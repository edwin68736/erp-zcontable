package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CreditNoteInput datos que pide el usuario para anular un comprobante electrónico con una nota de crédito.
type CreditNoteInput struct {
	// ReasonCode motivo del catálogo 09 de SUNAT; vacío = «01 Anulación de la operación».
	ReasonCode string
	// Reason texto libre que se imprime y viaja a SUNAT como descripción del motivo; vacío = el nombre del catálogo.
	Reason string
	// SeriesID serie de nota de crédito; 0 = la que corresponda (por defecto del área y del tipo corregido).
	SeriesID uint
}

// FiscalReceiptCreditNoteService emite notas de crédito electrónicas que dejan sin efecto una boleta o factura
// ya aceptada por SUNAT.
type FiscalReceiptCreditNoteService struct {
	series   *FiscalDocumentSeriesService
	receipt  *FiscalReceiptService
	einvoice *EInvoiceService
}

func NewFiscalReceiptCreditNoteService() *FiscalReceiptCreditNoteService {
	return &FiscalReceiptCreditNoteService{
		series:   NewFiscalDocumentSeriesService(),
		receipt:  NewFiscalReceiptService(),
		einvoice: NewEInvoiceService(),
	}
}

// ErrCreditNoteNotAllowed se devuelve (con el motivo en el mensaje) cuando el comprobante no admite la nota.
var ErrCreditNoteNotAllowed = errors.New("el comprobante no se puede anular con nota de crédito")

func creditNoteBlocked(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrCreditNoteNotAllowed, fmt.Sprintf(format, a...))
}

// ActiveCreditNoteSQL condición (sobre tukifac_fiscal_receipts) de una nota que sigue «ocupando» al comprobante.
// Una nota en error CON código de SUNAT/facturador (p. ej. 1033, número ya usado en otro sistema) recibió un veredicto
// definitivo: no salió, así que no bloquea y se puede emitir otra con otro número. Sin código no se sabe si salió: bloquea
// hasta reintentarla. Una nota rechazada por SUNAT tampoco cuenta: el comprobante sigue vigente.
const ActiveCreditNoteSQL = "(e_invoice_status IN ('pending','signed','accepted','observed') OR (e_invoice_status = 'error' AND COALESCE(sunat_code, '') = ''))"

// validateAnnullable comprueba lo que depende del comprobante original (sin tocar la base de datos).
func validateAnnullable(orig *models.TukifacFiscalReceipt, reason CreditNoteReason) error {
	if orig.DocumentTypeID != "01" && orig.DocumentTypeID != "03" {
		return creditNoteBlocked("solo las facturas y boletas electrónicas se corrigen con nota de crédito")
	}
	if reason.FacturaOnly && orig.DocumentTypeID != "01" {
		return creditNoteBlocked("el motivo «%s» solo corresponde a facturas", reason.Label)
	}
	if orig.AnnulledByReceiptID != nil {
		return creditNoteBlocked("ya está anulado con la nota de crédito %s", orig.AnnulledByNumber)
	}
	switch orig.EInvoiceStatus {
	case EInvoiceStatusAccepted, EInvoiceStatusObserved:
		return nil
	case EInvoiceStatusNone:
		return creditNoteBlocked("es un comprobante interno, no se envió a SUNAT")
	case EInvoiceStatusRejected:
		return creditNoteBlocked("SUNAT lo rechazó, así que no existe para SUNAT: emita uno nuevo")
	case EInvoiceStatusError:
		return creditNoteBlocked("no llegó a SUNAT (hubo un error de envío): reintente el envío o emita uno nuevo")
	default:
		return creditNoteBlocked("SUNAT aún no responde si lo aceptó; espere su respuesta")
	}
}

// resolveCreditNoteSeries elige la serie de nota de crédito: la pedida o, si no, la por defecto del mismo área y de la
// letra que SUNAT exige (F si corrige una factura, B si corrige una boleta).
func (s *FiscalReceiptCreditNoteService) resolveCreditNoteSeries(orig *models.TukifacFiscalReceipt, seriesID uint) (*models.FiscalDocumentSeries, error) {
	letter := "B"
	if orig.DocumentTypeID == "01" {
		letter = "F"
	}
	suitable := func(ser *models.FiscalDocumentSeries) error {
		switch {
		case ser.SunatCode != models.FiscalDocTypeCreditNote:
			return errors.New("la serie elegida no es de notas de crédito (código SUNAT 07)")
		case !ser.Active:
			return errors.New("la serie de nota de crédito está inactiva")
		case !ser.SendsToSunat:
			return errors.New("la serie de nota de crédito no está marcada para enviarse a SUNAT")
		case !strings.HasPrefix(strings.ToUpper(ser.Series), letter):
			return fmt.Errorf("la nota de una %s debe usar una serie que empiece con %s (ej. %sC01)", map[string]string{"B": "boleta", "F": "factura"}[letter], letter, letter)
		}
		return nil
	}
	if seriesID > 0 {
		ser, err := s.series.GetByID(seriesID)
		if err != nil {
			return nil, errors.New("serie no encontrada")
		}
		if err := suitable(ser); err != nil {
			return nil, err
		}
		return ser, nil
	}
	area := ""
	if orig.FiscalSeriesID != nil {
		var os models.FiscalDocumentSeries
		if err := database.DB.Select("id", "area").First(&os, *orig.FiscalSeriesID).Error; err == nil {
			area = os.Area
		}
	}
	q := database.DB.Where("sunat_code = ? AND active = ? AND sends_to_sunat = ? AND series LIKE ?",
		models.FiscalDocTypeCreditNote, true, true, letter+"%")
	if area != "" {
		q = q.Where("area = ?", area)
	}
	var ser models.FiscalDocumentSeries
	if err := q.Order("is_default DESC, id ASC").First(&ser).Error; err != nil {
		what := "boletas"
		if letter == "F" {
			what = "facturas"
		}
		return nil, fmt.Errorf("no hay una serie de notas de crédito para %s: cree una en Ajustes → Series y correlativos "+
			"(código SUNAT 07, serie %sC01 u otra que empiece con %s, «Enviar a SUNAT» activado)", what, letter, letter)
	}
	return &ser, nil
}

// IssueCreditNote emite la nota de crédito que acredita el comprobante completo y la envía a SUNAT. El comprobante
// original queda anulado cuando SUNAT acepta la nota (ver EInvoiceService.Refresh).
func (s *FiscalReceiptCreditNoteService) IssueCreditNote(receiptID uint, in CreditNoteInput, userID uint) (*models.TukifacFiscalReceipt, error) {
	code := strings.TrimSpace(in.ReasonCode)
	if code == "" {
		code = creditNoteReasons[0].Code
	}
	reason, ok := CreditNoteReasonByCode(code)
	if !ok {
		return nil, fmt.Errorf("el motivo %q no está disponible: use 01 (anulación de la operación), 02 (error en el RUC, solo facturas) o 06 (devolución total)", code)
	}
	text := strings.TrimSpace(in.Reason)
	if len([]rune(text)) > 250 {
		return nil, errors.New("el detalle del motivo no puede superar 250 caracteres")
	}
	if text == "" {
		text = reason.Label
	}

	var orig models.TukifacFiscalReceipt
	if err := database.DB.First(&orig, receiptID).Error; err != nil {
		return nil, errors.New("comprobante no encontrado")
	}
	if err := validateAnnullable(&orig, reason); err != nil {
		return nil, err
	}
	if err := s.einvoice.EnsureReady(); err != nil {
		return nil, err
	}
	ser, err := s.resolveCreditNoteSeries(&orig, in.SeriesID)
	if err != nil {
		return nil, err
	}

	var nc models.TukifacFiscalReceipt
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		// Con el comprobante bloqueado se vuelve a comprobar: dos pedidos simultáneos no pueden emitir dos notas.
		var locked models.TukifacFiscalReceipt
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&locked, receiptID).Error; e != nil {
			return errors.New("comprobante no encontrado")
		}
		if e := validateAnnullable(&locked, reason); e != nil {
			return e
		}
		var open models.TukifacFiscalReceipt
		e := tx.Where("affected_receipt_id = ? AND document_type_id = ? AND "+ActiveCreditNoteSQL,
			locked.ID, models.FiscalDocTypeCreditNote).Order("id DESC").First(&open).Error
		if e == nil {
			return creditNoteBlocked("ya tiene la nota de crédito %s (%s)", open.Number, einvoiceStatusLabel(open.EInvoiceStatus))
		} else if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		var lines []models.FiscalReceiptLine
		if e := tx.Where("fiscal_receipt_id = ?", locked.ID).Order("sort_order ASC, id ASC").Find(&lines).Error; e != nil {
			return e
		}
		if len(lines) == 0 {
			return creditNoteBlocked("no tiene el detalle guardado, necesario para la nota de crédito")
		}

		fullNumber, _, e := s.series.ReserveNextNumberTx(tx, ser.ID)
		if e != nil {
			return e
		}
		serID := ser.ID
		affID := locked.ID
		var by *uint
		if userID > 0 {
			u := userID
			by = &u
		}
		nc = models.TukifacFiscalReceipt{
			ExternalID:           fmt.Sprintf("local-nc%d-%s", locked.ID, fullNumber),
			CompanyID:            locked.CompanyID,
			DocumentTypeID:       models.FiscalDocTypeCreditNote,
			Number:               fullNumber,
			Total:                locked.Total,
			Subtotal:             locked.Subtotal,
			TaxAmount:            locked.TaxAmount,
			TotalDiscount:        locked.TotalDiscount,
			IssueDate:            time.Now(),
			CustomerNumber:       locked.CustomerNumber,
			CustomerName:         locked.CustomerName,
			CustomerDocType:      locked.CustomerDocType,
			CustomerAddress:      locked.CustomerAddress,
			ReconciliationStatus: models.TukifacReceiptCreditNote,
			StateTypeDescription: "Nota de crédito",
			Origin:               models.TukifacReceiptOriginIssuedLocal,
			IssuedByUserID:       by,
			FiscalSeriesID:       &serID,
			Area:                 models.NormalizeProductArea(locked.Area),
			PaymentMethod:        locked.PaymentMethod,
			Notes:                text,
			EInvoiceStatus:       EInvoiceStatusPending,
			NoteReasonCode:       reason.Code,
			NoteReason:           text,
			AffectedReceiptID:    &affID,
			AffectedDocType:      locked.DocumentTypeID,
			AffectedNumber:       locked.Number,
		}
		if e := tx.Create(&nc).Error; e != nil {
			return e
		}
		for i := range lines {
			ln := lines[i]
			ln.ID = 0
			ln.FiscalReceiptID = nc.ID
			ln.CreatedAt = time.Time{}
			ln.UpdatedAt = time.Time{}
			if e := tx.Create(&ln).Error; e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.einvoice.ProcessAsync(nc.ID)
	return &nc, nil
}

// einvoiceStatusLabel nombre corto del estado, para mensajes.
func einvoiceStatusLabel(status string) string {
	switch status {
	case EInvoiceStatusPending, EInvoiceStatusSigned:
		return "en proceso de envío"
	case EInvoiceStatusAccepted:
		return "aceptada por SUNAT"
	case EInvoiceStatusObserved:
		return "aceptada con observaciones"
	case EInvoiceStatusError:
		return "con error de envío: reintente ese envío"
	case EInvoiceStatusRejected:
		return "rechazada por SUNAT"
	}
	return status
}

// applyCreditNoteAcceptance deja anulado el comprobante que corrige una nota de crédito aceptada por SUNAT y libera
// el pago al que estaba vinculado para que pueda recibir un comprobante nuevo. Es idempotente.
func applyCreditNoteAcceptance(note *models.TukifacFiscalReceipt) error {
	if note == nil || note.DocumentTypeID != models.FiscalDocTypeCreditNote || note.AffectedReceiptID == nil {
		return nil
	}
	reason, ok := CreditNoteReasonByCode(note.NoteReasonCode)
	if !ok || !reason.AnnulsReceipt {
		return nil
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		res := tx.Model(&models.TukifacFiscalReceipt{}).
			Where("id = ? AND annulled_by_receipt_id IS NULL", *note.AffectedReceiptID).
			Updates(map[string]any{"annulled_by_receipt_id": note.ID, "annulled_by_number": note.Number, "annulled_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		var orig models.TukifacFiscalReceipt
		if err := tx.Select("id", "linked_payment_id").First(&orig, *note.AffectedReceiptID).Error; err != nil {
			return err
		}
		if orig.LinkedPaymentID != nil {
			return tx.Model(&models.Payment{}).
				Where("id = ? AND fiscal_status = ?", *orig.LinkedPaymentID, "linked").
				Update("fiscal_status", "pending_receipt").Error
		}
		return nil
	})
}

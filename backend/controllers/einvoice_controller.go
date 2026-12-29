package controllers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"miappfiber/config"
	"miappfiber/database"
	"miappfiber/models"
	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// EInvoiceController facturación electrónica: ajustes del facturador y seguimiento de cada comprobante.
type EInvoiceController struct {
	settings *services.EInvoiceSettingsService
	svc      *services.EInvoiceService
	receipts *services.FiscalReceiptService
	access   *services.AccessService
	notes    *services.FiscalReceiptCreditNoteService
}

func NewEInvoiceController() *EInvoiceController {
	return &EInvoiceController{
		settings: services.NewEInvoiceSettingsService(),
		svc:      services.NewEInvoiceService(),
		receipts: services.NewFiscalReceiptService(),
		access:   services.NewAccessService(),
		notes:    services.NewFiscalReceiptCreditNoteService(),
	}
}

// GetSettingsAPI GET /einvoice/settings — nunca devuelve secretos, solo si están configurados.
func (ctrl *EInvoiceController) GetSettingsAPI(c fiber.Ctx) error {
	row, err := ctrl.settings.Get()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// UpdateSettingsAPI PUT /einvoice/settings.
func (ctrl *EInvoiceController) UpdateSettingsAPI(c fiber.Ctx) error {
	var body services.EInvoiceSettingsInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	row, err := ctrl.settings.Save(&body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// ConnectAPI POST /einvoice/connect — conecta el ERP con el facturador canjeando el código de enlace que se genera en
// el panel del facturador (Conexiones). Guarda la dirección y el token cifrado; no hay que copiar nada a mano.
func (ctrl *EInvoiceController) ConnectAPI(c fiber.Ctx) error {
	var body struct {
		FacturadorURL string `json:"facturador_url"`
		Code          string `json:"code"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	row, conn, err := ctrl.settings.Connect(ctx, body.FacturadorURL, body.Code)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"settings": row, "system": conn.Slug, "system_name": conn.Name}})
}

// TestSettingsAPI POST /einvoice/settings/test — registra al emisor en el facturador y prueba la conexión.
// Si el RUC ya está con otro sistema responde 409 (code ruc_assigned) para que la pantalla pregunte; con
// {"request_transfer": true} deja pedido el traspaso.
func (ctrl *EInvoiceController) TestSettingsAPI(c fiber.Ctx) error {
	var body struct {
		RequestTransfer bool `json:"request_transfer"`
	}
	_ = c.Bind().Body(&body) // el cuerpo es opcional
	ctx, cancel := context.WithTimeout(c.Context(), 60*time.Second)
	defer cancel()
	status, message, err := ctrl.svc.SyncAndTest(ctx, body.RequestTransfer)
	if err != nil {
		var terr *services.EInvoiceTransferError
		if errors.As(err, &terr) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": terr.Error(), "code": "ruc_assigned", "ruc": terr.RUC,
				"current_consumer": terr.CurrentConsumer, "transfer_requested": terr.Requested,
			})
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	row, _ := ctrl.settings.Get()
	return c.JSON(fiber.Map{"data": fiber.Map{"status": status, "message": message, "settings": row}})
}

func (ctrl *EInvoiceController) receiptForRequest(c fiber.Ctx) (*models.TukifacFiscalReceipt, error) {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return nil, fiber.NewError(fiber.StatusBadRequest, "ID inválido")
	}
	var rec models.TukifacFiscalReceipt
	if err := database.DB.First(&rec, uint(id)).Error; err != nil {
		return nil, fiber.NewError(fiber.StatusNotFound, "Comprobante no encontrado")
	}
	if !hasStudioScope(c) {
		uid, err := getUserID(c)
		if err != nil {
			return nil, fiber.NewError(fiber.StatusUnauthorized, "No autenticado")
		}
		ok, err := ctrl.access.CanAccessCompany(uid, rec.CompanyID)
		if err != nil || !ok {
			return nil, fiber.NewError(fiber.StatusForbidden, "Sin acceso a esta empresa")
		}
	}
	return &rec, nil
}

// StatusAPI GET /fiscal-receipts/:id/einvoice — consulta el estado actual (y lo actualiza si aún no hay veredicto).
// `pdf_ready` es verdadero apenas existe el hash: el PDF no espera a SUNAT.
func (ctrl *EInvoiceController) StatusAPI(c fiber.Ctx) error {
	rec, err := ctrl.receiptForRequest(c)
	if err != nil {
		return err
	}
	// También se consulta si SUNAT ya respondió pero el comprobante quedó sin hash: se completa con el XML firmado.
	noHash := (rec.EInvoiceStatus == services.EInvoiceStatusAccepted || rec.EInvoiceStatus == services.EInvoiceStatusObserved) && rec.SunatHash == ""
	if rec.EInvoiceStatus == services.EInvoiceStatusPending || rec.EInvoiceStatus == services.EInvoiceStatusSigned || noHash {
		ctx, cancel := context.WithTimeout(c.Context(), 20*time.Second)
		defer cancel()
		_ = ctrl.svc.Refresh(ctx, rec.ID)
		database.DB.First(rec, rec.ID)
	}
	return c.JSON(fiber.Map{"data": einvoiceView(rec)})
}

func einvoiceView(rec *models.TukifacFiscalReceipt) fiber.Map {
	view := fiber.Map{
		"id":                rec.ID,
		"number":            rec.Number,
		"document_type":     rec.DocumentTypeID,
		"einvoice_status":   rec.EInvoiceStatus,
		"electronic":        rec.EInvoiceStatus != services.EInvoiceStatusNone,
		"pdf_ready":         rec.EInvoiceStatus == services.EInvoiceStatusNone || rec.SunatHash != "",
		"sunat_hash":        rec.SunatHash,
		"qr_data":           rec.QRData,
		"sunat_code":        rec.SunatCode,
		"sunat_message":     rec.SunatMessage,
		"last_error":        rec.EInvoiceLastError,
		"sunat_accepted_at": rec.SunatAcceptedAt,
		"has_xml":           rec.XmlSignedPath != "",
		"has_cdr":           rec.CdrPath != "",
		// Nota de crédito: motivo y comprobante que corrige. Comprobante corregido: la nota que lo anuló.
		"note_reason_code":   rec.NoteReasonCode,
		"note_reason":        rec.NoteReason,
		"affected_number":    rec.AffectedNumber,
		"annulled_by_number": rec.AnnulledByNumber,
		"annulled_at":        rec.AnnulledAt,
		"credit_note":        nil,
	}
	// La nota de crédito más reciente que cuelga de este comprobante (en proceso, aceptada o con error).
	if rec.DocumentTypeID == "01" || rec.DocumentTypeID == "03" {
		var nc models.TukifacFiscalReceipt
		err := database.DB.Select("id", "number", "e_invoice_status", "e_invoice_last_error", "sunat_message").
			Where("affected_receipt_id = ? AND document_type_id = ? AND "+services.ActiveCreditNoteSQL, rec.ID, models.FiscalDocTypeCreditNote).
			Order("id DESC").First(&nc).Error
		if err == nil {
			view["credit_note"] = fiber.Map{"id": nc.ID, "number": nc.Number, "einvoice_status": nc.EInvoiceStatus, "last_error": nc.EInvoiceLastError}
		} else {
			// Sin nota vigente: si hubo una que SUNAT rechazó o que falló con veredicto, se informa (y se puede emitir otra).
			var failed models.TukifacFiscalReceipt
			if e := database.DB.Select("id", "number", "e_invoice_status", "e_invoice_last_error", "sunat_code", "sunat_message").
				Where("affected_receipt_id = ? AND document_type_id = ? AND NOT "+services.ActiveCreditNoteSQL, rec.ID, models.FiscalDocTypeCreditNote).
				Order("id DESC").First(&failed).Error; e == nil {
				msg := failed.SunatMessage
				if msg == "" {
					msg = failed.EInvoiceLastError
				}
				view["failed_credit_note"] = fiber.Map{"id": failed.ID, "number": failed.Number, "sunat_code": failed.SunatCode, "message": msg}
			}
		}
	}
	return view
}

// CreditNoteReasonsAPI GET /fiscal-receipts/credit-note-reasons — motivos del catálogo 09 que el ERP sabe emitir.
func (ctrl *EInvoiceController) CreditNoteReasonsAPI(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"data": services.CreditNoteReasons()})
}

// CreditNoteAPI POST /fiscal-receipts/:id/credit-note — anula una boleta o factura aceptada por SUNAT emitiendo una
// nota de crédito por su total. El comprobante queda anulado cuando SUNAT acepta la nota.
func (ctrl *EInvoiceController) CreditNoteAPI(c fiber.Ctx) error {
	rec, err := ctrl.receiptForRequest(c)
	if err != nil {
		return err
	}
	var body struct {
		ReasonCode string `json:"reason_code"`
		Reason     string `json:"reason"`
		SeriesID   uint   `json:"series_id"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, _ := getUserID(c)
	note, err := ctrl.notes.IssueCreditNote(rec.ID, services.CreditNoteInput{ReasonCode: body.ReasonCode, Reason: body.Reason, SeriesID: body.SeriesID}, uid)
	if err != nil {
		status := fiber.StatusBadRequest
		if errors.Is(err, services.ErrCreditNoteNotAllowed) {
			status = fiber.StatusConflict
		}
		return c.Status(status).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": fiber.Map{"id": note.ID, "number": note.Number, "einvoice_status": note.EInvoiceStatus}})
}

// RetryAPI POST /fiscal-receipts/:id/einvoice/retry.
func (ctrl *EInvoiceController) RetryAPI(c fiber.Ctx) error {
	rec, err := ctrl.receiptForRequest(c)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	if err := ctrl.svc.Retry(ctx, rec.ID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	database.DB.First(rec, rec.ID)
	return c.JSON(fiber.Map{"data": einvoiceView(rec)})
}

// FileAPI GET /fiscal-receipts/:id/einvoice/files/:kind — XML firmado o CDR guardados. El PDF no pasa por aquí:
// lo arma el ERP.
func (ctrl *EInvoiceController) FileAPI(c fiber.Ctx) error {
	rec, err := ctrl.receiptForRequest(c)
	if err != nil {
		return err
	}
	var rel, name, ctype string
	switch c.Params("kind") {
	case "xml":
		rel, name, ctype = rec.XmlSignedPath, rec.Number+".xml", "application/xml"
	case "cdr":
		rel, name, ctype = rec.CdrPath, "R-"+rec.Number+".zip", "application/zip"
	default:
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Archivo no disponible"})
	}
	if rel == "" {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Archivo no disponible todavía"})
	}
	data, err := os.ReadFile(filepath.Join(config.AppConfig.StoragePath, filepath.FromSlash(rel)))
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Archivo no disponible"})
	}
	c.Set("Content-Type", ctype)
	c.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	return c.Send(data)
}

package services

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"
	debtsvc "miappfiber/services/debt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PaymentService struct{}

func NewPaymentService() *PaymentService {
	return &PaymentService{}
}

// PaymentAllocationInput línea de imputación manual o precalculada.
type PaymentAllocationInput struct {
	DocumentID uint    `json:"document_id"`
	Amount     float64 `json:"amount"`
	// NewDebt: en lugar de una deuda existente, una deuda nueva que se crea en este mismo pago y se cobra con él (solo imputación
	// manual). Su monto es el de la deuda.
	NewDebt *NewDebtInput `json:"new_debt,omitempty"`
}

// PaymentCreateParams creación de pago con FIFO, manual o un solo documento.
type PaymentCreateParams struct {
	CompanyID      uint
	DocumentID     *uint
	Type           string
	Date           time.Time
	Amount         float64
	DiscountAmount float64
	Method         string
	Reference      string
	Attachment     string
	Description    string
	Notes          string
	AllocationMode string // fifo, manual (implícito si hay allocations), vacío + document_id = un documento
	Allocations    []PaymentAllocationInput
	FiscalStatus   string // na, pending_receipt, linked
	// Purpose (Fase 4 §2): decisión EXPLÍCITA del llamador sobre la naturaleza del dinero —
	// models.PaymentPurposeDebt o models.PaymentPurposeService. Nil = sin clasificar, permitido
	// únicamente por compatibilidad con los llamadores existentes que todavía no lo proporcionan
	// (comportamiento sin cambios para ellos). Nunca se infiere aquí de Allocations, DocumentID,
	// TaxSettlementID ni de ningún otro campo — si el flujo conoce la naturaleza del dinero, debe
	// fijar este campo explícitamente.
	Purpose *string
	// AllowUnallocatedRemainder: en FIFO, si la deuda es menor que el monto, se imputa solo lo posible y el resto queda
	// como saldo a favor en el mismo pago (monto total del pago sin cambiar). Típico en conciliación Tukifac.
	AllowUnallocatedRemainder bool
	TaxSettlementID           *uint
}

type PaymentListParams struct {
	CompanyID         uint
	DocumentID        uint
	Type              string
	DateFrom          *time.Time
	DateTo            *time.Time
	AllowedCompanyIDs []uint
	// Area: contabilidad | administracion; vacío = sin filtrar.
	Area string
}

func normalizePaymentType(value string) string {
	v := strings.TrimSpace(strings.ToLower(value))
	switch v {
	case "":
		return ""
	case "applied":
		return "applied"
	case "on_account":
		return "on_account"
	default:
		return v
	}
}

func isValidPaymentType(value string) bool {
	return value == "applied" || value == "on_account"
}

func recalculateDocumentStatusTx(tx *gorm.DB, documentID uint) error {
	return debtsvc.NewService().PersistBalanceAndStatus(tx, documentID)
}

func (s *PaymentService) Create(input *models.Payment) error {
	if input == nil {
		return errors.New("datos inválidos")
	}
	if input.Date.IsZero() {
		input.Date = time.Now()
	}
	fs := strings.TrimSpace(input.FiscalStatus)
	if fs == "" {
		fs = "na"
	}
	p := PaymentCreateParams{
		CompanyID:      input.CompanyID,
		DocumentID:     input.DocumentID,
		Type:           input.Type,
		Date:           input.Date,
		Amount:         input.Amount,
		Method:         input.Method,
		Reference:      input.Reference,
		Attachment:     input.Attachment,
		Description:    strings.TrimSpace(input.Description),
		Notes:          input.Notes,
		FiscalStatus:   fs,
		AllocationMode: "",
		Allocations:    nil,
	}
	_, err := s.CreateFromParams(&p)
	return err
}

// CreateFromParams registra pago con imputación simple, FIFO o manual. Devuelve el id del pago. Si el registro termina bien,
// dispara el gancho opcional OnPaymentRegistered (nil por defecto; ver client_hooks.go).
func (s *PaymentService) CreateFromParams(p *PaymentCreateParams) (uint, error) {
	id, err := s.createFromParams(p)
	if err == nil && id > 0 {
		fireClientHook("pago registrado", OnPaymentRegistered, p.CompanyID, id)
	}
	return id, err
}

func (s *PaymentService) createFromParams(p *PaymentCreateParams) (uint, error) {
	if p.CompanyID == 0 {
		return 0, errors.New("la empresa es requerida")
	}
	if p.Amount <= 0 {
		return 0, errors.New("el monto debe ser mayor a 0")
	}
	p.DiscountAmount = math.Round(p.DiscountAmount*100) / 100
	if p.DiscountAmount < 0 {
		return 0, errors.New("el descuento no puede ser negativo")
	}
	if p.Date.IsZero() {
		p.Date = time.Now()
	}

	p.Type = normalizePaymentType(p.Type)
	if p.Type == "" {
		p.Type = "on_account"
	}
	if !isValidPaymentType(p.Type) {
		return 0, errors.New("tipo de pago inválido")
	}
	if p.Purpose != nil && !models.IsValidPaymentPurpose(*p.Purpose) {
		return 0, errors.New("purpose inválido: use 'deuda' o 'servicio'")
	}
	// Un pago registrado desde Finanzas es dinero para cancelar deudas: nace clasificado como «deuda» (el blueprint exige
	// fijar el propósito al crear; sin esto quedaba NULL y luego no se podía aplicar). El POS fija «servicio» por su cuenta.
	if p.Purpose == nil {
		deuda := models.PaymentPurposeDebt
		p.Purpose = &deuda
	}

	if p.DocumentID != nil && *p.DocumentID == 0 {
		p.DocumentID = nil
	}

	fs := strings.TrimSpace(p.FiscalStatus)
	if fs == "" {
		fs = "na"
	}
	p.FiscalStatus = fs

	if p.Type == "on_account" && hasNewDebts(p.Allocations) {
		return 0, errors.New("una deuda nueva solo se puede cobrar en un pago aplicado a deudas")
	}
	if p.Type == "on_account" {
		p.DocumentID = nil
		p.Allocations = nil
		p.TaxSettlementID = nil
		pay := models.Payment{
			CompanyID:    p.CompanyID,
			DocumentID:   nil,
			Type:         "on_account",
			Purpose:      p.Purpose,
			Date:         p.Date,
			Amount:       p.Amount,
			Method:       p.Method,
			Reference:    p.Reference,
			Attachment:   p.Attachment,
			Description:  p.Description,
			Notes:        p.Notes,
			FiscalStatus: p.FiscalStatus,
		}
		if err := database.DB.Create(&pay).Error; err != nil {
			return 0, err
		}
		return pay.ID, nil
	}

	if p.TaxSettlementID != nil && *p.TaxSettlementID > 0 {
		var ts models.TaxSettlement
		if err := database.DB.First(&ts, *p.TaxSettlementID).Error; err != nil {
			return 0, errors.New("liquidación inválida")
		}
		if ts.CompanyID != p.CompanyID {
			return 0, errors.New("la liquidación no corresponde a la empresa del pago")
		}
		if ts.Status != models.TaxSettlementStatusIssued {
			return 0, errors.New("solo se puede vincular el pago a una liquidación emitida")
		}
	}

	// applied
	mode := strings.ToLower(strings.TrimSpace(p.AllocationMode))
	if p.DiscountAmount > 0.005 && mode == "fifo" {
		return 0, errors.New("el descuento no puede combinarse con imputación FIFO")
	}
	var lines []PaymentAllocationInput

	newDebts := hasNewDebts(p.Allocations)
	if newDebts {
		if err := validateNewDebtLines(p.Allocations); err != nil {
			return 0, err
		}
	}
	if len(p.Allocations) > 0 {
		lines = p.Allocations
		mode = "manual"
	} else if mode == "fifo" {
		var err error
		lines, err = s.buildFIFOAllocations(p.CompanyID, p.Amount, p.AllowUnallocatedRemainder, p.TaxSettlementID)
		if err != nil {
			return 0, err
		}
		if len(lines) == 0 && p.AllowUnallocatedRemainder && p.Amount > 0 {
			pay := models.Payment{
				CompanyID:    p.CompanyID,
				DocumentID:   nil,
				Type:         "on_account",
				Purpose:      p.Purpose,
				Date:         p.Date,
				Amount:       p.Amount,
				Method:       p.Method,
				Reference:    p.Reference,
				Attachment:   p.Attachment,
				Description:  p.Description,
				Notes:        p.Notes,
				FiscalStatus: p.FiscalStatus,
			}
			if err := database.DB.Create(&pay).Error; err != nil {
				return 0, err
			}
			return pay.ID, nil
		}
	} else if p.DocumentID != nil {
		debtSvc := debtsvc.NewService()
		var doc models.Document
		if err := database.DB.First(&doc, *p.DocumentID).Error; err != nil {
			return 0, errors.New("documento inválido")
		}
		if doc.CompanyID != p.CompanyID {
			return 0, errors.New("el documento no pertenece a la empresa")
		}
		bal := debtSvc.EffectiveBalance(database.DB, &doc)
		if p.DiscountAmount > 0.005 {
			if math.Abs(p.Amount+p.DiscountAmount-bal) > 0.02 {
				return 0, errors.New("con descuento, el monto pagado más el descuento debe igualar el saldo de la deuda")
			}
			lines = []PaymentAllocationInput{{DocumentID: *p.DocumentID, Amount: bal}}
		} else {
			// Fase 2.3: si el monto pagado excede el saldo de la deuda, se imputa solo hasta el
			// saldo disponible — el resto queda como remanente sin aplicar dentro del mismo Payment,
			// en vez de intentar imputar el monto completo (lo que antes siempre fallaba por exceder
			// el saldo del documento). Si el monto no excede el saldo, el comportamiento es idéntico
			// al de siempre (allocation = monto completo).
			allocAmount := p.Amount
			if allocAmount > bal {
				allocAmount = bal
			}
			lines = []PaymentAllocationInput{{DocumentID: *p.DocumentID, Amount: allocAmount}}
		}
		mode = "single"
	} else {
		return 0, errors.New("indique documento, allocation_mode=fifo o lista allocations")
	}

	// Con deudas nuevas la validación completa (montos, descuento, saldos) corre dentro de la transacción, ya con esas deudas creadas:
	// si algo falla se deshace todo, también la deuda.
	if (mode == "manual" || mode == "single") && !newDebts {
		var sum float64
		for _, ln := range lines {
			if ln.DocumentID == 0 || ln.Amount <= 0 {
				return 0, errors.New("cada imputación requiere documento y monto válido")
			}
			sum += ln.Amount
		}
		debtSvc := debtsvc.NewService()
		if err := debtSvc.ValidatePaymentAmountsAndAllocations(database.DB, p.CompanyID, p.Amount, p.DiscountAmount, toDebtLines(lines), p.TaxSettlementID); err != nil {
			return 0, err
		}
	}

	var paymentID uint
	debtSvc := debtsvc.NewService()
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if newDebts {
			created, cerr := s.createNewDebtsTx(tx, p.CompanyID, p.TaxSettlementID, p.Date, lines)
			if cerr != nil {
				return cerr
			}
			lines = created
		}
		applyLines := toDebtLines(lines)
		pid, err := debtSvc.ApplyPaymentTx(tx, debtsvc.ApplyPaymentInput{
			CompanyID:       p.CompanyID,
			Date:            p.Date,
			Amount:          p.Amount,
			DiscountAmount:  p.DiscountAmount,
			Method:          p.Method,
			Reference:       p.Reference,
			Attachment:      p.Attachment,
			Description:     p.Description,
			Notes:           p.Notes,
			FiscalStatus:    p.FiscalStatus,
			TaxSettlementID: p.TaxSettlementID,
			Purpose:         p.Purpose,
			Lines:           applyLines,
		})
		if err != nil {
			return err
		}
		paymentID = pid
		return nil
	})
	return paymentID, err
}

func (s *PaymentService) buildFIFOAllocations(companyID uint, amount float64, allowPartial bool, taxSettlementID *uint) ([]PaymentAllocationInput, error) {
	var docs []models.Document
	q := database.DB.
		Where("company_id = ? AND status IN ?", companyID, []string{"pendiente", "parcial"})
	if taxSettlementID != nil && *taxSettlementID > 0 {
		q = q.Where("tax_settlement_id = ?", *taxSettlementID)
	}
	err := q.Order("issue_date ASC, id ASC").Find(&docs).Error
	if err != nil {
		return nil, err
	}

	debtSvc := debtsvc.NewService()
	remaining := amount
	var lines []PaymentAllocationInput

	for _, d := range docs {
		if remaining < 0.005 {
			break
		}
		bal := debtSvc.EffectiveBalance(database.DB, &d)
		if bal < 0.005 {
			continue
		}
		take := bal
		if take > remaining {
			take = remaining
		}
		if take >= 0.005 {
			lines = append(lines, PaymentAllocationInput{DocumentID: d.ID, Amount: take})
			remaining -= take
		}
	}

	// Fase 2.3: ya no se rechaza únicamente porque sobre dinero (remaining>0) habiendo encontrado
	// al menos una deuda que cubrir — es un sobrepago legítimo, el remanente queda sin aplicar
	// dentro del mismo Payment (ValidatePaymentAmountsAndAllocations ya lo permite). Se preserva sin
	// cambios el único caso que sigue bloqueado por defecto: no encontrar ninguna deuda en absoluto.
	if len(lines) == 0 && !allowPartial {
		if taxSettlementID != nil && *taxSettlementID > 0 {
			return nil, errors.New("no hay deudas vinculadas a esta liquidación con saldo pendiente (FIFO)")
		}
		return nil, errors.New("no hay documentos pendientes para aplicar FIFO")
	}
	return lines, nil
}

func (s *PaymentService) Update(id uint, input *models.Payment) error {
	var p models.Payment
	if err := database.DB.First(&p, id).Error; err != nil {
		return err
	}

	var allocCount int64
	database.DB.Model(&models.PaymentAllocation{}).Where("payment_id = ?", p.ID).Count(&allocCount)

	if p.DocumentID != nil || normalizePaymentType(p.Type) == "applied" || allocCount > 0 {
		return errors.New("no se puede editar un pago aplicado o con imputaciones; elimínelo y regístrelo de nuevo")
	}

	oldDocID := p.DocumentID

	if input.Amount > 0 {
		p.Amount = input.Amount
	}
	if !input.Date.IsZero() {
		p.Date = input.Date
	}
	if input.Method != "" {
		p.Method = input.Method
	}
	if input.Reference != "" {
		p.Reference = input.Reference
	}
	if input.Attachment != "" {
		p.Attachment = input.Attachment
	}
	if input.Notes != "" {
		p.Notes = input.Notes
	}
	if input.Description != "" {
		p.Description = input.Description
	}
	if input.DocumentID != nil {
		if *input.DocumentID == 0 {
			p.DocumentID = nil
		} else {
			p.DocumentID = input.DocumentID
		}
	}
	if strings.TrimSpace(input.Type) != "" {
		p.Type = normalizePaymentType(input.Type)
	}

	p.Type = normalizePaymentType(p.Type)
	if strings.TrimSpace(input.Type) != "" {
		if !isValidPaymentType(p.Type) {
			return errors.New("tipo de pago inválido")
		}
		if p.Type == "on_account" {
			p.DocumentID = nil
		}
		if p.Type == "applied" && p.DocumentID == nil {
			return errors.New("el documento es requerido para pagos aplicados")
		}
	} else {
		if p.DocumentID == nil {
			p.Type = "on_account"
		} else {
			p.Type = "applied"
		}
	}

	return database.DB.Transaction(func(tx *gorm.DB) error {
		var newDoc models.Document
		if p.DocumentID != nil {
			if err := tx.First(&newDoc, *p.DocumentID).Error; err != nil {
				return errors.New("documento inválido")
			}
			if newDoc.CompanyID != p.CompanyID {
				return errors.New("el documento no pertenece a la empresa")
			}
			if newDoc.Status == "anulado" {
				return errors.New("no se puede registrar pagos en un documento anulado")
			}

			debtSvc := debtsvc.NewService()
			paidOthers := debtSvc.PaidTotal(tx, *p.DocumentID) - p.Amount
			if paidOthers < 0 {
				paidOthers = 0
			}
			bal := debtsvc.BalanceFromTotalPaid(newDoc.TotalAmount, paidOthers)
			if p.Amount > bal+0.005 {
				return errors.New("el monto excede el saldo del documento")
			}
		}

		if err := tx.Save(&p).Error; err != nil {
			return err
		}

		if oldDocID != nil && (p.DocumentID == nil || *oldDocID != *p.DocumentID) {
			if err := recalculateDocumentStatusTx(tx, *oldDocID); err != nil {
				return err
			}
		}
		if p.DocumentID != nil {
			if err := recalculateDocumentStatusTx(tx, *p.DocumentID); err != nil {
				return err
			}
		}
		return nil
	})
}

// AllocateExisting aplica dinero disponible de un Payment YA EXISTENTE a una o varias deudas, sin
// crear un Payment nuevo (Fase 2.4). Toda la validación de negocio vive en
// debt.AllocateExistingPaymentTx — este wrapper solo abre la transacción, mismo patrón que
// CreateFromParams.
func (s *PaymentService) AllocateExisting(paymentID, companyID uint, lines []PaymentAllocationInput) error {
	if len(lines) == 0 {
		return errors.New("indique al menos una imputación")
	}
	debtSvc := debtsvc.NewService()
	return database.DB.Transaction(func(tx *gorm.DB) error {
		return debtSvc.AllocateExistingPaymentTx(tx, debtsvc.AllocateExistingInput{
			PaymentID: paymentID,
			CompanyID: companyID,
			Lines:     toDebtLines(lines),
		})
	})
}

func (s *PaymentService) List(params PaymentListParams) ([]models.Payment, error) {
	var list []models.Payment
	q := database.DB.Preload("Company").Preload("Document").Preload("Allocations").Preload("TaxSettlement").Preload("TukifacFiscalReceipt").Model(&models.Payment{})

	if params.AllowedCompanyIDs != nil {
		if len(params.AllowedCompanyIDs) == 0 {
			return []models.Payment{}, nil
		}
		q = q.Where("company_id IN ?", params.AllowedCompanyIDs)
	}

	if params.CompanyID != 0 {
		q = q.Where("company_id = ?", params.CompanyID)
	}
	if params.DocumentID != 0 {
		q = q.Where("document_id = ?", params.DocumentID)
	}
	if strings.TrimSpace(params.Type) != "" {
		q = q.Where("type = ?", normalizePaymentType(params.Type))
	}
	if a := strings.TrimSpace(params.Area); a != "" {
		q = q.Where("area = ?", models.NormalizeProductArea(a))
	}
	if params.DateFrom != nil {
		q = q.Where("created_at >= ?", *params.DateFrom)
	}
	if params.DateTo != nil {
		q = q.Where("created_at < ?", *params.DateTo)
	}

	if err := q.Order("created_at DESC, id DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *PaymentService) ListPaged(params PaymentListParams, page int, perPage int) ([]models.Payment, int64, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}

	base := database.DB.Model(&models.Payment{})

	if params.AllowedCompanyIDs != nil {
		if len(params.AllowedCompanyIDs) == 0 {
			return []models.Payment{}, 0, nil
		}
		base = base.Where("company_id IN ?", params.AllowedCompanyIDs)
	}

	if params.CompanyID != 0 {
		base = base.Where("company_id = ?", params.CompanyID)
	}
	if params.DocumentID != 0 {
		base = base.Where("document_id = ?", params.DocumentID)
	}
	if strings.TrimSpace(params.Type) != "" {
		base = base.Where("type = ?", normalizePaymentType(params.Type))
	}
	if a := strings.TrimSpace(params.Area); a != "" {
		base = base.Where("area = ?", models.NormalizeProductArea(a))
	}
	if params.DateFrom != nil {
		base = base.Where("created_at >= ?", *params.DateFrom)
	}
	if params.DateTo != nil {
		base = base.Where("created_at < ?", *params.DateTo)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []models.Payment
	q := base.Preload("Company").
		Preload("Document").
		Preload("Allocations").
		Preload("TaxSettlement").
		Preload("TukifacFiscalReceipt").
		Order("created_at DESC, id DESC").
		Limit(perPage).
		Offset((page - 1) * perPage)

	if err := q.Find(&list).Error; err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (s *PaymentService) GetByID(id uint) (*models.Payment, error) {
	var p models.Payment
	if err := database.DB.
		Preload("Company").
		Preload("Document").
		Preload("Allocations").
		Preload("Allocations.Document").
		Preload("TaxSettlement").
		Preload("TukifacFiscalReceipt").
		First(&p, id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

// ErrPaymentAlreadyVoided (Fase 6, Blueprint §19): DeletePaymentTx devuelve este sentinel cuando el
// pago ya tenía VoidedAt fijado — idempotencia real: el llamador puede distinguir "ya estaba anulado"
// (no-op) de cualquier otro error, sin repetir ningún efecto secundario.
var ErrPaymentAlreadyVoided = errors.New("el pago ya fue anulado")

// DeletePaymentTx anula el pago (Fase 6, Blueprint §19: ya no es un DELETE físico —de hecho nunca lo
// fue, Payment usa soft-delete de GORM vía DeletedAt desde siempre— ahora además queda auditado con
// VoidedAt/VoidedBy/VoidReason) y revierte sus imputaciones dentro de una transacción ya abierta
// (p. ej. cascada al borrar/revertir una liquidación).
//
// Fase 2.5 (docs/diseno-fase2-5-locking-concurrencia-2026-09-14.md §7): el Payment se bloquea
// (FOR UPDATE) inmediatamente al leerlo, y los Documents afectados (por sus allocations o por el
// DocumentID legacy) se bloquean en orden ascendente por ID antes de borrar las allocations — mismo
// orden Payment→Documents(ASC) que usan AllocateExistingPaymentTx/ApplyPaymentTx, para que un
// borrado concurrente con una asignación sobre el mismo Payment quede serializado y nunca deje una
// allocation huérfana ni dinero aplicado sin rastro. Ese mismo lock es lo que hace atómica e
// idempotente la anulación: dos anulaciones concurrentes del mismo Payment se serializan ahí; la
// segunda, tras el lock, ve VoidedAt ya fijado y corta de inmediato sin repetir ningún efecto.
//
// Fase 6, Blueprint §19.5 (docs/diseno-fase6-paso2-cancelaciones-writeoff-2026-09-15.md A.3): además
// revierte Document.tax_settlement_id cuando este pago lo había establecido, SOLO si ningún otro
// Payment activo lo sigue sosteniendo (ver debt.Service.revertSettlementDebtLinksTx). No toca
// TaxSettlementLine (decisión E.1: fuera de alcance de Fase 6).
func (s *PaymentService) DeletePaymentTx(tx *gorm.DB, id uint, reason string, userID uint) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return errors.New("el motivo de anulación es obligatorio")
	}

	// Unscoped(): la primera anulación deja deleted_at fijado (igual que siempre), así que un
	// reintento con el scope por defecto de GORM ya no encontraría la fila (falsamente,
	// gorm.ErrRecordNotFound) y nunca llegaría al chequeo de idempotencia de abajo. Unscoped aquí NO
	// cambia nada para una fila todavía activa (deleted_at NULL) — solo permite ver también la ya
	// anulada, que es exactamente lo que la idempotencia necesita.
	var p models.Payment
	if err := tx.Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).First(&p, id).Error; err != nil {
		return err
	}

	if p.VoidedAt != nil {
		return ErrPaymentAlreadyVoided
	}

	// Una boleta o factura ya enviada a SUNAT no se deshace anulando el pago: solo se corrige con una nota de crédito.
	var locked []string
	tx.Model(&models.TukifacFiscalReceipt{}).
		Where("linked_payment_id = ? AND annulled_by_receipt_id IS NULL AND e_invoice_status NOT IN ?", id, []string{"", EInvoiceStatusRejected}).
		Pluck("number", &locked)
	if len(locked) > 0 {
		return fmt.Errorf("el pago tiene un comprobante electrónico emitido (%s): no se puede anular el pago; se corrige con una nota de crédito", strings.Join(locked, ", "))
	}

	// Comprobantes fiscales Tukifac vinculados: revertir conciliación antes de anular el pago.
	if err := tx.Model(&models.TukifacFiscalReceipt{}).
		Where("linked_payment_id = ? AND annulled_by_receipt_id IS NULL", id).
		Updates(map[string]interface{}{
			"linked_payment_id":     nil,
			"reconciliation_status": models.TukifacReceiptPending,
		}).Error; err != nil {
		return err
	}

	docIDs := map[uint]struct{}{}
	var allocs []models.PaymentAllocation
	tx.Where("payment_id = ?", id).Find(&allocs)
	for _, a := range allocs {
		docIDs[a.DocumentID] = struct{}{}
	}
	if p.DocumentID != nil {
		docIDs[*p.DocumentID] = struct{}{}
	}

	orderedDocIDs := make([]uint, 0, len(docIDs))
	for did := range docIDs {
		orderedDocIDs = append(orderedDocIDs, did)
	}
	if _, err := debtsvc.NewService().LockDocumentsForUpdateAsc(tx, orderedDocIDs); err != nil {
		return err
	}

	if err := tx.Where("payment_id = ?", id).Delete(&models.PaymentAllocation{}).Error; err != nil {
		return err
	}

	// Fase 6, Blueprint §19.5: revertir el vínculo deuda↔liquidación que este pago haya establecido,
	// solo si ningún otro Payment activo con el mismo TaxSettlementID lo sigue sosteniendo. Debe
	// correr DESPUÉS de borrar las allocations de este pago (para que la verificación de "¿sigue
	// habiendo otro pago activo?" ya no cuente las de este mismo pago que se está anulando).
	if p.TaxSettlementID != nil {
		if err := debtsvc.NewService().RevertSettlementDebtLinksTx(tx, *p.TaxSettlementID, orderedDocIDs); err != nil {
			return err
		}
	}

	now := time.Now()
	result := tx.Model(&models.Payment{}).Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]interface{}{
			"deleted_at":  now,
			"voided_at":   now,
			"voided_by":   userID,
			"void_reason": reason,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	for did := range docIDs {
		if err := recalculateDocumentStatusTx(tx, did); err != nil {
			return err
		}
	}
	return nil
}

// Delete anula un pago fuera de una transacción ya abierta (endpoint manual). reason es obligatorio
// (Blueprint §19); userID identifica al actor (0 si no aplica, p. ej. procesos internos sin usuario
// humano directo — ninguno de los llamadores actuales usa 0, ver TaxSettlementService).
func (s *PaymentService) Delete(id uint, reason string, userID uint) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		return s.DeletePaymentTx(tx, id, reason, userID)
	})
}

// PaymentVoidedListParams filtros para la vía de auditoría de pagos anulados (Fase 7,
// docs/diseno-fase7-paso2-ui-reportes-2026-09-15.md D.1). Deliberadamente un tipo separado de
// PaymentListParams — no comparte código con el listado activo para que nunca puedan mezclarse por
// accidente al reutilizar una misma función/ruta interna.
type PaymentVoidedListParams struct {
	CompanyID         uint
	DocumentID        uint
	VoidedFrom        *time.Time // filtra por voided_at, no por date (es una vista de auditoría de anulaciones)
	VoidedTo          *time.Time
	AllowedCompanyIDs []uint
	Area              string // contabilidad | administracion; vacío = sin filtrar
}

// ListVoided devuelve EXCLUSIVAMENTE pagos anulados (voided_at IS NOT NULL), con la información de
// auditoría precargada. Es la única función de lectura de Payment en todo el backend que usa
// .Unscoped() — necesario porque el scope por defecto de GORM (que toda otra consulta de Payment
// respeta) excluye estas filas automáticamente. El filtro explícito "voided_at IS NOT NULL" es la
// condición excluyente que garantiza que nunca puede devolver un pago activo: estructuralmente no
// puede solaparse con List/ListPaged/GetByID (ninguno de los tres usa Unscoped).
func (s *PaymentService) ListVoided(params PaymentVoidedListParams, page, perPage int) ([]models.Payment, int64, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}

	base := database.DB.Unscoped().Model(&models.Payment{}).Where("voided_at IS NOT NULL")
	if a := strings.TrimSpace(params.Area); a != "" {
		base = base.Where("area = ?", models.NormalizeProductArea(a))
	}

	if params.AllowedCompanyIDs != nil {
		if len(params.AllowedCompanyIDs) == 0 {
			return []models.Payment{}, 0, nil
		}
		base = base.Where("company_id IN ?", params.AllowedCompanyIDs)
	}
	if params.CompanyID != 0 {
		base = base.Where("company_id = ?", params.CompanyID)
	}
	if params.DocumentID != 0 {
		// Alcanza tanto el esquema legacy (Payment.DocumentID directo) como el moderno, vía
		// subconsulta a las allocations (soft-eliminadas al anular, pero igual consultables Unscoped).
		base = base.Where(
			"document_id = ? OR id IN (SELECT payment_id FROM payment_allocations WHERE document_id = ?)",
			params.DocumentID, params.DocumentID,
		)
	}
	if params.VoidedFrom != nil {
		base = base.Where("voided_at >= ?", *params.VoidedFrom)
	}
	if params.VoidedTo != nil {
		base = base.Where("voided_at < ?", *params.VoidedTo)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []models.Payment
	err := base.
		Preload("Company").
		Preload("Document").      // legacy — Payment.DocumentID nunca se limpia al anular
		Preload("TaxSettlement"). // Payment.TaxSettlementID nunca se limpia al anular
		Preload("VoidedByUser").
		Preload("Allocations", func(db *gorm.DB) *gorm.DB {
			return db.Unscoped() // las allocations quedan soft-eliminadas (no destruidas) al anular
		}).
		Preload("Allocations.Document").
		Order("voided_at DESC, id DESC").
		Limit(perPage).Offset((page - 1) * perPage).
		Find(&list).Error
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func toDebtLines(lines []PaymentAllocationInput) []debtsvc.PaymentAllocationLine {
	out := make([]debtsvc.PaymentAllocationLine, 0, len(lines))
	for _, ln := range lines {
		out = append(out, debtsvc.PaymentAllocationLine{
			DocumentID: ln.DocumentID,
			Amount:     ln.Amount,
		})
	}
	return out
}

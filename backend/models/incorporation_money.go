package models

import "time"

// Dinero de Constitución de empresas (fase 2): cobros, cargos adicionales, egresos, devoluciones y tarifario.
// Son registros (no columnas): el estado de cobro y el margen se calculan. Nada se borra: un registro equivocado se ANULA con
// motivo (VoidedAt) para que el historial del dinero quede completo. Diseño: docs/constitucion-empresas-analisis-y-diseno-2026-12-29.md.

const (
	IncorporationPaymentAdelanto = "adelanto"
	IncorporationPaymentSaldo    = "saldo"
	IncorporationPaymentOtro     = "otro"

	IncorporationRefundPendiente = "pendiente"
	IncorporationRefundAprobada  = "aprobada"
	IncorporationRefundRechazada = "rechazada"
)

// IncorporationPayment cobro al cliente (adelanto, saldo u otro), con método y comprobante.
type IncorporationPayment struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	FileID        uint      `gorm:"not null;index" json:"file_id"`
	Kind          string    `gorm:"size:10;not null" json:"kind"`
	Amount        float64   `gorm:"type:decimal(12,2);not null" json:"amount"`
	PaidAt        time.Time `gorm:"type:date;not null;index" json:"-"`
	Method        string    `gorm:"size:15;not null" json:"method"`
	VoucherType   string    `gorm:"size:12" json:"voucher_type"`
	VoucherNumber string    `gorm:"size:30" json:"voucher_number"`
	Notes         string    `gorm:"size:255" json:"notes"`
	// DocumentID: deuda creada en la empresa del ERP cuando el cobro se cargó «a cuenta de contabilidad» (D12).
	DocumentID *uint `gorm:"index" json:"document_id,omitempty"`
	// ReceiptID: comprobante electrónico del ERP (area administración) que coincide con el tipo y número del cobro (D11).
	ReceiptID  *uint      `gorm:"index" json:"receipt_id,omitempty"`
	CreatedBy  *uint      `json:"created_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	VoidedAt   *time.Time `json:"voided_at,omitempty"`
	VoidedBy   *uint      `json:"voided_by,omitempty"`
	VoidReason string     `gorm:"size:255" json:"void_reason"`
}

func (IncorporationPayment) TableName() string { return "incorporation_payments" }

// IncorporationCharge cargo adicional (socio extra, nueva reserva de nombre, etc.): suma al total del expediente.
type IncorporationCharge struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	FileID    uint      `gorm:"not null;index" json:"file_id"`
	Concept   string    `gorm:"size:30;not null" json:"concept"`
	Amount    float64   `gorm:"type:decimal(12,2);not null" json:"amount"`
	Reason    string    `gorm:"size:255" json:"reason"`
	ChargedAt time.Time `gorm:"type:date;not null" json:"-"`
	// CertificateID: certificado adicional que originó este cargo (se anula junto con él).
	CertificateID *uint      `gorm:"index" json:"certificate_id,omitempty"`
	CreatedBy     *uint      `json:"created_by,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	VoidedAt      *time.Time `json:"voided_at,omitempty"`
	VoidedBy      *uint      `json:"voided_by,omitempty"`
	VoidReason    string     `gorm:"size:255" json:"void_reason"`
}

func (IncorporationCharge) TableName() string { return "incorporation_charges" }

// IncorporationExpense egreso: lo que cuesta el trámite (reserva, notaría, registros, certificado…). PaidBy distingue lo que paga el
// estudio (cuenta como costo) de lo que el cliente paga directo (no cuenta).
type IncorporationExpense struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	FileID     uint       `gorm:"not null;index" json:"file_id"`
	Concept    string     `gorm:"size:30;not null" json:"concept"`
	Amount     float64    `gorm:"type:decimal(12,2);not null" json:"amount"`
	PaidAt     *time.Time `gorm:"type:date" json:"-"`
	PaidBy     string     `gorm:"size:10;not null;default:'estudio'" json:"paid_by"`
	Voucher    string     `gorm:"size:60" json:"voucher"`
	Notes      string     `gorm:"size:255" json:"notes"`
	CreatedBy  *uint      `json:"created_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	VoidedAt   *time.Time `json:"voided_at,omitempty"`
	VoidedBy   *uint      `json:"voided_by,omitempty"`
	VoidReason string     `gorm:"size:255" json:"void_reason"`
}

func (IncorporationExpense) TableName() string { return "incorporation_expenses" }

// IncorporationRefund devolución o extorno al cliente (expedientes abandonados o anulados). La pide quien gestiona y la aprueba un
// supervisor; recién entonces resta de lo cobrado.
type IncorporationRefund struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	FileID       uint       `gorm:"not null;index" json:"file_id"`
	Amount       float64    `gorm:"type:decimal(12,2);not null" json:"amount"`
	Method       string     `gorm:"size:15;not null" json:"method"`
	Reason       string     `gorm:"size:255;not null" json:"reason"`
	Status       string     `gorm:"size:10;not null;default:'pendiente';index" json:"status"`
	RequestedBy  *uint      `json:"requested_by,omitempty"`
	DecidedBy    *uint      `json:"decided_by,omitempty"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
	DecisionNote string     `gorm:"size:255" json:"decision_note"`
	CreatedAt    time.Time  `json:"created_at"`
}

func (IncorporationRefund) TableName() string { return "incorporation_refunds" }

// IncorporationPriceTier tarifario: precio por tramo de capital de cada plan. CapitalTo es el tope del tramo (el tramo empieza donde
// termina el anterior). ClausesPrice es el precio cuando la minuta lleva cláusulas o facultades especiales (donde el plan lo distingue).
type IncorporationPriceTier struct {
	ID           uint     `gorm:"primaryKey" json:"id"`
	PlanID       uint     `gorm:"not null;uniqueIndex:idx_inc_tier,priority:1" json:"plan_id"`
	CapitalTo    float64  `gorm:"type:decimal(15,2);not null;uniqueIndex:idx_inc_tier,priority:2" json:"capital_to"`
	Price        float64  `gorm:"type:decimal(12,2);not null" json:"price"`
	ClausesPrice *float64 `gorm:"type:decimal(12,2)" json:"clauses_price,omitempty"`
}

func (IncorporationPriceTier) TableName() string { return "incorporation_price_tiers" }

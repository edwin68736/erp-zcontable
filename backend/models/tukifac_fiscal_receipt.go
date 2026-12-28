package models

import (
	"time"

	"gorm.io/gorm"
)

// Estados de conciliación con pagos locales.
const (
	TukifacReceiptPending   = "pendiente_vincular"
	TukifacReceiptLinked    = "vinculado"
	TukifacReceiptDiscarded = "descartado"
	// Las notas de crédito no son ingresos ni se concilian con pagos: viven aparte de la bandeja.
	TukifacReceiptCreditNote = "nota_credito"
)

// Código SUNAT de la nota de crédito electrónica.
const FiscalDocTypeCreditNote = "07"

// Origen del registro en bandeja: sincronizado desde Tukifac o emitido desde este sistema.
const (
	TukifacReceiptOriginSync        = "tukifac_sync"
	TukifacReceiptOriginIssuedLocal = "issued_local"
	TukifacReceiptOriginPOS         = "pos_sale"
)

// TukifacFiscalReceipt comprobante fiscal listado desde Tukifac (honorarios del estudio al cliente).
type TukifacFiscalReceipt struct {
	ID                     uint           `gorm:"primaryKey" json:"id"`
	ExternalID             string         `gorm:"size:100;not null;uniqueIndex" json:"external_id"`
	CompanyID              uint           `gorm:"not null;index;uniqueIndex:idx_receipt_company_sale_client_ref,priority:1" json:"company_id"`
	DocumentTypeID         string         `gorm:"size:50" json:"document_type_id"`
	Number                 string         `gorm:"size:50;not null" json:"number"`
	Total                  float64        `gorm:"type:decimal(15,2);not null" json:"total"`
	IssueDate              time.Time      `json:"issue_date"`
	CustomerNumber         string         `gorm:"size:20" json:"customer_number"`
	CustomerName           string         `gorm:"size:255" json:"customer_name"`
	ReconciliationStatus   string         `gorm:"size:30;not null;default:'pendiente_vincular'" json:"reconciliation_status"`
	LinkedPaymentID        *uint          `gorm:"index" json:"linked_payment_id,omitempty"`
	// Liquidación emitida asociada (directa o propagada desde el pago vinculado).
	TaxSettlementID *uint `gorm:"index" json:"tax_settlement_id,omitempty"`
	StateTypeDescription   string         `gorm:"size:100" json:"state_type_description,omitempty"`
	Origin                 string         `gorm:"size:30;not null;default:'tukifac_sync'" json:"origin"`
	IssuedByUserID         *uint          `gorm:"index" json:"issued_by_user_id,omitempty"`
	FiscalSeriesID         *uint          `gorm:"index" json:"fiscal_series_id,omitempty"`
	// Area: contabilidad | administracion. Sale de la serie con la que se emitió y separa los registros de cada área.
	Area string `gorm:"size:20;not null;default:contabilidad;index" json:"area"`
	// SaleClientRef (Fase 5 Paso 2A): referencia de idempotencia generada por el CLIENTE (POS
	// Web/Android/Tauri) ANTES de enviar la venta — no es ExternalID (ese se genera en el backend a
	// partir de time.Now()+correlativo y por eso NO sirve como idempotency key: cada retry recibiría
	// un valor distinto). Nullable: orígenes que no son pos_sale, y solicitudes POS que todavía no la
	// envíen (compatibilidad hacia atrás), quedan NULL — sin protección de idempotencia para esas
	// filas, documentado explícitamente. Unicidad (CompanyID, SaleClientRef): dos empresas pueden
	// generar localmente la misma referencia sin colisionar; NULL nunca colisiona consigo mismo
	// (comportamiento estándar de UNIQUE INDEX en MySQL y sqlite).
	SaleClientRef *string `gorm:"size:100;uniqueIndex:idx_receipt_company_sale_client_ref,priority:2" json:"sale_client_ref,omitempty"`
	Subtotal               float64        `gorm:"type:decimal(15,2);not null;default:0" json:"subtotal"`
	TaxAmount              float64        `gorm:"type:decimal(15,2);not null;default:0" json:"tax_amount"`
	TotalDiscount          float64        `gorm:"type:decimal(15,2);not null;default:0" json:"total_discount"`
	PaymentMethod          string         `gorm:"size:30" json:"payment_method,omitempty"`
	PaymentReference       string         `gorm:"size:120" json:"payment_reference,omitempty"`
	Notes                  string         `gorm:"type:text" json:"notes,omitempty"`
	// Snapshot JSON de DebtPaymentContext al emitir (PDF / reimpresión inmutable).
	DebtPaymentContextJSON string         `gorm:"type:text" json:"-"`
	// ── Facturación electrónica (solo comprobantes 01/03 de series que envían a SUNAT) ──
	// EInvoiceStatus vacío = comprobante interno. pending (por firmar/enviar) | signed (ya hay hash) |
	// accepted | observed | rejected | error (el facturador agotó los reintentos).
	EInvoiceStatus   string `gorm:"size:20;not null;default:'';index" json:"einvoice_status"`
	FacturadorUUID   string `gorm:"size:64;index" json:"-"`
	// SunatHash: valor resumen (DigestValue del XML firmado). Se fija al firmar y no vuelve a cambiar.
	SunatHash    string `gorm:"size:100" json:"sunat_hash,omitempty"`
	SunatCode    string `gorm:"size:20" json:"sunat_code,omitempty"`
	SunatMessage string `gorm:"size:500" json:"sunat_message,omitempty"`
	// QRData: texto exacto del QR impreso (se congela al firmar: el PDF nunca cambia después).
	QRData          string     `gorm:"type:text" json:"qr_data,omitempty"`
	CustomerDocType string     `gorm:"size:2" json:"customer_doc_type,omitempty"`
	CustomerAddress string     `gorm:"size:255" json:"customer_address,omitempty"`
	// IssuedFromReceiptID: nota de venta de la que se generó esta boleta/factura.
	IssuedFromReceiptID   *uint      `gorm:"index" json:"issued_from_receipt_id,omitempty"`
	EInvoiceAttempts      int        `gorm:"not null;default:0" json:"-"`
	EInvoiceNextAttemptAt *time.Time `gorm:"index" json:"-"`
	EInvoiceLastError     string     `gorm:"size:500" json:"einvoice_last_error,omitempty"`
	XmlSignedPath         string     `gorm:"size:255" json:"-"`
	CdrPath               string     `gorm:"size:255" json:"-"`
	SunatAcceptedAt       *time.Time `json:"sunat_accepted_at,omitempty"`
	// ── Nota de crédito (tipo 07) y anulación ──
	// En la nota de crédito: motivo (catálogo 09 de SUNAT), comprobante que corrige y su tipo (01 factura, 03 boleta).
	NoteReasonCode    string `gorm:"size:2" json:"note_reason_code,omitempty"`
	NoteReason        string `gorm:"size:255" json:"note_reason,omitempty"`
	AffectedReceiptID *uint  `gorm:"index" json:"affected_receipt_id,omitempty"`
	AffectedDocType   string `gorm:"size:2" json:"affected_doc_type,omitempty"`
	AffectedNumber    string `gorm:"size:50" json:"affected_number,omitempty"`
	// En el comprobante corregido: la nota de crédito aceptada por SUNAT que lo dejó sin efecto.
	AnnulledByReceiptID *uint      `gorm:"index" json:"annulled_by_receipt_id,omitempty"`
	AnnulledByNumber    string     `gorm:"size:50" json:"annulled_by_number,omitempty"`
	AnnulledAt          *time.Time `json:"annulled_at,omitempty"`
	// URLs de impresión/descarga (legacy / externas).
	PrintTicketURL string `gorm:"size:2000" json:"print_ticket_url,omitempty"`
	PdfURL         string `gorm:"size:2000" json:"pdf_url,omitempty"`
	CreatedAt              time.Time      `json:"created_at"`
	UpdatedAt              time.Time      `json:"updated_at"`
	DeletedAt              gorm.DeletedAt `gorm:"index" json:"-"`

	Company        *Company             `gorm:"foreignKey:CompanyID" json:"company,omitempty"`
	LinkedPayment  *Payment             `gorm:"foreignKey:LinkedPaymentID" json:"linked_payment,omitempty"`
	TaxSettlement  *TaxSettlement       `gorm:"foreignKey:TaxSettlementID" json:"tax_settlement,omitempty"`
	IssuedByUser   *User                `gorm:"foreignKey:IssuedByUserID" json:"issued_by_user,omitempty"`
	Lines          []FiscalReceiptLine     `gorm:"foreignKey:FiscalReceiptID" json:"lines,omitempty"`
	Payments       []FiscalReceiptPayment  `gorm:"foreignKey:FiscalReceiptID" json:"payments,omitempty"`

	// Campos calculados en detalle (no persistidos).
	PeriodLabel        string              `gorm:"-" json:"period_label,omitempty"`
	DebtPaymentContext *DebtPaymentContext `gorm:"-" json:"debt_payment_context,omitempty"`
}

// DebtPaymentContext resumen de pago aplicado a deuda(s) para comprobante/PDF.
type DebtPaymentContext struct {
	IsPartialPayment  bool     `json:"is_partial_payment"`
	StatusLabel       string   `json:"status_label"`
	DocumentNumber    string   `json:"document_number,omitempty"`
	PaidConceptLabel  string   `json:"paid_concept_label,omitempty"`
	PaidConcepts      []string `json:"paid_concepts,omitempty"`
	DebtTotal         float64  `json:"debt_total"`
	PaidThisOperation float64  `json:"paid_this_operation"`
	PaidAccumulated   float64  `json:"paid_accumulated"`
	BalancePending    float64  `json:"balance_pending"`
}

func (TukifacFiscalReceipt) TableName() string {
	return "tukifac_fiscal_receipts"
}

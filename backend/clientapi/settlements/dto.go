// Package settlements: GET /settlements, /settlements/:id y /settlements/:id/pdf. El cliente ve una liquidación SOLO si
// está emitida o cerrada (nunca borrador ni anulada: 404 aunque adivine el id). Paga solo honorarios; los impuestos del
// mes son informativos y nunca suman al saldo.
//
// La respuesta no incluye notes, payment_document_type crudo, pdt621_json crudo ni ids de cargos.
package settlements

// PeriodDTO periodo de la liquidación.
type PeriodDTO struct {
	YM    string `json:"ym"`
	Label string `json:"label"`
}

// PaymentDTO estado de pago de los honorarios.
type PaymentDTO struct {
	State       string  `json:"state"` // pendiente | parcial | pagada
	StateLabel  string  `json:"state_label"`
	Total       string  `json:"total"`
	Paid        string  `json:"paid"`
	Balance     string  `json:"balance"`
	PaidAt      *string `json:"paid_at,omitempty"`
	MovedToNext bool    `json:"moved_to_next,omitempty"`
	Note        string  `json:"note,omitempty"`
}

// ItemDTO fila de la lista.
type ItemDTO struct {
	ID       uint       `json:"id"`
	Number   string     `json:"number"`
	Period   PeriodDTO  `json:"period"`
	Status   string     `json:"status"` // emitida | cerrada
	IssuedAt string     `json:"issued_at"`
	Payment  PaymentDTO `json:"payment"`
}

// FeeLineDTO una línea de honorarios.
type FeeLineDTO struct {
	Concept string `json:"concept"`
	Period  string `json:"period,omitempty"`
	Amount  string `json:"amount"`
}

// FeesDTO bloque de honorarios del estudio.
type FeesDTO struct {
	Lines []FeeLineDTO `json:"lines"`
	Total string       `json:"total"`
}

// TaxesDTO impuestos del mes, INFORMATIVO: se pagan en SUNAT, no al estudio.
type TaxesDTO struct {
	Informational bool   `json:"informational"`
	PaidTo        string `json:"paid_to"`
	Notice        string `json:"notice"`
	SalesBase     string `json:"sales_base"`
	PurchasesBase string `json:"purchases_base"`
	IGV           string `json:"igv"`
	IncomeTax     string `json:"income_tax"`
	Others        string `json:"others,omitempty"`
	Total         string `json:"total"`
}

// DetailDTO respuesta de GET /settlements/:id.
type DetailDTO struct {
	ID       uint       `json:"id"`
	Number   string     `json:"number"`
	Period   PeriodDTO  `json:"period"`
	Status   string     `json:"status"`
	IssuedAt string     `json:"issued_at"`
	Payment  PaymentDTO `json:"payment"`
	Fees     FeesDTO    `json:"fees"`
	// Taxes es opcional: se omite si la liquidación no tiene impuestos cargados.
	Taxes *TaxesDTO `json:"taxes,omitempty"`
}

// ListDTO envoltorio de lista (la paginación va aparte, ver kernel.List).
type ListDTO = []ItemDTO

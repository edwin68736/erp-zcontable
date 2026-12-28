// Package statement: GET /statement, el estado de cuenta del cliente. SOLO honorarios: los impuestos no son deuda con el
// estudio. Los cargos condonados salen como cargo + abono «Condonación» del mismo importe, sin el motivo interno.
//
// La respuesta no incluye payment_id, notas de pago, motivos de anulación o condonación, ni modelos completos.
package statement

import (
	"time"

	"miappfiber/clientapi/kernel"
)

// CompanyDTO empresa del estado de cuenta.
type CompanyDTO struct {
	RUC          string `json:"ruc"`
	BusinessName string `json:"business_name"`
}

// PeriodDTO periodo consultado.
type PeriodDTO struct {
	Kind  string `json:"kind"` // month | range
	Label string `json:"label"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// SummaryDTO resumen del periodo.
type SummaryDTO struct {
	OpeningBalance string `json:"opening_balance"`
	Charges        string `json:"charges"`
	Payments       string `json:"payments"`
	ClosingBalance string `json:"closing_balance"`
}

// MovementDTO una fila del estado de cuenta.
type MovementDTO struct {
	Date      string  `json:"date"`
	Kind      string  `json:"kind"` // cargo | abono
	Number    *string `json:"number"`
	Detail    string  `json:"detail"`
	Method    *string `json:"method"`
	Reference *string `json:"reference"`
	Charge    *string `json:"charge"`
	Payment   *string `json:"payment"`
	Balance   string  `json:"balance"`
}

// StatementDTO respuesta de GET /statement.
type StatementDTO struct {
	Company     CompanyDTO        `json:"company"`
	Period      PeriodDTO         `json:"period"`
	Summary     SummaryDTO        `json:"summary"`
	Movements   []MovementDTO     `json:"movements"`
	Pagination  kernel.Pagination `json:"pagination"`
	GeneratedAt time.Time         `json:"generated_at"`
}

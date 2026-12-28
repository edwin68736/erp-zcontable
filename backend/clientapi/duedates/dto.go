// Package duedates: GET /due-dates, vencimientos de SUNAT según el último dígito del RUC más los honorarios con fecha
// límite. Los honorarios vencen a fin del mes de su liquidación (D-27).
package duedates

// ItemDTO un vencimiento.
type ItemDTO struct {
	Kind   string `json:"kind"` // sunat | honorarios
	Title  string `json:"title"`
	Date   string `json:"date"`
	Status string `json:"status"` // en_plazo | hoy | vencido
	Label  string `json:"label"`  // «en 5 días», «vence hoy», «Vencido»
	Days   int    `json:"days"`
	// Amount solo en honorarios: el saldo pendiente de ese cargo.
	Amount string `json:"amount,omitempty"`
	Number string `json:"number,omitempty"`
}

// DueDatesDTO respuesta de GET /due-dates.
type DueDatesDTO struct {
	RUCLastDigit *int      `json:"ruc_last_digit"`
	From         string    `json:"from"`
	To           string    `json:"to"`
	Items        []ItemDTO `json:"items"`
}

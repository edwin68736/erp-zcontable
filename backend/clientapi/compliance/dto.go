// Package compliance: GET /compliance, declaraciones del mes con estado traducido. El cliente ve solo Presentado, En proceso,
// Servicio suspendido y No corresponde. «Falta información» está aplazado (D-30) y nunca se muestra; tampoco observaciones,
// supervisor, riesgo ni porcentajes del estudio.
package compliance

// ItemDTO una obligación del mes.
type ItemDTO struct {
	Code       string  `json:"code"` // pdt_621 | pdt_601 | sire
	Name       string  `json:"name"`
	State      string  `json:"state"` // presentado | en_proceso | suspendido | no_corresponde
	StateLabel string  `json:"state_label"`
	DeclaredAt *string `json:"declared_at,omitempty"`
}

// SummaryDTO «Estás al día · 3 de 3»: presentadas sobre las que corresponden.
type SummaryDTO struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// ComplianceDTO respuesta de GET /compliance.
type ComplianceDTO struct {
	Period  string     `json:"period"`
	Items   []ItemDTO  `json:"items"`
	Summary SummaryDTO `json:"summary"`
}

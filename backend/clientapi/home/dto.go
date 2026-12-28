// Package home: GET /home, el Inicio de la app. Tiene su PROPIA consulta de saldo (no invoca a statement); la prueba de
// contrato verifica que ambos coincidan.
package home

import "time"

// CompanyDTO la empresa activa.
type CompanyDTO struct {
	ID           uint   `json:"id"`
	RUC          string `json:"ruc"`
	BusinessName string `json:"business_name"`
}

// FeesDTO honorarios pendientes: SOLO lo que se le paga al estudio.
type FeesDTO struct {
	Pending string `json:"pending"`
	Charges int    `json:"charges"`
}

// TaxesDTO impuestos del mes: INFORMATIVO. Se pagan en SUNAT y nunca suman a los honorarios pendientes.
type TaxesDTO struct {
	Informational bool   `json:"informational"`
	PaidTo        string `json:"paid_to"`
	Period        string `json:"period"`
	SettlementID  uint   `json:"settlement_id"`
	Total         string `json:"total"`
}

// HomeDTO respuesta de GET /home. Sin aviso de «documentos pendientes» (D-30 aplazado).
type HomeDTO struct {
	Company             CompanyDTO `json:"company"`
	Fees                FeesDTO    `json:"fees"`
	Taxes               *TaxesDTO  `json:"taxes,omitempty"`
	UnreadNotifications int        `json:"unread_notifications"`
	GeneratedAt         time.Time  `json:"generated_at"`
}

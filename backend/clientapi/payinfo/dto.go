// Package payinfo: GET /payment-info, cómo pagar al estudio (pantalla 06). Cuentas estructuradas, QR, observaciones y
// WhatsApp, siempre desde el backend: firm_config (solo columnas permitidas, jamás tokens ni claves) y
// client_app_settings / client_payment_accounts.
package payinfo

// AccountDTO una cuenta del estudio, con cada dato por separado para poder copiarlo.
type AccountDTO struct {
	Bank          string `json:"bank"`
	Holder        string `json:"holder,omitempty"`
	AccountType   string `json:"account_type,omitempty"`
	AccountNumber string `json:"account_number,omitempty"`
	CCI           string `json:"cci,omitempty"`
	// QRURL ruta relativa autenticada del QR propio de la cuenta (si el estudio subió uno).
	QRURL string `json:"qr_url,omitempty"`
}

// QRDTO código QR de pago (Yape/Plin).
type QRDTO struct {
	URL     string `json:"url"`
	Caption string `json:"caption,omitempty"`
}

// WhatsappDTO contacto del estudio para avisar el pago.
type WhatsappDTO struct {
	Number string `json:"number"`
	Link   string `json:"link"`
	Notice string `json:"notice,omitempty"`
}

// PaymentInfoDTO respuesta de GET /payment-info.
type PaymentInfoDTO struct {
	// DocumentType juego de datos que se muestra: «rh» o «factura» (el de la liquidación que se paga).
	DocumentType string       `json:"document_type"`
	Accounts     []AccountDTO `json:"accounts"`
	// LegacyText texto libre actual de firm_config; solo se envía cuando todavía no hay cuentas estructuradas.
	LegacyText   string       `json:"legacy_text,omitempty"`
	QR           *QRDTO       `json:"qr,omitempty"`
	BankLogoURL  string       `json:"bank_logo_url,omitempty"`
	Observations string       `json:"observations,omitempty"`
	Whatsapp     *WhatsappDTO `json:"whatsapp,omitempty"`
}

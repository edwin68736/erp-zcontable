package models

import "time"

// FirmConfig almacena la configuración del estudio contable (asumimos solo un registro)
type FirmConfig struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:255;not null" json:"name"`     // Nombre del estudio
	RUC         string    `gorm:"size:20;not null" json:"ruc"`       // RUC del estudio
	Address     string    `gorm:"size:255;not null" json:"address"`  // Dirección
	Phone       string    `gorm:"size:50" json:"phone"`
	Email       string    `gorm:"size:255" json:"email"`
	LogoURL     string    `gorm:"size:255" json:"logo_url"`
	TukifacAPIURL   string    `gorm:"size:512" json:"tukifac_api_url"`
	TukifacAPIToken string    `gorm:"type:text" json:"tukifac_api_token"`
	// ApiPeru.dev — consulta RUC (SUNAT). Base típica: https://apiperu.dev → POST /api/ruc
	ApiPeruBaseURL string `gorm:"size:512" json:"apiperu_base_url"`
	ApiPeruToken   string `gorm:"type:text" json:"apiperu_token"`
	// Pie de página del estado de cuenta (PDF / pantalla) — datos de pago para RH (Recibo por
	// Honorarios). Es el juego de datos por defecto/histórico (sin sufijo).
	StatementWhatsappNotice        string `gorm:"type:text" json:"statement_whatsapp_notice"`
	StatementBankInfo              string `gorm:"type:text" json:"statement_bank_info"`
	StatementPaymentObservations   string `gorm:"type:text" json:"statement_payment_observations"`
	StatementBankLogoURL           string `gorm:"size:512" json:"statement_bank_logo_url"`
	StatementPaymentQrURL          string `gorm:"size:512" json:"statement_payment_qr_url"`
	StatementPaymentQrCaption      string `gorm:"size:120" json:"statement_payment_qr_caption"`
	// Mismos datos de pago, pero para liquidaciones con payment_document_type = "factura"
	// (Factura/Boleta) en vez de RH — ver TaxSettlement.PaymentDocumentType.
	StatementWhatsappNoticeFactura      string `gorm:"type:text" json:"statement_whatsapp_notice_factura"`
	StatementBankInfoFactura            string `gorm:"type:text" json:"statement_bank_info_factura"`
	StatementPaymentObservationsFactura string `gorm:"type:text" json:"statement_payment_observations_factura"`
	StatementBankLogoURLFactura         string `gorm:"size:512" json:"statement_bank_logo_url_factura"`
	StatementPaymentQrURLFactura        string `gorm:"size:512" json:"statement_payment_qr_url_factura"`
	StatementPaymentQrCaptionFactura    string `gorm:"size:120" json:"statement_payment_qr_caption_factura"`
	OperationsKeyHash              string `gorm:"type:text" json:"-"`
	OperationsKeyConfigured        bool   `gorm:"-" json:"operations_key_configured"`
	// JSON {"1":"sky","2":"emerald",...} colores pastel por dígito (claves SOL).
	ClavesSolDigColorsJSON string `gorm:"type:text" json:"claves_sol_dig_colors_json,omitempty"`
	// Capturas de buzón SUNAT/SUNAFIL que debe subir el asistente por semana (1–7).
	MailboxCapturesPerWeek int `gorm:"not null;default:2" json:"mailbox_captures_per_week"`
	// Tarjeta de cumpleaños (diseño global para los gerentes de las empresas). Se editan solo por /settings/birthday-card,
	// no por el formulario general de la configuración (json:"-").
	BirthdayCardTemplateJSON string `gorm:"type:text" json:"-"`
	BirthdayCardBgURL        string `gorm:"size:512" json:"-"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (FirmConfig) TableName() string {
	return "firm_config"
}

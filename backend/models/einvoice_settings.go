package models

import "time"

// Valores válidos de EInvoiceSettings.
const (
	EInvoiceEnvPruebas    = "pruebas"
	EInvoiceEnvProduccion = "produccion"

	EInvoiceModePSE         = "pse"
	EInvoiceModeSunatDirect = "sunat_direct"

	EInvoiceProviderValidaPSE = "validapse"
	EInvoiceProviderPSEApp    = "pseapp"
)

// EInvoiceSettings configuración única de la facturación electrónica del estudio (una sola fila).
//
// El ERP habla solo con el facturador: le envía el JSON del comprobante y consulta su estado. Los
// secretos (token del facturador, clave del PSE, clave SOL, certificado) se guardan cifrados con
// APP_ENCRYPTION_KEY y nunca se devuelven por la API (solo un indicador de «configurado»).
type EInvoiceSettings struct {
	ID uint `gorm:"primaryKey" json:"id"`

	// Enabled: sin esto el ERP no envía nada a SUNAT (las series marcadas «envía a SUNAT» se rechazan).
	Enabled       bool   `gorm:"not null;default:false" json:"enabled"`
	FacturadorURL string `gorm:"size:512" json:"facturador_url"`
	TokenSealed   string `gorm:"type:text" json:"-"`

	Environment string `gorm:"size:20;not null;default:'pruebas'" json:"environment"`
	SendMode    string `gorm:"size:20;not null;default:'pse'" json:"send_mode"`
	Provider    string `gorm:"size:20;not null;default:'validapse'" json:"provider"`

	PseUser         string `gorm:"size:255" json:"pse_user"`
	PseSecretSealed string `gorm:"type:text" json:"-"`

	SolUser           string `gorm:"size:50" json:"sol_user"`
	SolPassSealed     string `gorm:"type:text" json:"-"`
	CertificateSealed string `gorm:"type:mediumtext" json:"-"`

	// Envío automático: el facturador manda a SUNAT apenas firma. Apagado = queda pendiente de envío manual.
	AutomaticSend bool `gorm:"not null;default:true" json:"automatic_send"`

	// Datos del emisor que el estudio completa aquí (razón social, RUC y dirección salen de la
	// configuración del estudio).
	TradeName  string `gorm:"size:255" json:"trade_name"`
	Ubigeo     string `gorm:"size:6" json:"ubigeo"`
	Department string `gorm:"size:100" json:"department"`
	Province   string `gorm:"size:100" json:"province"`
	District   string `gorm:"size:100" json:"district"`

	LastTestStatus  string     `gorm:"size:40" json:"last_test_status"`
	LastTestMessage string     `gorm:"size:500" json:"last_test_message"`
	LastTestAt      *time.Time `json:"last_test_at"`
	LastSyncAt      *time.Time `json:"last_sync_at"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Indicadores de «configurado» (no se guardan): la API nunca devuelve los secretos.
	TokenConfigured       bool `gorm:"-" json:"token_configured"`
	PseSecretConfigured   bool `gorm:"-" json:"pse_secret_configured"`
	SolPassConfigured     bool `gorm:"-" json:"sol_pass_configured"`
	CertificateConfigured bool `gorm:"-" json:"certificate_configured"`
}

func (EInvoiceSettings) TableName() string { return "einvoice_settings" }

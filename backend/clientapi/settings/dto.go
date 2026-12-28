// Package settings: GET /settings (empresa activa, tipo de cambio y datos del estudio). Los datos del estudio salen
// SIEMPRE del backend (D-41): firm_config con columnas permitidas y client_app_settings; nunca tokens ni claves.
package settings

// CompanyDTO la empresa activa.
type CompanyDTO struct {
	RUC          string `json:"ruc"`
	BusinessName string `json:"business_name"`
	TaxRegime    string `json:"tax_regime,omitempty"`
	TaxRegimeLbl string `json:"tax_regime_label,omitempty"`
	IgvRate      string `json:"igv_rate,omitempty"`
}

// ExchangeRateDTO último tipo de cambio guardado (solo lectura de la tabla; no consulta ApiPeru).
type ExchangeRateDTO struct {
	Currency string `json:"currency"`
	Date     string `json:"date"`
	Buy      string `json:"buy"`
	Sell     string `json:"sell"`
}

// StudioDTO datos del estudio.
type StudioDTO struct {
	Name            string `json:"name"`
	RUC             string `json:"ruc"`
	Address         string `json:"address,omitempty"`
	Phone           string `json:"phone,omitempty"`
	Email           string `json:"email,omitempty"`
	LogoURL         string `json:"logo_url,omitempty"`
	WhatsappNumber  string `json:"whatsapp_number,omitempty"`
	OfficeHoursText string `json:"office_hours,omitempty"`
}

// SettingsDTO respuesta de GET /settings.
type SettingsDTO struct {
	Company      CompanyDTO       `json:"company"`
	ExchangeRate *ExchangeRateDTO `json:"exchange_rate,omitempty"`
	Studio       StudioDTO        `json:"studio"`
}

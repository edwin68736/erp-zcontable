package settings

import (
	"miappfiber/clientapi/kernel"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	Company(companyID uint) (*companyRow, error)
	LatestExchangeRate(currency, onOrBefore string) (*exchangeRow, error)
	Firm() (firmRow, error)
	AppSettings() (appRow, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

type companyRow struct {
	RUC          string `gorm:"column:ruc"`
	BusinessName string
	TaxRegime    string
	IgvRate      string
}

func (r *gormReader) Company(id uint) (*companyRow, error) {
	var row companyRow
	found, err := kernel.Take(r.db.Table("companies").Select("ruc, business_name, tax_regime, igv_rate").
		Where("id = ? AND deleted_at IS NULL", id), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

type exchangeRow struct {
	Currency string
	Date     string
	Buy      float64
	Sell     float64
}

// LatestExchangeRate el último registro del tipo de cambio hasta la fecha dada (AAAA-MM-DD). Solo lee la tabla.
func (r *gormReader) LatestExchangeRate(currency, onOrBefore string) (*exchangeRow, error) {
	var row exchangeRow
	found, err := kernel.Take(r.db.Table("exchange_rates").Select("currency, date, buy, sell").
		Where("currency = ? AND date <= ?", currency, onOrBefore).Order("date DESC"), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

// firmRow SOLO las columnas permitidas de firm_config (lista blanca). Nunca tukifac_api_token, apiperu_token,
// operations_key_hash ni claves_sol_dig_colors_json.
type firmRow struct {
	Name    string
	RUC     string `gorm:"column:ruc"`
	Address string
	Phone   string
	Email   string
	LogoURL string
}

func (r *gormReader) Firm() (firmRow, error) {
	var row firmRow
	err := r.db.Table("firm_config").Select("name, ruc, address, phone, email, logo_url").Order("id ASC").Limit(1).Scan(&row).Error
	return row, err
}

type appRow struct {
	OfficeHoursText string
	WhatsappNumber  string
}

func (r *gormReader) AppSettings() (appRow, error) {
	var row appRow
	err := r.db.Table("client_app_settings").Select("office_hours_text, whatsapp_number").Order("id ASC").Limit(1).Scan(&row).Error
	return row, err
}

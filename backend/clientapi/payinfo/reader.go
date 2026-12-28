package payinfo

import (
	"miappfiber/clientapi/kernel"

	"miappfiber/clientapi/rules"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	CompanyDefaultType(companyID uint) (string, bool, error)
	SettlementType(companyID, settlementID uint) (string, bool, error)
	Firm() (firmRow, error)
	Accounts(documentType string) ([]accountRow, error)
	// AccountQRPath ruta privada del QR de una cuenta ACTIVA; "" si no existe, está inactiva o no tiene QR.
	AccountQRPath(id uint) (string, error)
	Whatsapp() (string, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

func (r *gormReader) CompanyDefaultType(companyID uint) (string, bool, error) {
	var row struct{ DefaultPaymentDocumentType string }
	found, err := kernel.Take(r.db.Table("companies").Select("default_payment_document_type").
		Where("id = ? AND deleted_at IS NULL", companyID), &row)
	return row.DefaultPaymentDocumentType, found, err
}

// SettlementType tipo de cobro de una liquidación VISIBLE de la empresa activa (false si no existe, es de otra empresa o
// es borrador/anulada).
func (r *gormReader) SettlementType(companyID, settlementID uint) (string, bool, error) {
	var row struct{ PaymentDocumentType string }
	found, err := kernel.Take(r.db.Table("tax_settlements").Select("payment_document_type").
		Where("id = ? AND company_id = ? AND deleted_at IS NULL AND status IN ?", settlementID, companyID, rules.SettlementVisibleStatuses()), &row)
	return row.PaymentDocumentType, found, err
}

// firmRow LISTA BLANCA de columnas de firm_config. Nunca tukifac_api_token, apiperu_token, operations_key_hash ni
// claves_sol_dig_colors_json.
type firmRow struct {
	WhatsappNotice        string `gorm:"column:statement_whatsapp_notice"`
	BankInfo              string `gorm:"column:statement_bank_info"`
	Observations          string `gorm:"column:statement_payment_observations"`
	BankLogoURL           string `gorm:"column:statement_bank_logo_url"`
	QrURL                 string `gorm:"column:statement_payment_qr_url"`
	QrCaption             string `gorm:"column:statement_payment_qr_caption"`
	WhatsappNoticeFactura string `gorm:"column:statement_whatsapp_notice_factura"`
	BankInfoFactura       string `gorm:"column:statement_bank_info_factura"`
	ObservationsFactura   string `gorm:"column:statement_payment_observations_factura"`
	BankLogoURLFactura    string `gorm:"column:statement_bank_logo_url_factura"`
	QrURLFactura          string `gorm:"column:statement_payment_qr_url_factura"`
	QrCaptionFactura      string `gorm:"column:statement_payment_qr_caption_factura"`
}

func (r *gormReader) Firm() (firmRow, error) {
	var row firmRow
	err := r.db.Table("firm_config").Select("statement_whatsapp_notice, statement_bank_info, statement_payment_observations, " +
		"statement_bank_logo_url, statement_payment_qr_url, statement_payment_qr_caption, " +
		"statement_whatsapp_notice_factura, statement_bank_info_factura, statement_payment_observations_factura, " +
		"statement_bank_logo_url_factura, statement_payment_qr_url_factura, statement_payment_qr_caption_factura").
		Order("id ASC").Limit(1).Scan(&row).Error
	return row, err
}

type accountRow struct {
	ID            uint
	QRPath        string `gorm:"column:qr_path"`
	Bank          string
	Holder        string
	AccountType   string
	AccountNumber string
	CCI           string `gorm:"column:cci"`
}

func (r *gormReader) Accounts(documentType string) ([]accountRow, error) {
	var rows []accountRow
	err := r.db.Table("client_payment_accounts").Select("id, bank, holder, account_type, account_number, cci, qr_path").
		Where("document_type = ? AND active = ?", documentType, true).Order("sort_order ASC, id ASC").Scan(&rows).Error
	return rows, err
}

func (r *gormReader) Whatsapp() (string, error) {
	var row struct{ WhatsappNumber string }
	err := r.db.Table("client_app_settings").Select("whatsapp_number").Order("id ASC").Limit(1).Scan(&row).Error
	return row.WhatsappNumber, err
}

func (r *gormReader) AccountQRPath(id uint) (string, error) {
	var row struct {
		QRPath string `gorm:"column:qr_path"`
	}
	_, err := kernel.Take(r.db.Table("client_payment_accounts").Select("qr_path").Where("id = ? AND active = ?", id, true), &row)
	return row.QRPath, err
}

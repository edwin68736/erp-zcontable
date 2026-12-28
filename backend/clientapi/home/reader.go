package home

import (
	"miappfiber/clientapi/kernel"

	"miappfiber/clientapi/rules"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	Company(companyID uint) (*companyRow, error)
	Charges(companyID uint) ([]rules.Charge, error)
	LatestSettlement(companyID uint) (*settlementRow, error)
	Unread(companyID, accountID uint) (int, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

type companyRow struct {
	ID           uint
	RUC          string `gorm:"column:ruc"`
	BusinessName string
}

func (r *gormReader) Company(id uint) (*companyRow, error) {
	var row companyRow
	found, err := kernel.Take(r.db.Table("companies").Select("id, ruc, business_name").Where("id = ? AND deleted_at IS NULL", id), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

type chargeRow struct {
	Status        string
	LegacyStatus  string
	BalanceAmount float64
	TaxManual     int
}

// Charges cargos pendientes o parciales de la empresa (columnas explícitas). El saldo se calcula en rules.
func (r *gormReader) Charges(companyID uint) ([]rules.Charge, error) {
	var rows []chargeRow
	err := r.db.Table("documents AS d").
		Select("d.status AS status, d.legacy_status AS legacy_status, d.balance_amount AS balance_amount, "+
			"CASE WHEN EXISTS (SELECT 1 FROM tax_settlement_lines l WHERE l.document_id = d.id AND l.line_type = 'tax_manual') THEN 1 ELSE 0 END AS tax_manual").
		Where("d.company_id = ? AND d.deleted_at IS NULL AND d.status IN ?", companyID, []string{rules.StatusPendiente, rules.StatusParcial}).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]rules.Charge, 0, len(rows))
	for _, c := range rows {
		out = append(out, rules.Charge{Status: c.Status, LegacyStatus: c.LegacyStatus, BalanceAmount: c.BalanceAmount, TaxManual: c.TaxManual == 1})
	}
	return out, nil
}

type settlementRow struct {
	ID                uint
	LiquidationPeriod string
	Pdt621JSON        string `gorm:"column:pdt621_json"`
}

// LatestSettlement la última liquidación VISIBLE (emitida o cerrada) con impuestos informativos; nil si no hay.
func (r *gormReader) LatestSettlement(companyID uint) (*settlementRow, error) {
	var row settlementRow
	found, err := kernel.Take(r.db.Table("tax_settlements").Select("id, liquidation_period, pdt621_json").
		Where("company_id = ? AND deleted_at IS NULL AND status IN ?", companyID, rules.SettlementVisibleStatuses()).
		Order("liquidation_period DESC, id DESC"), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

func (r *gormReader) Unread(companyID, accountID uint) (int, error) {
	var n int64
	err := r.db.Table("client_notifications AS n").Where("n.company_id = ?", companyID).
		Where("NOT EXISTS (SELECT 1 FROM client_notification_reads r WHERE r.notification_id = n.id AND r.client_account_id = ?)", accountID).
		Count(&n).Error
	return int(n), err
}

package duedates

import (
	"miappfiber/clientapi/kernel"
	"time"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	RUC(companyID uint) (string, bool, error)
	Cronograma() ([]cronogramaRow, error)
	PendingCharges(companyID uint) ([]chargeRow, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

func (r *gormReader) RUC(companyID uint) (string, bool, error) {
	var row struct {
		RUC string `gorm:"column:ruc"`
	}
	found, err := kernel.Take(r.db.Table("companies").Select("ruc").Where("id = ? AND deleted_at IS NULL", companyID), &row)
	return row.RUC, found, err
}

type cronogramaRow struct {
	Month     int
	DatesJSON string
}

// Cronograma las 12 filas del cronograma OFICIAL de SUNAT (una fuente única, D-27). La tabla no tiene columna de año: cada
// fecha ya viene completa (AAAA-MM-DD) dentro de dates_json.
func (r *gormReader) Cronograma() ([]cronogramaRow, error) {
	var rows []cronogramaRow
	err := r.db.Table("sunat_official_due_date_rows").Select("month, dates_json").Order("month ASC").Scan(&rows).Error
	return rows, err
}

// chargeRow un cargo con saldo, con lo necesario para fijar su vencimiento.
type chargeRow struct {
	Number            string
	BalanceAmount     float64
	DueDate           *time.Time
	LiquidationPeriod string
	ServiceMonth      string
	IssueDate         time.Time
}

// PendingCharges cargos del estudio con saldo (pendiente o parcial), sin clones históricos ni cargos de impuestos
// cobrables, con el periodo de su liquidación.
func (r *gormReader) PendingCharges(companyID uint) ([]chargeRow, error) {
	var rows []chargeRow
	err := r.db.Table("documents AS d").
		Select("d.number AS number, d.balance_amount AS balance_amount, d.due_date AS due_date, ts.liquidation_period AS liquidation_period, "+
			"d.service_month AS service_month, d.issue_date AS issue_date").
		Joins("LEFT JOIN tax_settlements AS ts ON ts.id = d.tax_settlement_id").
		Where("d.company_id = ? AND d.deleted_at IS NULL AND d.status IN ?", companyID, []string{"pendiente", "parcial"}).
		Where("(d.legacy_status IS NULL OR d.legacy_status NOT IN ?)", []string{"legacy_merged", "archived"}).
		Where("NOT EXISTS (SELECT 1 FROM tax_settlement_lines l WHERE l.document_id = d.id AND l.line_type = 'tax_manual')").
		Order("d.issue_date ASC, d.id ASC").Scan(&rows).Error
	return rows, err
}

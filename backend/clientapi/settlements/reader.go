package settlements

import (
	"miappfiber/clientapi/kernel"
	"time"

	"miappfiber/clientapi/rules"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	List(companyID uint, status string, page, perPage int) ([]settlementRow, int, error)
	One(companyID, id uint) (*settlementRow, error)
	Lines(settlementID uint) ([]lineRow, error)
	Payments(ids []uint) (map[uint]paymentAgg, error)
	Company(companyID uint) (*companyRow, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

// settlementRow columnas explícitas: no se lee notes. pdt621_json solo se usa para los impuestos informativos.
type settlementRow struct {
	ID                uint
	Number            string
	LiquidationPeriod string
	PeriodLabel       string
	IssueDate         time.Time
	Status            string
	TotalHonorarios   float64
	Pdt621JSON        string `gorm:"column:pdt621_json"`
	// PaymentDocumentType solo para elegir el juego de datos de pago del PDF (rh | factura); no sale en ningún DTO.
	PaymentDocumentType string
}

const settlementCols = "id, number, liquidation_period, period_label, issue_date, status, total_honorarios, pdt621_json, payment_document_type"

// List solo liquidaciones VISIBLES de la empresa (emitida o cerrada); status opcional las filtra a una de las dos.
func (r *gormReader) List(companyID uint, status string, page, perPage int) ([]settlementRow, int, error) {
	statuses := rules.SettlementVisibleStatuses()
	if status == rules.SettlementEmitida || status == rules.SettlementCerrada {
		statuses = []string{status}
	}
	base := r.db.Table("tax_settlements").Where("company_id = ? AND deleted_at IS NULL AND status IN ?", companyID, statuses)
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []settlementRow
	err := base.Session(&gorm.Session{}).Select(settlementCols).
		Order("liquidation_period DESC, id DESC").Limit(perPage).Offset((page - 1) * perPage).Scan(&rows).Error
	return rows, int(total), err
}

// One una liquidación de la empresa activa y VISIBLE; nil si no existe, es de otra empresa o es borrador/anulada.
func (r *gormReader) One(companyID, id uint) (*settlementRow, error) {
	var row settlementRow
	found, err := kernel.Take(r.db.Table("tax_settlements").Select(settlementCols).
		Where("id = ? AND company_id = ? AND deleted_at IS NULL AND status IN ?", id, companyID, rules.SettlementVisibleStatuses()), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

type lineRow struct {
	Concept  string
	PeriodYM string `gorm:"column:period_ym"`
	Amount   float64
}

// Lines líneas de honorarios (document_ref y adjustment). Nunca tax_manual.
func (r *gormReader) Lines(settlementID uint) ([]lineRow, error) {
	var rows []lineRow
	err := r.db.Table("tax_settlement_lines").Select("concept, period_ym, amount").
		Where("tax_settlement_id = ? AND line_type IN ?", settlementID, []string{"document_ref", "adjustment"}).
		Order("sort_order ASC, id ASC").Scan(&rows).Error
	return rows, err
}

// paymentAgg lo necesario para el estado de pago de una liquidación.
type paymentAgg struct {
	LinkedCharges int
	LinkedBalance float64
	LinkedPaid    float64
	LastPaidAt    *time.Time
	Snapshot      float64
}

const notTaxManual = "NOT EXISTS (SELECT 1 FROM tax_settlement_lines tl WHERE tl.document_id = d.id AND tl.line_type = 'tax_manual')"
const activeCharge = "d.deleted_at IS NULL AND d.status <> 'anulado' AND (d.legacy_status IS NULL OR d.legacy_status NOT IN ('legacy_merged','archived'))"

// Payments calcula, por liquidación, los cargos enlazados (documents.tax_settlement_id), su saldo vivo, lo aplicado,
// la fecha del último pago y la suma de los saldos congelados al cerrar. Es el MISMO cálculo que usa el saldo oficial
// (balance_amount de pendientes y parciales), repetido aquí a propósito.
func (r *gormReader) Payments(ids []uint) (map[uint]paymentAgg, error) {
	out := map[uint]paymentAgg{}
	if len(ids) == 0 {
		return out, nil
	}
	var linked []struct {
		SettlementID uint `gorm:"column:tax_settlement_id"`
		N            int
		Bal          float64
	}
	err := r.db.Table("documents AS d").
		Select("d.tax_settlement_id AS tax_settlement_id, COUNT(*) AS n, "+
			"COALESCE(SUM(CASE WHEN d.status IN ('pendiente','parcial') THEN d.balance_amount ELSE 0 END),0) AS bal").
		Where("d.tax_settlement_id IN ?", ids).Where(activeCharge).Where(notTaxManual).
		Group("d.tax_settlement_id").Scan(&linked).Error
	if err != nil {
		return nil, err
	}
	for _, l := range linked {
		a := out[l.SettlementID]
		a.LinkedCharges, a.LinkedBalance = l.N, l.Bal
		out[l.SettlementID] = a
	}

	var paid []struct {
		SettlementID uint `gorm:"column:tax_settlement_id"`
		Paid         float64
		LastDate     *string
	}
	err = r.db.Table("payment_allocations AS pa").
		Select("d.tax_settlement_id AS tax_settlement_id, COALESCE(SUM(pa.amount),0) AS paid, MAX(p.date) AS last_date").
		Joins("JOIN payments AS p ON p.id = pa.payment_id").
		Joins("JOIN documents AS d ON d.id = pa.document_id").
		Where("d.tax_settlement_id IN ?", ids).Where(activeCharge).Where(notTaxManual).
		Where("pa.deleted_at IS NULL AND p.deleted_at IS NULL AND p.voided_at IS NULL").
		Group("d.tax_settlement_id").Scan(&paid).Error
	if err != nil {
		return nil, err
	}
	for _, p := range paid {
		a := out[p.SettlementID]
		a.LinkedPaid = p.Paid
		if p.LastDate != nil {
			a.LastPaidAt = parseDBTime(*p.LastDate)
		}
		out[p.SettlementID] = a
	}

	var snaps []struct {
		SettlementID uint `gorm:"column:tax_settlement_id"`
		Snap         float64
	}
	err = r.db.Table("tax_settlement_lines").
		Select("tax_settlement_id, COALESCE(SUM(document_balance_snapshot),0) AS snap").
		Where("tax_settlement_id IN ? AND document_id IS NOT NULL", ids).
		Group("tax_settlement_id").Scan(&snaps).Error
	if err != nil {
		return nil, err
	}
	for _, s := range snaps {
		a := out[s.SettlementID]
		a.Snapshot = s.Snap
		out[s.SettlementID] = a
	}
	return out, nil
}

// parseDBTime lee el MAX(date) que cada motor devuelve en su formato (MySQL con parseTime ya entrega time; SQLite, texto).
func parseDBTime(s string) *time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999 -0700 MST", "2006-01-02T15:04:05Z07:00", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return &t
		}
	}
	return nil
}

// companyRow el cliente de la liquidación (solo razón social y RUC).
type companyRow struct {
	RUC          string `gorm:"column:ruc"`
	BusinessName string
}

func (r *gormReader) Company(id uint) (*companyRow, error) {
	var row companyRow
	found, err := kernel.Take(r.db.Table("companies").Select("ruc, business_name").Where("id = ? AND deleted_at IS NULL", id), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

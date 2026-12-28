package compliance

import (
	"miappfiber/clientapi/kernel"
	"time"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	Control(companyID uint, periodYM string) (*controlRow, error)
	Declarations(controlID uint) ([]declRow, error)
	Pdt621(controlID uint) (*pdt621Row, error)
	Pdt601(controlID uint) (*pdt601Row, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

// controlRow solo id y suspendida: nunca general_status, risk_level ni observations (internos).
type controlRow struct {
	ID         uint
	Suspendida bool
}

func (r *gormReader) Control(companyID uint, ym string) (*controlRow, error) {
	var row controlRow
	found, err := kernel.Take(r.db.Table("supervisor_monthly_controls").Select("id, suspendida").
		Where("company_id = ? AND period_ym = ? AND deleted_at IS NULL", companyID, ym), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

// declRow solo tipo y estado; nunca notes ni responsables.
type declRow struct {
	DeclarationType string
	Status          string
}

func (r *gormReader) Declarations(controlID uint) ([]declRow, error) {
	var rows []declRow
	err := r.db.Table("supervisor_declarations").Select("declaration_type, status").
		Where("monthly_control_id = ? AND deleted_at IS NULL AND declaration_type IN ?", controlID, []string{"pdt_621", "pdt_601", "sire"}).
		Scan(&rows).Error
	return rows, err
}

type pdt621Row struct {
	FechaDeclaracion *time.Time
	EnvioSire        string
	FechaEnvioSire   *time.Time
}

func (r *gormReader) Pdt621(controlID uint) (*pdt621Row, error) {
	var row pdt621Row
	found, err := kernel.Take(r.db.Table("supervisor_pdt621_records").Select("fecha_declaracion, envio_sire, fecha_envio_sire").
		Where("monthly_control_id = ? AND deleted_at IS NULL", controlID), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

type pdt601Row struct {
	SinPlanilla         bool
	FechaDeclaracionPdt *time.Time
}

func (r *gormReader) Pdt601(controlID uint) (*pdt601Row, error) {
	var row pdt601Row
	found, err := kernel.Take(r.db.Table("supervisor_pdt601_planillas").Select("sin_planilla, fecha_declaracion_pdt").
		Where("monthly_control_id = ? AND deleted_at IS NULL", controlID), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

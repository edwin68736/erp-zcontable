package statement

import (
	"miappfiber/clientapi/kernel"
	"time"

	"gorm.io/gorm"
)

// Reader lecturas de este paquete.
type Reader interface {
	Company(companyID uint) (*companyRow, error)
	Charges(companyID uint) ([]chargeRow, error)
	ItemDetails(documentIDs []uint) (map[uint]string, error)
	Allocations(companyID uint, documentIDs []uint) ([]allocRow, error)
	// DefaultPayType tipo de cobro por defecto de la empresa («rh» o «factura»), para elegir los datos de pago del pie.
	DefaultPayType(companyID uint) (string, error)
}

type gormReader struct{ db *gorm.DB }

// NewReader implementación GORM.
func NewReader(db *gorm.DB) Reader { return &gormReader{db: db} }

type companyRow struct {
	RUC          string `gorm:"column:ruc"`
	BusinessName string
	Address      string
}

func (r *gormReader) Company(id uint) (*companyRow, error) {
	var row companyRow
	found, err := kernel.Take(r.db.Table("companies").Select("ruc, business_name, address").Where("id = ? AND deleted_at IS NULL", id), &row)
	if err != nil || !found {
		return nil, err
	}
	return &row, nil
}

// chargeRow un cargo del estudio. No se leen notes, external_id ni writeoff_reason/writeoff_by.
type chargeRow struct {
	ID            uint
	Number        string
	IssueDate     time.Time
	TotalAmount   float64
	Status        string
	Description   string
	ServiceMonth  string
	WriteoffAt    *time.Time
	CreatedAt     time.Time
	TaxSettlement *uint `gorm:"column:tax_settlement_id"`
}

// Charges todos los cargos del estudio de la empresa que cuentan para el cliente: no eliminados, no anulados, no clones
// de una consolidación histórica ni cargos de impuestos cobrables (tax_manual).
func (r *gormReader) Charges(companyID uint) ([]chargeRow, error) {
	var rows []chargeRow
	err := r.db.Table("documents AS d").
		Select("d.id AS id, d.number AS number, d.issue_date AS issue_date, d.total_amount AS total_amount, d.status AS status, "+
			"d.description AS description, d.service_month AS service_month, d.writeoff_at AS writeoff_at, d.created_at AS created_at, "+
			"d.tax_settlement_id AS tax_settlement_id").
		Where("d.company_id = ? AND d.deleted_at IS NULL AND d.status <> ?", companyID, "anulado").
		Where("(d.legacy_status IS NULL OR d.legacy_status NOT IN ?)", []string{"legacy_merged", "archived"}).
		Where("NOT EXISTS (SELECT 1 FROM tax_settlement_lines l WHERE l.document_id = d.id AND l.line_type = 'tax_manual')").
		Order("d.issue_date ASC, d.id ASC").Scan(&rows).Error
	return rows, err
}

// ItemDetails descripción de las líneas de cada cargo (para el detalle cuando el cargo no tiene descripción propia).
func (r *gormReader) ItemDetails(ids []uint) (map[uint]string, error) {
	out := map[uint]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		DocumentID  uint
		Description string
	}
	err := r.db.Table("document_items").Select("document_id, description").
		Where("document_id IN ?", ids).Order("sort_order ASC, id ASC").Scan(&rows).Error
	for _, it := range rows {
		if it.Description == "" {
			continue
		}
		if prev, ok := out[it.DocumentID]; ok {
			out[it.DocumentID] = prev + "; " + it.Description
		} else {
			out[it.DocumentID] = it.Description
		}
	}
	return out, err
}

// allocRow una imputación de un pago a un cargo. Solo pagos vigentes (no eliminados ni anulados). No se leen notes,
// attachment ni ids del pago.
type allocRow struct {
	DocumentID uint
	Amount     float64
	Date       time.Time
	Method     string
	Reference  string
	CreatedAt  time.Time
}

func (r *gormReader) Allocations(companyID uint, ids []uint) ([]allocRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []allocRow
	err := r.db.Table("payment_allocations AS pa").
		Select("pa.document_id AS document_id, pa.amount AS amount, p.date AS date, p.method AS method, p.reference AS reference, pa.id AS pa_id, pa.created_at AS created_at").
		Joins("JOIN payments AS p ON p.id = pa.payment_id").
		Where("p.company_id = ? AND pa.document_id IN ?", companyID, ids).
		Where("pa.deleted_at IS NULL AND p.deleted_at IS NULL AND p.voided_at IS NULL").
		Order("p.date ASC, pa.id ASC").Scan(&rows).Error
	return rows, err
}

func (r *gormReader) DefaultPayType(companyID uint) (string, error) {
	var row struct{ DefaultPaymentDocumentType string }
	_, err := kernel.Take(r.db.Table("companies").Select("default_payment_document_type").Where("id = ? AND deleted_at IS NULL", companyID), &row)
	return row.DefaultPaymentDocumentType, err
}

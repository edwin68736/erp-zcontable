package models

import (
	"time"

	"gorm.io/gorm"
)

// FiscalDocumentSeries controla serie y correlativo local por tipo de comprobante (SUNAT).
type FiscalDocumentSeries struct {
	ID            uint           `gorm:"primaryKey" json:"id"`
	Name          string         `gorm:"size:120;not null" json:"name"`
	SunatCode     string         `gorm:"size:2;not null;uniqueIndex:idx_fiscal_series_sunat_series,priority:1" json:"sunat_code"`
	Series        string         `gorm:"size:20;not null;uniqueIndex:idx_fiscal_series_sunat_series,priority:2" json:"series"`
	CurrentNumber int            `gorm:"not null;default:0" json:"current_number"`
	Active        bool           `gorm:"not null;default:true" json:"active"`
	// Area: a qué área del estudio pertenece la serie (contabilidad | administracion). Cada área lleva sus series.
	Area string `gorm:"size:20;not null;default:contabilidad;index" json:"area"`
	// IsDefault: serie que el sistema propone por defecto para (área, tipo de comprobante).
	IsDefault bool `gorm:"not null;default:false" json:"is_default"`
	// SendsToSunat: los comprobantes de esta serie (factura/boleta) se envían a SUNAT por el facturador.
	// Falso = serie interna (como hasta ahora). Las notas de venta (00) nunca se envían.
	SendsToSunat bool `gorm:"not null;default:false" json:"sends_to_sunat"`
	Description   string         `gorm:"size:500" json:"description,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

func (FiscalDocumentSeries) TableName() string {
	return "fiscal_document_series"
}

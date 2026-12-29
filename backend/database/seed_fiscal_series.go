package database

import (
	"strings"

	"miappfiber/models"

	"gorm.io/gorm/clause"
)

// SeedFiscalDocumentSeries inserta series por defecto solo en instalación vacía.
// Si ya existe al menos una serie (p. ej. NV03 tras editar), no hace nada en cada deploy. otra prueba para ejecutar
func SeedFiscalDocumentSeries() error {
	var count int64
	if err := DB.Model(&models.FiscalDocumentSeries{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return backfillFiscalSeriesDefaults()
	}

	defaults := []models.FiscalDocumentSeries{
		{Name: "Nota de Venta", SunatCode: "00", Series: "NV01", CurrentNumber: 0, Active: true, Description: "Nota de venta interna (no se envía a SUNAT)"},
		{Name: "Boleta", SunatCode: "03", Series: "B001", CurrentNumber: 0, Active: true, Description: "Boleta de venta electrónica"},
		{Name: "Factura", SunatCode: "01", Series: "F001", CurrentNumber: 0, Active: true, Description: "Factura electrónica"},
	}
	for i := range defaults {
		row := defaults[i]
		if err := DB.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "sunat_code"}, {Name: "series"}},
			DoNothing: true,
		}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

// backfillFiscalSeriesDefaults deja una serie «por defecto» por cada (área, tipo) que aún no tenga ninguna
// (instalaciones anteriores a esa columna). Mantiene el criterio de siempre: la que termina en 01, y si no, la
// de menor id. No toca los (área, tipo) que ya tienen una marcada. Es idempotente.
func backfillFiscalSeriesDefaults() error {
	var rows []models.FiscalDocumentSeries
	if err := DB.Order("id ASC").Find(&rows).Error; err != nil {
		return err
	}
	type key struct{ area, code string }
	hasDefault := map[key]bool{}
	for _, r := range rows {
		if r.IsDefault {
			hasDefault[key{r.Area, r.SunatCode}] = true
		}
	}
	chosen := map[key]uint{}
	for _, r := range rows {
		k := key{r.Area, r.SunatCode}
		if hasDefault[k] || !r.Active {
			continue
		}
		if _, ok := chosen[k]; !ok || strings.HasSuffix(r.Series, "01") && !strings.HasSuffix(rowSeries(rows, chosen[k]), "01") {
			chosen[k] = r.ID
		}
	}
	for _, id := range chosen {
		if err := DB.Model(&models.FiscalDocumentSeries{}).Where("id = ?", id).Update("is_default", true).Error; err != nil {
			return err
		}
	}
	return nil
}

func rowSeries(rows []models.FiscalDocumentSeries, id uint) string {
	for _, r := range rows {
		if r.ID == id {
			return r.Series
		}
	}
	return ""
}

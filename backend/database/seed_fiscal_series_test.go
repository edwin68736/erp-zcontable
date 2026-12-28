package database

import (
	"testing"

	"miappfiber/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestBackfillFiscalSeriesDefaults(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:seriesbackfill?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Skipf("sqlite no disponible: %v", err)
	}
	old := DB
	DB = db
	defer func() { DB = old }()
	if err := db.AutoMigrate(&models.FiscalDocumentSeries{}); err != nil {
		t.Fatal(err)
	}
	rows := []models.FiscalDocumentSeries{
		{Name: "B2", SunatCode: "03", Series: "B002", Active: true, Area: "contabilidad"},
		{Name: "B1", SunatCode: "03", Series: "B001", Active: true, Area: "contabilidad"},
		{Name: "F2", SunatCode: "01", Series: "F002", Active: true, Area: "contabilidad", IsDefault: true},
		{Name: "F1", SunatCode: "01", Series: "F001", Active: true, Area: "contabilidad"},
		{Name: "BA", SunatCode: "03", Series: "B101", Active: true, Area: "administracion"},
	}
	for i := range rows {
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ { // idempotente
		if err := backfillFiscalSeriesDefaults(); err != nil {
			t.Fatal(err)
		}
	}
	var def []models.FiscalDocumentSeries
	db.Where("is_default = ?", true).Order("series").Find(&def)
	got := ""
	for _, d := range def {
		got += d.Series + " "
	}
	// B001 (termina en 01 aunque tenga mayor id), F002 (ya marcada, se respeta), B101 (otra área).
	if got != "B001 B101 F002 " {
		t.Fatalf("por defecto = %q", got)
	}
}

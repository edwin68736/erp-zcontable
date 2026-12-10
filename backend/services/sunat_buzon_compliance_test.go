package services

import (
	"fmt"
	"testing"
	"time"

	"miappfiber/models"
)

// Desde BUZON_CONTROL_DESDE el cumplimiento de SUNAT sale de las notificaciones leídas (sin capturas); SUNAFIL sigue con captura.
func TestSunatSeMideConLasNotificaciones(t *testing.T) {
	db := setupSunatInboxSummaryTestDB(t)
	if err := db.AutoMigrate(&models.SunatBuzonMessage{}, &models.SunatBuzonSync{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -2, 0)
	periodYM := month.Format("2006-01")
	wednesday := month.AddDate(0, 0, 7)
	for wednesday.Weekday() != time.Wednesday {
		wednesday = wednesday.AddDate(0, 0, 1)
	}
	t.Setenv("BUZON_CONTROL_DESDE", month.Format("2006-01-02"))
	seedSunatInboxCalendarActivities(t, db, periodYM, []int{wednesday.Day()})
	co := seedEstudioCompany(t, db, "B001")
	if err := db.Create(&models.SunatBuzonSync{CompanyID: co.ID, Status: "ok", LastSuccessAt: &now}).Error; err != nil {
		t.Fatalf("sync: %v", err)
	}
	// Publicada el martes a las 9:00: se lee ese martes o no se leyó.
	published := wednesday.AddDate(0, 0, -1).Add(9 * time.Hour)
	msg := models.SunatBuzonMessage{CompanyID: co.ID, Tipo: 2, FecPublica: &published, EnBuzon: true}
	if err := db.Create(&msg).Error; err != nil {
		t.Fatalf("mensaje: %v", err)
	}

	svc := NewSupervisorService()
	check := func(step string, want ComplianceSummary) {
		t.Helper()
		got, err := svc.SunatInboxDashboardSummary(SupervisorDashboardParams{PeriodYM: periodYM})
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		have := fmt.Sprint(got.OnTime, got.Late, got.Missing, got.Pending, got.Exempt)
		if expected := fmt.Sprint(want.OnTime, want.Late, want.Missing, want.Pending, want.Exempt); have != expected {
			t.Fatalf("%s: a tiempo/tarde/vencido/pendiente/exento = %s, want %s", step, have, expected)
		}
	}
	// SUNAFIL sin captura siempre es 1 vencido; lo que cambia es SUNAT (una unidad por día con notificaciones).
	check("sin leer", ComplianceSummary{Missing: 2})

	readAt := published.Add(6 * time.Hour)
	db.Model(&msg).Updates(map[string]interface{}{"leido": true, "leido_detectado_at": readAt})
	check("leída el mismo día", ComplianceSummary{OnTime: 1, Missing: 1})

	// No existe la lectura tardía: leída al día siguiente es como no leída ese día.
	db.Model(&msg).Update("leido_detectado_at", published.AddDate(0, 0, 1).Add(1*time.Hour))
	check("leída al día siguiente", ComplianceSummary{Missing: 2})

	db.Model(&models.SunatBuzonSync{}).Where("company_id = ?", co.ID).Update("status", models.SunatBuzonStatusSinClave)
	check("sin clave SOL", ComplianceSummary{Missing: 1, Pending: 1})

	week := formatWeekStart(mondayOfWeekContaining(wednesday))
	if _, err := svc.UploadMailboxCapture(co.ID, periodYM, week, 1, models.SupervisorMailboxTypeSunat, "x.pdf", []byte("%PDF"), 1); err == nil {
		t.Fatal("no debería aceptar una captura de SUNAT")
	}
}

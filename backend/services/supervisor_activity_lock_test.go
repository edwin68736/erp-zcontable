package services

import (
	"testing"
	"time"

	"miappfiber/models"
)

// Suspendida bloquea TODAS las actividades; «No corresponde» solo la marcada. Ni cargar, ni revisar, ni aprobar.
func TestActivityLock_SuspendidaBloqueaTodoYNoCorrespondeSoloSuActividad(t *testing.T) {
	db, svc := setupNotApplicableTestDB(t)
	a, b := seedEstudioCompany(t, db, "LK01"), seedEstudioCompany(t, db, "LK02")

	// «a» entrega un informe (queda por revisar) y luego se suspende desde otra actividad.
	inf := pdfReportSubmit(t, svc, PdfReportInformeDetracciones, a.ID, naPeriod, "2026-10-02")
	sis, err := svc.EnsurePdfReport(PdfReportSiscontBalances, a.ID, naPeriod)
	if err != nil {
		t.Fatalf("siscont: %v", err)
	}
	ws := mondayOfWeekContaining(time.Date(2026, time.October, 7, 0, 0, 0, 0, time.Local))
	slot := models.SupervisorMailboxCaptureSlot{MonthlyControlID: inf.ControlID, WeekStart: ws, SlotIndex: 1, SlotsPerWeek: 2,
		SunatStatus: models.SupervisorMailboxStatusCargado, SunafilStatus: models.SupervisorMailboxStatusPendiente}
	if err := db.Create(&slot).Error; err != nil {
		t.Fatalf("slot: %v", err)
	}
	if _, err := svc.SetCompanySuspendida(a.ID, naPeriod, true, 1); err != nil {
		t.Fatalf("suspender: %v", err)
	}

	blocked := map[string]error{}
	_, blocked["subir captura"] = svc.UploadMailboxCapture(a.ID, naPeriod, formatWeekStart(ws), 1, "sunafil", "c.pdf", []byte("%PDF-1"), 1)
	_, blocked["verificar captura"] = svc.VerifyMailboxCapture(slot.ID, "sunat", 1, nil)
	_, blocked["observar captura"] = svc.ObserveMailboxCapture(slot.ID, "sunat", "falta hoja", 1, nil)
	_, blocked["aprobar"] = svc.ApproveDeclaration(inf.Declaration.ID, 1)
	_, blocked["observar"] = svc.ObserveDeclaration(inf.Declaration.ID, 1, "motivo")
	blocked["adjuntar en otra actividad"] = svc.EnsureAttachmentTargetUnlocked(0, sis.Declaration.ID)
	blocked["adjuntar al control"] = svc.EnsureAttachmentTargetUnlocked(inf.ControlID, 0)
	_, blocked["guardar PDT 621"] = svc.SavePdt621Record(a.ID, naPeriod, Pdt621RecordInput{})
	for what, err := range blocked {
		if err == nil {
			t.Errorf("suspendida: %q debe rechazarse", what)
		}
	}
	// La suspendida no queda en la cola «por revisar».
	var out DashboardOverview
	if _, err := svc.fillDashboardReview(SupervisorDashboardParams{PeriodYM: naPeriod}, []uint{a.ID}, map[uint]uint{}, &out); err != nil || out.Review.Total != 0 {
		t.Errorf("cola por revisar de una suspendida: total=%d err=%v", out.Review.Total, err)
	}

	// «b»: solo Siscont no corresponde; el informe sigue disponible.
	if err := svc.SetNotApplicable(models.SupervisorDeclSiscontBalances, b.ID, naPeriod, true, 1); err != nil {
		t.Fatalf("marcar: %v", err)
	}
	bSis, err := svc.EnsurePdfReport(PdfReportSiscontBalances, b.ID, naPeriod)
	if err != nil {
		t.Fatalf("siscont b: %v", err)
	}
	if svc.EnsureDeclarationUnlocked(bSis.Declaration.ID) == nil {
		t.Error("la actividad marcada no admite adjuntos")
	}
	bInf := pdfReportSubmit(t, svc, PdfReportInformeDetracciones, b.ID, naPeriod, "2026-10-02")
	if _, err := svc.ApproveDeclaration(bInf.Declaration.ID, 1); err != nil {
		t.Errorf("las demás actividades siguen abiertas: %v", err)
	}
}

// PDT 601 «sin planilla»: no se adjunta ni se aprueba, pero se puede seguir quitando la marca.
func TestActivityLock_SinPlanilla(t *testing.T) {
	db, svc := setupNotApplicableTestDB(t)
	co := seedEstudioCompany(t, db, "LK03")
	saved, err := svc.SavePdt601Planilla(co.ID, naPeriod, Pdt601PlanillaInput{RegimenLaboral: models.Pdt601RegimenGeneral, SinPlanilla: true})
	if err != nil {
		t.Fatalf("sin planilla: %v", err)
	}
	if svc.EnsureDeclarationUnlocked(saved.Declaration.ID) == nil {
		t.Error("sin planilla no admite adjuntos")
	}
	if err := svc.SetNotApplicable(models.SupervisorDeclPDT601, co.ID, naPeriod, false, 1); err != nil {
		t.Fatalf("quitar la marca: %v", err)
	}
	if err := svc.EnsureDeclarationUnlocked(saved.Declaration.ID); err != nil {
		t.Errorf("sin la marca vuelve a admitir: %v", err)
	}
}

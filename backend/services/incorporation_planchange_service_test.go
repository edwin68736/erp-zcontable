package services

import (
	"strings"
	"testing"

	"miappfiber/database"
	"miappfiber/models"
)

func TestIncorporationPlanChange_SocioAIndependienteYVuelta(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	d, err := s.CreateFile(IncorporationCreateInput{PlanCode: "ZS", BusinessName: "Panadería Andes S.A.C.", ResponsibleID: uid, Capital: ptrF(5000), BasePrice: ptrF(250),
		Applicant: IncorporationApplicantInput{Name: "Rosa Mamani", Document: "11112222"}}, uid)
	if err != nil || d.Code != "ZS-2498" {
		t.Fatalf("alta: %v %+v", err, d)
	}
	// Etapas: «reserva_nombre» existe en ZI con el mismo valor; «contrato_contable» no existe en ZI.
	d, err = s.UpdateFile(d.ID, IncorporationUpdateInput{Version: d.Version, Stages: map[string]string{"reserva_nombre": "OK", "contrato_contable": "PENDIENTE", "n_solicitud": "Z1"}}, uid)
	if err != nil {
		t.Fatal(err)
	}

	pv, err := s.PreviewPlanChange(d.ID, "ZI")
	if err != nil || pv.NewPrice == nil || *pv.NewPrice != 450 || pv.Difference == nil || *pv.Difference != 200 || pv.NewCodeText != "ZI-3294" {
		t.Fatalf("vista previa: %v %+v", err, pv)
	}
	if len(pv.Dropped) != 1 || !strings.Contains(pv.Dropped[0], "Contrato contable") || len(pv.Kept) != 2 {
		t.Errorf("etapas: kept=%v dropped=%v", pv.Kept, pv.Dropped)
	}
	if _, err := s.ChangePlan(d.ID, IncorporationPlanChangeInput{Version: d.Version, PlanCode: "ZI"}, uid); err == nil {
		t.Error("el motivo es obligatorio")
	}
	if _, err := s.ChangePlan(d.ID, IncorporationPlanChangeInput{Version: d.Version, PlanCode: "ZS", Reason: "x"}, uid); err == nil {
		t.Error("no cambia al mismo plan")
	}
	if _, err := s.ChangePlan(d.ID, IncorporationPlanChangeInput{Version: d.Version, PlanCode: "MF", Reason: "x"}, uid); err == nil {
		t.Error("no cambia a un plan de modificaciones")
	}
	if _, err := s.ChangePlan(d.ID, IncorporationPlanChangeInput{Version: d.Version - 1, PlanCode: "ZI", Reason: "x"}, uid); err == nil {
		t.Error("versión vieja = conflicto")
	} else if _, ok := err.(*IncorporationConflictError); !ok {
		t.Errorf("debía ser conflicto: %v", err)
	}

	got, err := s.ChangePlan(d.ID, IncorporationPlanChangeInput{Version: d.Version, PlanCode: "ZI", Reason: "El cliente no firma contabilidad"}, uid)
	if err != nil {
		t.Fatal(err)
	}
	if got.Code != "ZI-3294" || got.PlanCode != "ZI" || got.Money.BasePrice == nil || *got.Money.BasePrice != 450 {
		t.Fatalf("expediente cambiado: %+v", got)
	}
	if got.Stages["reserva_nombre"] != "OK" || got.Stages["n_solicitud"] != "Z1" || got.Stages["contrato_contable"] != "" {
		t.Errorf("etapas trasladadas: %+v", got.Stages)
	}
	var zi models.IncorporationPlan
	database.DB.Where("code = ?", "ZI").First(&zi)
	if zi.NextNumber != 3295 {
		t.Errorf("siguiente de ZI: %d", zi.NextNumber)
	}
	var n int64
	database.DB.Model(&models.IncorporationAudit{}).Where("file_id = ? AND field = ?", d.ID, "plan_change").Count(&n)
	if n != 2 {
		t.Errorf("el historial guarda el cambio y las etapas que no pasaron: %d", n)
	}

	// Independiente → Socio: el precio NO baja solo.
	back, err := s.ChangePlan(d.ID, IncorporationPlanChangeInput{Version: got.Version, PlanCode: "ZS", Reason: "Sí firmará contabilidad"}, uid)
	if err != nil || *back.Money.BasePrice != 450 || back.Code != "ZS-2499" {
		t.Fatalf("de vuelta: %v %+v", err, back)
	}
	pv, _ = s.PreviewPlanChange(d.ID, "ZI")
	if pv.NewPrice == nil || !strings.Contains(pv.PriceNote, "sube") {
		t.Errorf("nota de precio: %+v", pv)
	}
	if _, err = s.ChangeStatus(d.ID, IncorporationStatusInput{Version: back.Version, Status: models.IncorporationStatusAbandonado, Reason: "Desistió"}, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PreviewPlanChange(d.ID, "ZI"); err == nil {
		t.Error("un expediente cerrado no cambia de plan")
	}
}

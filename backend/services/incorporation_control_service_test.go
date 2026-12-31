package services

import (
	"strings"
	"testing"
	"time"

	"miappfiber/database"
	"miappfiber/models"
)

// backdate abre el expediente hace n días y lo deja sin movimiento desde entonces.
func backdate(t *testing.T, id uint, days int) {
	t.Helper()
	opened := todayLima().AddDate(0, 0, -days)
	old := time.Now().AddDate(0, 0, -days)
	if err := database.DB.Exec("UPDATE incorporation_files SET opened_at = ?, updated_at = ? WHERE id = ?", opened, old, id).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.DB.Exec("UPDATE incorporation_audit SET created_at = ? WHERE file_id = ?", old, id).Error; err != nil {
		t.Fatal(err)
	}
}

func controlOf(t *testing.T, s *IncorporationService, id uint) IncorporationControlDTO {
	t.Helper()
	d, err := s.dtoByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return d.Control
}

func TestIncorporationControl_PausasUmbralesYAtrasos(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "70000001")

	// Umbrales: valores iniciales y validación.
	th := s.Thresholds()
	if th.TargetDays != 30 || th.DormantWarn != 7 || th.DormantAlert != 14 || th.AbandonAsk != 60 {
		t.Fatalf("umbrales iniciales: %+v", th)
	}
	if _, err := s.SaveThresholds(IncorporationThresholds{TargetDays: 30, DormantWarn: 14, DormantAlert: 7, AbandonAsk: 60}, uid); err == nil {
		t.Error("el aviso debe ser menor que la alerta")
	}
	if _, err := s.SaveThresholds(IncorporationThresholds{TargetDays: 30, DormantWarn: 7, DormantAlert: 14, AbandonAsk: 20}, uid); err == nil {
		t.Error("abandonar debe superar el plazo")
	}
	if _, err := s.SaveThresholds(IncorporationThresholds{TargetDays: 0, DormantWarn: 7, DormantAlert: 14, AbandonAsk: 60}, uid); err == nil {
		t.Error("los días deben ser ≥ 1")
	}

	// Pausa: motivo del catálogo, «otro» exige nota, de a una, y se reanuda.
	if _, err := s.StartPause(f.ID, IncorporationPauseInput{Reason: "inventado"}, uid); err == nil {
		t.Error("el motivo debe ser del catálogo")
	}
	if _, err := s.StartPause(f.ID, IncorporationPauseInput{Reason: "otro"}, uid); err == nil {
		t.Error("«otro» exige explicar")
	}
	if _, err := s.EndPause(f.ID, uid); err == nil {
		t.Error("no se reanuda lo que no está pausado")
	}
	d, err := s.StartPause(f.ID, IncorporationPauseInput{Reason: "falta_dni", Note: "DNI del socio 2"}, uid)
	if err != nil {
		t.Fatal(err)
	}
	if d.Control.PausedNow == "" {
		t.Error("el expediente debe figurar esperando al cliente")
	}
	if _, err := s.StartPause(f.ID, IncorporationPauseInput{Reason: "falta_pago"}, uid); err == nil {
		t.Error("ya hay una pausa abierta")
	}

	// 40 días abierto, de los cuales 10 esperando al cliente: plazo neto 30 → todavía no está atrasado.
	backdate(t, f.ID, 40)
	database.DB.Exec("UPDATE incorporation_pauses SET started_at = ? WHERE file_id = ?", time.Now().AddDate(0, 0, -10), f.ID)
	if _, err := s.EndPause(f.ID, uid); err != nil {
		t.Fatal(err)
	}
	c := controlOf(t, s, f.ID)
	if c.PausedDays != 10 || c.NetDays != 30 || c.Late || c.PausedNow != "" {
		t.Fatalf("40 días con 10 de pausa: %+v", c)
	}
	if !c.AskAbandon == false && c.AskAbandon {
		t.Error("40 días no pide abandonar")
	}
	// Un día más abierto → neto 31 → atrasado.
	backdate(t, f.ID, 41)
	if c = controlOf(t, s, f.ID); !c.Late || c.NetDays != 31 {
		t.Fatalf("neto 31 debe estar atrasado: %+v", c)
	}
	// Sin movimiento: 41 días → rojo; la pausa detiene la inactividad.
	if c.Dormant != "rojo" || c.IdleDays < 14 {
		t.Errorf("inactivo rojo: %+v", c)
	}
	// Historial: las pausas quedan registradas.
	ps, _ := s.FilePauses(f.ID)
	if len(ps) != 1 || ps[0].Open || ps[0].Days != 10 || ps[0].Label == "" {
		t.Errorf("historial de pausas: %+v", ps)
	}
	det, _ := s.GetFile(f.ID)
	found := 0
	for _, x := range det.History {
		if x.Label == "Espera del cliente" || x.Label == "Fin de la espera" {
			found++
		}
	}
	if found != 2 {
		t.Errorf("la pausa debe quedar en el historial: %d", found)
	}
	// A los 60 días se pregunta si abandonar; umbrales editables.
	backdate(t, f.ID, 61)
	if !controlOf(t, s, f.ID).AskAbandon {
		t.Error("a los 60 días se pide decidir")
	}
	if _, err := s.SaveThresholds(IncorporationThresholds{TargetDays: 90, DormantWarn: 70, DormantAlert: 80, AbandonAsk: 120}, uid); err != nil {
		t.Fatal(err)
	}
	if c = controlOf(t, s, f.ID); c.Late || c.AskAbandon || c.Dormant != "" {
		t.Errorf("con umbrales más holgados no hay alerta: %+v", c)
	}
	// Un expediente cerrado no admite pausas.
	if _, err := s.ChangeStatus(f.ID, IncorporationStatusInput{Version: mustVersion(t, s, f.ID), Status: "abandonado", Reason: "no responde"}, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartPause(f.ID, IncorporationPauseInput{Reason: "falta_dni"}, uid); err == nil || !strings.Contains(err.Error(), "abandonado") {
		t.Errorf("abandonado no admite pausas: %v", err)
	}
}

func mustVersion(t *testing.T, s *IncorporationService, id uint) int {
	t.Helper()
	d, err := s.dtoByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return d.Version
}

func TestIncorporationControl_TableroListasYConversion(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	a := newFile(t, s, uid, "70000002") // atrasado y sin movimiento
	b := newFile(t, s, uid, "70000003") // pausado
	c := newFile(t, s, uid, "70000004") // al día
	backdate(t, a.ID, 45)
	backdate(t, b.ID, 20)
	if _, err := s.StartPause(b.ID, IncorporationPauseInput{Reason: "falta_pago"}, uid); err != nil {
		t.Fatal(err)
	}

	d, err := s.Dashboard("", true)
	if err != nil {
		t.Fatal(err)
	}
	if d.InProgress != 3 || d.Late != 1 || d.Paused != 1 || d.Dormant != 1 || d.AskAbandon != 0 {
		t.Fatalf("tablero: %+v", d)
	}
	if d.IncomeMonth == nil {
		t.Error("con permiso de finanzas se ve lo cobrado del mes")
	}
	if d2, _ := s.Dashboard("", false); d2.IncomeMonth != nil {
		t.Error("sin finanzas no se ve el ingreso")
	}
	if len(d.ByPlan) == 0 || d.ByPlan[0].PlanCode != "ZA" || d.ByPlan[0].InProgress != 3 || d.ByPlan[0].Late != 1 {
		t.Errorf("por plan: %+v", d.ByPlan)
	}

	// Listas paginadas en el servidor.
	r, err := s.ControlList(IncorporationControlParams{Kind: "atrasados", Page: 1, PerPage: 25})
	if err != nil || r.Total != 1 || r.Rows[0].ID != a.ID || !r.Rows[0].Control.Late {
		t.Fatalf("atrasados: %+v %v", r, err)
	}
	if r, _ = s.ControlList(IncorporationControlParams{Kind: "pausados", Page: 1, PerPage: 25}); r.Total != 1 || r.Rows[0].ID != b.ID {
		t.Errorf("pausados: %+v", r)
	}
	if r, _ = s.ControlList(IncorporationControlParams{Kind: "inactivos", Page: 1, PerPage: 25}); r.Total != 1 || r.Rows[0].ID != a.ID {
		t.Errorf("inactivos (el pausado no cuenta): %+v", r)
	}
	if r, _ = s.ControlList(IncorporationControlParams{Kind: "atrasados", Page: 2, PerPage: 1}); len(r.Rows) != 0 || r.Total != 1 || r.TotalPages != 1 {
		t.Errorf("paginación: %+v", r)
	}
	if _, err = s.ControlList(IncorporationControlParams{Kind: "otra"}); err == nil {
		t.Error("lista desconocida")
	}

	// Conversión: terminado con RUC y empresa externa → por pasar a contabilidad; con RUC y sin empresa → falta el alta.
	fin := func(id uint, ruc string) {
		v := mustVersion(t, s, id)
		if _, err := s.UpdateFile(id, IncorporationUpdateInput{Version: v, Fields: map[string]interface{}{"ruc": ruc, "finished_at": todayLima().Format("2006-01-02")}}, uid); err != nil {
			t.Fatal(err)
		}
	}
	s.PreloadExpenses(c.ID, uid)
	if err := s.ConfirmExpenses(c.ID, uid); err != nil {
		t.Fatal(err)
	}
	fin(c.ID, "20123456789")
	if r, _ = s.ControlList(IncorporationControlParams{Kind: "sin_empresa", Page: 1, PerPage: 25}); r.Total != 1 || r.Rows[0].ID != c.ID {
		t.Fatalf("sin empresa: %+v", r)
	}
	if _, err := s.CreateCompany(c.ID, uid); err != nil {
		t.Fatal(err)
	}
	if r, _ = s.ControlList(IncorporationControlParams{Kind: "sin_empresa", Page: 1, PerPage: 25}); r.Total != 0 {
		t.Errorf("ya tiene empresa: %+v", r)
	}
	if r, _ = s.ControlList(IncorporationControlParams{Kind: "por_convertir", Page: 1, PerPage: 25}); r.Total != 1 || r.Rows[0].CompanyType != "externo" {
		t.Errorf("por convertir: %+v", r)
	}
	if d, _ = s.Dashboard("", false); d.ToConvert != 1 || d.NoCompany != 0 {
		t.Errorf("tablero de conversión: %+v", d)
	}
	// Al pasar la empresa a cliente del estudio, sale del embudo.
	database.DB.Model(&models.Company{}).Where("ruc = ?", "20123456789").Update("client_type", "estudio")
	if r, _ = s.ControlList(IncorporationControlParams{Kind: "por_convertir", Page: 1, PerPage: 25}); r.Total != 0 {
		t.Errorf("ya es cliente del estudio: %+v", r)
	}
}

func TestIncorporationControl_ProductividadYResultados(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	month := todayLima().Format("2006-01")
	// Dos terminados (uno con devolución, que no cuenta) y un abandonado.
	mk := func(doc string, price float64) *IncorporationFileDTO {
		f := newFile(t, s, uid, doc)
		d, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: f.Version, Fields: map[string]interface{}{"base_price": price}}, uid)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	a, b, c := mk("70000010", 300), mk("70000011", 300), mk("70000012", 300)
	for _, f := range []*IncorporationFileDTO{a, b} {
		if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 300, Method: "yape"}, uid); err != nil {
			t.Fatal(err)
		}
		if err := s.AddExpense(f.ID, IncorporationExpenseInput{Concept: "derechos_registrales", Amount: 100}, uid); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmExpenses(f.ID, uid); err != nil {
			t.Fatal(err)
		}
	}
	backdate(t, a.ID, 4)
	backdate(t, b.ID, 10)
	for i, f := range []*IncorporationFileDTO{a, b} {
		v := mustVersion(t, s, f.ID)
		if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: v, Fields: map[string]interface{}{"ruc": "2012345678" + string(rune('0'+i)), "finished_at": todayLima().Format("2006-01-02")}}, uid); err != nil {
			t.Fatal(err)
		}
	}
	// c cobró un adelanto, se abandona y se le devuelve parte: no cuenta como abandonado «normal» ni en el promedio.
	if err := s.AddPayment(c.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 300, Method: "yape"}, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ChangeStatus(c.ID, IncorporationStatusInput{Version: mustVersion(t, s, c.ID), Status: "abandonado", Reason: "no responde"}, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestRefund(c.ID, IncorporationRefundInput{Amount: 50, Method: "yape", Reason: "extorno"}, uid); err != nil {
		t.Fatal(err)
	}
	var ref models.IncorporationRefund
	database.DB.First(&ref)
	database.DB.Model(&ref).Updates(map[string]interface{}{"status": "aprobada", "decided_at": time.Now()})

	p, err := s.Productivity(month, "")
	if err != nil || len(p.Rows) != 1 {
		t.Fatalf("productividad: %+v %v", p, err)
	}
	r := p.Rows[0]
	if r.Assigned != 3 || r.Finished != 2 || r.WithRefund != 1 || r.Abandoned != 0 || r.AvgGross != 7 || r.AvgNet != 7 || r.OnTime != 2 || r.OnTimePct != 100 {
		t.Errorf("fila: %+v", r)
	}
	if _, err := s.Productivity("2026/12", ""); err == nil {
		t.Error("el mes debe ser AAAA-MM")
	}
	if other, _ := s.Productivity("2020-01", ""); len(other.Rows) != 0 {
		t.Errorf("otro mes sin datos: %+v", other.Rows)
	}

	// Resultados del mes: cobrado 900 − devuelto 50 = 850; costo 200; utilidad 650.
	res, err := s.Results(month, month, "")
	if err != nil || len(res.Totals) != 1 {
		t.Fatalf("resultados: %+v %v", res, err)
	}
	tt := res.Totals[0]
	if tt.Files != 3 || tt.Paid != 850 || tt.Cost != 200 || tt.Profit != 650 || tt.Margin != 76.47 {
		t.Errorf("total del mes: %+v", tt)
	}
	if len(res.Rows) != 1 || res.Rows[0].PlanCode != "ZA" {
		t.Errorf("por plan: %+v", res.Rows)
	}
	if _, err := s.Results(month, "2020-01", ""); err == nil {
		t.Error("rango invertido")
	}
	if _, err := s.Results("2020-01", month, ""); err == nil {
		t.Error("el rango máximo es de 24 meses")
	}
}

func TestIncorporationControl_EtapasYResultadoComercial(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "70000888")
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: f.Version, Stages: map[string]string{"links_validacion": "OK"}}, uid); err != nil {
		t.Fatal(err)
	}
	d, err := s.Dashboard("ZA", false)
	if err != nil || len(d.ByStage) == 0 {
		t.Fatalf("tablero por etapa: %v %+v", err, d)
	}
	var reserva, objeto int
	for _, st := range d.ByStage {
		switch st.Key {
		case "links_validacion":
			reserva = st.Count
		case "validacion_identidad":
			objeto = st.Count
		}
	}
	if reserva != 0 || objeto != 1 {
		t.Errorf("con los links en OK el expediente está en validación de identidad: %+v", d.ByStage)
	}
	if d, _ = s.Dashboard("", false); len(d.ByStage) != 0 {
		t.Errorf("sin plan no hay tablero por etapa: %+v", d.ByStage)
	}
	// Resultado comercial del Plan Socio.
	socio, err := s.CreateFile(IncorporationCreateInput{PlanCode: "ZS", BusinessName: "Socio S.A.C.", ResponsibleID: uid, Applicant: IncorporationApplicantInput{Name: "Luis Quispe", Document: "70000889", Phone: "999111222"}}, uid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateFile(socio.ID, IncorporationUpdateInput{Version: socio.Version, Stages: map[string]string{"contrato_contable": "FIRMO"}}, uid); err != nil {
		t.Fatal(err)
	}
	database.DB.Model(&models.IncorporationFile{}).Where("id = ?", socio.ID).Updates(map[string]interface{}{"status": models.IncorporationStatusTerminado})
	if d, _ = s.Dashboard("ZS", false); len(d.Commercial) != 1 || d.Commercial[0].Key != "FIRMO" || d.Commercial[0].Count != 1 {
		t.Errorf("resultado comercial: %+v", d.Commercial)
	}
}

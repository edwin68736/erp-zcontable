package services

import (
	"errors"
	"testing"
	"time"

	"miappfiber/config"
	"miappfiber/database"
	"miappfiber/models"
)

func setupIncorporationTest(t *testing.T) (*IncorporationService, uint) {
	t.Helper()
	db := setupCompanyRucTestDB(t)
	if err := db.AutoMigrate(&models.Role{}, &models.IncorporationPlan{}, &models.IncorporationStageDef{}, &models.IncorporationApplicant{},
		&models.Notary{}, &models.IncorporationFile{}, &models.IncorporationFileStage{}, &models.IncorporationAudit{}, &models.IncorporationPayment{}, &models.IncorporationCharge{},
		&models.IncorporationExpense{}, &models.IncorporationRefund{}, &models.IncorporationPriceTier{},
		&models.IncorporationPartner{}, &models.IncorporationChecklistItem{}, &models.IncorporationFileCheck{}, &models.IncorporationAttachment{},
		&models.IncorporationTemplate{}, &models.IncorporationTemplateVersion{}, &models.IncorporationGeneratedDoc{}, &models.IncorporationSunarpQuery{}, &models.IncorporationCertPackage{}, &models.IncorporationCertificate{}, &models.IncorporationPause{}, &models.IncorporationSetting{}, &models.IncorporationCatalogPrice{}); err != nil {
		t.Fatal(err)
	}
	if err := SeedIncorporation(db); err != nil {
		t.Fatal(err)
	}
	if err := SeedIncorporationTiers(db); err != nil {
		t.Fatal(err)
	}
	if err := SeedIncorporationModifications(db); err != nil {
		t.Fatal(err)
	}
	if err := SeedIncorporationPlans(db); err != nil {
		t.Fatal(err)
	}
	if err := SeedIncorporationChecklist(db); err != nil {
		t.Fatal(err)
	}
	config.AppConfig = &config.Config{StoragePath: t.TempDir()}
	u := models.User{Name: "Usuario C", Username: "usuario.c", Password: "x", Active: true}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	return NewIncorporationService(), u.ID
}

func newFile(t *testing.T, s *IncorporationService, uid uint, doc string) *IncorporationFileDTO {
	t.Helper()
	d, err := s.CreateFile(IncorporationCreateInput{
		PlanCode: "ZA", BusinessName: "Agro Sur S.A.C.S.", ResponsibleID: uid, Province: "AREQUIPA",
		Applicant: IncorporationApplicantInput{Name: "Rosa Mamani", Document: doc, Phone: "999111222"},
	}, uid)
	if err != nil {
		t.Fatalf("CreateFile: %v", err)
	}
	return d
}

func TestIncorporation_CorrelativoYSolicitanteReutilizado(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	a := newFile(t, s, uid, "12345678")
	b := newFile(t, s, uid, "12345678")
	if a.Number != 4560 || b.Number != 4561 || b.Code != "ZA-4561" {
		t.Fatalf("correlativo: %d, %d (%s)", a.Number, b.Number, b.Code)
	}
	if a.Applicant.ID != b.Applicant.ID {
		t.Error("el mismo DNI debe reutilizar al solicitante")
	}
	if a.Status != models.IncorporationStatusEnCurso || a.Version != 1 || a.SocietyType != "SACS" {
		t.Errorf("estado inicial: %+v", a)
	}
	again, _ := s.dtoByID(a.ID)
	if again.OtherFiles != 1 {
		t.Errorf("el solicitante tiene otro expediente: otros=%d", again.OtherFiles)
	}
	var plan models.IncorporationPlan
	database.DB.Where("code = ?", "ZA").First(&plan)
	if plan.NextNumber != 4562 {
		t.Errorf("siguiente correlativo %d", plan.NextNumber)
	}
}

func TestIncorporation_AltaValidaciones(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	database.DB.Model(&models.IncorporationPlan{}).Where("code = ?", "ZI").Update("active", false) // un plan que el estudio aún no habilita
	base := IncorporationCreateInput{PlanCode: "ZA", BusinessName: "X SAC", ResponsibleID: uid, Applicant: IncorporationApplicantInput{Name: "Ana"}}
	cases := map[string]func(*IncorporationCreateInput){
		"sin responsable":    func(i *IncorporationCreateInput) { i.ResponsibleID = 0 },
		"sin razón social":   func(i *IncorporationCreateInput) { i.BusinessName = "  " },
		"plan sin habilitar": func(i *IncorporationCreateInput) { i.PlanCode = "ZI" },
		"plan inexistente":   func(i *IncorporationCreateInput) { i.PlanCode = "XX" },
		"sin solicitante":    func(i *IncorporationCreateInput) { i.Applicant = IncorporationApplicantInput{} },
		"capital negativo":   func(i *IncorporationCreateInput) { v := -5.0; i.Capital = &v },
		"fecha mala":         func(i *IncorporationCreateInput) { i.OpenedAt = "29/12/2026" },
		"responsable ajeno":  func(i *IncorporationCreateInput) { i.ResponsibleID = 9999 },
	}
	for name, mod := range cases {
		in := base
		mod(&in)
		if _, err := s.CreateFile(in, uid); err == nil {
			t.Errorf("%s: debía fallar", name)
		}
	}
	// Los intentos fallidos no gastan correlativos.
	d := newFile(t, s, uid, "")
	if d.Number != 4560 {
		t.Errorf("tras errores el primer correlativo debe ser 4560, fue %d", d.Number)
	}
}

func TestIncorporation_EdicionEtapasYVersion(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "11111111")

	d, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 1, Stages: map[string]string{"objeto_social": "enviado"}}, uid)
	if err != nil {
		t.Fatal(err)
	}
	if d.Stages["objeto_social"] != "ENVIADO" || d.Version != 2 {
		t.Fatalf("etapa/versión: %+v v%d", d.Stages, d.Version)
	}
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 2, Stages: map[string]string{"objeto_social": "QUIZAS"}}, uid); err == nil {
		t.Error("un valor fuera de la lista debía rechazarse")
	}
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 2, Stages: map[string]string{"no_existe": "OK"}}, uid); err == nil {
		t.Error("una etapa inexistente debía rechazarse")
	}
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 2, Stages: map[string]string{"capital": "5000"}}, uid); err == nil {
		t.Error("capital es un campo del expediente, no una etapa")
	}

	// Conflicto: otra persona ya cambió la fila (versión 2) y esta edición llega con la versión vieja.
	_, err = s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 1, Fields: map[string]interface{}{"province": "CUSCO"}}, uid)
	var conflict *IncorporationConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("se esperaba conflicto, fue %v", err)
	}
	if conflict.Current.Version != 2 || conflict.Current.Province != "AREQUIPA" {
		t.Errorf("el conflicto debe traer la fila vigente: %+v", conflict.Current)
	}

	// Campos con validación.
	bad := []map[string]interface{}{
		{"capital": "abc"}, {"capital": -1.0}, {"capital": 0.0}, {"ruc": "123"}, {"opened_at": "ayer"},
		{"business_name": " "}, {"responsible_id": 9999.0}, {"campo_raro": "x"}, {"finished_at": "2020-01-01"},
	}
	for _, fields := range bad {
		if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 2, Fields: fields}, uid); err == nil {
			t.Errorf("%v debía rechazarse", fields)
		}
	}
	d, err = s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 2, Fields: map[string]interface{}{"capital": "1,500.50", "province": "CUSCO"}}, uid)
	if err != nil || d.Capital == nil || *d.Capital != 1500.50 || d.Province != "CUSCO" || d.Version != 3 {
		t.Fatalf("edición válida: %v %+v", err, d)
	}
	// Sin cambios reales no sube la versión.
	d, _ = s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 3, Fields: map[string]interface{}{"province": "CUSCO"}}, uid)
	if d.Version != 3 {
		t.Errorf("sin cambios la versión no debe subir: %d", d.Version)
	}

	det, err := s.GetFile(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(det.History) != 4 || det.History[len(det.History)-1].Field != "created" {
		t.Errorf("historial: %d filas", len(det.History))
	}
	labels := map[string]bool{}
	for _, h := range det.History {
		labels[h.Label] = true
		if h.UserName != "Usuario C" {
			t.Errorf("el historial debe decir quién cambió: %+v", h)
		}
	}
	if !labels["Objeto social"] || !labels["Monto de capital"] {
		t.Errorf("etiquetas del historial: %v", labels)
	}
}

func TestIncorporation_TerminadoAutomaticoYAbandono(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "22222222")

	d, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 1, Fields: map[string]interface{}{"ruc": "20616000111", "finished_at": "2099-01-01"}}, uid)
	if err == nil {
		t.Fatalf("una finalización futura debía rechazarse: %+v", d)
	}
	d, err = s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 1, Fields: map[string]interface{}{"ruc": "20616000111"}}, uid)
	if err != nil || d.Status != models.IncorporationStatusEnCurso {
		t.Fatalf("solo RUC: sigue en curso: %v %s", err, d.Status)
	}
	// D10: sin egresos confirmados no se puede terminar.
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 2, Fields: map[string]interface{}{"finished_at": d.OpenedAt}}, uid); err == nil {
		t.Fatal("terminar sin confirmar egresos debía rechazarse")
	}
	if err := s.ConfirmExpenses(f.ID, uid); err != nil {
		t.Fatal(err)
	}
	d, err = s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 2, Fields: map[string]interface{}{"finished_at": d.OpenedAt}}, uid)
	if err != nil || d.Status != models.IncorporationStatusTerminado || d.Days == nil || *d.Days != 0 {
		t.Fatalf("RUC + fecha = terminado: %v %+v", err, d)
	}
	d, err = s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 3, Fields: map[string]interface{}{"ruc": ""}}, uid)
	if err != nil || d.Status != models.IncorporationStatusEnCurso {
		t.Fatalf("sin RUC vuelve a en curso: %v %s", err, d.Status)
	}

	// Abandono: exige motivo.
	if _, err := s.ChangeStatus(f.ID, IncorporationStatusInput{Version: 4, Status: "abandonado"}, uid); err == nil {
		t.Error("abandonar sin motivo debía fallar")
	}
	d, err = s.ChangeStatus(f.ID, IncorporationStatusInput{Version: 4, Status: "abandonado", Stage: "objeto_social", Reason: "No volvió a responder"}, uid)
	if err != nil || d.Status != "abandonado" || d.StatusStage != "objeto_social" || d.StatusReason == "" {
		t.Fatalf("abandono: %v %+v", err, d)
	}
	// Un abandonado deja de sumar días: abierto hace 20 días y cerrado hace 5 -> estuvo 15 días abierto.
	today := todayLima()
	database.DB.Model(&models.IncorporationFile{}).Where("id = ?", f.ID).Updates(map[string]interface{}{"opened_at": today.AddDate(0, 0, -20), "status_at": today.AddDate(0, 0, -5).Add(12 * time.Hour)})
	if g, err := s.GetFile(f.ID); err != nil || g.DaysOpen != 15 {
		t.Errorf("un abandonado congela los días abierto: %v %+v", err, g)
	}
	// Reabrir y anular; un anulado no se edita.
	d, err = s.ChangeStatus(f.ID, IncorporationStatusInput{Version: d.Version, Status: "en_curso"}, uid)
	if err != nil || d.Status != "en_curso" || d.StatusReason != "" {
		t.Fatalf("reabrir: %v %+v", err, d)
	}
	d, err = s.ChangeStatus(f.ID, IncorporationStatusInput{Version: d.Version, Status: "anulado", Reason: "Registrado por error"}, uid)
	if err != nil || d.Status != "anulado" {
		t.Fatalf("anular: %v", err)
	}
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: d.Version, Fields: map[string]interface{}{"province": "X"}}, uid); err == nil {
		t.Error("un expediente anulado no se edita")
	}
	// Versión vieja al cambiar estado.
	_, err = s.ChangeStatus(f.ID, IncorporationStatusInput{Version: 1, Status: "en_curso"}, uid)
	var conflict *IncorporationConflictError
	if !errors.As(err, &conflict) {
		t.Errorf("se esperaba conflicto: %v", err)
	}
}

func TestIncorporation_ListadoPaginadoBusquedaYConteos(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	for i := 0; i < 7; i++ {
		newFile(t, s, uid, "")
	}
	last := newFile(t, s, uid, "33333333")
	s.ChangeStatus(last.ID, IncorporationStatusInput{Version: 1, Status: "abandonado", Reason: "x"}, uid)

	out, err := s.ListFiles(IncorporationListParams{PlanCode: "ZA", Page: 1, PerPage: 5})
	if err != nil {
		t.Fatal(err)
	}
	if out.Total != 8 || len(out.Rows) != 5 || out.TotalPages != 2 || out.Rows[0].Number != 4567 {
		t.Errorf("página 1: total=%d filas=%d págs=%d primero=%d", out.Total, len(out.Rows), out.TotalPages, out.Rows[0].Number)
	}
	if out.Counts["en_curso"] != 7 || out.Counts["abandonado"] != 1 || out.Counts["todos"] != 8 {
		t.Errorf("conteos: %v", out.Counts)
	}
	out, _ = s.ListFiles(IncorporationListParams{PlanCode: "ZA", Status: "abandonado"})
	if out.Total != 1 || out.Rows[0].ID != last.ID || out.Counts["todos"] != 8 {
		t.Errorf("filtro por estado: %+v", out.Total)
	}
	out, _ = s.ListFiles(IncorporationListParams{PlanCode: "ZA", Q: "33333333"})
	if out.Total != 1 {
		t.Errorf("búsqueda por documento: %d", out.Total)
	}
	out, _ = s.ListFiles(IncorporationListParams{PlanCode: "ZA", Q: "4562"})
	if out.Total != 1 || out.Rows[0].Number != 4562 {
		t.Errorf("búsqueda por número: %d", out.Total)
	}
	out, _ = s.ListFiles(IncorporationListParams{PlanCode: "ZA", Order: "asc", PerPage: 2})
	if out.Rows[0].Number != 4560 {
		t.Errorf("orden ascendente: %d", out.Rows[0].Number)
	}
	if _, err := s.ListFiles(IncorporationListParams{PlanCode: "NO"}); err == nil {
		t.Error("plan inexistente")
	}
	// Una búsqueda con comodines no debe traer todo.
	out, _ = s.ListFiles(IncorporationListParams{PlanCode: "ZA", Q: "%"})
	if out.Total != 0 {
		t.Errorf("el %% se busca literal: %d", out.Total)
	}
}

func TestIncorporation_EmpresaDelERP(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "44444444")
	if _, err := s.CreateCompany(f.ID, uid); err == nil {
		t.Error("sin RUC no se puede dar de alta la empresa")
	}
	d, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: 1, Fields: map[string]interface{}{"ruc": "20616000111"}}, uid)
	if err != nil {
		t.Fatal(err)
	}
	d, err = s.CreateCompany(f.ID, uid)
	if err != nil || d.CompanyID == nil || d.CompanyType != models.CompanyClientTypeExterno || d.CompanyName != "Agro Sur S.A.C.S." {
		t.Fatalf("alta como externo: %v %+v", err, d)
	}
	if _, err := s.CreateCompany(f.ID, uid); err == nil {
		t.Error("ya está enlazado")
	}
	det0, _ := s.GetFile(f.ID)
	foundCompany := false
	for _, h := range det0.History {
		if h.Field == "company_id" && h.NewValue == "Agro Sur S.A.C.S." {
			foundCompany = true
		}
	}
	if !foundCompany {
		t.Errorf("el historial debe mostrar el nombre de la empresa enlazada, no su id: %+v", det0.History)
	}
	// Otro expediente con el mismo RUC se enlaza a la empresa existente sin duplicarla.
	g := newFile(t, s, uid, "55555555")
	if _, err := s.UpdateFile(g.ID, IncorporationUpdateInput{Version: 1, Fields: map[string]interface{}{"ruc": "20616000111"}}, uid); err != nil {
		t.Fatal(err)
	}
	g2, err := s.CreateCompany(g.ID, uid)
	if err != nil || g2.CompanyID == nil || *g2.CompanyID != *d.CompanyID {
		t.Fatalf("debía enlazar la empresa existente: %v", err)
	}
	var n int64
	database.DB.Model(&models.Company{}).Where("ruc = ?", "20616000111").Count(&n)
	if n != 1 {
		t.Errorf("empresas con ese RUC: %d", n)
	}
	// Quitar el enlace y verlo como relacionado.
	det, _ := s.GetFile(f.ID)
	if len(det.Related) != 1 || det.Related[0].ID != g.ID {
		t.Errorf("dos expedientes de la misma empresa se ven como relacionados: %+v", det.Related)
	}
	if _, err := s.LinkCompany(g.ID, 0, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LinkCompany(g.ID, 99999, uid); err == nil {
		t.Error("empresa inexistente")
	}
	det, _ = s.GetFile(f.ID)
	if len(det.Related) != 0 {
		t.Errorf("sin enlace ni solicitante común no hay relación: %+v", det.Related)
	}
}

package services

import (
	"strings"
	"testing"

	"miappfiber/database"
	"miappfiber/models"
)

func TestIncorporationModificaciones_EmpresaObligatoriaYTramite(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	plans, _ := s.ListPlans(true)
	var mf *IncorporationPlanDTO
	for i := range plans {
		if plans[i].Code == "MF" {
			mf = &plans[i]
		}
	}
	if mf == nil || mf.Kind != models.IncorporationKindModificacion || len(mf.Stages) != 12 {
		t.Fatalf("plan MF: %+v", mf)
	}
	var tramite *models.IncorporationStageDef
	for i := range mf.Stages {
		if mf.Stages[i].Key == "tramite" {
			tramite = &mf.Stages[i]
		}
	}
	if tramite == nil || len(tramite.Options) != 14 {
		t.Fatalf("trámites: %+v", tramite)
	}
	// Idempotente: una segunda siembra no duplica etapas.
	if err := SeedIncorporationModifications(database.DB); err != nil {
		t.Fatal(err)
	}
	var n int64
	database.DB.Model(&models.IncorporationStageDef{}).Where("plan_id = ?", mf.ID).Count(&n)
	if n != 12 {
		t.Fatalf("etapas tras re-sembrar: %d", n)
	}

	in := IncorporationCreateInput{PlanCode: "MF", ResponsibleID: uid, Procedure: "Aumento de capital",
		Applicant: IncorporationApplicantInput{Name: "Rosa Mamani", Document: "11112222"}}
	if _, err := s.CreateFile(in, uid); err == nil || !strings.Contains(err.Error(), "empresa") {
		t.Errorf("una modificación exige empresa: %v", err)
	}
	co := rucTestCompany("20123456789", "C777")
	co.BusinessName = "COMERCIAL ANDINA S.A.C."
	if err := database.DB.Create(co).Error; err != nil {
		t.Fatal(err)
	}
	in.CompanyID, in.Capital, in.SocietyType = &co.ID, ptrF(9000), "SRL"
	d, err := s.CreateFile(in, uid)
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != models.IncorporationKindModificacion || d.BusinessName != "COMERCIAL ANDINA S.A.C." || d.RUC != "20123456789" || d.Code != "MF-5068" ||
		d.Capital != nil || d.SocietyType != "" || d.Stages["tramite"] != "Aumento de capital" {
		t.Fatalf("expediente MF: %+v", d)
	}
	if _, err := s.CreateFile(IncorporationCreateInput{PlanCode: "MF", ResponsibleID: uid, CompanyID: &co.ID, Procedure: "Inventado",
		Applicant: IncorporationApplicantInput{Name: "Rosa", Document: "11112222"}}, uid); err == nil {
		t.Error("el trámite debe ser de la lista")
	}
	if _, err := s.LinkCompany(d.ID, 0, uid); err == nil {
		t.Error("no se puede quitar la empresa de una modificación")
	}
	// Con fecha de finalización (el RUC ya viene de la empresa) y egresos confirmados, termina; MF no precarga egresos.
	if n, _ := s.PreloadExpenses(d.ID, uid); n != 0 {
		t.Errorf("MF no tiene costos estándar: %d", n)
	}
	if err := s.ConfirmExpenses(d.ID, uid); err != nil {
		t.Fatal(err)
	}
	cur, _ := s.dtoByID(d.ID)
	cur, err = s.UpdateFile(d.ID, IncorporationUpdateInput{Version: cur.Version, Fields: map[string]interface{}{"finished_at": todayLima().Format("2006-01-02")}}, uid)
	if err != nil || cur.Status != models.IncorporationStatusTerminado {
		t.Fatalf("debía terminar: %v %+v", err, cur)
	}
	// Los derechos se cobran aparte, al costo.
	if err := s.AddCharge(d.ID, IncorporationChargeInput{Concept: "derechos_notariales", Amount: 170}, uid); err != nil {
		t.Fatal(err)
	}
}

func ptrF(v float64) *float64 { return &v }

func TestIncorporationCertificados_PaquetesCuposYVencimientos(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "55550000")
	_ = s.SavePartner(f.ID, 0, partnerIn("Ana Pérez", "12345678", 60, 3000), uid)
	_ = s.SavePartner(f.ID, 0, partnerIn("Luis Huaman", "87654321", 40, 2000), uid)
	ps, _ := s.ListPartners(f.ID)
	today := todayLima()
	day := func(back int) string { return today.AddDate(0, 0, -back).Format(incDateLayout) }

	if _, err := s.SaveCertPackage(0, IncorporationCertPackageInput{StartedAt: day(0), Total: 0}, uid); err == nil {
		t.Error("el total debe ser positivo")
	}
	if _, err := s.SaveCertPackage(0, IncorporationCertPackageInput{StartedAt: today.AddDate(0, 0, 1).Format(incDateLayout), Total: 5}, uid); err == nil {
		t.Error("la compra no puede ser futura")
	}
	p1, err := s.SaveCertPackage(0, IncorporationCertPackageInput{Number: 9, StartedAt: day(20), Total: 3, Notes: "Lote de prueba"}, uid)
	if err != nil || p1.Number != 9 || p1.ValidDays != 90 || p1.Remaining != 3 || p1.State != "vigente" || p1.EndsAt != today.AddDate(0, 0, 70).Format(incDateLayout) {
		t.Fatalf("paquete: %+v %v", p1, err)
	}
	if _, err := s.SaveCertPackage(0, IncorporationCertPackageInput{Number: 9, StartedAt: day(0), Total: 5}, uid); err == nil {
		t.Error("número repetido")
	}
	if p2, _ := s.SaveCertPackage(0, IncorporationCertPackageInput{StartedAt: day(0), Total: 5}, uid); p2 == nil || p2.Number != 10 {
		t.Errorf("el siguiente número es 10: %+v", p2)
	}
	old, _ := s.SaveCertPackage(0, IncorporationCertPackageInput{Number: 1, StartedAt: day(95), Total: 5}, uid)
	if old.State != "vencido" || old.DaysLeft >= 0 {
		t.Errorf("paquete vencido: %+v", old)
	}
	soon, _ := s.SaveCertPackage(0, IncorporationCertPackageInput{Number: 2, StartedAt: day(80), Total: 5}, uid)
	if soon.State != "por_vencer" {
		t.Errorf("paquete por vencer: %+v", soon)
	}

	in := IncorporationCertInput{PackageID: p1.ID, PartnerID: &ps[0].ID, OrderNumber: "PD2026-001", RequestedAt: day(12), Status: "ok", ValidatedAt: day(11)}
	if err := s.SaveCertificate(f.ID, 0, IncorporationCertInput{PackageID: old.ID, RequestedAt: day(0), Status: "pendiente"}, uid); err == nil || !strings.Contains(err.Error(), "venció") {
		t.Errorf("paquete vencido: %v", err)
	}
	bad := in
	bad.ValidatedAt = ""
	if err := s.SaveCertificate(f.ID, 0, bad, uid); err == nil {
		t.Error("validado sin fecha")
	}
	bad = in
	bad.Status, bad.ValidatedAt, bad.Downloaded = "pendiente", "", true
	if err := s.SaveCertificate(f.ID, 0, bad, uid); err == nil {
		t.Error("no se descarga lo que no está validado")
	}
	bad = in
	bad.RequestedAt = day(30)
	if err := s.SaveCertificate(f.ID, 0, bad, uid); err == nil || !strings.Contains(err.Error(), "anterior a la compra") {
		t.Errorf("solicitud anterior a la compra: %v", err)
	}
	if err := s.SaveCertificate(f.ID, 0, in, uid); err != nil { // validado hace 11 días: vence en 4 → por vencer
		t.Fatal(err)
	}
	dup := in
	dup.PartnerID = &ps[1].ID
	if err := s.SaveCertificate(f.ID, 0, dup, uid); err == nil || !strings.Contains(err.Error(), "ya está registrado") {
		t.Errorf("pedido repetido: %v", err)
	}
	dup.OrderNumber, dup.Status, dup.ValidatedAt = "PD2026-002", "pendiente", ""
	if err := s.SaveCertificate(f.ID, 0, dup, uid); err != nil {
		t.Fatal(err)
	}
	third := IncorporationCertInput{PackageID: p1.ID, OrderNumber: "PD2026-003", RequestedAt: day(1), Status: "ok", ValidatedAt: day(1), Extra: true}
	if err := s.SaveCertificate(f.ID, 0, third, uid); err != nil {
		t.Fatal(err)
	}
	// El certificado adicional genera solo el cargo de S/ 50 al cliente.
	if m, _ := s.GetMoney(f.ID, false); len(m.Charges) != 1 || m.Charges[0].Concept != "certificado_adicional" || m.Charges[0].Amount != 50 {
		t.Fatalf("cargo del certificado adicional: %+v", m.Charges)
	}
	fourth := third
	fourth.OrderNumber = "PD2026-004"
	if err := s.SaveCertificate(f.ID, 0, fourth, uid); err == nil || !strings.Contains(err.Error(), "no tiene certificados disponibles") {
		t.Errorf("paquete agotado: %v", err)
	}
	other := newFile(t, s, uid, "66660000")
	foreign := third
	foreign.OrderNumber, foreign.PackageID = "PD2026-009", soon.ID
	foreign.PartnerID = &ps[0].ID
	if err := s.SaveCertificate(other.ID, 0, foreign, uid); err == nil || !strings.Contains(err.Error(), "no pertenece") {
		t.Errorf("socio de otro expediente: %v", err)
	}

	fc, _ := s.FileCertificates(f.ID)
	if !fc.Enabled || len(fc.Certificates) != 3 || len(fc.Partners) != 2 {
		t.Fatalf("certificados del expediente: %+v", fc)
	}
	for _, p := range fc.Packages {
		if p.State == "vencido" || p.Remaining <= 0 {
			t.Errorf("el paquete %d no debería ofrecerse", p.Number)
		}
	}
	states := map[string]string{}
	for _, c := range fc.Certificates {
		states[c.OrderNumber] = c.State
	}
	if states["PD2026-001"] != "por_vencer" || states["PD2026-002"] != "pendiente" || states["PD2026-003"] != "vigente" {
		t.Fatalf("estados: %v", states)
	}
	if fc.Certificates[0].PartnerName != "Ana Pérez" || fc.Certificates[0].FileCode != f.Code || fc.Certificates[0].DaysLeft == nil || *fc.Certificates[0].DaysLeft != 4 {
		t.Errorf("fila: %+v", fc.Certificates[0])
	}

	al, _ := s.CertAlerts()
	if al.Expiring != 1 || al.Expired != 0 || al.Pending != 1 || al.PackagesExpiring != 1 {
		t.Fatalf("alertas: %+v", al)
	}
	// Vence si se corrige la validación a hace 20 días; al descargarlo deja de alertar.
	c1 := fc.Certificates[0]
	edit := IncorporationCertInput{PackageID: p1.ID, PartnerID: &ps[0].ID, OrderNumber: "PD2026-001", RequestedAt: day(25), Status: "ok", ValidatedAt: day(20)}
	edit.RequestedAt = day(21) // dentro de la vigencia del paquete 9 (compra hace 20 días): debe rechazarse
	if err := s.SaveCertificate(f.ID, c1.ID, edit, uid); err == nil {
		t.Error("solicitud anterior a la compra al editar")
	}
	edit.RequestedAt = day(20)
	if err := s.SaveCertificate(f.ID, c1.ID, edit, uid); err != nil {
		t.Fatal(err)
	}
	if al, _ = s.CertAlerts(); al.Expired != 1 || al.Expiring != 0 {
		t.Fatalf("vencido: %+v", al)
	}
	list, _ := s.ListCertificates(IncorporationCertParams{State: "vencido"})
	if list.Total != 1 || list.Rows[0].State != "vencido" || list.Rows[0].BusinessName == "" {
		t.Fatalf("lista de vencidos: %+v", list)
	}
	edit.Downloaded = true
	if err := s.SaveCertificate(f.ID, c1.ID, edit, uid); err != nil {
		t.Fatal(err)
	}
	if al, _ = s.CertAlerts(); al.Expired != 0 {
		t.Errorf("descargado no alerta: %+v", al)
	}
	// Anular libera el cupo y deja huella.
	if err := s.VoidCertificate(f.ID, c1.ID, "", uid); err == nil {
		t.Error("anular exige motivo")
	}
	if err := s.VoidCertificate(f.ID, c1.ID, "Duplicado del pedido anterior", uid); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCertificate(f.ID, c1.ID, edit, uid); err == nil {
		t.Error("un anulado no se edita")
	}
	if err := s.SaveCertificate(f.ID, 0, fourth, uid); err != nil {
		t.Errorf("el cupo liberado debe poder usarse: %v", err)
	}
	if l, _ := s.ListCertificates(IncorporationCertParams{PackageID: p1.ID}); l.Total != 3 {
		t.Errorf("sin anulados: %d", l.Total)
	}
	if l, _ := s.ListCertificates(IncorporationCertParams{State: "anulado"}); l.Total != 1 || l.Rows[0].VoidReason == "" {
		t.Errorf("anulados: %+v", l)
	}
	if l, _ := s.ListCertificates(IncorporationCertParams{Q: "PD2026-002"}); l.Total != 1 {
		t.Errorf("búsqueda por pedido: %d", l.Total)
	}
	if _, err := s.ListCertificates(IncorporationCertParams{State: "raro"}); err == nil {
		t.Error("estado inválido")
	}
	if pkgs, _ := s.ListCertPackages(1, 2); pkgs.Total != 4 || len(pkgs.Rows) != 2 || pkgs.Rows[0].Number != 10 || pkgs.TotalPages != 2 {
		t.Errorf("paquetes paginados: %+v", pkgs)
	}
	if _, err := s.SaveCertPackage(p1.ID, IncorporationCertPackageInput{StartedAt: day(20), Total: 2}, uid); err == nil || !strings.Contains(err.Error(), "no puede ser menor") {
		t.Errorf("total por debajo de lo usado: %v", err)
	}
	// Un expediente que no es SAC-S no usa certificados.
	database.DB.Model(&models.IncorporationFile{}).Where("id = ?", other.ID).Update("society_type", "SAC")
	if err := s.SaveCertificate(other.ID, 0, IncorporationCertInput{PackageID: soon.ID, RequestedAt: day(1), Status: "pendiente"}, uid); err == nil {
		t.Error("solo SAC-S")
	}
}

func TestIncorporationCompanyLookup(t *testing.T) {
	s, _ := setupIncorporationTest(t)
	co := rucTestCompany("20555666777", "C888")
	co.BusinessName = "Inversiones Sur S.A.C."
	if err := database.DB.Create(co).Error; err != nil {
		t.Fatal(err)
	}
	if r, _ := s.CompanyLookup("a"); len(r) != 0 {
		t.Error("menos de 2 letras no busca")
	}
	r, err := s.CompanyLookup("20555")
	if err != nil || len(r) != 1 || r[0].RUC != "20555666777" {
		t.Fatalf("por RUC: %+v %v", r, err)
	}
	if r, _ = s.CompanyLookup("inversiones"); len(r) != 1 || r[0].BusinessName == "" {
		t.Errorf("por razón social: %+v", r)
	}
}

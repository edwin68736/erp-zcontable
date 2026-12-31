package services

import (
	"os"
	"strings"
	"testing"

	"miappfiber/database"
	"miappfiber/models"
)

func partnerIn(name, doc string, pct, amount float64) IncorporationPartnerInput {
	return IncorporationPartnerInput{Name: name, Document: doc, SharePercent: pct, ContributionKind: "dinero", ContributionAmount: amount}
}

func TestIncorporationDocs_SociosYChecklist(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "55555555")
	if err := s.SavePartner(f.ID, 0, IncorporationPartnerInput{Name: ""}, uid); err == nil {
		t.Error("el socio necesita nombre")
	}
	if err := s.SavePartner(f.ID, 0, IncorporationPartnerInput{Name: "Ana", Document: "12"}, uid); err == nil {
		t.Error("documento muy corto")
	}
	if err := s.SavePartner(f.ID, 0, IncorporationPartnerInput{Name: "Ana", Document: "12345678", PropertyRegime: "gananciales"}, uid); err == nil {
		t.Error("el régimen solo aplica a casados")
	}
	if err := s.SavePartner(f.ID, 0, partnerIn("Ana Pérez", "12345678", 60, 3000), uid); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePartner(f.ID, 0, partnerIn("Luis Huaman", "87654321", 50, 2000), uid); err == nil || !strings.Contains(err.Error(), "100") {
		t.Errorf("los porcentajes no pueden pasar de 100: %v", err)
	}
	if err := s.SavePartner(f.ID, 0, partnerIn("Luis Huaman", "87654321", 40, 2000), uid); err != nil {
		t.Fatal(err)
	}
	ps, _ := s.ListPartners(f.ID)
	if len(ps) != 2 || ps[0].Sort != 1 || ps[1].Sort != 2 {
		t.Fatalf("socios: %+v", ps)
	}
	// Editar uno y retirar otro (no se borra).
	if err := s.SavePartner(f.ID, ps[0].ID, IncorporationPartnerInput{Name: "Ana Pérez", Document: "12345678", CivilStatus: "casado", PropertyRegime: "separacion", SpouseName: "Pedro", SharePercent: 60, ContributionAmount: 3000}, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.RemovePartner(f.ID, ps[1].ID, uid); err != nil {
		t.Fatal(err)
	}
	if ps, _ = s.ListPartners(f.ID); len(ps) != 1 || ps[0].SpouseName != "Pedro" || ps[0].ContributionKind != "dinero" {
		t.Fatalf("tras editar: %+v", ps)
	}
	var total int64
	database.DB.Model(&models.IncorporationPartner{}).Where("file_id = ?", f.ID).Count(&total)
	if total != 2 {
		t.Errorf("el socio retirado no se borra: %d", total)
	}

	// Checklist: 14 puntos sembrados; marcar y desmarcar deja huella.
	cl, _ := s.GetChecklist(f.ID)
	if len(cl) != 14 || cl[0].Key != "paso0" || cl[0].Checked {
		t.Fatalf("checklist: %d", len(cl))
	}
	if err := s.SetCheck(f.ID, "d4", true, "Aprobado por el gerente", uid); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCheck(f.ID, "zzz", true, "", uid); err == nil {
		t.Error("punto inexistente")
	}
	cl, _ = s.GetChecklist(f.ID)
	var d4 IncorporationChecklistDTO
	for _, c := range cl {
		if c.Key == "d4" {
			d4 = c
		}
	}
	if !d4.Checked || d4.CheckedBy != "Usuario C" || d4.Note == "" || d4.CheckedAt == nil {
		t.Fatalf("d4: %+v", d4)
	}
	if err := s.SetCheck(f.ID, "d4", false, "", uid); err != nil {
		t.Fatal(err)
	}
	if cl, _ = s.GetChecklist(f.ID); cl[4].Checked {
		t.Error("debía quedar desmarcado")
	}
	var audits int64
	database.DB.Model(&models.IncorporationAudit{}).Where("file_id = ? AND field IN ?", f.ID, []string{"partner", "checklist"}).Count(&audits)
	if audits < 6 {
		t.Errorf("faltan huellas en el historial: %d", audits)
	}
}

func TestIncorporationDocs_Adjuntos(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "66666666")
	if err := s.AddAttachment(f.ID, "ruc", "ficha.exe", []byte("x"), uid); err == nil {
		t.Error("formato no permitido")
	}
	if err := s.AddAttachment(f.ID, "cualquiera", "ficha.pdf", []byte("x"), uid); err == nil {
		t.Error("tipo no permitido")
	}
	if err := s.AddAttachment(f.ID, "ruc", "../../ficha RUC.pdf", []byte("%PDF-1.4"), uid); err != nil {
		t.Fatal(err)
	}
	as, _ := s.ListAttachments(f.ID)
	if len(as) != 1 || as[0].Name != "ficha RUC.pdf" || as[0].KindLabel != "Ficha RUC" || as[0].UploadedBy != "Usuario C" {
		t.Fatalf("adjuntos: %+v", as)
	}
	path, name, err := s.AttachmentFile(f.ID, as[0].ID)
	if err != nil || name != "ficha RUC.pdf" {
		t.Fatal(err, name)
	}
	if b, _ := os.ReadFile(path); string(b) != "%PDF-1.4" {
		t.Error("contenido distinto")
	}
	if strings.Contains(path, "..") && !strings.Contains(path, "incorporation") {
		t.Errorf("ruta fuera de la carpeta privada: %s", path)
	}
	// Un adjunto de otro expediente no se alcanza.
	g := newFile(t, s, uid, "77777777")
	if _, _, err := s.AttachmentFile(g.ID, as[0].ID); err == nil {
		t.Error("no debe poder bajar el adjunto de otro expediente")
	}
	if err := s.VoidAttachment(f.ID, as[0].ID, "", uid); err == nil {
		t.Error("retirar exige motivo")
	}
	if err := s.VoidAttachment(f.ID, as[0].ID, "Subido al expediente equivocado", uid); err != nil {
		t.Fatal(err)
	}
	if as, _ = s.ListAttachments(f.ID); as[0].VoidedAt == nil || as[0].VoidReason == "" {
		t.Error("queda tachado con su motivo")
	}
}

func TestIncorporationDocs_PlantillasYGeneracion(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "88888888")
	tpl := BuildSampleDocx([]string{
		"ACTO {{razon_social}} — capital {{capital}} ({{capital_letras}}) — {{tipo_sociedad}}",
		"Socio {{socio.numero}}: {{socio.nombre}} ({{socio.documento}}) {{socio.porcentaje}} % aporta {{socio.aporte}}",
		"{{objeto_social}}",
	})
	if _, err := s.GenerateDocument(f.ID, "acto_constitutivo", false, uid); err == nil || !strings.Contains(err.Error(), "No hay plantilla") {
		t.Errorf("sin plantilla: %v", err)
	}
	if _, err := s.UploadTemplate("acto_constitutivo", "", "", "plantilla.pdf", tpl, uid); err == nil {
		t.Error("solo .docx")
	}
	if _, err := s.UploadTemplate("acto_constitutivo", "", "", "x.docx", []byte("no es zip"), uid); err == nil {
		t.Error("archivo dañado")
	}
	warn, err := s.UploadTemplate("acto_constitutivo", "", "primera", "acto.docx", BuildSampleDocx([]string{"{{razon_social}} {{mal_escrita}}"}), uid)
	if err != nil || len(warn) != 1 || !strings.Contains(warn[0], "mal_escrita") {
		t.Fatalf("aviso de variable desconocida: %v %v", warn, err)
	}
	// Segunda versión: la vigente es la mayor; una específica de SACS gana sobre la general.
	if _, err := s.UploadTemplate("acto_constitutivo", "", "v2", "acto.docx", tpl, uid); err != nil {
		t.Fatal(err)
	}
	ts, _ := s.ListTemplates()
	if len(ts.Templates) != 1 || len(ts.Templates[0].Versions) != 2 || ts.Templates[0].Versions[0].Version != 2 {
		t.Fatalf("versiones: %+v", ts.Templates)
	}

	// Faltan datos: capital, objeto social, socios.
	_, err = s.GenerateDocument(f.ID, "acto_constitutivo", false, uid)
	pr, ok := err.(*IncorporationDocProblems)
	if !ok {
		t.Fatalf("debía pedir datos: %v", err)
	}
	joined := strings.Join(pr.Problems, " | ")
	for _, want := range []string{"Capital con símbolo", "Objeto social (texto)", "no tiene socios"} {
		if !strings.Contains(joined, want) {
			t.Errorf("falta aviso %q en %s", want, joined)
		}
	}
	// Datos completos pero porcentajes y aportes incoherentes.
	cur, _ := s.dtoByID(f.ID)
	cur, err = s.UpdateFile(f.ID, IncorporationUpdateInput{Version: cur.Version, Fields: map[string]interface{}{"capital": 5000.0, "corporate_purpose": "Venta de productos agrícolas."}}, uid)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.SavePartner(f.ID, 0, partnerIn("Ana Pérez", "12345678", 60, 3000), uid)
	_ = s.SavePartner(f.ID, 0, partnerIn("Luis Huaman", "87654321", 30, 1500), uid)
	_, err = s.GenerateDocument(f.ID, "acto_constitutivo", false, uid)
	pr, ok = err.(*IncorporationDocProblems)
	if !ok || len(pr.Problems) != 2 || !strings.Contains(strings.Join(pr.Problems, "|"), "suman 90.00 %") || !strings.Contains(strings.Join(pr.Problems, "|"), "no coinciden con el capital") {
		t.Fatalf("incoherencias: %v %v", ok, pr)
	}
	// Se corrige y sale completo.
	ps, _ := s.ListPartners(f.ID)
	_ = s.SavePartner(f.ID, ps[1].ID, partnerIn("Luis Huaman", "87654321", 40, 2000), uid)
	g, err := s.GenerateDocument(f.ID, "acto_constitutivo", false, uid)
	if err != nil {
		t.Fatal(err)
	}
	if g.Version != 2 || g.Forced {
		t.Errorf("generado: %+v", g)
	}
	path, name, err := s.GeneratedFile(f.ID, g.ID)
	if err != nil || !strings.HasPrefix(name, "Acto constitutivo / minuta - ZA-") {
		t.Fatal(err, name)
	}
	data, _ := os.ReadFile(path)
	x := docxPart(t, data, "word/document.xml")
	for _, want := range []string{"Agro Sur S.A.C.S.", "S/ 5,000.00", "CINCO MIL CON 00/100 SOLES", "SOCIEDAD ANÓNIMA CERRADA SIMPLIFICADA",
		"Socio 1: Ana Pérez (12345678) 60.00 % aporta S/ 3,000.00", "Socio 2: Luis Huaman (87654321) 40.00 % aporta S/ 2,000.00", "Venta de productos agrícolas."} {
		if !strings.Contains(x, want) {
			t.Errorf("falta %q en el documento: %s", want, x)
		}
	}
	if strings.Contains(x, "{{") {
		t.Error("no debe quedar ninguna variable sin llenar")
	}
	// Un objeto social de más de 1 000 palabras se rechaza al guardarlo.
	cur, _ = s.dtoByID(f.ID)
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: cur.Version, Fields: map[string]interface{}{"corporate_purpose": strings.Repeat("palabra ", 1001)}}, uid); err == nil {
		t.Error("más de 1 000 palabras")
	}
	// Generar con avisos pendientes solo si se fuerza, y queda anotado.
	_ = s.RemovePartner(f.ID, ps[1].ID, uid)
	if _, err := s.GenerateDocument(f.ID, "acto_constitutivo", false, uid); err == nil {
		t.Error("debía avisar")
	}
	if g, err = s.GenerateDocument(f.ID, "acto_constitutivo", true, uid); err != nil || !g.Forced {
		t.Fatalf("forzado: %v %+v", err, g)
	}
	if gs, _ := s.ListGenerated(f.ID); len(gs) != 2 || gs[0].Label != "Acto constitutivo / minuta" {
		t.Errorf("historial: %+v", gs)
	}
	d, _ := s.GetDocs(f.ID)
	var avail IncorporationAvailableDocDTO
	for _, a := range d.Available {
		if a.Key == "acto_constitutivo" {
			avail = a
		}
	}
	if !avail.Available || avail.Version != 2 || len(d.Partners) != 1 || d.PurposeWords != 4 {
		t.Errorf("paquete: %+v / %d socios / %d palabras", avail, len(d.Partners), d.PurposeWords)
	}
}

func TestIncorporationSunarp_ConsultasYPendientes(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "99999999")
	if err := s.AddSunarpQuery(f.ID, IncorporationSunarpInput{Result: "inscrito"}, uid); err == nil || !strings.Contains(err.Error(), "n.º de título") {
		t.Errorf("sin título no se consulta: %v", err)
	}
	if p, _ := s.SunarpPending(IncorporationSunarpPendingParams{}); p.Total != 0 {
		t.Fatal("sin título no hay nada por consultar")
	}
	cur, _ := s.dtoByID(f.ID)
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: cur.Version, Stages: map[string]string{"titulo": "2026-00012345"}}, uid); err != nil {
		t.Fatal(err)
	}
	g := newFile(t, s, uid, "10101010") // sin título: no aparece
	_ = g
	p, _ := s.SunarpPending(IncorporationSunarpPendingParams{})
	if p.Total != 1 || p.ToQueryNow != 1 || p.Rows[0].TitleNumber != "2026-00012345" || p.Rows[0].LastAt != nil {
		t.Fatalf("pendientes: %+v", p)
	}
	if err := s.AddSunarpQuery(f.ID, IncorporationSunarpInput{Result: "raro"}, uid); err == nil {
		t.Error("resultado fuera del catálogo")
	}
	if err := s.AddSunarpQuery(f.ID, IncorporationSunarpInput{Result: "observado", Note: "Falta firma", UpdateStage: true}, uid); err != nil {
		t.Fatal(err)
	}
	sd, _ := s.GetSunarp(f.ID)
	if !sd.Enabled || sd.Status != "OBSERVADO" || sd.Observations != 1 || len(sd.Queries) != 1 || sd.Queries[0].QueriedBy != "Usuario C" {
		t.Fatalf("sunarp: %+v", sd)
	}
	after, _ := s.dtoByID(f.ID)
	if after.Version != cur.Version+2 {
		t.Errorf("la etapa cambió dos veces (título y consulta), versión %d", after.Version)
	}
	p, _ = s.SunarpPending(IncorporationSunarpPendingParams{})
	if p.ToQueryNow != 0 || !p.Rows[0].QueriedToday || p.Rows[0].Status != "OBSERVADO" || p.Rows[0].Observations != 1 || p.Rows[0].LastResult != "Observado" {
		t.Fatalf("tras consultar: %+v", p.Rows[0])
	}
	if p, _ = s.SunarpPending(IncorporationSunarpPendingParams{OnlyToday: true}); p.Total != 0 {
		t.Error("ya se consultó hoy")
	}
	// Una consulta sin pedir cambio de etapa no la toca; inscrito la pasa a OK y el expediente sale de la lista.
	if err := s.AddSunarpQuery(f.ID, IncorporationSunarpInput{Result: "reingresado"}, uid); err != nil {
		t.Fatal(err)
	}
	if sd, _ = s.GetSunarp(f.ID); sd.Status != "OBSERVADO" || sd.Reentries != 1 {
		t.Errorf("sin actualizar etapa: %+v", sd)
	}
	if err := s.AddSunarpQuery(f.ID, IncorporationSunarpInput{Result: "inscrito", UpdateStage: true}, uid); err != nil {
		t.Fatal(err)
	}
	if sd, _ = s.GetSunarp(f.ID); sd.Status != "OK" {
		t.Errorf("inscrito: %+v", sd)
	}
	if p, _ = s.SunarpPending(IncorporationSunarpPendingParams{}); p.Total != 0 {
		t.Error("inscrito sale de la lista")
	}
}

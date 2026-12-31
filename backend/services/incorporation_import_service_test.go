package services

import (
	"strings"
	"testing"

	"miappfiber/database"
	"miappfiber/models"
)

func TestIncorporationPlans_ZS_ZI_ZL_QuedanHabilitados(t *testing.T) {
	setupIncorporationTest(t)
	for _, code := range []string{"ZS", "ZI", "ZL"} {
		var p models.IncorporationPlan
		if err := database.DB.Where("code = ?", code).First(&p).Error; err != nil || !p.Active {
			t.Fatalf("%s debía quedar activo: %v", code, err)
		}
		var n int64
		database.DB.Model(&models.IncorporationStageDef{}).Where("plan_id = ?", p.ID).Count(&n)
		if n < 12 {
			t.Errorf("%s tiene pocas etapas: %d", code, n)
		}
	}
	// Idempotente: no duplica etapas.
	if err := SeedIncorporationPlans(database.DB); err != nil {
		t.Fatal(err)
	}
	var zs models.IncorporationPlan
	database.DB.Where("code = ?", "ZS").First(&zs)
	var keys []string
	database.DB.Model(&models.IncorporationStageDef{}).Where("plan_id = ?", zs.ID).Pluck("`key`", &keys)
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] {
			t.Fatalf("etapa repetida %s", k)
		}
		seen[k] = true
	}
	for _, k := range []string{"titulo", "aprobado_rrpp", "ruc", "capital", "fecha_finalizacion", "contrato_contable"} {
		if !seen[k] {
			t.Errorf("ZS sin la etapa %s", k)
		}
	}
}

func TestIncorporationImport_CargaInicialDelCorte(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	cols, err := s.ImportColumns("ZS")
	if err != nil || len(cols) < 20 || cols[0].Key != "number" || cols[1].Key != "business_name" {
		t.Fatalf("columnas: %v %d", err, len(cols))
	}
	if _, err := s.ImportColumns("MF"); err == nil {
		t.Error("las modificaciones no usan la carga inicial")
	}
	col := func(key string) int {
		for i, c := range cols {
			if c.Key == key {
				return i
			}
		}
		t.Fatalf("sin columna %s", key)
		return -1
	}
	row := func(m map[string]string) []string {
		r := make([]string, len(cols))
		for k, v := range m {
			r[col(k)] = v
		}
		return r
	}
	good := row(map[string]string{"number": "ZS-2480", "business_name": "Panadería Los Andes S.A.C.", "opened_at": "15/12/2026", "province": "Camaná",
		"base_price": "450", "advance": "225", "advance_method": "yape", "reserva_nombre": "ok", "objeto_social": "EN PROCESO", "capital": "5,000", "doc_listo": "20/12/2026"})
	noNum := row(map[string]string{"business_name": "Ferretería Norte E.I.R.L.", "opened_at": "2026-12-20"})
	bad := row(map[string]string{"number": "2481", "business_name": "", "opened_at": "31/02/2026", "reserva_nombre": "QUIZAS", "fecha_finalizacion": "29/12/2026", "advance": "100"})
	empty := make([]string, len(cols))

	// Solo validar: marca los problemas y no crea nada.
	r, err := s.ImportFiles(IncorporationImportInput{PlanCode: "ZS", ResponsibleID: uid, ValidateOnly: true, Rows: [][]string{good, empty, noNum, bad}}, uid)
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 3 || r.Valid != 2 || r.Created != 0 || len(r.Rows[2].Errors) < 4 {
		t.Fatalf("validación: %+v", r)
	}
	if r.Rows[2].Line != 4 {
		t.Errorf("la fila vacía no cuenta pero sí ocupa la línea: %d", r.Rows[2].Line)
	}
	var n int64
	database.DB.Model(&models.IncorporationFile{}).Count(&n)
	if n != 0 {
		t.Fatalf("validar no crea: %d", n)
	}
	// Con una fila mala no se crea ninguna.
	if r, _ = s.ImportFiles(IncorporationImportInput{PlanCode: "ZS", ResponsibleID: uid, Rows: [][]string{good, bad}}, uid); r.Created != 0 {
		t.Fatalf("todo o nada: %+v", r)
	}

	r, err = s.ImportFiles(IncorporationImportInput{PlanCode: "ZS", ResponsibleID: uid, Rows: [][]string{good, noNum}}, uid)
	if err != nil || r.Created != 2 || r.Rows[0].Created != "ZS-2480" || r.Rows[1].Created != "ZS-2498" {
		t.Fatalf("carga: %v %+v", err, r)
	}
	d, _ := s.dtoByID(r.Rows[0].FileID)
	if d.Status != models.IncorporationStatusEnCurso || d.OpenedAt != "2026-12-15" || d.Province != "Camaná" || d.Capital == nil || *d.Capital != 5000 {
		t.Errorf("expediente cargado: %+v", d)
	}
	if d.Stages["reserva_nombre"] != "OK" || d.Stages["objeto_social"] != "EN PROCESO" || d.Stages["doc_listo"] != "2026-12-20" {
		t.Errorf("etapas: %+v", d.Stages)
	}
	if d.Money.Paid != 225 || d.Applicant.Name != incImportApplName {
		t.Errorf("adelanto o solicitante: %v %q", d.Money.Paid, d.Applicant.Name)
	}
	var imp int64
	database.DB.Model(&models.IncorporationAudit{}).Where("file_id = ? AND field = ?", d.ID, "import").Count(&imp)
	if imp != 1 {
		t.Errorf("el historial debe decir que es carga inicial: %d", imp)
	}
	// El correlativo siguiente respeta los números cargados.
	var zs models.IncorporationPlan
	database.DB.Where("code = ?", "ZS").First(&zs)
	if zs.NextNumber != 2499 {
		t.Errorf("siguiente número: %d", zs.NextNumber)
	}
	// Un número ya usado se rechaza al validar.
	r, _ = s.ImportFiles(IncorporationImportInput{PlanCode: "ZS", ResponsibleID: uid, ValidateOnly: true, Rows: [][]string{good}}, uid)
	if r.Valid != 0 || !strings.Contains(strings.Join(r.Rows[0].Errors, " "), "Ya existe") {
		t.Errorf("duplicado: %+v", r)
	}
	// Un número menor al siguiente no lo retrocede.
	low := row(map[string]string{"number": "100", "business_name": "Vieja S.A.C.", "opened_at": "01/10/2026"})
	if r, _ = s.ImportFiles(IncorporationImportInput{PlanCode: "ZS", ResponsibleID: uid, Rows: [][]string{low}}, uid); r.Created != 1 {
		t.Fatalf("número bajo: %+v", r)
	}
	database.DB.Where("code = ?", "ZS").First(&zs)
	if zs.NextNumber != 2499 {
		t.Errorf("el siguiente no debe retroceder: %d", zs.NextNumber)
	}
	if _, err := s.ImportFiles(IncorporationImportInput{PlanCode: "ZS", Rows: [][]string{good}}, uid); err == nil {
		t.Error("el responsable es obligatorio")
	}
}

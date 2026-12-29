package services

import (
	"strings"
	"testing"
	"time"

	"miappfiber/models"
)

func TestParseManagerBirth(t *testing.T) {
	today := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local)
	if d, err := parseManagerBirth("", today); err != nil || d != nil {
		t.Fatalf("vacío debe quitar la fecha: %v %v", d, err)
	}
	d, err := parseManagerBirth("1985-03-09", today)
	if err != nil || d == nil || formatManagerBirth(d) != "1985-03-09" {
		t.Fatalf("fecha válida: %v %v", d, err)
	}
	for _, bad := range []string{"09/03/1985", "1985-13-01", "1850-01-01", "2026-12-19", "abc"} {
		if _, err := parseManagerBirth(bad, today); err == nil {
			t.Errorf("%q debía rechazarse", bad)
		}
	}
	// Hoy mismo es válido (no es futura).
	if _, err := parseManagerBirth("2026-12-18", today); err != nil {
		t.Errorf("la fecha de hoy debe aceptarse: %v", err)
	}
}

// El gerente se guarda solo dentro del alcance de quien lo registra, y la lista de cumpleaños trae todas las empresas
// visibles (con o sin fecha), sin las inactivas ni eliminadas.
func TestManagerBirthday_GuardarYListar(t *testing.T) {
	db := setupCompanyRucTestDB(t)
	mk := func(code, status string) models.Company {
		co := models.Company{RUC: "20" + code + "1", BusinessName: "Empresa " + code, InternalCode: code,
			ClientType: models.CompanyClientTypeEstudio, Status: status}
		if err := db.Create(&co).Error; err != nil {
			t.Fatal(err)
		}
		return co
	}
	a, b, ina := mk("M001", "activo"), mk("M002", "activo"), mk("M003", "inactivo")
	svc := NewCompanyAccessCredentialService()

	name, birth, err := svc.UpdateManager(a.ID, "  Rosa Pérez  ", "1980-12-18", nil)
	if err != nil || name != "Rosa Pérez" || birth != "1980-12-18" {
		t.Fatalf("guardar: %q %q %v", name, birth, err)
	}
	// Fuera de alcance: la empresa b no está entre las permitidas.
	if _, _, err := svc.UpdateManager(b.ID, "X", "1990-01-01", []uint{a.ID}); err == nil || !strings.Contains(err.Error(), "alcance") {
		t.Fatalf("debía rechazar fuera de alcance, err=%v", err)
	}
	// Una empresa inactiva no se edita.
	if _, _, err := svc.UpdateManager(ina.ID, "X", "1990-01-01", nil); err == nil {
		t.Fatal("una empresa inactiva no debía poder editarse")
	}
	// Quitar la fecha.
	if _, birth, err := svc.UpdateManager(a.ID, "Rosa Pérez", "", nil); err != nil || birth != "" {
		t.Fatalf("quitar fecha: %q %v", birth, err)
	}
	if _, _, err := svc.UpdateManager(a.ID, "Rosa Pérez", "1980-12-18", nil); err != nil {
		t.Fatal(err)
	}

	res, err := NewAdminService().ListBirthdays(BirthdayListParams{Today: "2026-12-10"})
	if err != nil || len(res.Rows) != 2 || res.Total != 2 {
		t.Fatalf("la lista debía traer las 2 activas, trae %d (%v)", len(res.Rows), err)
	}
	byID := map[uint]AdminBirthdayRow{}
	for _, r := range res.Rows {
		byID[r.CompanyID] = r
	}
	if byID[a.ID].ManagerBirthDate != "1980-12-18" || byID[a.ID].ManagerName != "Rosa Pérez" {
		t.Errorf("empresa a: %+v", byID[a.ID])
	}
	if byID[b.ID].ManagerBirthDate != "" {
		t.Errorf("empresa b sin fecha: %+v", byID[b.ID])
	}
}

func TestAdminEvents_CRUDYValidacion(t *testing.T) {
	db := setupCompanyRucTestDB(t)
	if err := db.AutoMigrate(&models.AdminCalendarEvent{}); err != nil {
		t.Fatal(err)
	}
	svc := NewAdminService()
	if _, err := svc.CreateEvent(AdminEventInput{Title: " ", EventDate: "2026-12-20"}, 1); err == nil {
		t.Error("sin título debía fallar")
	}
	if _, err := svc.CreateEvent(AdminEventInput{Title: "X", EventDate: "2026-12-20", StartTime: "10:00", EndTime: "09:00"}, 1); err == nil {
		t.Error("fin antes del inicio debía fallar")
	}
	if _, err := svc.CreateEvent(AdminEventInput{Title: "X", EventDate: "2026-12-20", Color: "rosado"}, 1); err == nil {
		t.Error("color fuera de la paleta debía fallar")
	}
	ev, err := svc.CreateEvent(AdminEventInput{Title: "Reunión de socios", EventDate: "2026-12-20", StartTime: "10:00", EndTime: "11:30"}, 7)
	if err != nil || ev.Color != "green" || ev.EventDate != "2026-12-20" {
		t.Fatalf("crear: %+v %v", ev, err)
	}
	if _, err := svc.CreateEvent(AdminEventInput{Title: "Fuera de rango", EventDate: "2027-02-01"}, 7); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListEvents("2026-12-01", "2026-12-31")
	if err != nil || len(list) != 1 || list[0].Title != "Reunión de socios" {
		t.Fatalf("listar diciembre: %+v %v", list, err)
	}
	up, err := svc.UpdateEvent(ev.ID, AdminEventInput{Title: "Reunión movida", EventDate: "2026-12-22", Color: "blue"})
	if err != nil || up.EventDate != "2026-12-22" || up.Color != "blue" {
		t.Fatalf("editar: %+v %v", up, err)
	}
	if err := svc.DeleteEvent(ev.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteEvent(ev.ID); err == nil {
		t.Error("borrar dos veces debía fallar")
	}
	if _, err := svc.ListEvents("2026-12-31", "2026-12-01"); err == nil {
		t.Error("rango invertido debía fallar")
	}
}

// La lista de cumpleaños se filtra, busca, ordena por próximo cumpleaños y se pagina en el servidor.
func TestListBirthdays_FiltrosOrdenYPaginacion(t *testing.T) {
	db := setupCompanyRucTestDB(t)
	// Hoy = 2026-12-10. Días que faltan: Alfa=0 (hoy), Zeta=1, Beta=3, Gamma=20, Delta y Épsilon sin fecha.
	mk := func(code, name, birth string) {
		co := models.Company{RUC: "20" + code + "1", BusinessName: name, InternalCode: code,
			ClientType: models.CompanyClientTypeEstudio, Status: "activo", ManagerName: "Gerente " + name}
		if birth != "" {
			d, err := time.ParseInLocation("2006-01-02", birth, time.Local)
			if err != nil {
				t.Fatal(err)
			}
			co.ManagerBirthDate = &d
		}
		if err := db.Create(&co).Error; err != nil {
			t.Fatal(err)
		}
	}
	mk("P001", "Alfa", "1980-12-10")
	mk("P002", "Beta", "1990-12-13")
	mk("P003", "Gamma", "1975-12-30")
	mk("P004", "Delta", "")
	mk("P005", "Épsilon", "")
	mk("P006", "Zeta", "1992-12-11")
	svc := NewAdminService()
	list := func(p BirthdayListParams) *BirthdayListResult {
		p.Today = "2026-12-10"
		out, err := svc.ListBirthdays(p)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	names := func(r *BirthdayListResult) string {
		var n []string
		for _, x := range r.Rows {
			n = append(n, x.BusinessName)
		}
		return strings.Join(n, ",")
	}

	all := list(BirthdayListParams{PerPage: 100})
	if got := names(all); got != "Alfa,Zeta,Beta,Gamma,Delta,Épsilon" {
		t.Errorf("orden por próximo cumpleaños, sin fecha al final: %s", got)
	}
	if all.Counts != (BirthdayCounts{All: 6, Today: 1, Soon: 2, Missing: 2}) {
		t.Errorf("conteos: %+v", all.Counts)
	}

	// Paginación: 4 por página → 2 páginas; la página pasada del final se acota a la última.
	p1 := list(BirthdayListParams{PerPage: 4, Page: 1})
	p2 := list(BirthdayListParams{PerPage: 4, Page: 2})
	if p1.Total != 6 || p1.TotalPages != 2 || names(p1) != "Alfa,Zeta,Beta,Gamma" || names(p2) != "Delta,Épsilon" {
		t.Errorf("paginación: p1=%s p2=%s total=%d pages=%d", names(p1), names(p2), p1.Total, p1.TotalPages)
	}
	if far := list(BirthdayListParams{PerPage: 4, Page: 99}); far.Page != 2 || names(far) != "Delta,Épsilon" {
		t.Errorf("página fuera de rango: %d %s", far.Page, names(far))
	}

	// Filtros; las insignias no dependen del filtro ni de la búsqueda.
	cases := map[string]string{"today": "Alfa", "week": "Alfa,Zeta,Beta", "month": "Alfa,Zeta,Beta,Gamma", "missing": "Delta,Épsilon"}
	for f, want := range cases {
		if got := names(list(BirthdayListParams{Filter: f, PerPage: 100})); got != want {
			t.Errorf("filtro %s: %s, esperaba %s", f, got, want)
		}
	}
	byName := list(BirthdayListParams{Q: "gerente zeta", PerPage: 100})
	if names(byName) != "Zeta" || byName.Total != 1 || byName.Counts.All != 6 {
		t.Errorf("búsqueda por gerente: %s %+v", names(byName), byName.Counts)
	}
	// per_page se acota a 200 y los valores inválidos usan los de por defecto.
	if big := list(BirthdayListParams{PerPage: 5000, Page: -3}); big.PerPage != 200 || big.Page != 1 {
		t.Errorf("límites: %d %d", big.PerPage, big.Page)
	}
}

func TestBirthdayDaysUntil(t *testing.T) {
	today := time.Date(2027, 2, 27, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		birth string
		want  int
	}{
		{"1990-02-27", 0}, {"1990-02-28", 1}, {"1990-02-26", 364}, {"2000-02-29", 1}, {"", -1}, {"basura", -1},
	}
	for _, c := range cases {
		if got := birthdayDaysUntil(c.birth, today); got != c.want {
			t.Errorf("%q: %d, esperaba %d", c.birth, got, c.want)
		}
	}
}

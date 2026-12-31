package rbac

import "testing"

// TestAreas_todoPermisoTieneAreaValida: el catálogo completo está clasificado y cada permiso tiene una sola área.
func TestAreas_todoPermisoTieneAreaValida(t *testing.T) {
	seen := 0
	for _, d := range PermDefs() {
		if !IsArea(d.Area()) && d.Area() != AreaTodas {
			t.Errorf("permiso %s: área inválida %q", d.Code, d.Area())
		}
		seen++
	}
	total := 0
	for _, a := range AreaCodes() {
		total += len(CodesOfArea(a))
	}
	// Los permisos comunes (AreaTodas) no cuentan en ninguna área.
	total += len(commonCodes)
	if total != seen {
		t.Fatalf("las áreas no cubren el catálogo: %d de %d permisos", total, seen)
	}
}

// TestAreas_clasificacionInicial: clasificación del paso 1 (lo existente queda en Contabilidad, salvo lo propio de
// Administración y de Estudio).
func TestAreas_clasificacionInicial(t *testing.T) {
	cases := map[string]string{
		SupervisorsDeclarationsApprove: AreaContabilidad,
		CompaniesView:                  AreaContabilidad,
		FinanceCalendarView:            AreaContabilidad,
		SalesEmit:                      AreaContabilidad, // hoy compartido; el paso 2 crea la copia de Administración
		BooksManage:                    AreaAdministracion,
		AdminCalendarView:              AreaAdministracion,
		AdminBirthdaysView:             AreaAdministracion,
		UsersView:                      AreaEstudio,
		RBACRolesManage:                AreaEstudio,
		SettingsFirmUpdate:             AreaEstudio,
		SecurityEventsView:             AreaEstudio,
		AccessStudio:                   AreaContabilidad, // ver todas las empresas es de Contabilidad
		SettingsFirmBrandingView:       AreaTodas,        // lo necesita todo PDF: común a todas las áreas
	}
	for code, want := range cases {
		if got := AreaOf(code); got != want {
			t.Errorf("%s: área %q, esperada %q", code, got, want)
		}
	}
	if AreaOf("no.existe") != "" {
		t.Error("un código inexistente no tiene área")
	}
	// Administración: sus 7 permisos de siempre, los 13 propios de ventas y productos y los 4 de constitución de empresas.
	if n := len(CodesOfArea(AreaAdministracion)); n != 25 {
		t.Errorf("Administración tiene %d permisos, esperados 25", n)
	}
}

// TestRoles_cadaRolDeSistemaSoloLlevaSuArea: ningún rol de sistema lleva permisos de otra área; todos tienen su entrada.
func TestRoles_cadaRolDeSistemaSoloLlevaSuArea(t *testing.T) {
	for _, rc := range SystemRoleCodes() {
		area := RoleArea(rc)
		codes := RolePermissionCodes(rc)
		if rc == RoleSuperusuario {
			if area != AreaTodas || len(codes) != len(AllPermissionCodes) {
				t.Errorf("el Super usuario no tiene área y lo tiene todo (área %q, %d permisos)", area, len(codes))
			}
			continue
		}
		if !IsArea(area) {
			t.Errorf("rol %s: área inválida %q", rc, area)
		}
		has := map[string]bool{}
		for _, c := range codes {
			has[c] = true
			if !CanRoleHold(area, c) {
				t.Errorf("rol %s (%s) lleva el permiso %s de otra área (%s)", rc, area, c, AreaOf(c))
			}
		}
	}
}

// TestRoles_rolesNuevosDeAdministracionYEstudio: el contenido pedido por el usuario para cada rol.
func TestRoles_rolesNuevosDeAdministracionYEstudio(t *testing.T) {
	has := func(role, code string) bool {
		for _, c := range RolePermissionCodes(role) {
			if c == code {
				return true
			}
		}
		return false
	}
	if !has(RoleEmisorComprobantes, AdminSalesEmit) || has(RoleEmisorComprobantes, SalesEmit) || has(RoleEmisorComprobantes, AdminProductsDelete) {
		t.Error("el Emisor vende en Administración y nada más (ni el POS de Contabilidad ni borrar productos)")
	}
	if !has(RoleAdminEncargadoArchivos, BooksManage) || has(RoleAdminEncargadoArchivos, AdminSalesEmit) {
		t.Error("el Encargado de archivos gestiona libros y no vende")
	}
	if !has(RoleAdminAdministrador, AdminSalesAnnul) || !has(RoleAdminAdministrador, BooksCatalog) || has(RoleAdminAdministrador, UsersView) {
		t.Error("el Administrador de Administración tiene toda el área y nada de Estudio")
	}
	if !has(RoleAdminGerencia, AdminSalesHistoryAll) || has(RoleAdminGerencia, AdminProductsUpdate) || has(RoleAdminGerencia, AdminSalesEmit) {
		t.Error("Gerencia de Administración ve ventas y catálogos sin editarlos ni vender")
	}
	if !has(RoleEstudioAdministrador, UsersView) || !has(RoleEstudioAdministrador, RBACRolesManage) || has(RoleEstudioAdministrador, BooksView) {
		t.Error("el Administrador del estudio gestiona usuarios y roles, sin permisos de otras áreas")
	}
	if !has(RoleEstudioFacturacion, FiscalSeriesManage) || !has(RoleEstudioFacturacion, SeriesAdministracionManage) || has(RoleEstudioFacturacion, UsersView) {
		t.Error("Facturación del estudio configura series y facturación electrónica, sin usuarios")
	}
}

// Todo rol que imprime PDF (comprobantes, etiquetas, reportes) necesita el membrete del estudio, que es común a las áreas.
func TestRoles_quienImprimeTieneElMembrete(t *testing.T) {
	for _, rc := range []string{RoleAsistente, RoleAnalista, RoleEmisorComprobantes, RoleAdminEncargadoArchivos, RoleAdminAdministrador, RoleAdminGerencia, RoleAdministrador, RoleSupervisor, RoleContador, RoleGerencia} {
		found := false
		for _, c := range RolePermissionCodes(rc) {
			found = found || c == SettingsFirmBrandingView
		}
		if !found {
			t.Errorf("el rol %s debía poder ver el membrete del estudio", rc)
		}
	}
}

// Constitución de empresas: el asistente edita pero no anula ni reabre; el supervisor sí y administra notarías; Contabilidad no entra.
func TestRoles_constitucionDeEmpresas(t *testing.T) {
	has := func(role, code string) bool {
		for _, c := range RolePermissionCodes(role) {
			if c == code {
				return true
			}
		}
		return false
	}
	if !has(RoleAdminConstitucion, IncorporationView) || !has(RoleAdminConstitucion, IncorporationManage) {
		t.Error("el asistente de constitución debe ver y editar expedientes")
	}
	if has(RoleAdminConstitucion, IncorporationSupervise) || has(RoleAdminConstitucion, IncorporationCatalog) {
		t.Error("el asistente de constitución no anula, reabre ni administra notarías")
	}
	if !has(RoleAdminSupervisorConst, IncorporationSupervise) || !has(RoleAdminSupervisorConst, IncorporationCatalog) {
		t.Error("el supervisor de constitución anula, reabre y administra notarías")
	}
	if has(RoleAdminConstitucion, IncorporationFinance) || !has(RoleAdminSupervisorConst, IncorporationFinance) || !has(RoleAdminGerencia, IncorporationFinance) {
		t.Error("los márgenes y el tarifario son del supervisor y la gerencia, no del asistente")
	}
	if !has(RoleAdminAdministrador, IncorporationManage) || !has(RoleAdminGerencia, IncorporationView) || has(RoleAdminGerencia, IncorporationManage) {
		t.Error("el administrador de Administración edita; la gerencia solo ve")
	}
	for _, rc := range []string{RoleAdministrador, RoleSupervisor, RoleContador, RoleAsistente, RoleGerencia} {
		if has(rc, IncorporationView) {
			t.Errorf("el rol de Contabilidad %s no debe ver constitución de empresas", rc)
		}
	}
}

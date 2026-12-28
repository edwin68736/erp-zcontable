package database

import (
	"testing"

	"gorm.io/gorm"

	"miappfiber/models"
	"miappfiber/rbac"
)

// TestAreas_matrizCanonica: cada rol de sistema tiene exactamente los permisos de su área (más los comunes y su entrada);
// el Super usuario, todo.
func TestAreas_matrizCanonica(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC: %v", err)
	}
	for _, r := range rbac.SystemRoleCodes() {
		got := roleCodes(t, db, r)
		want := rbac.RolePermissionCodes(r)
		if len(got) != len(want) {
			t.Errorf("rol %s: %d permisos en la base, %d esperados", r, len(got), len(want))
		}
		for _, c := range want {
			if _, ok := got[c]; !ok {
				t.Errorf("rol %s: falta %s", r, c)
			}
		}
		var role models.Role
		db.Where("code = ?", r).First(&role)
		if role.Area != rbac.RoleArea(r) {
			t.Errorf("rol %s: área %q, esperada %q", r, role.Area, rbac.RoleArea(r))
		}
	}
	// La entrada a un área se deriva de los roles: no queda ningún permiso de entrada en la base.
	var legacy int64
	db.Model(&models.Permission{}).Where("code IN ?", rbac.LegacyAccessCodes()).Count(&legacy)
	if legacy != 0 {
		t.Errorf("quedaron %d permisos de entrada a un área en la base", legacy)
	}
}

// legacyPerm crea (si falta) uno de los antiguos permisos de entrada a un área, para simular una base de antes del paso 6.
func legacyPerm(t *testing.T, db *gorm.DB, code string) models.Permission {
	t.Helper()
	var p models.Permission
	if err := db.Where("code = ?", code).First(&p).Error; err == nil {
		return p
	}
	var m models.Module
	if err := db.First(&m).Error; err != nil {
		t.Fatalf("sin módulos: %v", err)
	}
	p = models.Permission{ModuleID: m.ID, Code: code, Action: "legacy", Name: code, Area: rbac.AreaEstudio}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("permiso %s: %v", code, err)
	}
	return p
}

// TestAreas_estudioEsAreaPropia: «Estudio» (ajustes generales) es un área independiente: solo la tienen el Super usuario
// y el Administrador por defecto; Supervisor, Contador, Gerencia, Asistente, Analista y Emisor no entran. En una
// instalación existente la reciben una sola vez quienes ya usaban esos ajustes (también los roles propios).
// TestAreas_permisosGuardanSuArea: la siembra guarda el área de cada permiso (clasificación del paso 1).
func TestAreas_permisosGuardanSuArea(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC: %v", err)
	}
	want := map[string]string{
		rbac.SupervisorsDeclarationsApprove: rbac.AreaContabilidad,
		rbac.BooksManage:                    rbac.AreaAdministracion,
		rbac.UsersView:                      rbac.AreaEstudio,
	}
	for code, area := range want {
		var p models.Permission
		if err := db.Where("code = ?", code).First(&p).Error; err != nil {
			t.Fatalf("permiso %s: %v", code, err)
		}
		if p.Area != area {
			t.Errorf("permiso %s: área %q, esperada %q", code, p.Area, area)
		}
	}
	var sinArea int64
	db.Model(&models.Permission{}).Where("area = '' OR area IS NULL").Count(&sinArea)
	if sinArea != 0 {
		t.Errorf("%d permisos sin área", sinArea)
	}
}

func TestAreas_estudioEsAreaPropia(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC: %v", err)
	}
	want := map[string]string{rbac.RoleSuperusuario: rbac.AreaTodas, rbac.RoleEstudioAdministrador: rbac.AreaEstudio, rbac.RoleEstudioFacturacion: rbac.AreaEstudio}
	for _, r := range rbac.SystemRoleCodes() {
		var role models.Role
		db.Where("code = ?", r).First(&role)
		if w, ok := want[r]; ok && role.Area != w {
			t.Errorf("rol %s: área %q, esperada %q", r, role.Area, w)
		}
		if _, ok := want[r]; !ok && role.Area == rbac.AreaEstudio {
			t.Errorf("rol %s no debía ser del área Estudio", r)
		}
	}
}

// TestAreas_permisosDeAdministracion: calendario y cumpleaños de Administración los tienen el Administrador de Administración y
// el Super usuario (Gerencia de Administración solo los ve); registrar el gerente lo hace quien opera los controles de
// Contabilidad (Asistente, Analista, Supervisores), no el Emisor.
func TestAreas_permisosDeAdministracion(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC: %v", err)
	}
	for _, r := range rbac.SystemRoleCodes() {
		codes := roleCodes(t, db, r)
		want := r == rbac.RoleSuperusuario || r == rbac.RoleAdminAdministrador
		for _, c := range []string{rbac.AdminCalendarManage} {
			if _, ok := codes[c]; ok != want {
				t.Errorf("rol %s: %s=%v, esperado %v", r, c, ok, want)
			}
		}
	}
	has := func(role string) bool { _, ok := roleCodes(t, db, role)[rbac.CompaniesManagerUpdate]; return ok }
	if !has(rbac.RoleAsistente) || !has(rbac.RoleAdministrador) || !has(rbac.RoleSupervisor) {
		t.Error("Asistente, Administrador y Supervisor deben poder registrar el gerente")
	}
	if !has(rbac.RoleAnalista) || has(rbac.RoleEmisorComprobantes) {
		t.Error("el Analista (opera los controles) puede registrar el gerente; el Emisor no")
	}
}

// En una instalación existente, quien ya operaba Asistente/Supervisores recibe «registrar gerente» una sola vez y el
// Administrador recibe calendario y cumpleaños; si se quitan después, no vuelven.
func TestAreas_repartoAdministracionUnaVez(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 1: %v", err)
	}
	codes := []string{rbac.CompaniesManagerUpdate, rbac.AdminCalendarView, rbac.AdminCalendarManage, rbac.AdminBirthdaysView}
	var ids []uint
	for _, c := range codes {
		var p models.Permission
		db.Where("code = ?", c).First(&p)
		ids = append(ids, p.ID)
	}
	db.Where("permission_id IN ?", ids).Delete(&models.RolePermission{})
	db.Where("name LIKE ? OR name = ?", "rbac_admin_area_%", "rbac_companies_manager_update_v1").Delete(&models.SchemaMigration{})
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 2: %v", err)
	}
	has := func(role, code string) bool { _, ok := roleCodes(t, db, role)[code]; return ok }
	if !has(rbac.RoleAdministrador, rbac.AdminBirthdaysView) || !has(rbac.RoleAdministrador, rbac.AdminCalendarManage) {
		t.Fatal("el Administrador debía recibir calendario y cumpleaños")
	}
	if has(rbac.RoleContador, rbac.AdminBirthdaysView) {
		t.Fatal("el Contador no debía recibir cumpleaños")
	}
	if !has(rbac.RoleAsistente, rbac.CompaniesManagerUpdate) {
		t.Fatal("el Asistente debía recibir registrar gerente")
	}
	var asistente models.Role
	db.Where("code = ?", rbac.RoleAsistente).First(&asistente)
	db.Where("role_id = ? AND permission_id = ?", asistente.ID, ids[0]).Delete(&models.RolePermission{})
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 3: %v", err)
	}
	if has(rbac.RoleAsistente, rbac.CompaniesManagerUpdate) {
		t.Fatal("el permiso quitado por el administrador se volvió a poner solo")
	}
}

// Archivos contables (libros): solo los roles de Administración que los gestionan (Super usuario, Administrador de
// Administración y Encargado de archivos; Gerencia de Administración solo los ve); Contabilidad no entrega libros.
func TestBooks_soloAdministracion(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC: %v", err)
	}
	manage := map[string]bool{rbac.RoleSuperusuario: true, rbac.RoleAdminAdministrador: true, rbac.RoleAdminEncargadoArchivos: true}
	for _, r := range rbac.SystemRoleCodes() {
		have := roleCodes(t, db, r)
		for _, c := range []string{rbac.BooksManage, rbac.BooksLoan, rbac.BooksCatalog} {
			if _, ok := have[c]; ok != manage[r] {
				t.Errorf("rol %s, permiso %s: lo tiene=%v, esperado %v", r, c, ok, manage[r])
			}
		}
	}
	if _, ok := roleCodes(t, db, rbac.RoleAdminGerencia)[rbac.BooksView]; !ok {
		t.Error("Gerencia de Administración debe poder ver los libros")
	}
}

// TestAreas_renombradoYPermisosPropiosDeAdministracion simula una base anterior a la separación (códigos sin área y sin
// los permisos propios de Administración) y comprueba el paso 2: los códigos se renombran SIN perder los vínculos con los
// roles, y quien podía vender (o administrar productos, anular, ver series) y entraba a Administración recibe la copia
// propia; quien no entraba a Administración, no.
func TestAreas_renombradoYPermisosPropiosDeAdministracion(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 1: %v", err)
	}
	id := func(code string) uint {
		var p models.Permission
		if err := db.Where("code = ?", code).First(&p).Error; err != nil {
			t.Fatalf("permiso %s: %v", code, err)
		}
		return p.ID
	}
	vender, accAdm := id(rbac.SalesEmit), legacyPerm(t, db, rbac.LegacyAccessAdministration).ID
	productos := id(rbac.ProductsView)

	// Base «vieja»: códigos anteriores, sin las copias de Administración ni las marcas.
	for old, nw := range rbac.LegacyCodes() {
		db.Model(&models.Permission{}).Where("code = ?", nw).Update("code", old)
	}
	own := []string{rbac.AdminSalesEmit, rbac.AdminSalesHistory, rbac.AdminSalesHistoryAll, rbac.AdminSalesCatalogPick, rbac.AdminSalesCompaniesPick,
		rbac.AdminSalesLinePriceEdit, rbac.AdminSalesAnnul, rbac.AdminProductsView, rbac.AdminProductsCreate,
		rbac.AdminProductsUpdate, rbac.AdminProductsDelete, rbac.AdminProductCategoriesView, rbac.AdminProductCategoriesCreate,
		rbac.SeriesAdministracionView, rbac.SeriesAdministracionManage}
	var ownPerms []models.Permission
	db.Where("code IN ?", own).Find(&ownPerms)
	for _, p := range ownPerms {
		db.Where("permission_id = ?", p.ID).Delete(&models.RolePermission{})
		db.Delete(&models.Permission{}, p.ID)
	}
	db.Where("name IN ?", []string{"rbac_codes_area_prefix_v1", "rbac_admin_own_permissions_v1"}).Delete(&models.SchemaMigration{})

	vendedor := models.Role{Code: "vendedor", Name: "Vendedor", IsSystem: false}
	db.Create(&vendedor)
	db.Create(&models.RolePermission{RoleID: vendedor.ID, PermissionID: vender})
	db.Create(&models.RolePermission{RoleID: vendedor.ID, PermissionID: accAdm})
	soloConta := models.Role{Code: "solo_conta", Name: "Solo Contabilidad", IsSystem: false}
	db.Create(&soloConta)
	db.Create(&models.RolePermission{RoleID: soloConta.ID, PermissionID: vender})
	db.Create(&models.RolePermission{RoleID: soloConta.ID, PermissionID: productos})
	soloAdm := models.Role{Code: "solo_adm", Name: "Solo Administración", IsSystem: false}
	db.Create(&soloAdm)
	db.Create(&models.RolePermission{RoleID: soloAdm.ID, PermissionID: accAdm})

	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 2: %v", err)
	}

	// 1) Mismo id de permiso, código nuevo: los roles no perdieron nada.
	if got := id(rbac.SalesEmit); got != vender {
		t.Fatalf("el permiso de venta cambió de id (%d → %d): se perdieron vínculos", vender, got)
	}
	var old int64
	db.Model(&models.Permission{}).Where("code IN ?", []string{"sales.emit", "access.administration", "fiscal.series_view"}).Count(&old)
	if old != 0 {
		t.Fatalf("quedaron %d permisos con código antiguo", old)
	}
	has := func(role, code string) bool { _, ok := roleCodes(t, db, role)[code]; return ok }
	if !has("vendedor", rbac.SalesEmit) || !has("solo_conta", rbac.SalesEmit) || !has("solo_conta", rbac.ProductsView) {
		t.Fatal("los roles perdieron sus permisos al renombrar")
	}
	// 2) Copias propias de Administración solo para quien ya tenía el original Y entraba a Administración.
	if !has("vendedor", rbac.AdminSalesEmit) {
		t.Fatal("el vendedor que entraba a Administración debía recibir su copia propia de venta")
	}
	if has("solo_conta", rbac.AdminSalesEmit) || has("solo_conta", rbac.AdminProductsView) {
		t.Fatal("quien no entraba a Administración no debía recibir permisos propios de Administración")
	}
	if has("solo_adm", rbac.AdminSalesEmit) {
		t.Fatal("quien no tenía el permiso original no debía recibir la copia")
	}
	// 3) Una sola vez: si el administrador quita la copia, no vuelve.
	var cp models.Permission
	db.Where("code = ?", rbac.AdminSalesEmit).First(&cp)
	db.Where("role_id = ? AND permission_id = ?", vendedor.ID, cp.ID).Delete(&models.RolePermission{})
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 3: %v", err)
	}
	if has("vendedor", rbac.AdminSalesEmit) {
		t.Fatal("la copia quitada por el administrador se volvió a poner sola")
	}
}

// TestRolesByArea_separaLosRolesQueMezclabanAreas: un rol que mezclaba permisos de varias áreas queda en su área y lo que
// usaba de las otras pasa a un rol de esa área, asignado a los mismos usuarios (nadie pierde acceso); lo que llevaba de un
// área a la que no entraba se quita; el Administrador usa los roles de sistema de cada área; una sola vez.
func TestRolesByArea_separaLosRolesQueMezclabanAreas(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 1: %v", err)
	}
	perm := func(code string) models.Permission {
		if rbac.IsLegacyAccessCode(code) {
			return legacyPerm(t, db, code)
		}
		var p models.Permission
		if err := db.Where("code = ?", code).First(&p).Error; err != nil {
			t.Fatalf("permiso %s: %v", code, err)
		}
		return p
	}
	give := func(roleID uint, codes ...string) {
		for _, c := range codes {
			db.Create(&models.RolePermission{RoleID: roleID, PermissionID: perm(c).ID})
		}
	}
	role := func(code string) models.Role {
		var r models.Role
		if err := db.Where("code = ?", code).First(&r).Error; err != nil {
			t.Fatalf("rol %s: %v", code, err)
		}
		return r
	}
	newUser := func(name string, roleIDs ...uint) uint {
		u := models.User{Name: name, Username: name, Active: true}
		db.Create(&u)
		for _, id := range roleIDs {
			db.Create(&models.UserRole{UserID: u.ID, RoleID: id})
		}
		return u.ID
	}
	userRoles := func(uid uint) map[string]bool {
		var codes []string
		db.Table("roles r").Joins("JOIN user_roles ur ON ur.role_id = r.id").Where("ur.user_id = ?", uid).Pluck("r.code", &codes)
		out := map[string]bool{}
		for _, c := range codes {
			out[c] = true
		}
		return out
	}

	// Estado «anterior»: roles mezclados y sin la marca de la migración.
	adm := role(rbac.RoleAdministrador)
	give(adm.ID, rbac.AdminSalesEmit, rbac.BooksManage, rbac.UsersView, rbac.LegacyAccessAdministration, rbac.LegacyAccessStudioArea)
	emisor := role(rbac.RoleEmisorComprobantes)
	give(emisor.ID, rbac.SalesEmit)
	mixto := models.Role{Code: "mixto", Name: "Mixto", Area: rbac.AreaContabilidad}
	db.Create(&mixto)
	give(mixto.ID, rbac.CompaniesView, rbac.LegacyAccessAccounting, rbac.LegacyAccessAdministration, rbac.AdminSalesEmit, rbac.AdminProductsView, rbac.UsersView)
	soloAdm := models.Role{Code: "solo_adm", Name: "Solo Administración", Area: rbac.AreaContabilidad}
	db.Create(&soloAdm)
	give(soloAdm.ID, rbac.AdminSalesEmit, rbac.LegacyAccessAdministration)
	uAdm := newUser("ana", adm.ID)
	uMixto := newUser("beto", mixto.ID)
	uEmisor := newUser("carla", emisor.ID)
	uSolo := newUser("dino", soloAdm.ID)
	db.Where("name = ?", "rbac_roles_by_area_v1").Delete(&models.SchemaMigration{})

	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 2: %v", err)
	}
	has := func(roleCode, code string) bool { _, ok := roleCodes(t, db, roleCode)[code]; return ok }
	area := func(code string) string { return role(code).Area }

	// Cada rol queda en su área y solo con permisos de su área.
	if area("mixto") != rbac.AreaContabilidad || !has("mixto", rbac.CompaniesView) {
		t.Error("el rol mixto debía quedar en Contabilidad con lo suyo")
	}
	if has("mixto", rbac.AdminSalesEmit) || has("mixto", rbac.UsersView) {
		t.Error("el rol mixto no debía conservar permisos de otras áreas")
	}
	if area("solo_adm") != rbac.AreaAdministracion || !has("solo_adm", rbac.AdminSalesEmit) {
		t.Error("un rol que solo entraba a Administración debía quedar en Administración")
	}
	if has(rbac.RoleEmisorComprobantes, rbac.SalesEmit) || !has(rbac.RoleEmisorComprobantes, rbac.AdminSalesEmit) {
		t.Error("el Emisor es de Administración: no conserva el punto de venta de Contabilidad")
	}
	if has(rbac.RoleAdministrador, rbac.BooksManage) || has(rbac.RoleAdministrador, rbac.UsersView) {
		t.Error("el Administrador (Contabilidad) no debía conservar permisos de otras áreas")
	}

	// Lo que usaba pasa a un rol de su área, para los mismos usuarios.
	rolesBeto := userRoles(uMixto)
	var split models.Role
	for code := range rolesBeto {
		if code != "mixto" {
			split = role(code)
		}
	}
	if split.ID == 0 || split.Area != rbac.AreaAdministracion || split.IsSystem {
		t.Fatalf("beto debía recibir un rol propio de Administración, tiene %v", rolesBeto)
	}
	if !has(split.Code, rbac.AdminSalesEmit) || !has(split.Code, rbac.AdminProductsView) || has(split.Code, rbac.UsersView) {
		t.Error("el rol nuevo debía llevar lo que mixto usaba en Administración (y no lo de Estudio, al que no entraba)")
	}
	if r := userRoles(uAdm); !r[rbac.RoleAdministrador] || !r[rbac.RoleAdminAdministrador] || !r[rbac.RoleEstudioAdministrador] || len(r) != 3 {
		t.Errorf("el Administrador debía quedar con los roles de sistema de las tres áreas, tiene %v", r)
	}
	if r := userRoles(uEmisor); len(r) != 1 || !r[rbac.RoleEmisorComprobantes] {
		t.Errorf("el Emisor conserva solo su rol, tiene %v", r)
	}
	if r := userRoles(uSolo); len(r) != 1 {
		t.Errorf("un rol de una sola área no genera roles nuevos, tiene %v", r)
	}

	// Una sola vez: no se duplican roles al volver a sembrar.
	var before int64
	db.Model(&models.Role{}).Count(&before)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 3: %v", err)
	}
	var after int64
	db.Model(&models.Role{}).Count(&after)
	if before != after {
		t.Errorf("volver a sembrar creó roles: %d → %d", before, after)
	}
}

// Un Emisor de Comprobantes de una base anterior (sin usuarios) pierde los permisos de venta de Contabilidad; debe quedar con
// los de Administración, una sola vez (lo que el administrador quite después no se repone).
func TestRoles_emisorRecuperaSusPermisosDeAdministracion(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 1: %v", err)
	}
	var emisor models.Role
	db.Where("code = ?", rbac.RoleEmisorComprobantes).First(&emisor)
	db.Where("role_id = ?", emisor.ID).Delete(&models.RolePermission{})
	var viejo models.Permission
	db.Where("code = ?", rbac.SalesEmit).First(&viejo)
	db.Create(&models.RolePermission{RoleID: emisor.ID, PermissionID: viejo.ID})
	db.Where("name = ?", "rbac_emisor_admin_permissions_v1").Delete(&models.SchemaMigration{})
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 2: %v", err)
	}
	codes := roleCodes(t, db, rbac.RoleEmisorComprobantes)
	if _, ok := codes[rbac.AdminSalesEmit]; !ok {
		t.Fatalf("el Emisor debía recuperar emitir en Administración: %v", codes)
	}
	var perm models.Permission
	db.Where("code = ?", rbac.AdminSalesEmit).First(&perm)
	db.Where("role_id = ? AND permission_id = ?", emisor.ID, perm.ID).Delete(&models.RolePermission{})
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 3: %v", err)
	}
	if _, ok := roleCodes(t, db, rbac.RoleEmisorComprobantes)[rbac.AdminSalesEmit]; ok {
		t.Fatal("el permiso quitado por el administrador se repuso solo")
	}
}

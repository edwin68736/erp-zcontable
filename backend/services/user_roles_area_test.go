package services

import (
	"strings"
	"testing"

	"miappfiber/database"
	"miappfiber/models"
	"miappfiber/rbac"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// Un usuario tiene a lo sumo un rol por área; el Super usuario va solo; se pide al menos un rol.
func TestRolesForUser_unRolPorArea(t *testing.T) {
	db := setupRolesAreaTestDB(t)
	mk := func(code, name, area string) uint {
		r := models.Role{Code: code, Name: name, Area: area}
		db.Create(&r)
		return r.ID
	}
	conta1 := mk("conta1", "Asistente", rbac.AreaContabilidad)
	conta2 := mk("conta2", "Contador", rbac.AreaContabilidad)
	adm := mk("adm1", "Emisor", rbac.AreaAdministracion)
	est := mk("est1", "Facturación", rbac.AreaEstudio)
	super := mk("super", "Super usuario", rbac.AreaTodas)

	if roles, err := rolesForUser(db, []uint{conta1, adm, est}); err != nil || len(roles) != 3 {
		t.Fatalf("un rol por área debía aceptarse: %v (%d)", err, len(roles))
	}
	if _, err := rolesForUser(db, []uint{conta1, conta2}); err == nil || !strings.Contains(err.Error(), "un rol por área") {
		t.Fatalf("dos roles de la misma área debían rechazarse: %v", err)
	}
	if _, err := rolesForUser(db, []uint{super, adm}); err == nil {
		t.Fatal("el Super usuario no se combina con otros roles")
	}
	if roles, err := rolesForUser(db, []uint{super}); err != nil || len(roles) != 1 {
		t.Fatalf("el Super usuario solo: %v", err)
	}
	if _, err := rolesForUser(db, nil); err == nil {
		t.Fatal("sin roles debía pedir al menos uno")
	}
	if _, err := rolesForUser(db, []uint{9999}); err == nil {
		t.Fatal("un rol inexistente debía rechazarse")
	}
	if roles, err := rolesForUser(db, []uint{conta1, conta1}); err != nil || len(roles) != 1 {
		t.Fatalf("el mismo rol repetido cuenta una vez: %v", err)
	}
}

func setupRolesAreaTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.Role{}, &models.Permission{}, &models.RolePermission{}, &models.UserRole{}, &models.User{}, &models.Module{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	database.DB = db
	return db
}

// Un rol de un área solo acepta permisos de su área; el catálogo se filtra por área.
func TestRoleService_permisosSoloDeSuArea(t *testing.T) {
	db := setupRolesAreaTestDB(t)
	mod := models.Module{Code: "m", Name: "M", Active: true}
	db.Create(&mod)
	mkPerm := func(code string) models.Permission {
		p := models.Permission{Code: code, Name: code, ModuleID: mod.ID, Action: "x", Area: rbac.AreaOf(code)}
		db.Create(&p)
		return p
	}
	venta := mkPerm(rbac.AdminSalesEmit)
	empresas := mkPerm(rbac.CompaniesView)

	svc := NewRoleService()
	role, err := svc.CreateRole("", "Cajero", "", rbac.AreaAdministracion)
	if err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	if _, err := svc.CreateRole("", "Sin área", "", ""); err == nil {
		t.Fatal("crear un rol sin área debía rechazarse")
	}
	got, _ := svc.GetByID(role.ID)
	if len(got.Permissions) != 0 {
		t.Fatalf("el rol nuevo nace sin permisos: %+v", got.Permissions)
	}
	// Permiso de otra área: rechazado.
	if err := svc.ReplaceRolePermissions(role.ID, []uint{venta.ID, empresas.ID}); err == nil || !strings.Contains(err.Error(), "otra área") {
		t.Fatalf("un permiso de Contabilidad en un rol de Administración debía rechazarse: %v", err)
	}
	// Permiso propio: aceptado.
	if err := svc.ReplaceRolePermissions(role.ID, []uint{venta.ID}); err != nil {
		t.Fatalf("ReplaceRolePermissions: %v", err)
	}
	got, _ = svc.GetByID(role.ID)
	codes := map[string]bool{}
	for _, p := range got.Permissions {
		codes[p.Code] = true
	}
	if !codes[rbac.AdminSalesEmit] || len(codes) != 1 {
		t.Fatalf("el rol debía quedar solo con la venta: %v", codes)
	}
	// Catálogo por área: sin los permisos de otras áreas.
	mods, _ := svc.CatalogModules(rbac.AreaAdministracion)
	var seen []string
	for _, m := range mods {
		for _, p := range m.Permissions {
			seen = append(seen, p.Code)
		}
	}
	if len(seen) != 1 || seen[0] != rbac.AdminSalesEmit {
		t.Fatalf("el catálogo de Administración debía traer solo sus permisos asignables: %v", seen)
	}
}

// La entrada a un área se deriva de los roles del usuario: tener un rol del área abre su Home; el Super usuario, todas.
func TestAuthz_entradaAAreasSeDerivaDeLosRoles(t *testing.T) {
	db := setupRolesAreaTestDB(t)
	mkRole := func(code, area string) uint {
		r := models.Role{Code: code, Name: code, Area: area}
		db.Create(&r)
		return r.ID
	}
	mkUser := func(name string, roleIDs ...uint) uint {
		u := models.User{Name: name, Username: name, Active: true}
		db.Create(&u)
		for _, id := range roleIDs {
			db.Create(&models.UserRole{UserID: u.ID, RoleID: id})
		}
		return u.ID
	}
	conta, adm, super := mkRole("c", rbac.AreaContabilidad), mkRole("a", rbac.AreaAdministracion), mkRole("s", rbac.AreaTodas)
	soloConta := mkUser("u1", conta)
	contaYAdm := mkUser("u2", conta, adm)
	todo := mkUser("u3", super)

	check := func(uid uint, want ...string) {
		t.Helper()
		codes, err := Authz().PermissionCodesForUser(uid)
		if err != nil {
			t.Fatalf("PermissionCodesForUser: %v", err)
		}
		got := map[string]bool{}
		for _, c := range codes {
			got[c] = true
		}
		for _, a := range rbac.AreaCodes() {
			w := false
			for _, x := range want {
				w = w || x == a
			}
			if got[rbac.AccessCodeOf(a)] != w {
				t.Errorf("usuario %d: entra a %s=%v, esperado %v", uid, a, got[rbac.AccessCodeOf(a)], w)
			}
		}
	}
	Authz().InvalidateAll()
	check(soloConta, rbac.AreaContabilidad)
	check(contaYAdm, rbac.AreaContabilidad, rbac.AreaAdministracion)
	check(todo, rbac.AreaContabilidad, rbac.AreaAdministracion, rbac.AreaEstudio)
}

// Un usuario eliminado ya no usa su rol: no cuenta en «usuarios» y no impide borrar el rol.
func TestRoleService_usuariosEliminadosNoRetienenElRol(t *testing.T) {
	db := setupRolesAreaTestDB(t)
	svc := NewRoleService()
	role, err := svc.CreateRole("", "Temporal", "", rbac.AreaContabilidad)
	if err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	ev, eb := "v@x.test", "b@x.test"
	vivo := models.User{Username: "vivo", Name: "Vivo", Email: &ev, Password: "x"}
	baja := models.User{Username: "baja", Name: "Baja", Email: &eb, Password: "x"}
	db.Create(&vivo)
	db.Create(&baja)
	db.Create(&models.UserRole{UserID: vivo.ID, RoleID: role.ID})
	db.Create(&models.UserRole{UserID: baja.ID, RoleID: role.ID})
	db.Delete(&baja) // eliminación lógica: la fila de user_roles queda

	if err := svc.DeleteRole(role.ID); err == nil {
		t.Fatal("con un usuario vigente el rol no se puede eliminar")
	}
	db.Delete(&vivo)
	if err := svc.DeleteRole(role.ID); err != nil {
		t.Fatalf("sin usuarios vigentes el rol debía poder eliminarse: %v", err)
	}
	var left int64
	db.Model(&models.UserRole{}).Where("role_id = ?", role.ID).Count(&left)
	if left != 0 {
		t.Fatalf("no deben quedar filas de user_roles apuntando al rol eliminado: %d", left)
	}
}

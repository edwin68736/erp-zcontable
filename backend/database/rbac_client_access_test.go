package database

import (
	"testing"

	"miappfiber/models"
	"miappfiber/rbac"
)

// Base nueva: la siembra completa deja el permiso de la app de clientes (área Estudio) creado una sola vez, con el módulo
// y el área correctos, y solo lo llevan el Super usuario y el Administrador del estudio. Sembrar de nuevo no duplica nada.
func TestClientAccessManage_siembraBaseNueva(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 1: %v", err)
	}
	var perm models.Permission
	if err := db.Where("code = ?", rbac.ClientAccessManage).First(&perm).Error; err != nil {
		t.Fatalf("el permiso no se sembró: %v", err)
	}
	if perm.Area != rbac.AreaEstudio || perm.Group != "Accesos de clientes" {
		t.Errorf("área %q / grupo %q inesperados", perm.Area, perm.Group)
	}
	var mod models.Module
	db.First(&mod, perm.ModuleID)
	if mod.Code != rbac.ModEstudio {
		t.Errorf("módulo %q, esperado %q", mod.Code, rbac.ModEstudio)
	}
	holders := func() map[string]bool {
		var codes []string
		db.Table("roles r").Joins("JOIN role_permissions rp ON rp.role_id = r.id").
			Where("rp.permission_id = ?", perm.ID).Pluck("r.code", &codes)
		out := map[string]bool{}
		for _, c := range codes {
			out[c] = true
		}
		return out
	}
	got := holders()
	want := map[string]bool{rbac.RoleSuperusuario: true, rbac.RoleEstudioAdministrador: true}
	if len(got) != len(want) {
		t.Errorf("roles con el permiso: %v, esperados %v", got, want)
	}
	for r := range want {
		if !got[r] {
			t.Errorf("el rol %s debía llevar el permiso", r)
		}
	}
	var perms, links int64
	db.Model(&models.Permission{}).Count(&perms)
	db.Model(&models.RolePermission{}).Where("permission_id = ?", perm.ID).Count(&links)

	// Segunda siembra (y tercera): idempotente.
	for i := 0; i < 2; i++ {
		if err := SeedRBAC(db); err != nil {
			t.Fatalf("SeedRBAC repetida: %v", err)
		}
	}
	var perms2, links2 int64
	db.Model(&models.Permission{}).Count(&perms2)
	db.Model(&models.RolePermission{}).Where("permission_id = ?", perm.ID).Count(&links2)
	if perms != perms2 || links != links2 {
		t.Errorf("sembrar de nuevo cambió los datos: permisos %d→%d, vínculos %d→%d", perms, perms2, links, links2)
	}
	if int(perms) != len(rbac.AllPermissionCodes) {
		t.Errorf("permisos en la base %d, en el registro %d", perms, len(rbac.AllPermissionCodes))
	}
}

// Producción: los roles ya están configurados (la siembra no les agrega permisos nuevos) y el permiso aún no existe. Una
// sola vez lo reciben el Administrador del estudio y los roles de Estudio que ya administraban usuarios; ningún rol de
// otra área; y si el administrador lo quita después, no vuelve.
func TestClientAccessManage_instalacionExistente(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 1: %v", err)
	}
	var perm, users models.Permission
	db.Where("code = ?", rbac.ClientAccessManage).First(&perm)
	db.Where("code = ?", rbac.UsersView).First(&users)

	// Estado anterior al despliegue: el permiso no existe ni su marca.
	db.Where("permission_id = ?", perm.ID).Delete(&models.RolePermission{})
	db.Delete(&models.Permission{}, perm.ID)
	db.Where("name = ?", "rbac_estudio_client_access_manage_v1").Delete(&models.SchemaMigration{})

	// Un rol propio de Estudio que ya administraba usuarios, y uno de Estudio que no.
	propio := models.Role{Code: "gestor_estudio", Name: "Gestor", Area: rbac.AreaEstudio}
	sinUsuarios := models.Role{Code: "solo_series", Name: "Solo series", Area: rbac.AreaEstudio}
	db.Create(&propio)
	db.Create(&sinUsuarios)
	db.Create(&models.RolePermission{RoleID: propio.ID, PermissionID: users.ID})
	// Un rol de Contabilidad con «Ver usuarios» (no debería existir tras repartir por áreas, pero no debe recibirlo).
	conta := models.Role{Code: "conta_raro", Name: "Conta", Area: rbac.AreaContabilidad}
	db.Create(&conta)
	db.Create(&models.RolePermission{RoleID: conta.ID, PermissionID: users.ID})

	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 2: %v", err)
	}
	has := func(role string) bool { _, ok := roleCodes(t, db, role)[rbac.ClientAccessManage]; return ok }
	for _, r := range []string{rbac.RoleSuperusuario, rbac.RoleEstudioAdministrador, "gestor_estudio"} {
		if !has(r) {
			t.Errorf("el rol %s debía recibir el permiso", r)
		}
	}
	for _, r := range []string{"solo_series", "conta_raro", rbac.RoleAdministrador, rbac.RoleAdminAdministrador, rbac.RoleEstudioFacturacion, rbac.RoleSupervisor} {
		if has(r) {
			t.Errorf("el rol %s no debía recibir el permiso", r)
		}
	}

	// Una sola vez: lo quitado por el administrador no se repone.
	var admin models.Role
	db.Where("code = ?", rbac.RoleEstudioAdministrador).First(&admin)
	var p2 models.Permission
	db.Where("code = ?", rbac.ClientAccessManage).First(&p2)
	db.Where("role_id = ? AND permission_id = ?", admin.ID, p2.ID).Delete(&models.RolePermission{})
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 3: %v", err)
	}
	if has(rbac.RoleEstudioAdministrador) {
		t.Error("el permiso quitado por el administrador se volvió a poner solo")
	}
}

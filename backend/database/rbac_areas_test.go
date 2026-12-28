package database

import (
	"testing"

	"miappfiber/models"
	"miappfiber/rbac"
)

// TestAreas_matrizCanonica: todos los roles de sistema entran a Contabilidad (todo lo que existía quedó ahí); a
// Administración entra quien puede usar Facturación (permisos de venta): todos salvo Asistente y Analista.
func TestAreas_matrizCanonica(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC: %v", err)
	}
	for _, r := range rbac.SystemRoleCodes() {
		codes := roleCodes(t, db, r)
		if _, ok := codes[rbac.AccessAccounting]; !ok {
			t.Errorf("el rol %s debía poder entrar a Contabilidad", r)
		}
		_, admin := codes[rbac.AccessAdministration]
		_, vende := codes[rbac.SalesEmit]
		want := r != rbac.RoleAsistente && r != rbac.RoleAnalista
		if vende != want {
			t.Errorf("rol %s: puede vender=%v, esperado %v (Administración se reparte por los permisos de venta)", r, vende, want)
		}
		if admin != want {
			t.Errorf("rol %s: entra a Administración=%v, esperado %v", r, admin, want)
		}
	}
}

// TestAreas_repartoUnaVez: en una instalación existente (roles ya configurados, sin los permisos de área) Contabilidad
// se reparte a todos los roles con algún permiso —también a los propios— y Administración a quien administraba
// usuarios o ya podía vender (Facturación pasó a Administración); si el administrador lo quita después, no vuelve.
func TestAreas_repartoUnaVez(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 1: %v", err)
	}
	var acc, adm, view models.Permission
	db.Where("code = ?", rbac.AccessAccounting).First(&acc)
	db.Where("code = ?", rbac.AccessAdministration).First(&adm)
	db.Where("code = ?", rbac.CompaniesView).First(&view)
	db.Where("permission_id IN ?", []uint{acc.ID, adm.ID}).Delete(&models.RolePermission{})
	db.Where("name IN ?", []string{"rbac_area_accounting_v1", "rbac_area_administration_v1", "rbac_area_administration_facturacion_v1"}).Delete(&models.SchemaMigration{})
	custom := models.Role{Code: "propio", Name: "Propio", IsSystem: false}
	db.Create(&custom)
	db.Create(&models.RolePermission{RoleID: custom.ID, PermissionID: view.ID})
	vacio := models.Role{Code: "vacio", Name: "Vacío", IsSystem: false}
	db.Create(&vacio)
	var vender models.Permission
	db.Where("code = ?", rbac.SalesEmit).First(&vender)
	vendedor := models.Role{Code: "vendedor", Name: "Vendedor", IsSystem: false}
	db.Create(&vendedor)
	db.Create(&models.RolePermission{RoleID: vendedor.ID, PermissionID: vender.ID})

	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 2: %v", err)
	}
	has := func(role, code string) bool { _, ok := roleCodes(t, db, role)[code]; return ok }
	if !has("propio", rbac.AccessAccounting) || has("propio", rbac.AccessAdministration) {
		t.Fatal("un rol propio con permisos debía recibir Contabilidad y no Administración")
	}
	if has("vacio", rbac.AccessAccounting) {
		t.Fatal("un rol sin permisos no debía recibir nada")
	}
	if !has(rbac.RoleAdministrador, rbac.AccessAdministration) || has(rbac.RoleAsistente, rbac.AccessAdministration) {
		t.Fatal("Administración solo para quien ya administraba usuarios o vendía")
	}
	if !has("vendedor", rbac.AccessAdministration) {
		t.Fatal("un rol propio que ya podía emitir ventas debía recibir Administración para no perder Facturación")
	}

	var asistente models.Role
	db.Where("code = ?", rbac.RoleAsistente).First(&asistente)
	db.Where("role_id = ? AND permission_id = ?", asistente.ID, acc.ID).Delete(&models.RolePermission{})
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 3: %v", err)
	}
	if has(rbac.RoleAsistente, rbac.AccessAccounting) {
		t.Fatal("el permiso quitado por el administrador se volvió a poner solo")
	}
}

// TestAreas_estudioEsAreaPropia: «Estudio» (ajustes generales) es un área independiente: solo la tienen el Super usuario
// y el Administrador por defecto; Supervisor, Contador, Gerencia, Asistente, Analista y Emisor no entran. En una
// instalación existente la reciben una sola vez quienes ya usaban esos ajustes (también los roles propios).
func TestAreas_estudioEsAreaPropia(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 1: %v", err)
	}
	want := map[string]bool{rbac.RoleSuperusuario: true, rbac.RoleAdministrador: true}
	for _, r := range rbac.SystemRoleCodes() {
		if _, ok := roleCodes(t, db, r)[rbac.AccessStudioArea]; ok != want[r] {
			t.Errorf("rol %s: entra a Estudio=%v, esperado %v", r, ok, want[r])
		}
	}

	// Instalación existente: se quita el permiso y su marca, y un rol propio que administra usuarios debe recibirlo.
	var est, users models.Permission
	db.Where("code = ?", rbac.AccessStudioArea).First(&est)
	db.Where("code = ?", rbac.UsersView).First(&users)
	db.Where("permission_id = ?", est.ID).Delete(&models.RolePermission{})
	db.Where("name = ?", "rbac_area_estudio_v1").Delete(&models.SchemaMigration{})
	jefe := models.Role{Code: "jefe", Name: "Jefe", IsSystem: false}
	db.Create(&jefe)
	db.Create(&models.RolePermission{RoleID: jefe.ID, PermissionID: users.ID})
	otro := models.Role{Code: "otro", Name: "Otro", IsSystem: false}
	db.Create(&otro)
	var view models.Permission
	db.Where("code = ?", rbac.CompaniesView).First(&view)
	db.Create(&models.RolePermission{RoleID: otro.ID, PermissionID: view.ID})
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC 2: %v", err)
	}
	has := func(role string) bool { _, ok := roleCodes(t, db, role)[rbac.AccessStudioArea]; return ok }
	if !has("jefe") || !has(rbac.RoleAdministrador) {
		t.Fatal("quien ya administraba usuarios debía recibir el área Estudio")
	}
	if has("otro") || has(rbac.RoleAsistente) || has(rbac.RoleSupervisor) {
		t.Fatal("quien no usaba los ajustes del estudio no debía recibir el área Estudio")
	}
}

// TestAreas_permisosDeAdministracion: calendario y cumpleaños de Administración son solo del Super usuario y el
// Administrador (el resto se asigna desde Roles y permisos); registrar el gerente lo hace quien opera los controles
// (Asistente, Analista, Supervisores), no el Emisor.
func TestAreas_permisosDeAdministracion(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC: %v", err)
	}
	for _, r := range rbac.SystemRoleCodes() {
		codes := roleCodes(t, db, r)
		want := r == rbac.RoleSuperusuario || r == rbac.RoleAdministrador
		for _, c := range []string{rbac.AdminCalendarView, rbac.AdminCalendarManage, rbac.AdminBirthdaysView} {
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

// Archivos contables (libros): solo Super usuario y Administrador entregan y gestionan libros; Contabilidad
// (Supervisor, Gerencia, Contador…) no.
func TestBooks_soloAdministracion(t *testing.T) {
	db := setupRBACTestDB(t)
	if err := SeedRBAC(db); err != nil {
		t.Fatalf("SeedRBAC: %v", err)
	}
	codes := []string{rbac.BooksView, rbac.BooksManage, rbac.BooksLoan, rbac.BooksCatalog}
	want := map[string]bool{rbac.RoleSuperusuario: true, rbac.RoleAdministrador: true}
	for _, r := range rbac.SystemRoleCodes() {
		have := roleCodes(t, db, r)
		for _, c := range codes {
			_, ok := have[c]
			if ok != want[r] {
				t.Errorf("rol %s, permiso %s: lo tiene=%v, esperado %v", r, c, ok, want[r])
			}
		}
	}
}

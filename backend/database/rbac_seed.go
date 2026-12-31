package database

import (
	"errors"
	"fmt"
	"strings"

	"miappfiber/models"
	"miappfiber/rbac"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SeedRBAC construye TODO el RBAC a partir de la fuente única (paquete rbac):
// módulos, permisos, roles de sistema y la matriz rol↔permiso reconciliada
// (agrega faltantes y quita sobrantes en roles de sistema). Idempotente.
func SeedRBAC(db *gorm.DB) error {
	// Primero se renombran los códigos antiguos (sin área): si no, la siembra crearía los nuevos y borraría los viejos con
	// sus vínculos a los roles.
	if err := renamePermissionCodesToAreas(db); err != nil {
		return err
	}
	if err := seedRBACModules(db); err != nil {
		return err
	}
	if err := seedRBACPermissions(db); err != nil {
		return err
	}
	if err := seedRBACSystemRoles(db); err != nil {
		return err
	}
	if err := reconcileSystemRolePermissions(db); err != nil {
		return err
	}
	// El membrete (nombre y logo del estudio) lo necesita todo rol que imprime PDF.
	for _, rc := range []string{rbac.RoleAsistente, rbac.RoleAnalista, rbac.RoleAdminEncargadoArchivos, rbac.RoleAdminGerencia} {
		if err := backfillRolePermission(db, rc, rbac.SettingsFirmBrandingView); err != nil {
			return err
		}
	}
	// Ver usuario/clave SOL: Administrador y Supervisor (Super usuario ya tiene todo). Los roles ya
	// configurados no reciben permisos nuevos solos (ver reconcileSystemRolePermissions).
	for _, rc := range []string{rbac.RoleAdministrador, rbac.RoleSupervisor} {
		if err := backfillRolePermission(db, rc, rbac.CompanyCredentialsSolView); err != nil {
			return err
		}
	}
	// El administrador también puede recepcionar el archivador PDT 621 de cualquier empresa.
	if err := backfillRolePermission(db, rbac.RoleAdministrador, rbac.SupervisorsPdt621ReceiveAny); err != nil {
		return err
	}
	if err := backfillDetraccionesMarkStatus(db); err != nil {
		return err
	}
	if err := backfillCompanyCredentialsSireEdit(db); err != nil {
		return err
	}
	if err := backfillSecurityEventsView(db); err != nil {
		return err
	}
	if err := backfillSecurityDevicesManage(db); err != nil {
		return err
	}
	if err := backfillAreaAccounting(db); err != nil {
		return err
	}
	if err := backfillAreaAdministration(db); err != nil {
		return err
	}
	if err := backfillAreaAdministrationFacturacion(db); err != nil {
		return err
	}
	if err := backfillAreaEstudio(db); err != nil {
		return err
	}
	if err := backfillAdministrationOwnPermissions(db); err != nil {
		return err
	}
	if err := backfillBooks(db); err != nil {
		return err
	}
	if err := backfillIncorporation(db); err != nil {
		return err
	}
	if err := backfillAdminCalendarBirthdays(db); err != nil {
		return err
	}
	if err := backfillCompaniesManagerUpdate(db); err != nil {
		return err
	}
	// Al final: usa lo que dejaron los respaldos de una sola vez de arriba (qué rol entraba a qué área).
	if err := migrateRolesByArea(db); err != nil {
		return err
	}
	// Ya con los roles repartidos por área, los antiguos permisos de entrada a un área sobran: la entrada se deriva de los roles.
	if err := retireAreaAccessPermissions(db); err != nil {
		return err
	}
	if err := restoreEmisorAdministrationPermissions(db); err != nil {
		return err
	}
	// Después de repartir los roles por área: el permiso de la app de clientes es del área Estudio.
	if err := backfillClientAccessManage(db); err != nil {
		return err
	}
	if err := ensureDefaultRole(db); err != nil {
		return err
	}
	if err := assignDefaultRoleWhereNoRoles(db); err != nil {
		return err
	}
	return ensureAdminSuperusuarioUser(db)
}

// ─────────────────────────────── Módulos ───────────────────────────────

// operationalModules — módulos de la matriz de permisos, alineados con el sidebar.
func operationalModules() []models.Module {
	return []models.Module{
		{Code: rbac.ModRecursos, Name: "Recursos", Icon: "fas fa-globe", SortOrder: 10, Active: true},
		{Code: rbac.ModFinanzas, Name: "Finanzas del estudio", Icon: "fas fa-coins", SortOrder: 20, Active: true},
		{Code: rbac.ModSupervisores, Name: "Supervisores", Icon: "fas fa-user-check", SortOrder: 30, Active: true},
		{Code: rbac.ModVentas, Name: "Ventas", Icon: "fas fa-cash-register", SortOrder: 40, Active: true},
		{Code: rbac.ModAdministracion, Name: "Administración", Icon: "fas fa-briefcase", SortOrder: 45, Active: true},
		{Code: rbac.ModEstudio, Name: "Estudio", Icon: "fas fa-building-columns", SortOrder: 50, Active: true},
	}
}

func seedRBACModules(db *gorm.DB) error {
	rows := operationalModules()
	for i := range rows {
		r := rows[i]
		if err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "icon", "sort_order", "active", "updated_at"}),
		}).Create(&r).Error; err != nil {
			return fmt.Errorf("module %s: %w", r.Code, err)
		}
	}
	return nil
}

// cleanupOrphanModules elimina módulos que ya no existen en la taxonomía operativa
// (p. ej. los antiguos módulos de dominio). Seguro: los permisos ya fueron repuntados.
func cleanupOrphanModules(db *gorm.DB) error {
	valid := make([]string, 0)
	for _, m := range operationalModules() {
		valid = append(valid, m.Code)
	}
	return db.Where("code NOT IN ?", valid).Delete(&models.Module{}).Error
}

func moduleIDByCode(db *gorm.DB, code string) (uint, error) {
	var m models.Module
	if err := db.Where("code = ?", code).First(&m).Error; err != nil {
		return 0, err
	}
	return m.ID, nil
}

// ───────────────────────────── Permisos ─────────────────────────────

// seedRBACPermissions inserta/actualiza cada permiso del registro y ELIMINA los
// que ya no existan en el registro (limpieza de permisos retirados).
func seedRBACPermissions(db *gorm.DB) error {
	defs := rbac.PermDefs()

	// Cache module_id por código para no consultar por cada permiso.
	moduleIDs := map[string]uint{}
	for _, d := range defs {
		if _, ok := moduleIDs[d.Module]; ok {
			continue
		}
		mid, err := moduleIDByCode(db, d.Module)
		if err != nil {
			return fmt.Errorf("módulo %s: %w", d.Module, err)
		}
		moduleIDs[d.Module] = mid
	}

	for i, d := range defs {
		// Código «área.módulo.acción» (o «área.acción»): la acción es el último tramo.
		parts := strings.Split(d.Code, ".")
		if len(parts) < 2 {
			return fmt.Errorf("código de permiso inválido: %s", d.Code)
		}
		p := models.Permission{
			ModuleID:  moduleIDs[d.Module],
			Code:      d.Code,
			Action:    parts[len(parts)-1],
			Name:      d.Name,
			Group:     d.Group,
			Area:      d.Area(),
			SortOrder: i, // el orden del registro define el orden en la matriz
		}
		if err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{"module_id", "action", "name", "perm_group", "area", "sort_order", "updated_at"}),
		}).Create(&p).Error; err != nil {
			return fmt.Errorf("permiso %s: %w", d.Code, err)
		}
	}

	if err := cleanupOrphanPermissions(db, defs); err != nil {
		return err
	}
	return cleanupOrphanModules(db)
}

// cleanupOrphanPermissions borra permisos (y sus vínculos rol↔permiso) que ya no
// están en el registro. Evita que códigos retirados sigan apareciendo en el catálogo.
func cleanupOrphanPermissions(db *gorm.DB, defs []rbac.PermDef) error {
	valid := make([]string, 0, len(defs))
	for _, d := range defs {
		valid = append(valid, d.Code)
	}
	// Los antiguos permisos de entrada a un área se conservan hasta terminar las migraciones (retireAreaAccessPermissions).
	valid = append(valid, rbac.LegacyAccessCodes()...)
	var orphans []models.Permission
	if err := db.Where("code NOT IN ?", valid).Find(&orphans).Error; err != nil {
		return err
	}
	for _, op := range orphans {
		if err := db.Where("permission_id = ?", op.ID).Delete(&models.RolePermission{}).Error; err != nil {
			return fmt.Errorf("limpiar vínculos permiso %s: %w", op.Code, err)
		}
		if err := db.Delete(&models.Permission{}, op.ID).Error; err != nil {
			return fmt.Errorf("eliminar permiso huérfano %s: %w", op.Code, err)
		}
	}
	return nil
}

// ───────────────────────────── Roles ─────────────────────────────

func seedRBACSystemRoles(db *gorm.DB) error {
	system := []models.Role{
		{Code: rbac.RoleSuperusuario, Name: "Super usuario", Description: "Acceso total al sistema y alcance global del estudio", IsSystem: true},
		{Code: rbac.RoleAdministrador, Name: "Administrador", Description: "Administración de área o equipo (permisos configurables)", IsSystem: true},
		{Code: rbac.RoleSupervisor, Name: "Supervisor", Description: "Supervisión operativa", IsSystem: true},
		{Code: rbac.RoleContador, Name: "Contador", Description: "Gestión contable y fiscal", IsSystem: true},
		{Code: rbac.RoleAsistente, Name: "Asistente", Description: "Apoyo operativo", IsSystem: true},
		{Code: rbac.RoleAnalista, Name: "Analista", Description: "Analista contable (avance y liquidaciones)", IsSystem: true},
		{Code: rbac.RoleGerencia, Name: "Gerencia", Description: "Gerencia — supervisión y cierre (mismo alcance que supervisor)", IsSystem: true},
		{Code: rbac.RoleEmisorComprobantes, Name: "Emisor de Comprobantes", Description: "Emisión rápida de comprobantes (POS)", IsSystem: true},
		// Administración.
		{Code: rbac.RoleAdminEncargadoArchivos, Name: "Encargado de archivos", Description: "Administración — libros y archivos contables de los clientes", IsSystem: true},
		{Code: rbac.RoleAdminAdministrador, Name: "Administrador de Administración", Description: "Administración — todos los permisos del área", IsSystem: true},
		{Code: rbac.RoleAdminGerencia, Name: "Gerencia de Administración", Description: "Administración — ver ventas, catálogos y calendario sin modificarlos", IsSystem: true},
		{Code: rbac.RoleAdminConstitucion, Name: "Asistente de constitución", Description: "Administración — abre y lleva los expedientes de constitución de empresas", IsSystem: true},
		{Code: rbac.RoleAdminSupervisorConst, Name: "Supervisor de constitución", Description: "Administración — supervisa constituciones: anula, reabre y administra notarías", IsSystem: true},
		// Estudio.
		{Code: rbac.RoleEstudioAdministrador, Name: "Administrador del estudio", Description: "Estudio — usuarios, roles, seguridad y configuración general", IsSystem: true},
		{Code: rbac.RoleEstudioFacturacion, Name: "Facturación", Description: "Estudio — series y facturación electrónica de cada área", IsSystem: true},
	}
	for i := range system {
		r := system[i]
		r.Area = rbac.RoleArea(r.Code)
		if err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "description", "is_system", "area", "updated_at"}),
		}).Create(&r).Error; err != nil {
			return fmt.Errorf("rol %s: %w", r.Code, err)
		}
	}
	return nil
}

// reconcileSystemRolePermissions fija la matriz rol↔permiso de CADA rol de sistema
// EXACTAMENTE a su conjunto canónico (agrega faltantes y quita sobrantes). Los roles
// personalizados (is_system=false) no se tocan.
// reconcileSystemRolePermissions siembra los permisos POR DEFECTO de los roles de sistema.
//
// Importante (evita que un deploy pise la configuración del administrador):
//   - super_usuario: se mantiene SIEMPRE con el catálogo completo (rol omnipotente / red de
//     seguridad; además el enforcement depende de que tenga todos los permisos).
//   - demás roles de sistema: se siembran con su set canónico SOLO la primera vez (cuando aún
//     no tienen permisos). Si ya están configurados, se respeta lo que haya definido el
//     administrador por la UI — no se restablece en cada arranque.
//
// La limpieza de permisos huérfanos (código retirado del registro) sí ocurre siempre, en
// seedRBACPermissions; eso no es "restablecer un rol", es quitar referencias muertas.
func reconcileSystemRolePermissions(db *gorm.DB) error {
	var perms []models.Permission
	if err := db.Find(&perms).Error; err != nil {
		return err
	}
	idByCode := make(map[string]uint, len(perms))
	for _, p := range perms {
		idByCode[p.Code] = p.ID
	}

	setCanonical := func(role *models.Role, roleCode string) error {
		codes := rbac.RolePermissionCodes(roleCode)
		want := make([]models.Permission, 0, len(codes))
		for _, c := range codes {
			if id, ok := idByCode[c]; ok {
				want = append(want, models.Permission{ID: id})
			}
		}
		if err := db.Model(role).Association("Permissions").Replace(want); err != nil {
			return fmt.Errorf("sembrar rol %s: %w", roleCode, err)
		}
		return nil
	}

	for _, roleCode := range rbac.SystemRoleCodes() {
		var role models.Role
		if err := db.Where("code = ? AND is_system = ?", roleCode, true).First(&role).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return err
		}

		// super_usuario siempre completo.
		if roleCode == rbac.RoleSuperusuario {
			if err := setCanonical(&role, roleCode); err != nil {
				return err
			}
			continue
		}

		// Resto: sembrar solo si el rol aún no tiene permisos (primera vez / rol recién creado).
		var count int64
		if err := db.Model(&models.RolePermission{}).Where("role_id = ?", role.ID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue // ya configurado; respetar al administrador
		}
		if err := setCanonical(&role, roleCode); err != nil {
			return err
		}
	}
	return nil
}

// backfillRolePermission agrega UN permiso puntual a un rol de sistema que ya tenía permisos
// configurados (por eso reconcileSystemRolePermissions no lo toca, "ya configurado; respetar al
// administrador") — a diferencia de esa función, esto NUNCA reemplaza ni quita nada, solo agrega
// si falta. Pensado para capacidades nuevas que un rol existente necesita a partir de ahora (p. ej.
// el asistente generando el PDF de Preliminar de Ventas, que necesita leer el membrete del estudio).
// Idempotente: si ya lo tiene, no hace nada.
func backfillRolePermission(db *gorm.DB, roleCode, permCode string) error {
	var role models.Role
	if err := db.Where("code = ? AND is_system = ?", roleCode, true).First(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	var perm models.Permission
	if err := db.Where("code = ?", permCode).First(&perm).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	var count int64
	if err := db.Model(&models.RolePermission{}).
		Where("role_id = ? AND permission_id = ?", role.ID, perm.ID).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if err := db.Model(&role).Association("Permissions").Append(&perm); err != nil {
		return fmt.Errorf("backfill %s → %s: %w", roleCode, permCode, err)
	}
	return nil
}

// ensureDefaultRole marca el rol por defecto si ninguno lo es todavía.
func ensureDefaultRole(db *gorm.DB) error {
	var n int64
	if err := db.Model(&models.Role{}).Where("is_default = ?", true).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var r models.Role
	if err := db.Where("code = ?", rbac.DefaultRoleCode).First(&r).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	return db.Model(&r).Update("is_default", true).Error
}

// ─────────────────────── Asignación de roles a usuarios ───────────────────────

func assignDefaultRoleWhereNoRoles(db *gorm.DB) error {
	var def models.Role
	if err := db.Where("is_default = ?", true).First(&def).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	var users []models.User
	if err := db.Preload("Roles").Find(&users).Error; err != nil {
		return err
	}
	for i := range users {
		u := &users[i]
		if len(u.Roles) == 0 {
			if err := db.Model(u).Association("Roles").Replace([]models.Role{def}); err != nil {
				return fmt.Errorf("usuario %d: %w", u.ID, err)
			}
		}
	}
	return nil
}

func findUserByAdminUsername(db *gorm.DB) (*models.User, error) {
	var admin models.User
	err := db.Where("LOWER(TRIM(username)) = ?", "admin").First(&admin).Error
	if err == nil {
		return &admin, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return nil, nil
}

func assignUserRolesExplicit(db *gorm.DB, userID, roleID uint) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&models.UserRole{}).Error; err != nil {
			return err
		}
		return tx.Create(&models.UserRole{UserID: userID, RoleID: roleID}).Error
	})
}

// ensureAdminSuperusuarioUser: si existe el usuario "admin", le asigna super_usuario
// (cuyos permisos ya reconcilió reconcileSystemRolePermissions).
func ensureAdminSuperusuarioUser(db *gorm.DB) error {
	admin, err := findUserByAdminUsername(db)
	if err != nil {
		return err
	}
	if admin == nil {
		return nil
	}
	var superRole models.Role
	if err := db.Where("code = ?", rbac.RoleSuperusuario).First(&superRole).Error; err != nil {
		return fmt.Errorf("usuario admin: falta rol %s: %w", rbac.RoleSuperusuario, err)
	}
	if err := assignUserRolesExplicit(db, admin.ID, superRole.ID); err != nil {
		return fmt.Errorf("usuario admin: asignar rol: %w", err)
	}
	if err := db.Model(admin).Association("Roles").Replace([]models.Role{superRole}); err != nil {
		return fmt.Errorf("usuario admin: sync roles: %w", err)
	}
	return nil
}

// backfillPermissionOnce (una sola vez, registrada en schema_migrations) reparte un permiso NUEVO en instalaciones
// que ya tienen los roles configurados: lo reciben los roles —de sistema o creados por el administrador— que ya tenían
// alguno de los permisos de `sinceCodes` (para que nadie pierda lo que ya podía hacer) y los roles de sistema de
// `roleCodes`. Al ser una sola vez, si el administrador lo quita después de un rol, no se vuelve a poner al reiniciar.
func backfillPermissionOnce(db *gorm.DB, migrationName, newCode string, sinceCodes, roleCodes []string) error {
	return applyMigrationOnce(db, migrationName, func(tx *gorm.DB) error {
		var newPerm models.Permission
		if err := tx.Where("code = ?", newCode).First(&newPerm).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		roleIDs := map[uint]bool{}
		for _, since := range sinceCodes {
			var p models.Permission
			if err := tx.Where("code = ?", since).First(&p).Error; err != nil {
				continue
			}
			var links []models.RolePermission
			if err := tx.Where("permission_id = ?", p.ID).Find(&links).Error; err != nil {
				return err
			}
			for _, l := range links {
				roleIDs[l.RoleID] = true
			}
		}
		for _, rc := range roleCodes {
			var r models.Role
			if err := tx.Where("code = ? AND is_system = ?", rc, true).First(&r).Error; err == nil {
				roleIDs[r.ID] = true
			}
		}
		for id := range roleIDs {
			link := models.RolePermission{RoleID: id, PermissionID: newPerm.ID}
			if err := tx.Where(link).FirstOrCreate(&link).Error; err != nil {
				return fmt.Errorf("permiso %s → rol %d: %w", newCode, id, err)
			}
		}
		return nil
	})
}

// backfillDetraccionesMarkStatus «Marcar Sin clave / No corresponde» en Estado cta. detracciones: lo reciben los roles
// que ya podían hacerlo («Aprobar declaración») y el Asistente.
func backfillDetraccionesMarkStatus(db *gorm.DB) error {
	return backfillPermissionOnce(db, "rbac_detracciones_mark_status_v1", rbac.SupervisorsDetraccionesMarkStatus,
		[]string{rbac.SupervisorsDeclarationsApprove}, []string{rbac.RoleAsistente})
}

// backfillCompanyCredentialsSireEdit «Registrar credenciales de API SIRE»: lo reciben los roles que ya podían editar
// las claves de la empresa (editar claves o ver usuario/clave SOL) y el Asistente.
func backfillCompanyCredentialsSireEdit(db *gorm.DB) error {
	return backfillPermissionOnce(db, "rbac_company_credentials_sire_edit_v1", rbac.CompanyCredentialsSireEdit,
		[]string{rbac.CompanyCredentialsManage, rbac.CompanyCredentialsSolView}, []string{rbac.RoleAsistente})
}

// backfillSecurityEventsView «Ver la bitácora de seguridad»: lo reciben los roles que ya podían administrar usuarios
// (Administrador y Super usuario por defecto).
func backfillSecurityEventsView(db *gorm.DB) error {
	return backfillPermissionOnce(db, "rbac_security_events_view_v1", rbac.SecurityEventsView,
		[]string{rbac.UsersView}, nil)
}

// backfillSecurityDevicesManage «Administrar dispositivos de confianza»: lo reciben los roles que ya podían administrar
// usuarios (Administrador y Super usuario por defecto).
func backfillSecurityDevicesManage(db *gorm.DB) error {
	return backfillPermissionOnce(db, "rbac_security_devices_manage_v1", rbac.SecurityDevicesManage,
		[]string{rbac.UsersView}, nil)
}

// backfillClientAccessManage «Gestionar accesos de clientes a la app» (área Estudio): una sola vez, lo reciben el
// Administrador del estudio y los roles de Estudio que ya administraban usuarios (el Super usuario ya tiene todo). Va
// DESPUÉS de repartir los roles por área. Un rol de otra área no puede llevarlo (ver rbac.CanRoleHold), así que solo se
// consideran roles cuya área sea Estudio. La marca es nueva: el permiso nunca existió con otro código en producción.
func backfillClientAccessManage(db *gorm.DB) error {
	return applyMigrationOnce(db, "rbac_estudio_client_access_manage_v1", func(tx *gorm.DB) error {
		var perm models.Permission
		if err := tx.Where("code = ?", rbac.ClientAccessManage).First(&perm).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		roleIDs := map[uint]bool{}
		var admin models.Role
		if err := tx.Where("code = ? AND is_system = ?", rbac.RoleEstudioAdministrador, true).First(&admin).Error; err == nil {
			roleIDs[admin.ID] = true
		}
		var users models.Permission
		if err := tx.Where("code = ?", rbac.UsersView).First(&users).Error; err == nil {
			var ids []uint
			if err := tx.Model(&models.RolePermission{}).Where("permission_id = ?", users.ID).Pluck("role_id", &ids).Error; err != nil {
				return err
			}
			if len(ids) > 0 {
				var estudioIDs []uint
				if err := tx.Model(&models.Role{}).Where("id IN ? AND area = ?", ids, rbac.AreaEstudio).Pluck("id", &estudioIDs).Error; err != nil {
					return err
				}
				for _, id := range estudioIDs {
					roleIDs[id] = true
				}
			}
		}
		for id := range roleIDs {
			link := models.RolePermission{RoleID: id, PermissionID: perm.ID}
			if err := tx.Where(link).FirstOrCreate(&link).Error; err != nil {
				return fmt.Errorf("permiso %s → rol %d: %w", rbac.ClientAccessManage, id, err)
			}
		}
		return nil
	})
}

// backfillAreaAccounting «Entrar al área Contabilidad»: al separar el ERP en áreas, todo lo que existía hasta hoy quedó
// dentro de Contabilidad. Una sola vez, lo reciben TODOS los roles que ya tenían algún permiso (de sistema o creados por
// el administrador), para que nadie pierda acceso; si después se quita de un rol, no se vuelve a poner.
func backfillAreaAccounting(db *gorm.DB) error {
	return applyMigrationOnce(db, "rbac_area_accounting_v1", func(tx *gorm.DB) error {
		var perm models.Permission
		if err := tx.Where("code = ?", rbac.LegacyAccessAccounting).First(&perm).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		var roleIDs []uint
		if err := tx.Model(&models.RolePermission{}).Distinct().Pluck("role_id", &roleIDs).Error; err != nil {
			return err
		}
		for _, id := range roleIDs {
			link := models.RolePermission{RoleID: id, PermissionID: perm.ID}
			if err := tx.Where(link).FirstOrCreate(&link).Error; err != nil {
				return fmt.Errorf("permiso %s → rol %d: %w", rbac.LegacyAccessAccounting, id, err)
			}
		}
		return nil
	})
}

// backfillAreaAdministration «Entrar al área Administración»: por ahora solo la reciben los roles que ya administraban
// usuarios (Administrador y Super usuario por defecto). El resto de los roles se asigna desde Roles y permisos.
func backfillAreaAdministration(db *gorm.DB) error {
	return backfillPermissionOnce(db, "rbac_area_administration_v1", rbac.LegacyAccessAdministration,
		[]string{rbac.UsersView}, []string{rbac.RoleAdministrador})
}

// backfillAreaAdministrationFacturacion Facturación (punto de venta: Nueva venta y Mis comprobantes) pasó de Contabilidad
// a Administración. Una sola vez, quien ya podía emitir o ver ventas recibe también «Entrar al área Administración»
// para no perder el acceso a su pantalla (roles de sistema y propios).
func backfillAreaAdministrationFacturacion(db *gorm.DB) error {
	return backfillPermissionOnce(db, "rbac_area_administration_facturacion_v1", rbac.LegacyAccessAdministration,
		[]string{rbac.SalesEmit, rbac.SalesHistory}, nil)
}

// backfillAreaEstudio «Entrar al área Estudio»: los ajustes generales del estudio (configuración, usuarios, roles,
// seguridad) salieron de Contabilidad y de Administración a su propia área. Una sola vez, la reciben el Administrador y
// todo rol (de sistema o propio) que ya usaba alguno de esos ajustes, para que nadie pierda su acceso; el Super usuario
// ya lo tiene todo. El resto de los roles se asigna desde Roles y permisos.
func backfillAreaEstudio(db *gorm.DB) error {
	return backfillPermissionOnce(db, "rbac_area_estudio_v1", rbac.LegacyAccessStudioArea,
		[]string{rbac.UsersView, rbac.RBACRolesView, rbac.SettingsFirmView, rbac.SettingsFirmUpdate, rbac.SecurityEventsView, rbac.SecurityDevicesManage},
		[]string{rbac.RoleAdministrador})
}

// backfillAdminCalendarBirthdays calendario de Administración y control de cumpleaños: una sola vez, solo para el
// Administrador (el Super usuario ya tiene todo). El resto de los roles se asigna desde Roles y permisos.
func backfillAdminCalendarBirthdays(db *gorm.DB) error {
	for _, code := range []string{rbac.AdminCalendarView, rbac.AdminCalendarManage, rbac.AdminBirthdaysView} {
		if err := backfillPermissionOnce(db, "rbac_admin_area_"+legacyName(code)+"_v1", code, nil, []string{rbac.RoleAdministrador}); err != nil {
			return err
		}
	}
	return nil
}

// backfillCompaniesManagerUpdate «Registrar gerente y fecha de nacimiento»: una sola vez, quien ya operaba el módulo
// Asistente/Supervisores (controles) y el Administrador.
func backfillCompaniesManagerUpdate(db *gorm.DB) error {
	return backfillPermissionOnce(db, "rbac_companies_manager_update_v1", rbac.CompaniesManagerUpdate,
		[]string{rbac.SupervisorsControlsView, rbac.CompaniesAssignAssistant}, []string{rbac.RoleAdministrador})
}

// backfillBooks Archivos contables (libros): una sola vez, solo para el Administrador (el Super usuario ya tiene todo).
func backfillBooks(db *gorm.DB) error {
	for _, code := range []string{rbac.BooksView, rbac.BooksManage, rbac.BooksLoan, rbac.BooksCatalog} {
		if err := backfillPermissionOnce(db, "rbac_books_"+legacyName(code)+"_v1", code, nil, []string{rbac.RoleAdministrador}); err != nil {
			return err
		}
	}
	return nil
}

// backfillIncorporation Constitución de empresas: una sola vez, para el Administrador de Administración (todo el módulo) y la
// Gerencia de Administración (solo ver). Los roles nuevos de constitución nacen con sus permisos al sembrarse.
func backfillIncorporation(db *gorm.DB) error {
	for _, code := range []string{rbac.IncorporationView, rbac.IncorporationManage, rbac.IncorporationSupervise, rbac.IncorporationCatalog, rbac.IncorporationFinance} {
		roles := []string{rbac.RoleAdminAdministrador}
		if code == rbac.IncorporationView || code == rbac.IncorporationFinance {
			roles = append(roles, rbac.RoleAdminGerencia)
		}
		if err := backfillPermissionOnce(db, "rbac_incorporation_"+legacyName(code)+"_v1", code, nil, roles); err != nil {
			return err
		}
	}
	return nil
}

// legacyName nombre histórico de un permiso (el que tenía antes de llevar el área). Las marcas de migración ya aplicadas
// usan ese nombre; conservarlo evita que una migración de una sola vez se repita tras el renombrado.
func legacyName(code string) string {
	if old := rbac.LegacyCodeOf(code); old != "" {
		return old
	}
	return code
}

// renamePermissionCodesToAreas paso 2 de la separación por áreas: los códigos de permiso pasan a llevar el área como prefijo
// (p. ej. sales.emit → contabilidad.sales.emit). Una sola vez. Los roles enlazan por id de permiso, así que los roles
// conservan exactamente lo que tenían; solo cambia el texto del código.
func renamePermissionCodesToAreas(db *gorm.DB) error {
	return applyMigrationOnce(db, "rbac_codes_area_prefix_v1", func(tx *gorm.DB) error {
		for old, nw := range rbac.LegacyCodes() {
			var n int64
			if err := tx.Model(&models.Permission{}).Where("code = ?", old).Count(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				continue
			}
			// Si el código nuevo ya existe (siembra previa), se deja y se une el viejo al nuevo.
			var existing models.Permission
			if err := tx.Where("code = ?", nw).First(&existing).Error; err == nil {
				var oldPerm models.Permission
				if err := tx.Where("code = ?", old).First(&oldPerm).Error; err != nil {
					return err
				}
				var links []models.RolePermission
				if err := tx.Where("permission_id = ?", oldPerm.ID).Find(&links).Error; err != nil {
					return err
				}
				for _, l := range links {
					nl := models.RolePermission{RoleID: l.RoleID, PermissionID: existing.ID}
					if err := tx.Where(nl).FirstOrCreate(&nl).Error; err != nil {
						return err
					}
				}
				if err := tx.Where("permission_id = ?", oldPerm.ID).Delete(&models.RolePermission{}).Error; err != nil {
					return err
				}
				if err := tx.Delete(&models.Permission{}, oldPerm.ID).Error; err != nil {
					return err
				}
				continue
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err := tx.Model(&models.Permission{}).Where("code = ?", old).Update("code", nw).Error; err != nil {
				return fmt.Errorf("renombrar permiso %s → %s: %w", old, nw, err)
			}
		}
		return nil
	})
}

// adminOwnPermissionPairs permiso de Contabilidad → su copia propia en Administración. Hasta hoy las dos áreas usaban los
// mismos permisos (ventas, productos, anulación, series): al separarlos, quien ya tenía el original Y podía entrar a
// Administración recibe la copia para no perder nada. Después cada área se administra por separado.
var adminOwnPermissionPairs = [][2]string{
	{rbac.SalesEmit, rbac.AdminSalesEmit},
	{rbac.SalesHistory, rbac.AdminSalesHistory},
	{rbac.FiscalReceiptsList, rbac.AdminSalesHistoryAll},
	{rbac.SalesCatalogPick, rbac.AdminSalesCatalogPick},
	{rbac.SalesCompaniesPick, rbac.AdminSalesCompaniesPick},
	{rbac.SalesLinePriceEdit, rbac.AdminSalesLinePriceEdit},
	{rbac.FiscalReceiptsCreditNote, rbac.AdminSalesAnnul},
	{rbac.ProductsView, rbac.AdminProductsView},
	{rbac.ProductsCreate, rbac.AdminProductsCreate},
	{rbac.ProductsUpdate, rbac.AdminProductsUpdate},
	{rbac.ProductsDelete, rbac.AdminProductsDelete},
	{rbac.ProductCategoriesView, rbac.AdminProductCategoriesView},
	{rbac.ProductCategoriesCreate, rbac.AdminProductCategoriesCreate},
	{rbac.FiscalSeriesView, rbac.SeriesAdministracionView},
	{rbac.FiscalSeriesManage, rbac.SeriesAdministracionManage},
}

// restoreEmisorAdministrationPermissions devuelve al Emisor de Comprobantes sus permisos de venta de Administración. Ese rol
// existía antes de las áreas con los permisos de venta de Contabilidad; al repartir por área se le quitan por ser de otra
// área y, si no tenía usuarios (no recibió la copia propia), quedaba sin poder emitir. Se hace una sola vez.
func restoreEmisorAdministrationPermissions(db *gorm.DB) error {
	return applyMigrationOnce(db, "rbac_emisor_admin_permissions_v1", func(tx *gorm.DB) error {
		for _, code := range []string{
			rbac.AdminSalesEmit, rbac.AdminSalesHistory, rbac.AdminSalesCatalogPick,
			rbac.AdminSalesCompaniesPick, rbac.AdminSalesLinePriceEdit,
		} {
			if err := backfillRolePermission(tx, rbac.RoleEmisorComprobantes, code); err != nil {
				return err
			}
		}
		return nil
	})
}

// backfillAdministrationOwnPermissions reparte, una sola vez, los permisos propios de Administración (copias de los de
// Contabilidad) a los roles que ya tenían el original y entraban a Administración (roles de sistema y propios).
func backfillAdministrationOwnPermissions(db *gorm.DB) error {
	return applyMigrationOnce(db, "rbac_admin_own_permissions_v1", func(tx *gorm.DB) error {
		roleHas := func(code string) (map[uint]bool, error) {
			out := map[uint]bool{}
			var p models.Permission
			if err := tx.Where("code = ?", code).First(&p).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return out, nil
				}
				return nil, err
			}
			var links []models.RolePermission
			if err := tx.Where("permission_id = ?", p.ID).Find(&links).Error; err != nil {
				return nil, err
			}
			for _, l := range links {
				out[l.RoleID] = true
			}
			return out, nil
		}
		inAdmin, err := roleHas(rbac.LegacyAccessAdministration)
		if err != nil {
			return err
		}
		for _, pair := range adminOwnPermissionPairs {
			orig, err := roleHas(pair[0])
			if err != nil {
				return err
			}
			var copyPerm models.Permission
			if err := tx.Where("code = ?", pair[1]).First(&copyPerm).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					continue
				}
				return err
			}
			for roleID := range orig {
				if !inAdmin[roleID] {
					continue
				}
				link := models.RolePermission{RoleID: roleID, PermissionID: copyPerm.ID}
				if err := tx.Where(link).FirstOrCreate(&link).Error; err != nil {
					return fmt.Errorf("permiso %s → rol %d: %w", pair[1], roleID, err)
				}
			}
		}
		return nil
	})
}

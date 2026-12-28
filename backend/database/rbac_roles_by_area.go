package database

import (
	"fmt"
	"log"
	"regexp"
	"strings"

	"miappfiber/models"
	"miappfiber/rbac"

	"gorm.io/gorm"
)

// Paso 5 de docs/permisos-por-area-propuesta-2026-12-28.md: cada rol pertenece a UNA sola área y cada usuario tiene a lo
// sumo un rol por área. Los roles que hasta hoy mezclaban permisos de varias áreas se separan SIN que nadie pierda acceso.

var areaLabels = map[string]string{
	rbac.AreaContabilidad:   "Contabilidad",
	rbac.AreaAdministracion: "Administración",
	rbac.AreaEstudio:        "Estudio",
}

// migrateRolesByArea (una sola vez, al final de la siembra):
//  1. Fija el área de cada rol: la de los roles de sistema es fija; la de un rol propio sale de a qué áreas entraba (si
//     entraba a Contabilidad, o a ninguna, es de Contabilidad; si no, de la primera a la que entraba).
//  2. Los permisos de OTRA área que el rol llevaba y usaba (porque también tenía el permiso de entrada a esa área) pasan
//     a un rol nuevo de esa área, que se asigna a los mismos usuarios. El Administrador de sistema usa los roles de
//     sistema «Administrador de Administración» y «Administrador del estudio».
//  3. Lo que el rol llevaba de un área a la que no podía entrar (nunca lo habría usado) se quita.
//  4. Cada rol queda con el permiso de entrada de SU área.
//
// El Super usuario no se toca: es el único sin área.
func migrateRolesByArea(db *gorm.DB) error {
	return applyMigrationOnce(db, "rbac_roles_by_area_v1", func(tx *gorm.DB) error {
		var perms []models.Permission
		if err := tx.Find(&perms).Error; err != nil {
			return err
		}
		codeByID := make(map[uint]string, len(perms))
		idByCode := make(map[string]uint, len(perms))
		for _, p := range perms {
			codeByID[p.ID] = p.Code
			idByCode[p.Code] = p.ID
		}

		var roles []models.Role
		if err := tx.Order("id ASC").Find(&roles).Error; err != nil {
			return err
		}
		for _, role := range roles {
			if role.Code == rbac.RoleSuperusuario {
				continue
			}
			var links []models.RolePermission
			if err := tx.Where("role_id = ?", role.ID).Find(&links).Error; err != nil {
				return err
			}
			held := map[string]bool{}
			for _, l := range links {
				if c, ok := codeByID[l.PermissionID]; ok {
					held[c] = true
				}
			}

			home := rolHomeArea(role, held)
			if err := tx.Model(&models.Role{}).Where("id = ?", role.ID).Update("area", home).Error; err != nil {
				return err
			}

			var userIDs []uint
			if err := tx.Model(&models.UserRole{}).Where("role_id = ?", role.ID).Pluck("user_id", &userIDs).Error; err != nil {
				return err
			}

			// 2. Permisos de otras áreas que el rol realmente usaba → rol de esa área.
			dropped := 0
			for _, area := range rbac.AreaCodes() {
				if area == home {
					continue
				}
				var codes []string
				for c := range held {
					if !rbac.IsLegacyAccessCode(c) && rbac.AreaOf(c) == area {
						codes = append(codes, c)
					}
				}
				if len(codes) == 0 {
					continue
				}
				usable := held[rbac.LegacyAccessCodeOf(area)] && !(role.IsSystem && home != rbac.AreaContabilidad)
				// Un rol de sistema sin usuarios no necesita copia: no hay a quién conservarle el acceso (los roles de sistema de
				// cada área ya existen).
				if usable && role.IsSystem && len(userIDs) == 0 {
					usable = false
				}
				if !usable {
					dropped += len(codes)
					continue
				}
				target, err := areaRoleFor(tx, role, area, codes, idByCode)
				if err != nil {
					return err
				}
				for _, uid := range userIDs {
					ur := models.UserRole{UserID: uid, RoleID: target}
					if err := tx.Where(ur).FirstOrCreate(&ur).Error; err != nil {
						return err
					}
				}
			}

			// 3 y 4. El rol queda solo con su área (más los comunes) y su permiso de entrada.
			for _, l := range links {
				c := codeByID[l.PermissionID]
				if !rbac.IsLegacyAccessCode(c) && !rbac.CanRoleHold(home, c) {
					if err := tx.Where("role_id = ? AND permission_id = ?", l.RoleID, l.PermissionID).Delete(&models.RolePermission{}).Error; err != nil {
						return err
					}
				}
			}
			if acc, ok := idByCode[rbac.LegacyAccessCodeOf(home)]; ok {
				rp := models.RolePermission{RoleID: role.ID, PermissionID: acc}
				if err := tx.Where(rp).FirstOrCreate(&rp).Error; err != nil {
					return err
				}
			}
			if dropped > 0 {
				log.Printf("rbac: el rol %q (%s) llevaba %d permisos de áreas a las que no entraba; se quitaron", role.Name, home, dropped)
			}
		}
		return nil
	})
}

// rolHomeArea área de un rol: la fija de los roles de sistema; la de uno propio, según a qué áreas entraba.
func rolHomeArea(role models.Role, held map[string]bool) string {
	if role.IsSystem {
		if a := rbac.RoleArea(role.Code); rbac.IsArea(a) {
			return a
		}
		return rbac.AreaContabilidad
	}
	for _, area := range rbac.AreaCodes() { // contabilidad, administración, estudio
		if held[rbac.LegacyAccessCodeOf(area)] {
			return area
		}
	}
	return rbac.AreaContabilidad
}

// areaRoleFor devuelve el rol de `area` que recibe los permisos que `src` usaba en esa área: para el Administrador de
// sistema, el rol de sistema equivalente; para los demás, un rol propio nuevo con exactamente esos permisos.
func areaRoleFor(tx *gorm.DB, src models.Role, area string, codes []string, idByCode map[string]uint) (uint, error) {
	if src.IsSystem && src.Code == rbac.RoleAdministrador {
		target := rbac.RoleAdminAdministrador
		if area == rbac.AreaEstudio {
			target = rbac.RoleEstudioAdministrador
		}
		var r models.Role
		if err := tx.Where("code = ?", target).First(&r).Error; err == nil {
			return r.ID, nil
		}
	}
	name := fmt.Sprintf("%s (%s)", src.Name, areaLabels[area])
	code, err := uniqueRoleCode(tx, name)
	if err != nil {
		return 0, err
	}
	nr := models.Role{
		Code:        code,
		Name:        name,
		Description: fmt.Sprintf("Creado al separar los roles por área: lo que «%s» podía hacer en %s.", src.Name, areaLabels[area]),
		IsSystem:    false,
		Area:        area,
	}
	if err := tx.Create(&nr).Error; err != nil {
		return 0, err
	}
	want := append(append([]string(nil), codes...), rbac.LegacyAccessCodeOf(area))
	for c := range commonHeld(src, tx, idByCode) {
		want = append(want, c)
	}
	seen := map[string]bool{}
	for _, c := range want {
		id, ok := idByCode[c]
		if !ok || seen[c] {
			continue
		}
		seen[c] = true
		if err := tx.Create(&models.RolePermission{RoleID: nr.ID, PermissionID: id}).Error; err != nil {
			return 0, err
		}
	}
	return nr.ID, nil
}

// commonHeld permisos comunes que el rol de origen llevaba (se copian al rol nuevo).
func commonHeld(src models.Role, tx *gorm.DB, idByCode map[string]uint) map[string]bool {
	out := map[string]bool{}
	var ids []uint
	tx.Model(&models.RolePermission{}).Where("role_id = ?", src.ID).Pluck("permission_id", &ids)
	have := map[uint]bool{}
	for _, id := range ids {
		have[id] = true
	}
	for c, id := range idByCode {
		if rbac.IsCommonCode(c) && have[id] {
			out[c] = true
		}
	}
	return out
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// uniqueRoleCode identificador interno único a partir del nombre.
func uniqueRoleCode(tx *gorm.DB, name string) (string, error) {
	base := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(asciiFold(name)), "_"), "_")
	if base == "" || base[0] < 'a' || base[0] > 'z' {
		base = "rol_" + base
	}
	if len(base) > 55 {
		base = strings.TrimRight(base[:55], "_")
	}
	for i := 0; i < 200; i++ {
		candidate := base
		if i > 0 {
			candidate = fmt.Sprintf("%s_%d", base, i+1)
		}
		var n int64
		if err := tx.Model(&models.Role{}).Where("code = ?", candidate).Count(&n).Error; err != nil {
			return "", err
		}
		if n == 0 {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("no se pudo generar un identificador único para el rol %q", name)
}

// asciiFold quita tildes y la ñ para el identificador interno.
func asciiFold(s string) string {
	r := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
		"Á", "a", "É", "e", "Í", "i", "Ó", "o", "Ú", "u", "Ñ", "n")
	return r.Replace(s)
}

// retireAreaAccessPermissions borra los antiguos permisos de entrada a un área (y sus vínculos con los roles): desde el
// paso 6 la entrada a un área se deriva de tener un rol de esa área. Se ejecuta después de todas las migraciones que
// todavía los leen; en una base nueva no hace nada.
func retireAreaAccessPermissions(db *gorm.DB) error {
	var perms []models.Permission
	if err := db.Where("code IN ?", rbac.LegacyAccessCodes()).Find(&perms).Error; err != nil {
		return err
	}
	for _, p := range perms {
		if err := db.Where("permission_id = ?", p.ID).Delete(&models.RolePermission{}).Error; err != nil {
			return fmt.Errorf("retirar permiso %s: %w", p.Code, err)
		}
		if err := db.Delete(&models.Permission{}, p.ID).Error; err != nil {
			return fmt.Errorf("retirar permiso %s: %w", p.Code, err)
		}
	}
	return nil
}

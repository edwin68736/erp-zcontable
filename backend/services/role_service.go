package services

import (
	"errors"
	"fmt"

	"miappfiber/database"
	"miappfiber/models"
	"miappfiber/rbac"

	"gorm.io/gorm"
)

type RoleService struct{}

func NewRoleService() *RoleService {
	return &RoleService{}
}

func (s *RoleService) List() ([]models.Role, error) {
	var roles []models.Role
	if err := database.DB.Order("is_system DESC, id ASC").Find(&roles).Error; err != nil {
		return nil, err
	}
	if err := s.attachRoleListCounts(roles); err != nil {
		return nil, err
	}
	return roles, nil
}

func (s *RoleService) GetByID(id uint) (*models.Role, error) {
	var r models.Role
	if err := database.DB.Preload("Permissions", func(db *gorm.DB) *gorm.DB {
		return db.Order("permissions.code ASC")
	}).First(&r, id).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *RoleService) ReplaceRolePermissions(roleID uint, permissionIDs []uint) error {
	var role models.Role
	if err := database.DB.First(&role, roleID).Error; err != nil {
		return err
	}
	var perms []models.Permission
	if len(permissionIDs) > 0 {
		if err := database.DB.Where("id IN ?", permissionIDs).Find(&perms).Error; err != nil {
			return err
		}
		if len(perms) != len(permissionIDs) {
			return errors.New("algunos permisos no existen")
		}
	}
	// Un rol de un área solo lleva permisos de esa área (más los comunes).
	if rbac.IsArea(role.Area) {
		for _, p := range perms {
			if !rbac.CanRoleHold(role.Area, p.Code) {
				return fmt.Errorf("el permiso «%s» pertenece a otra área: el rol «%s» es de %s", p.Name, role.Name, roleAreaLabel(role.Area))
			}
		}
	}
	if err := database.DB.Model(&role).Association("Permissions").Replace(perms); err != nil {
		return err
	}
	s.invalidateUsersWithRole(roleID)
	return nil
}

func (s *RoleService) invalidateUsersWithRole(roleID uint) {
	var userIDs []uint
	_ = database.DB.Model(&models.UserRole{}).Where("role_id = ?", roleID).Pluck("user_id", &userIDs)
	for _, uid := range userIDs {
		Authz().InvalidateUser(uid)
	}
}

// roleAreaLabel nombre de un área para mensajes.
func roleAreaLabel(area string) string {
	switch area {
	case rbac.AreaContabilidad:
		return "Contabilidad"
	case rbac.AreaAdministracion:
		return "Administración"
	case rbac.AreaEstudio:
		return "Estudio"
	}
	return "todas las áreas"
}

// CatalogModules permisos agrupados por módulo (y subgrupo) para la UI matriz. Con `area` solo los que puede llevar un
// rol de esa área.
func (s *RoleService) CatalogModules(area string) ([]models.Module, error) {
	var mods []models.Module
	if err := database.DB.Where("active = ?", true).Order("sort_order ASC, id ASC").Preload("Permissions", func(db *gorm.DB) *gorm.DB {
		return db.Order("permissions.sort_order ASC, permissions.id ASC")
	}).Find(&mods).Error; err != nil {
		return nil, err
	}
	out := make([]models.Module, 0, len(mods))
	for _, m := range mods {
		kept := make([]models.Permission, 0, len(m.Permissions))
		for _, p := range m.Permissions {
			if rbac.IsArea(area) && !rbac.CanRoleHold(area, p.Code) {
				continue
			}
			kept = append(kept, p)
		}
		if len(kept) == 0 {
			continue
		}
		m.Permissions = kept
		out = append(out, m)
	}
	return out, nil
}

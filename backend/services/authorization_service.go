package services

import (
	"sync"
	"time"

	"miappfiber/database"
	"miappfiber/models"
	"miappfiber/rbac"
)

// userActiveTTL cuánto se recuerda que un usuario está activo antes de volver a preguntarlo a la base.
const userActiveTTL = 30 * time.Second

type userActiveEntry struct {
	active     bool
	mustChange bool
	at         time.Time
}

// AuthorizationService resuelve permisos con caché en memoria por usuario.
type AuthorizationService struct {
	mu    sync.RWMutex
	cache map[uint]map[string]struct{} // userID -> set de códigos permission
	// active recuerda unos segundos si el usuario sigue activo (para no consultar la base en cada petición).
	active map[uint]userActiveEntry
	now    func() time.Time
}

func NewAuthorizationService() *AuthorizationService {
	return &AuthorizationService{
		cache:  make(map[uint]map[string]struct{}),
		active: make(map[uint]userActiveEntry),
		now:    time.Now,
	}
}

var globalAuthz = NewAuthorizationService()

// Authz instancia global (inyección simple; invalidar tras cambios RBAC).
func Authz() *AuthorizationService {
	return globalAuthz
}

// InvalidateUser borra la caché de un usuario.
func (s *AuthorizationService) InvalidateUser(userID uint) {
	s.mu.Lock()
	delete(s.cache, userID)
	delete(s.active, userID)
	s.mu.Unlock()
}

// UserActive true si el usuario existe y está activo. Un usuario desactivado o eliminado pierde el acceso aunque su
// token todavía no haya vencido (el resultado se recuerda 30 s y se descarta al editar al usuario).
func (s *AuthorizationService) UserActive(userID uint) bool {
	active, _ := s.UserAccess(userID)
	return active
}

// UserAccess indica si el usuario está activo y si debe cambiar su contraseña antes de seguir (la puso un administrador).
func (s *AuthorizationService) UserAccess(userID uint) (active bool, mustChangePassword bool) {
	s.mu.RLock()
	e, ok := s.active[userID]
	s.mu.RUnlock()
	if ok && s.now().Sub(e.at) < userActiveTTL {
		return e.active, e.mustChange
	}
	var u models.User
	found := database.DB.Select("id", "active", "must_change_password").First(&u, userID).Error == nil
	entry := userActiveEntry{active: found && u.Active, mustChange: found && u.MustChangePassword, at: s.now()}
	s.mu.Lock()
	s.active[userID] = entry
	s.mu.Unlock()
	return entry.active, entry.mustChange
}

// InvalidateAll vacía toda la caché (p. ej. cambio masivo de permisos).
func (s *AuthorizationService) InvalidateAll() {
	s.mu.Lock()
	s.cache = make(map[uint]map[string]struct{})
	s.active = make(map[uint]userActiveEntry)
	s.mu.Unlock()
}

// HasPermission true si el usuario tiene el permiso vía user_roles → role_permissions.
func (s *AuthorizationService) HasPermission(userID uint, permissionCode string) bool {
	set, err := s.permissionSetForUser(userID)
	if err != nil || set == nil {
		return false
	}
	_, ok := set[permissionCode]
	return ok
}

// HasAnyPermission true si tiene al menos uno de los permisos (códigos vacíos se ignoran).
func (s *AuthorizationService) HasAnyPermission(userID uint, permissionCodes ...string) bool {
	if len(permissionCodes) == 0 {
		return true
	}
	set, err := s.permissionSetForUser(userID)
	if err != nil || set == nil {
		return false
	}
	for _, c := range permissionCodes {
		if c == "" {
			continue
		}
		if _, ok := set[c]; ok {
			return true
		}
	}
	return false
}

// HasAllPermissions true si tiene todos los permisos indicados (códigos vacíos se ignoran).
func (s *AuthorizationService) HasAllPermissions(userID uint, permissionCodes ...string) bool {
	set, err := s.permissionSetForUser(userID)
	if err != nil || set == nil {
		return false
	}
	for _, c := range permissionCodes {
		if c == "" {
			continue
		}
		if _, ok := set[c]; !ok {
			return false
		}
	}
	return true
}

func (s *AuthorizationService) PermissionCodesForUser(userID uint) ([]string, error) {
	set, err := s.permissionSetForUser(userID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	return out, nil
}

func (s *AuthorizationService) permissionSetForUser(userID uint) (map[string]struct{}, error) {
	s.mu.RLock()
	if set, ok := s.cache[userID]; ok {
		s.mu.RUnlock()
		return set, nil
	}
	s.mu.RUnlock()

	set, err := s.loadPermissionSet(userID)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.cache[userID] = set
	s.mu.Unlock()
	return set, nil
}

func (s *AuthorizationService) loadPermissionSet(userID uint) (map[string]struct{}, error) {
	var codes []string
	err := database.DB.
		Table("permissions").
		Select("permissions.code").
		Joins("JOIN role_permissions rp ON rp.permission_id = permissions.id").
		Joins("JOIN user_roles ur ON ur.role_id = rp.role_id").
		Where("ur.user_id = ?", userID).
		Group("permissions.code").
		Pluck("permissions.code", &codes).Error
	if err != nil {
		return nil, err
	}

	out := make(map[string]struct{}, len(codes)+3)
	for _, c := range codes {
		out[c] = struct{}{}
	}
	// La entrada a cada área se deriva de los roles: tener un rol del área (el Super usuario es de todas) abre su Home.
	var areas []string
	if err := database.DB.Table("roles").
		Joins("JOIN user_roles ur ON ur.role_id = roles.id").
		Where("ur.user_id = ?", userID).
		Group("roles.area").
		Pluck("roles.area", &areas).Error; err != nil {
		return nil, err
	}
	for _, a := range areas {
		if a == rbac.AreaTodas {
			for _, x := range rbac.AreaCodes() {
				out[rbac.AccessCodeOf(x)] = struct{}{}
			}
			continue
		}
		if c := rbac.AccessCodeOf(a); c != "" {
			out[c] = struct{}{}
		}
	}
	return out, nil
}

package services

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"miappfiber/database"
	"miappfiber/models"
	"miappfiber/rbac"

	"gorm.io/gorm"
)

type UserService struct{}

func NewUserService() *UserService {
	return &UserService{}
}

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,32}$`)

func randomPassword(length int) string {
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, length)
	for i := range b {
		var x [1]byte
		_, _ = rand.Read(x[:])
		b[i] = chars[int(x[0])%len(chars)]
	}
	return string(b)
}

func (s *UserService) List() ([]models.User, error) {
	var users []models.User
	if err := database.DB.Preload("Roles").Order("id ASC").Find(&users).Error; err != nil {
		return nil, err
	}
	if err := AttachEffectivePermissionCodes(users); err != nil {
		return nil, err
	}
	return users, nil
}

func (s *UserService) GetByID(id uint) (*models.User, error) {
	var u models.User
	if err := database.DB.Preload("Roles").First(&u, id).Error; err != nil {
		return nil, err
	}
	arr := []models.User{u}
	if err := AttachEffectivePermissionCodes(arr); err != nil {
		return nil, err
	}
	return &arr[0], nil
}

func roleByID(db *gorm.DB, id uint) (*models.Role, error) {
	var r models.Role
	if err := db.First(&r, id).Error; err != nil {
		return nil, err
	}
	return &r, nil
}

// rolesForUser valida y carga los roles de un usuario: existen, a lo sumo UNO por área, y el Super usuario (sin área) va
// solo. Devuelve los roles en el orden pedido.
func rolesForUser(db *gorm.DB, roleIDs []uint) ([]models.Role, error) {
	var roles []models.Role
	seenID := map[uint]bool{}
	perArea := map[string]string{}
	for _, id := range roleIDs {
		if id == 0 || seenID[id] {
			continue
		}
		seenID[id] = true
		role, err := roleByID(db, id)
		if err != nil {
			return nil, errors.New("rol inválido")
		}
		if role.Area != "" && role.Area != rbac.AreaTodas {
			if other, dup := perArea[role.Area]; dup {
				return nil, fmt.Errorf("un usuario solo puede tener un rol por área: ya tiene «%s» en %s, y se pidió también «%s»", other, role.Area, role.Name)
			}
			perArea[role.Area] = role.Name
		}
		roles = append(roles, *role)
	}
	if len(roles) == 0 {
		return nil, errors.New("elija al menos un rol")
	}
	if len(roles) > 1 {
		for _, r := range roles {
			if r.Area == rbac.AreaTodas {
				return nil, errors.New("el rol «" + r.Name + "» ya da acceso a todas las áreas: no se combina con otros roles")
			}
		}
	}
	return roles, nil
}

// Create devuelve el usuario y, si se generó contraseña aleatoria, su texto en claro (solo para mostrar una vez).
// roleIDs: roles RBAC (tabla roles), a lo sumo uno por área; si viene vacío se usa el rol predeterminado.
func (s *UserService) Create(username, name, emailStr, password string, roleIDs []uint, dni, phone, address string, active bool) (*models.User, string, error) {
	username = strings.TrimSpace(username)
	name = strings.TrimSpace(name)
	emailStr = strings.TrimSpace(emailStr)
	password = strings.TrimSpace(password)
	dni = strings.TrimSpace(dni)
	phone = strings.TrimSpace(phone)
	address = strings.TrimSpace(address)

	if name == "" || username == "" {
		return nil, "", errors.New("nombre y usuario son requeridos")
	}
	if !usernamePattern.MatchString(username) {
		return nil, "", errors.New("usuario inválido: 3-32 caracteres (letras, números, . _ -)")
	}

	var emailPtr *string
	if emailStr != "" {
		emailPtr = &emailStr
	}

	generatedPlain := ""
	if password == "" {
		password = randomPassword(12)
		generatedPlain = password
	} else if err := ValidatePasswordPolicy(password, username); err != nil {
		return nil, "", err
	}

	var exists int64
	if err := database.DB.Model(&models.User{}).Where("username = ?", username).Count(&exists).Error; err != nil {
		return nil, "", err
	}
	if exists > 0 {
		return nil, "", errors.New("ese nombre de usuario ya está en uso")
	}
	if emailPtr != nil {
		if err := database.DB.Model(&models.User{}).Where("email = ?", *emailPtr).Count(&exists).Error; err != nil {
			return nil, "", err
		}
		if exists > 0 {
			return nil, "", errors.New("ese correo ya está registrado")
		}
	}

	if len(roleIDs) == 0 {
		def, err := NewRoleService().GetDefaultRole()
		if err != nil {
			return nil, "", err
		}
		roleIDs = []uint{def.ID}
	}
	roles, err := rolesForUser(database.DB, roleIDs)
	if err != nil {
		return nil, "", err
	}

	u := &models.User{
		Name:     name,
		Username: username,
		Email:    emailPtr,
		Active:   active,
		// La contraseña la eligió quien crea la cuenta (o se generó sola): la persona la cambia al entrar.
		MustChangePassword: true,
		DNI:                dni,
		Phone:              phone,
		Address:            address,
	}
	if err := u.SetPassword(password); err != nil {
		return nil, "", err
	}
	if err := database.DB.Create(u).Error; err != nil {
		return nil, "", err
	}
	if err := database.DB.Model(u).Association("Roles").Replace(roles); err != nil {
		return nil, "", err
	}
	Authz().InvalidateUser(u.ID)
	if err := database.DB.Preload("Roles").First(u, u.ID).Error; err != nil {
		return nil, "", err
	}
	return u, generatedPlain, nil
}

// Update actualiza datos del usuario. Si roleID > 0, reemplaza los roles RBAC por ese único rol.
func (s *UserService) Update(id uint, username, name, emailStr, password string, roleIDs []uint, active *bool, dni, phone, address *string) (*models.User, error) {
	u, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}

	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("el usuario es requerido")
	}
	if !usernamePattern.MatchString(username) {
		return nil, errors.New("usuario inválido: 3-32 caracteres (letras, números, . _ -)")
	}
	if username != u.Username {
		var cnt int64
		if err := database.DB.Model(&models.User{}).Where("username = ? AND id <> ?", username, id).Count(&cnt).Error; err != nil {
			return nil, err
		}
		if cnt > 0 {
			return nil, errors.New("ese nombre de usuario ya está en uso")
		}
	}
	u.Username = username

	if name = strings.TrimSpace(name); name != "" {
		u.Name = name
	}

	emailStr = strings.TrimSpace(emailStr)
	if emailStr == "" {
		u.Email = nil
	} else {
		var cnt int64
		if err := database.DB.Model(&models.User{}).Where("email = ? AND id <> ?", emailStr, id).Count(&cnt).Error; err != nil {
			return nil, err
		}
		if cnt > 0 {
			return nil, errors.New("ese correo ya está registrado")
		}
		u.Email = &emailStr
	}

	if active != nil {
		u.Active = *active
	}
	if dni != nil {
		u.DNI = strings.TrimSpace(*dni)
	}
	if phone != nil {
		u.Phone = strings.TrimSpace(*phone)
	}
	if address != nil {
		u.Address = strings.TrimSpace(*address)
	}
	if password = strings.TrimSpace(password); password != "" {
		if err := ValidatePasswordPolicy(password, u.Username); err != nil {
			return nil, err
		}
		if err := u.SetPassword(password); err != nil {
			return nil, err
		}
		// La puso un administrador: la persona debe cambiarla antes de seguir usando el sistema.
		u.MustChangePassword = true
	}

	if err := database.DB.Save(u).Error; err != nil {
		return nil, err
	}

	if roleIDs != nil {
		roles, err := rolesForUser(database.DB, roleIDs)
		if err != nil {
			return nil, err
		}
		if err := database.DB.Model(u).Association("Roles").Replace(roles); err != nil {
			return nil, err
		}
		Authz().InvalidateUser(u.ID)
	}

	if err := database.DB.Preload("Roles").First(u, u.ID).Error; err != nil {
		return nil, err
	}
	return u, nil
}

func (s *UserService) Delete(id uint) error {
	var user models.User
	if err := database.DB.Preload("Roles").First(&user, id).Error; err != nil {
		return err
	}
	if Authz().HasPermission(id, rbac.AccessStudio) {
		n, err := CountOtherUsersWithPermission(database.DB, rbac.AccessStudio, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return errors.New("no se puede eliminar el último usuario con alcance global del estudio")
		}
	}
	Authz().InvalidateUser(id)
	return database.DB.Delete(&models.User{}, id).Error
}

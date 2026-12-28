package controllers

import (
	"strconv"

	"miappfiber/models"
	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

type UserController struct {
	userService *services.UserService
}

func NewUserController() *UserController {
	return &UserController{
		userService: NewUserServiceWrapper(),
	}
}

// NewUserServiceWrapper existe para aislar la dependencia directa en services,
// facilitando pruebas si se requiere.
func NewUserServiceWrapper() *services.UserService {
	return services.NewUserService()
}

// ---- API ----

func (ctrl *UserController) ListAPI(c fiber.Ctx) error {
	users, err := ctrl.userService.List()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": users})
}

// DirectoryAPI lista los usuarios sin datos personales (DNI, teléfono, dirección, correo): solo lo necesario para elegir a
// alguien al asignar equipos o responsables. La lista completa (/users) es del área Estudio.
func (ctrl *UserController) DirectoryAPI(c fiber.Ctx) error {
	users, err := ctrl.userService.List()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	out := make([]models.User, 0, len(users))
	for _, u := range users {
		out = append(out, models.User{ID: u.ID, Name: u.Name, Username: u.Username, Active: u.Active, Roles: u.Roles, PermissionCodes: u.PermissionCodes})
	}
	return c.JSON(fiber.Map{"data": out})
}

func (ctrl *UserController) GetAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	u, err := ctrl.userService.GetByID(uint(id))
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Usuario no encontrado"})
	}
	return c.JSON(u)
}

func (ctrl *UserController) CreateAPI(c fiber.Ctx) error {
	var body struct {
		Username string `json:"username"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		// RoleIDs un rol por área (Contabilidad, Administración, Estudio). RoleID es la forma antigua (un solo rol).
		RoleIDs []uint `json:"role_ids"`
		RoleID  uint   `json:"role_id"`
		Active  *bool  `json:"active"`
		DNI     string `json:"dni"`
		Phone   string `json:"phone"`
		Address string `json:"address"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	active := true
	if body.Active != nil {
		active = *body.Active
	}
	u, generated, err := ctrl.userService.Create(body.Username, body.Name, body.Email, body.Password, roleIDsFromBody(body.RoleIDs, body.RoleID), body.DNI, body.Phone, body.Address, active)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	u, _ = ctrl.userService.GetByID(u.ID)
	resp := fiber.Map{
		"id":         u.ID,
		"name":       u.Name,
		"username":   u.Username,
		"roles":      u.Roles,
		"active":     u.Active,
		"dni":        u.DNI,
		"phone":      u.Phone,
		"address":    u.Address,
		"created_at": u.CreatedAt,
		"updated_at": u.UpdatedAt,
	}
	if u.Email != nil {
		resp["email"] = *u.Email
	}
	if generated != "" {
		resp["generated_password"] = generated
	}
	return c.Status(fiber.StatusCreated).JSON(resp)
}

func (ctrl *UserController) UpdateAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	var body struct {
		Username string  `json:"username"`
		Name     string  `json:"name"`
		Email    string  `json:"email"`
		Password string  `json:"password"`
		RoleIDs  []uint  `json:"role_ids"`
		RoleID   *uint   `json:"role_id"`
		Active   *bool   `json:"active"`
		DNI      *string `json:"dni"`
		Phone    *string `json:"phone"`
		Address  *string `json:"address"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	u, err := ctrl.userService.Update(uint(id), body.Username, body.Name, body.Email, body.Password, updateRoleIDs(body.RoleIDs, body.RoleID), body.Active, body.DNI, body.Phone, body.Address)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	// Si lo desactivaron, o le cambiaron la contraseña, sus sesiones abiertas se cierran enseguida.
	if (body.Active != nil && !*body.Active) || body.Password != "" {
		reason := services.SessionRevokedPassword
		if body.Active != nil && !*body.Active {
			reason = services.SessionRevokedDeactivate
		}
		services.Sessions().RevokeUser(u.ID, "", reason)
	}
	// Bitácora de seguridad: un administrador cambió la contraseña de otro usuario.
	if body.Password != "" {
		actor, _ := getUserID(c)
		services.NewAuthSecurityService().Record(models.AuthEventPasswordReset, u.ID, u.Username, clientIP(c), c.Get("User-Agent"),
			"restablecida por el usuario #"+strconv.FormatUint(uint64(actor), 10))
	}
	return c.JSON(u)
}

func (ctrl *UserController) DeleteAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.userService.Delete(uint(id)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"message": "Eliminado"})
}

// roleIDsFromBody roles pedidos al crear: la lista (un rol por área) o, en su forma antigua, un solo rol.
func roleIDsFromBody(ids []uint, legacy uint) []uint {
	if len(ids) > 0 {
		return ids
	}
	if legacy > 0 {
		return []uint{legacy}
	}
	return nil
}

// updateRoleIDs roles pedidos al editar: nil = no cambian; una lista vacía enviada a propósito es un error (elija al
// menos un rol) que valida el servicio.
func updateRoleIDs(ids []uint, legacy *uint) []uint {
	if ids != nil {
		return ids
	}
	if legacy != nil && *legacy > 0 {
		return []uint{*legacy}
	}
	return nil
}

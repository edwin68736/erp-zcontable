package access

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/store"

	"github.com/gofiber/fiber/v3"
)

// Handler rutas de gestión de accesos (personal).
type Handler struct {
	r   Reader
	cfg kernel.Config
	now func() time.Time
}

// Register monta las rutas sobre un router YA protegido por JWTProtected y RequirePermission(estudio.client_access.manage)
// (lo hace routes.go con el grupo /api/client-access). cfg aporta la vigencia de la clave temporal.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), cfg: d.Cfg, now: d.Now}
	r.Post("/accounts", h.Create)
	r.Get("/accounts", h.Search)
	r.Get("/companies/:companyId/accounts", h.ListByCompany)
	r.Post("/accounts/:id/reset-password", h.ResetPassword)
	r.Post("/accounts/:id/unlock", h.Unlock)
	r.Post("/accounts/:id/companies", h.LinkCompany)
	r.Delete("/accounts/:id/companies/:companyId", h.UnlinkCompany)
	r.Post("/accounts/:id/revoke-sessions", h.RevokeSessions)
	r.Post("/accounts/:id/active", h.SetActive)
	r.Get("/accounts/:id/devices", h.ListDevices)
	r.Post("/accounts/:id/devices/:deviceId/revoke", h.RevokeDevice)
}

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,59}$`)

// actor el usuario del personal que hace la acción (lo deja el JWT del ERP en el contexto; no se importa su middleware).
func actor(c fiber.Ctx) *uint {
	switch v := c.Locals("user_id").(type) {
	case uint:
		return &v
	case int:
		if v > 0 {
			u := uint(v)
			return &u
		}
	}
	return nil
}

func (h *Handler) audit(c fiber.Ctx, accountID uint, companyID *uint, action string) {
	_ = h.r.Log(store.ClientAccessLog{ClientAccountID: accountID, CompanyID: companyID, ActorUserID: actor(c), Action: action,
		IP: kernel.RemoteIP(c), CreatedAt: h.now()})
}

func (h *Handler) auditResource(c fiber.Ctx, accountID uint, action, resource, resourceID string) {
	_ = h.r.Log(store.ClientAccessLog{ClientAccountID: accountID, ActorUserID: actor(c), Action: action, Resource: resource,
		ResourceID: resourceID, IP: kernel.RemoteIP(c), CreatedAt: h.now()})
}

func parseUint(s string) (uint, bool) {
	n, err := strconv.ParseUint(s, 10, 64)
	return uint(n), err == nil && n > 0
}

func (h *Handler) toDTO(a *store.ClientAccount, withCompanies bool) (AccountDTO, error) {
	now := h.now()
	n, err := h.r.ActiveSessions(a.ID, now)
	if err != nil {
		return AccountDTO{}, err
	}
	dto := AccountDTO{ID: a.ID, Username: a.Username, Name: a.Name, Phone: a.Phone, Active: a.Active,
		Locked:             a.LockedUntil != nil && a.LockedUntil.After(now),
		MustChangePassword: a.MustChangePassword, TempPasswordExpiresAt: a.TempPasswordExpiresAt,
		TermsAccepted: a.TermsAcceptedAt != nil && a.PrivacyAcceptedAt != nil, LastLoginAt: a.LastLoginAt,
		ActiveSessions: n, CreatedAt: a.CreatedAt}
	if withCompanies {
		if dto.Companies, err = h.r.CompaniesOf(a.ID); err != nil {
			return AccountDTO{}, err
		}
	}
	return dto, nil
}

func (h *Handler) findAccount(c fiber.Ctx) (*store.ClientAccount, error, bool) {
	id, ok := parseUint(c.Params("id"))
	if !ok {
		return nil, kernel.NotFound(c), false
	}
	acc, err := h.r.Account(id)
	if err != nil {
		return nil, kernel.ServerError(c, err), false
	}
	if acc == nil {
		return nil, kernel.NotFound(c), false
	}
	return acc, nil, true
}

const tempNotice = "Entregue el usuario y esta clave temporal al cliente por WhatsApp. Se muestra una sola vez y vence en 72 horas; el cliente deberá crear su propia contraseña."

// Create crea el acceso: usuario + empresas vinculadas + clave temporal de 12 caracteres (se devuelve UNA vez).
func (h *Handler) Create(c fiber.Ctx) error {
	var req CreateRequest
	if len(c.Body()) == 0 || json.Unmarshal(c.Body(), &req) != nil {
		return kernel.BadRequest(c, "invalid_body", "Datos no válidos.")
	}
	username := strings.ToLower(strings.TrimSpace(req.Username))
	name := strings.TrimSpace(req.Name)
	if !usernameRe.MatchString(username) {
		return kernel.BadRequest(c, "invalid_username", "El usuario debe tener de 3 a 60 caracteres: letras, números, punto, guion o guion bajo.")
	}
	if name == "" || len(name) > 255 {
		return kernel.BadRequest(c, "invalid_name", "Escriba el nombre de la persona.")
	}
	ids := dedupe(req.CompanyIDs)
	if len(ids) == 0 {
		return kernel.BadRequest(c, "company_required", "Indique al menos una empresa para vincular.")
	}
	found, err := h.r.Companies(ids)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if len(found) != len(ids) {
		return kernel.BadRequest(c, "company_invalid", "Alguna empresa no existe o no es cliente del estudio.")
	}
	if taken, err := h.r.UsernameTaken(username); err != nil {
		return kernel.ServerError(c, err)
	} else if taken {
		return kernel.Fail(c, fiber.StatusConflict, "username_taken", "Ese usuario ya existe. Elija otro nombre de usuario o, si es la misma persona, vincúlela desde «Vincular usuario existente».")
	}
	temp, err := kernel.GenerateTempPassword()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	hash, err := kernel.HashPassword(temp)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	now := h.now()
	expires := now.Add(h.cfg.TempPasswordTTL)
	acc := &store.ClientAccount{Username: username, Name: name, Phone: strings.TrimSpace(req.Phone), PasswordHash: hash,
		MustChangePassword: true, TempPasswordExpiresAt: &expires, Active: true, CreatedByUserID: actor(c)}
	if err := h.r.Create(acc, ids, actor(c), now); err != nil {
		return kernel.ServerError(c, err)
	}
	h.audit(c, acc.ID, nil, "staff.account_created")
	dto, err := h.toDTO(acc, true)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.Created(c, CredentialsDTO{Account: dto, TemporaryPassword: temp, TempPasswordExpiresAt: expires, Notice: tempNotice})
}

func dedupe(ids []uint) []uint {
	seen := map[uint]bool{}
	var out []uint
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ListByCompany cuentas con acceso a una empresa (para la ficha de la empresa).
func (h *Handler) ListByCompany(c fiber.Ctx) error {
	companyID, ok := parseUint(c.Params("companyId"))
	if !ok {
		return kernel.NotFound(c)
	}
	if cos, err := h.r.Companies([]uint{companyID}); err != nil {
		return kernel.ServerError(c, err)
	} else if len(cos) == 0 {
		return kernel.NotFound(c)
	}
	rows, err := h.r.AccountsOfCompany(companyID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := make([]AccountDTO, 0, len(rows))
	for i := range rows {
		dto, err := h.toDTO(&rows[i].ClientAccount, false)
		if err != nil {
			return kernel.ServerError(c, err)
		}
		dto.Active = rows[i].Active && rows[i].LinkActive // el acceso a ESTA empresa solo funciona si ambos están activos
		out = append(out, dto)
	}
	return kernel.OK(c, out)
}

// ResetPassword restablece la contraseña: nueva clave temporal (72 h), desbloquea y cierra todas sus sesiones.
func (h *Handler) ResetPassword(c fiber.Ctx) error {
	acc, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	temp, err := kernel.GenerateTempPassword()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	hash, err := kernel.HashPassword(temp)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	now := h.now()
	expires := now.Add(h.cfg.TempPasswordTTL)
	if err := h.r.SetTempPassword(acc.ID, hash, expires, now); err != nil {
		return kernel.ServerError(c, err)
	}
	h.audit(c, acc.ID, nil, "staff.password_reset")
	fresh, err := h.r.Account(acc.ID)
	if err != nil || fresh == nil {
		return kernel.ServerError(c, err)
	}
	dto, err := h.toDTO(fresh, true)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, CredentialsDTO{Account: dto, TemporaryPassword: temp, TempPasswordExpiresAt: expires, Notice: tempNotice})
}

// Unlock quita el bloqueo por intentos fallidos.
func (h *Handler) Unlock(c fiber.Ctx) error {
	acc, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	if err := h.r.Unlock(acc.ID); err != nil {
		return kernel.ServerError(c, err)
	}
	h.audit(c, acc.ID, nil, "staff.account_unlocked")
	return kernel.OK(c, fiber.Map{"ok": true})
}

// LinkCompany vincula (o reactiva) una empresa a la cuenta.
func (h *Handler) LinkCompany(c fiber.Ctx) error {
	acc, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	var req LinkRequest
	if len(c.Body()) == 0 || json.Unmarshal(c.Body(), &req) != nil || req.CompanyID == 0 {
		return kernel.BadRequest(c, "invalid_body", "Indique la empresa.")
	}
	if cos, err := h.r.Companies([]uint{req.CompanyID}); err != nil {
		return kernel.ServerError(c, err)
	} else if len(cos) == 0 {
		return kernel.BadRequest(c, "company_invalid", "La empresa no existe o no es cliente del estudio.")
	}
	if err := h.r.Link(acc.ID, req.CompanyID, actor(c), h.now()); err != nil {
		return kernel.ServerError(c, err)
	}
	co := req.CompanyID
	h.audit(c, acc.ID, &co, "staff.company_linked")
	return kernel.OK(c, fiber.Map{"ok": true})
}

// UnlinkCompany quita el acceso a una empresa (conserva el historial del vínculo, inactivo).
func (h *Handler) UnlinkCompany(c fiber.Ctx) error {
	acc, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	companyID, okc := parseUint(c.Params("companyId"))
	if !okc {
		return kernel.NotFound(c)
	}
	found, err := h.r.Unlink(acc.ID, companyID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !found {
		return kernel.NotFound(c)
	}
	h.audit(c, acc.ID, &companyID, "staff.company_unlinked")
	return kernel.OK(c, fiber.Map{"ok": true})
}

// RevokeSessions cierra todas las sesiones de la cuenta (el access vigente caduca solo en ≤ 15 min).
func (h *Handler) RevokeSessions(c fiber.Ctx) error {
	acc, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	if err := h.r.RevokeSessions(acc.ID, "revoked_by_staff", h.now()); err != nil {
		return kernel.ServerError(c, err)
	}
	h.audit(c, acc.ID, nil, "staff.sessions_revoked")
	return kernel.OK(c, fiber.Map{"ok": true})
}

// SetActive desactiva o reactiva la cuenta; al desactivar cierra sus sesiones.
func (h *Handler) SetActive(c fiber.Ctx) error {
	acc, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	var req ActiveRequest
	if len(c.Body()) == 0 || json.Unmarshal(c.Body(), &req) != nil {
		return kernel.BadRequest(c, "invalid_body", "Indique si la cuenta queda activa.")
	}
	if err := h.r.SetActive(acc.ID, req.Active); err != nil {
		return kernel.ServerError(c, err)
	}
	action := "staff.account_activated"
	if !req.Active {
		action = "staff.account_deactivated"
		if err := h.r.RevokeSessions(acc.ID, "account_deactivated", h.now()); err != nil {
			return kernel.ServerError(c, err)
		}
	}
	h.audit(c, acc.ID, nil, action)
	return kernel.OK(c, fiber.Map{"ok": true})
}

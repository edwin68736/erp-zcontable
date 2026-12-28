package team

import (
	"log"
	"net/http"
	"os"

	"miappfiber/clientapi/kernel"

	"github.com/gofiber/fiber/v3"
)

// Handler GET /team.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /team.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/team", d.Guards.Session, d.Guards.Company, h.Get)
	r.Get("/team/:role/photo", d.Guards.Session, d.Guards.Company, h.Photo)
}

// Roles de la URL de la foto: la persona NUNCA se identifica por su id de usuario, sino por su rol en la empresa activa, así
// que no hay forma de pedir la foto de alguien que no sea el equipo de la propia empresa.
const (
	roleAccountant = "accountant"
	roleAssistant  = "assistant"
)

func member(p profileRow, fallbackRole, role string) *MemberDTO {
	r := p.RoleLabel
	if r == "" {
		r = fallbackRole
	}
	m := &MemberDTO{DisplayName: p.DisplayName, RoleLabel: r, WorkPhone: p.WorkPhone, WorkEmail: p.WorkEmail}
	if p.PhotoPath != "" {
		m.PhotoURL = kernel.APIPrefix + "/team/" + role + "/photo"
	}
	return m
}

// Photo entrega la foto de la contadora o la asistente asignadas a la empresa activa. Solo si la persona tiene perfil visible
// (su permiso) y foto; en cualquier otro caso 404. La respuesta es privada: no la guarda ningún proxy.
func (h *Handler) Photo(c fiber.Ctx) error {
	role := c.Params("role")
	if role != roleAccountant && role != roleAssistant {
		return kernel.NotFound(c)
	}
	a, err := h.r.Assignment(kernel.CompanyID(c))
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if a == nil {
		return kernel.NotFound(c)
	}
	uid := a.AccountantUserID
	if role == roleAssistant {
		uid = a.AssistantUserID
	}
	if uid == nil || !h.d.Files.Enabled() {
		return kernel.NotFound(c)
	}
	profiles, err := h.r.Profiles([]uint{*uid})
	if err != nil {
		return kernel.ServerError(c, err)
	}
	p, ok := profiles[*uid]
	if !ok || p.PhotoPath == "" {
		return kernel.NotFound(c)
	}
	data, err := h.d.Files.Read(p.PhotoPath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("clientapi: foto del equipo: %v", err)
		}
		return kernel.NotFound(c)
	}
	ct := http.DetectContentType(data)
	if ct != "image/jpeg" && ct != "image/png" {
		return kernel.NotFound(c)
	}
	c.Set(fiber.HeaderContentType, ct)
	c.Set(fiber.HeaderCacheControl, "private, max-age=300")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(data)
}

// Get contadora y asistente de la empresa activa. Solo aparece quien tiene perfil público visible (con su permiso);
// el supervisor nunca se muestra. La foto se pide aparte (photo_url).
func (h *Handler) Get(c fiber.Ctx) error {
	a, err := h.r.Assignment(kernel.CompanyID(c))
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if a == nil {
		return kernel.NotFound(c)
	}
	var ids []uint
	if a.AccountantUserID != nil {
		ids = append(ids, *a.AccountantUserID)
	}
	if a.AssistantUserID != nil {
		ids = append(ids, *a.AssistantUserID)
	}
	profiles, err := h.r.Profiles(ids)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	app, err := h.r.AppSettings()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := TeamDTO{OfficeHours: app.OfficeHoursText, WhatsappNumber: app.WhatsappNumber}
	if a.AccountantUserID != nil {
		if p, ok := profiles[*a.AccountantUserID]; ok {
			out.Accountant = member(p, "Contadora asignada", roleAccountant)
		}
	}
	if a.AssistantUserID != nil {
		if p, ok := profiles[*a.AssistantUserID]; ok {
			out.Assistant = member(p, "Asistente", roleAssistant)
		}
	}
	return kernel.OK(c, out)
}

package team

import (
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
}

func member(p profileRow, fallbackRole string) *MemberDTO {
	role := p.RoleLabel
	if role == "" {
		role = fallbackRole
	}
	return &MemberDTO{DisplayName: p.DisplayName, RoleLabel: role, WorkPhone: p.WorkPhone, WorkEmail: p.WorkEmail,
		HasPhoto: p.PhotoPath != ""}
}

// Get contadora y asistente de la empresa activa. Solo aparece quien tiene perfil público visible (con su permiso);
// el supervisor nunca se muestra. TODO: la foto se sirve cuando exista un endpoint autenticado de archivos privados.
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
			out.Accountant = member(p, "Contadora asignada")
		}
	}
	if a.AssistantUserID != nil {
		if p, ok := profiles[*a.AssistantUserID]; ok {
			out.Assistant = member(p, "Asistente")
		}
	}
	return kernel.OK(c, out)
}

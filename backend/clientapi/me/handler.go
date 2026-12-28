package me

import (
	"miappfiber/clientapi/kernel"

	"github.com/gofiber/fiber/v3"
)

// Handler rutas /me.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /me, GET /me/sessions y DELETE /me/sessions/:id. Se permiten aunque falte cambiar la clave.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/me", d.Guards.SessionPending, h.Me)
	r.Get("/me/sessions", d.Guards.Session, h.Sessions)
	r.Delete("/me/sessions/:id", d.Guards.Session, h.RevokeSession)
}

// Me la cuenta, las empresas a las que puede entrar y los interruptores globales.
func (h *Handler) Me(c fiber.Ctx) error {
	id := kernel.AccountID(c)
	acc, err := h.r.Account(id)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if acc == nil {
		return kernel.Fail(c, fiber.StatusUnauthorized, "account_inactive", "Su acceso ya no está activo. Consulte con el estudio.")
	}
	companies, err := h.r.Companies(id)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	features, err := h.r.Features()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, MeDTO{Account: *acc, Companies: companies, Features: features})
}

// Sessions dispositivos y sesiones propias.
func (h *Handler) Sessions(c fiber.Ctx) error {
	rows, err := h.r.Sessions(kernel.AccountID(c), h.d.Now())
	if err != nil {
		return kernel.ServerError(c, err)
	}
	cur := kernel.SessionID(c)
	out := make([]SessionDTO, 0, len(rows))
	for _, s := range rows {
		label := s.Label
		if label == "" {
			label = "Dispositivo sin nombre"
		}
		out = append(out, SessionDTO{ID: s.ID, Device: label, Platform: s.Platform, AppVersion: s.AppVersion,
			CreatedAt: s.CreatedAt, LastUsedAt: s.LastUsedAt, Current: s.ID == cur})
	}
	return kernel.OK(c, out)
}

// RevokeSession cierra otra sesión propia (otra cuenta responde 404).
func (h *Handler) RevokeSession(c fiber.Ctx) error {
	ok, err := h.r.RevokeSession(kernel.AccountID(c), c.Params("id"), h.d.Now())
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !ok {
		return kernel.NotFound(c)
	}
	return kernel.OK(c, fiber.Map{"ok": true})
}

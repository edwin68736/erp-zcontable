package devices

import (
	"encoding/json"
	"strings"

	"miappfiber/clientapi/kernel"

	"github.com/gofiber/fiber/v3"
)

// Handler POST /devices.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta POST /devices.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Post("/devices", d.Guards.Session, h.Register)
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Register guarda los datos del dispositivo de la sesión actual.
func (h *Handler) Register(c fiber.Ctx) error {
	var req Request
	if len(c.Body()) == 0 || json.Unmarshal(c.Body(), &req) != nil {
		return kernel.BadRequest(c, "invalid_body", "Datos del dispositivo no válidos.")
	}
	req.UID, req.Platform = clip(req.UID, 100), clip(req.Platform, 20)
	req.AppVersion, req.OSVersion, req.Label = clip(req.AppVersion, 30), clip(req.OSVersion, 30), clip(req.Label, 100)
	if req.UID == "" {
		return kernel.BadRequest(c, "invalid_body", "Falta el identificador del dispositivo.")
	}
	if err := h.r.Upsert(kernel.AccountID(c), kernel.SessionID(c), req, h.d.Now()); err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, Response{OK: true})
}

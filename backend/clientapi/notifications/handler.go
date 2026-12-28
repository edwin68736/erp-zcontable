package notifications

import (
	"encoding/json"

	"miappfiber/clientapi/kernel"

	"github.com/gofiber/fiber/v3"
)

// Handler rutas /notifications.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /notifications y POST /notifications/read.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/notifications", d.Guards.Session, d.Guards.Company, h.List)
	r.Post("/notifications/read", d.Guards.Session, d.Guards.Company, h.Read)
}

// List bandeja de la empresa activa (filter=unread para solo las no leídas).
func (h *Handler) List(c fiber.Ctx) error {
	page, per := kernel.ParsePage(c)
	rows, total, err := h.r.List(kernel.CompanyID(c), kernel.AccountID(c), c.Query("filter") == "unread", page, per)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := make([]NotificationDTO, 0, len(rows))
	for _, n := range rows {
		out = append(out, NotificationDTO{ID: n.ID, Kind: n.Kind, Title: n.Title, Body: n.Body, RefType: n.RefType,
			RefID: n.RefID, Read: n.ReadAt != nil, CreatedAt: n.CreatedAt})
	}
	return kernel.List(c, out, kernel.NewPagination(page, per, total))
}

// Read marca como leídos avisos de la empresa activa.
func (h *Handler) Read(c fiber.Ctx) error {
	var req ReadRequest
	if len(c.Body()) == 0 || json.Unmarshal(c.Body(), &req) != nil || (!req.All && len(req.IDs) == 0) {
		return kernel.BadRequest(c, "invalid_body", "Indique qué avisos marcar como leídos.")
	}
	if len(req.IDs) > 500 {
		return kernel.BadRequest(c, "invalid_body", "Demasiados avisos en una sola petición.")
	}
	company, account := kernel.CompanyID(c), kernel.AccountID(c)
	marked, err := h.r.MarkRead(company, account, req.IDs, req.All, h.d.Now())
	if err != nil {
		return kernel.ServerError(c, err)
	}
	unread, err := h.r.Unread(company, account)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, ReadResponse{Marked: marked, Unread: unread})
}

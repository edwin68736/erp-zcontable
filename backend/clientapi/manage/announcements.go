package manage

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"
	"miappfiber/clientapi/store"

	"github.com/gofiber/fiber/v3"
)

// Cómo se agrupan los comunicados: cada publicación (POST /announcements) crea UNA fila en client_announcements y todos los
// avisos que genera (uno por empresa) llevan su announcement_id. Listar = una fila por publicación; retirar = borrar esos avisos
// (y sus marcas de lectura) de las bandejas. Los comunicados anteriores a la columna se agrupan una vez al arrancar
// (store.BackfillAnnouncements: mismo título + texto + día). La clave de no duplicados (com:<hash>:<empresa>:<día>) no cambia.

// Announce publica un comunicado en la bandeja de una o varias empresas. Mismo texto, misma empresa y mismo día no se repite.
func (h *Handler) Announce(c fiber.Ctx) error {
	var req AnnouncementRequest
	if !body(c, &req) {
		return kernel.BadRequest(c, "invalid_body", "Datos no válidos.")
	}
	title, ok1 := cleanText(req.Title, 200)
	text, ok2 := cleanText(req.Body, 1000)
	if title == "" || !ok1 {
		return kernel.BadRequest(c, "invalid_title", "Escriba el título del comunicado (hasta 200 caracteres).")
	}
	if !ok2 {
		return kernel.BadRequest(c, "invalid_body_text", "El texto del comunicado es demasiado largo (máximo 1000 caracteres).")
	}
	seen := map[uint]bool{}
	var ids []uint
	for _, id := range req.CompanyIDs {
		if id != 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > 500 {
		return kernel.BadRequest(c, "company_required", "Indique de 1 a 500 empresas.")
	}
	n, err := h.r.StudioCompanies(ids)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if n != len(ids) {
		return kernel.BadRequest(c, "company_invalid", "Alguna empresa no existe o no es cliente del estudio.")
	}
	sum := sha256.Sum256([]byte(title + "\n" + text))
	digest := hex.EncodeToString(sum[:8])
	day := rules.DateOnly(h.now())
	now := h.now()
	a := &store.ClientAnnouncement{Title: title, Body: text, CreatedByUserID: actor(c), CreatedAt: now}
	res, err := h.r.PublishAnnouncement(a, ids, func(companyID uint) string {
		return fmt.Sprintf("com:%s:%d:%s", digest, companyID, day)
	}, now)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if res.Created > 0 {
		res.AnnouncementID = &a.ID
		h.audit(c, "staff.announcement_published", "announcement", strconv.FormatUint(uint64(a.ID), 10))
	} else {
		h.audit(c, "staff.announcement_published", "announcement", "0")
	}
	return kernel.Created(c, res)
}

// ListAnnouncements comunicados vigentes (no retirados), del más reciente al más antiguo, paginados en servidor.
func (h *Handler) ListAnnouncements(c fiber.Ctx) error {
	page, perPage := kernel.ParsePage(c)
	rows, total, err := h.r.Announcements(page, perPage)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := make([]AnnouncementDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, AnnouncementDTO{ID: r.ID, Title: r.Title, Body: r.Body, CreatedAt: r.CreatedAt, CompanyCount: r.CompanyCount,
			PublishedBy: r.PublishedBy})
	}
	return kernel.List(c, out, kernel.NewPagination(page, perPage, total))
}

// RetireAnnouncement retira un comunicado: sus avisos desaparecen de las bandejas de los clientes. Ya retirado o inexistente: 404.
func (h *Handler) RetireAnnouncement(c fiber.Ctx) error {
	id, ok := parseUint(c.Params("id"))
	if !ok {
		return kernel.NotFound(c)
	}
	removed, found, err := h.r.RetireAnnouncement(id, actor(c), h.now())
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !found {
		return kernel.NotFound(c)
	}
	h.audit(c, "staff.announcement_retired", "announcement", strconv.FormatUint(uint64(id), 10))
	return kernel.OK(c, fiber.Map{"ok": true, "removed": removed})
}

// EligibleStaff usuarios activos que pueden figurar como contadora o asistente (mismo criterio que la ficha de la empresa),
// para elegir a quién poner en el equipo público sin pedir el permiso de ver Usuarios. Solo id, nombre y rol.
func (h *Handler) EligibleStaff(c fiber.Ctx) error {
	rows, err := h.r.EligibleStaff()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, rows)
}

package access

import (
	"strings"

	"miappfiber/clientapi/kernel"

	"github.com/gofiber/fiber/v3"
)

// searchMaxLen tope del texto buscado.
const searchMaxLen = 100

// likeEscape escapa % _ y el propio carácter de escape para usar el texto en un LIKE ... ESCAPE '!' (el '\' no sirve: en MySQL
// es el escape de las cadenas).
func likeEscape(s string) string {
	r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return r.Replace(s)
}

// Search busca cuentas por usuario o nombre (paginado en servidor) para vincularlas desde otra empresa. ?company_id= marca las que
// ya tienen acceso activo a esa empresa. No expone hashes ni datos internos; las empresas listadas son solo del estudio.
func (h *Handler) Search(c fiber.Ctx) error {
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	if len([]rune(q)) > searchMaxLen {
		return kernel.BadRequest(c, "invalid_query", "El texto de búsqueda es demasiado largo.")
	}
	var companyID uint
	if raw := strings.TrimSpace(c.Query("company_id")); raw != "" {
		id, ok := parseUint(raw)
		if !ok {
			return kernel.BadRequest(c, "invalid_company", "La empresa indicada no es válida.")
		}
		companyID = id
	}
	page, perPage := kernel.ParsePage(c)
	rows, total, err := h.r.SearchAccounts(likeEscape(q), page, perPage)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	companies, err := h.r.StudioCompaniesOf(ids)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	var linked map[uint]bool
	if companyID != 0 {
		if linked, err = h.r.ActiveLinks(companyID, ids); err != nil {
			return kernel.ServerError(c, err)
		}
	}
	out := make([]SearchDTO, 0, len(rows))
	for _, r := range rows {
		dto := SearchDTO{ID: r.ID, Username: r.Username, Name: r.Name, Active: r.Active, Companies: companies[r.ID]}
		if dto.Companies == nil {
			dto.Companies = []CompanyDTO{}
		}
		if companyID != 0 {
			v := linked[r.ID]
			dto.LinkedToCompany = &v
		}
		out = append(out, dto)
	}
	return kernel.List(c, out, kernel.NewPagination(page, perPage, total))
}

// ListDevices dispositivos de la cuenta (más reciente primero), con las sesiones abiertas de cada uno.
func (h *Handler) ListDevices(c fiber.Ctx) error {
	acc, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	rows, err := h.r.Devices(acc.ID, h.now())
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := make([]DeviceDTO, 0, len(rows))
	for _, d := range rows {
		out = append(out, DeviceDTO{ID: d.ID, Platform: d.Platform, AppVersion: d.AppVersion, OSVersion: d.OSVersion, Label: d.Label,
			FirstSeenAt: d.FirstSeenAt, LastSeenAt: d.LastSeenAt, Revoked: d.RevokedAt != nil, RevokedAt: d.RevokedAt,
			ActiveSessions: d.ActiveSessions})
	}
	return kernel.OK(c, out)
}

// RevokeDevice revoca un dispositivo de la cuenta: lo marca y cierra las sesiones abiertas desde él (las de los demás teléfonos
// siguen). Un dispositivo de OTRA cuenta (o inexistente) responde 404. Repetirlo no cambia la fecha de revocación.
func (h *Handler) RevokeDevice(c fiber.Ctx) error {
	acc, resp, ok := h.findAccount(c)
	if !ok {
		return resp
	}
	deviceID, okd := parseUint(c.Params("deviceId"))
	if !okd {
		return kernel.NotFound(c)
	}
	found, err := h.r.RevokeDevice(acc.ID, deviceID, h.now())
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !found {
		return kernel.NotFound(c)
	}
	h.auditResource(c, acc.ID, "staff.device_revoked", "device", c.Params("deviceId"))
	return kernel.OK(c, fiber.Map{"ok": true})
}

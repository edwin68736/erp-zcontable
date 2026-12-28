package kernel

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// ActiveCompany lee X-Company-Id y comprueba que la empresa esté vinculada y activa para la cuenta, que no esté
// eliminada ni inactiva y que sea cliente del estudio. Si no pertenece responde 404 (no revela si existe). Deja el
// company_id en el contexto (CompanyID). Debe ir DESPUÉS del middleware de sesión.
func ActiveCompany(d *Deps) fiber.Handler {
	return func(c fiber.Ctx) error {
		accountID := AccountID(c)
		if accountID == 0 {
			return Fail(c, fiber.StatusUnauthorized, "unauthenticated", "Inicie sesión para continuar.")
		}
		raw := strings.TrimSpace(c.Get(CompanyHeader))
		if raw == "" {
			return BadRequest(c, "company_required", "Falta indicar la empresa activa.")
		}
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			return NotFound(c)
		}
		var n int64
		err = d.DB.Table("client_account_companies AS acc").
			Joins("JOIN companies AS co ON co.id = acc.company_id").
			Where("acc.client_account_id = ? AND acc.company_id = ? AND acc.active = ?", accountID, uint(id), true).
			Where("co.deleted_at IS NULL AND co.client_type = ? AND co.status <> ?", "estudio", "inactivo").
			Count(&n).Error
		if err != nil {
			return ServerError(c, err)
		}
		if n == 0 {
			return NotFound(c)
		}
		c.Locals(localCompanyID, uint(id))
		return c.Next()
	}
}

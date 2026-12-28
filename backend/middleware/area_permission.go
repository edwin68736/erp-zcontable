package middleware

import (
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v3"

	"miappfiber/database"
	"miappfiber/models"
	"miappfiber/services"
)

// Permisos por área (paso 3 de docs/permisos-por-area-propuesta-2026-12-28.md).
//
// Varias rutas las comparten las áreas (ventas, productos, series, comprobantes): lo que cambia es el área del dato.
// Cada área tiene sus PROPIOS permisos, así que el permiso exigido depende del área sobre la que se opera. Sin esta
// comprobación, quien puede vender en una área podría vender en otra solo con cambiar el parámetro `area`.

// AreaPermissions código(s) que dan acceso en cada área (basta uno). Un área sin entrada queda prohibida en esa ruta.
type AreaPermissions map[string][]string

// AreaResolver devuelve el área sobre la que opera la petición ("" si no se puede determinar).
type AreaResolver func(c fiber.Ctx) string

const (
	localArea    = "perm_area"
	localAllowed = "perm_allowed_areas"
)

// RequireAreaPermission exige el permiso del área sobre la que opera la petición.
//   - Área determinada: debe tener alguno de los permisos de ESA área.
//   - Área indeterminada (""): basta tener permiso en alguna área; el controlador acota el resultado con ScopedArea.
func RequireAreaPermission(resolve AreaResolver, perms AreaPermissions) fiber.Handler {
	return func(c fiber.Ctx) error {
		uid, err := userIDFromCtx(c)
		if err != nil || uid == 0 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"code":    "UNAUTHORIZED",
				"message": "No autenticado",
			})
		}
		area := resolve(c)
		if area != "" {
			codes := perms[area]
			if len(codes) > 0 && services.Authz().HasAnyPermission(uid, codes...) {
				c.Locals(localArea, area)
				return c.Next()
			}
			return forbiddenPermissionJSON(c)
		}
		var allowed []string
		for _, a := range []string{models.ProductAreaContabilidad, models.ProductAreaAdministracion} {
			if codes := perms[a]; len(codes) > 0 && services.Authz().HasAnyPermission(uid, codes...) {
				allowed = append(allowed, a)
			}
		}
		if len(allowed) == 0 {
			return forbiddenPermissionJSON(c)
		}
		c.Locals(localAllowed, allowed)
		return c.Next()
	}
}

// ScopedArea área a la que debe limitarse el resultado: la determinada por la ruta o, si no había, la única área en la
// que el usuario tiene permiso. "" = sin límite (tiene permiso en todas las áreas de la ruta).
func ScopedArea(c fiber.Ctx) string {
	if a, ok := c.Locals(localArea).(string); ok && a != "" {
		return a
	}
	if allowed, ok := c.Locals(localAllowed).([]string); ok && len(allowed) == 1 {
		return allowed[0]
	}
	return ""
}

// AreaFixed área fija de la ruta.
func AreaFixed(area string) AreaResolver {
	return func(fiber.Ctx) string { return area }
}

// AreaQuery área del parámetro `area` de la URL; vacío → def ("" = indeterminada). «todas» = indeterminada.
func AreaQuery(def string) AreaResolver {
	return func(c fiber.Ctx) string {
		v := strings.ToLower(strings.TrimSpace(c.Query("area", "")))
		switch v {
		case "":
			return def
		case "todas", "all":
			return ""
		}
		return models.NormalizeProductArea(v)
	}
}

// AreaBody área del campo `area` del cuerpo JSON; vacío → def ("" = indeterminada).
func AreaBody(def string) AreaResolver {
	return func(c fiber.Ctx) string {
		var b struct {
			Area string `json:"area"`
		}
		if body := c.Body(); len(body) > 0 && strings.HasPrefix(strings.TrimSpace(c.Get(fiber.HeaderContentType)), "application/json") {
			_ = json.Unmarshal(body, &b)
		}
		if strings.TrimSpace(b.Area) == "" {
			return def
		}
		return models.NormalizeProductArea(b.Area)
	}
}

// AreaOfRow área del registro identificado por el parámetro :id de la ruta. Si no existe, queda indeterminada y el
// controlador responde 404 como siempre.
func AreaOfRow(model any) AreaResolver {
	return func(c fiber.Ctx) string {
		id := c.Params("id")
		if id == "" {
			return ""
		}
		var area string
		if err := database.DB.Model(model).Where("id = ?", id).Select("area").Scan(&area).Error; err != nil || area == "" {
			return ""
		}
		return models.NormalizeProductArea(area)
	}
}

// RequireProductCopyPermission copiar productos de un área a otra: ver el catálogo de origen y crear en el de destino.
func RequireProductCopyPermission(view, create AreaPermissions) fiber.Handler {
	return func(c fiber.Ctx) error {
		uid, err := userIDFromCtx(c)
		if err != nil || uid == 0 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"success": false, "code": "UNAUTHORIZED", "message": "No autenticado"})
		}
		var b struct {
			From string `json:"from"`
			To   string `json:"to"`
		}
		_ = json.Unmarshal(c.Body(), &b)
		from, to := models.NormalizeProductArea(b.From), models.NormalizeProductArea(b.To)
		if len(view[from]) > 0 && len(create[to]) > 0 &&
			services.Authz().HasAnyPermission(uid, view[from]...) && services.Authz().HasAnyPermission(uid, create[to]...) {
			return c.Next()
		}
		return forbiddenPermissionJSON(c)
	}
}

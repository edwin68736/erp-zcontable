package kernel

import (
	"strings"

	"miappfiber/clientapi/store"

	"github.com/gofiber/fiber/v3"
)

const (
	localAccountID = "client_account_id"
	localSessionID = "client_session_id"
	localCompanyID = "client_company_id"
	// LocalAuthFailed / LocalAuthOK los marca el handler de /auth/*; RateLimit los lee para contar el intento.
	localAuthFailed = "client_auth_failed"
	localAuthOK     = "client_auth_ok"
)

// AccountID cuenta autenticada (0 si no hay sesión).
func AccountID(c fiber.Ctx) uint {
	v, _ := c.Locals(localAccountID).(uint)
	return v
}

// SessionID sesión autenticada.
func SessionID(c fiber.Ctx) string {
	v, _ := c.Locals(localSessionID).(string)
	return v
}

// CompanyID empresa activa ya validada (0 si la ruta no pasó por ActiveCompany). ES LA ÚNICA fuente confiable del
// company_id: ningún handler lo toma del cuerpo ni de la ruta.
func CompanyID(c fiber.Ctx) uint {
	v, _ := c.Locals(localCompanyID).(uint)
	return v
}

// MarkAuthFailed el intento de /auth/* falló (cuenta para el límite por IP y por usuario).
func MarkAuthFailed(c fiber.Ctx) { c.Locals(localAuthFailed, true) }

// MarkAuthOK el intento fue correcto (reinicia el contador del usuario).
func MarkAuthOK(c fiber.Ctx) { c.Locals(localAuthOK, true) }

func bearerToken(c fiber.Ctx) string {
	h := strings.TrimSpace(c.Get("Authorization"))
	parts := strings.SplitN(h, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

// sessionMiddleware valida firma, iss/aud, vencimiento, que la sesión exista y no esté revocada ni vencida y que la
// cuenta siga activa. No usa nada del personal (ni JWT_SECRET, ni services.Sessions, ni permisos).
func sessionMiddleware(d *Deps, allowPending bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		raw := bearerToken(c)
		if raw == "" {
			return Fail(c, fiber.StatusUnauthorized, "unauthenticated", "Inicie sesión para continuar.")
		}
		claims, err := d.Tokens.ParseAccess(raw)
		if err != nil {
			return Fail(c, fiber.StatusUnauthorized, "token_invalid", "Su sesión no es válida. Inicie sesión de nuevo.")
		}
		accountID, _ := claims.AccountID()

		var sess store.ClientSession
		found, err := Take(d.DB.Where("id = ? AND client_account_id = ?", claims.SessionID, accountID), &sess)
		if err != nil {
			return ServerError(c, err)
		}
		if !found {
			return Fail(c, fiber.StatusUnauthorized, "session_revoked", "Su sesión fue cerrada. Inicie sesión de nuevo.")
		}
		if sess.RevokedAt != nil {
			return Fail(c, fiber.StatusUnauthorized, "session_revoked", "Su sesión fue cerrada. Inicie sesión de nuevo.")
		}
		if !sess.ExpiresAt.After(d.Now()) {
			return Fail(c, fiber.StatusUnauthorized, "session_expired", "Su sesión venció. Inicie sesión de nuevo.")
		}

		var acc store.ClientAccount
		found, err = Take(d.DB.Select("id", "active", "must_change_password").Where("id = ?", accountID), &acc)
		if err != nil {
			return ServerError(c, err)
		}
		if !found {
			return Fail(c, fiber.StatusUnauthorized, "account_inactive", "Su acceso ya no está activo. Consulte con el estudio.")
		}
		if !acc.Active {
			return Fail(c, fiber.StatusUnauthorized, "account_inactive", "Su acceso ya no está activo. Consulte con el estudio.")
		}
		if acc.MustChangePassword && !allowPending {
			return Fail(c, fiber.StatusForbidden, "password_change_required", "Debe cambiar su contraseña antes de continuar.")
		}
		c.Locals(localAccountID, accountID)
		c.Locals(localSessionID, sess.ID)
		return c.Next()
	}
}

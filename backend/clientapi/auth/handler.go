package auth

import (
	"encoding/json"
	"strings"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/store"

	"github.com/gofiber/fiber/v3"
)

const genericLoginError = "Usuario o contraseña incorrectos. Si no puede ingresar, consulte con el estudio."

// Handler rutas de /auth.
type Handler struct {
	r    Reader
	d    *kernel.Deps
	hash func(string) (string, error)
}

// NewHandler arma el handler con su lector.
func NewHandler(r Reader, d *kernel.Deps) *Handler {
	return &Handler{r: r, d: d, hash: kernel.HashPassword}
}

// Register monta las rutas bajo /auth. Todas pasan por el límite de intentos (5 / 15 min por IP y por usuario).
func Register(r fiber.Router, d *kernel.Deps) {
	h := NewHandler(NewReader(d.DB), d)
	g := r.Group("/auth", d.Guards.AuthLimit)
	g.Post("/login", h.Login)
	g.Post("/refresh", h.Refresh)
	g.Post("/change-password", d.Guards.SessionPending, h.ChangePassword)
	g.Post("/accept-terms", d.Guards.Session, h.AcceptTerms)
	g.Post("/logout", d.Guards.SessionPending, h.Logout)
}

func invalidCredentials(c fiber.Ctx) error {
	kernel.MarkAuthFailed(c)
	return kernel.Fail(c, fiber.StatusUnauthorized, "invalid_credentials", genericLoginError)
}

func parseBody(c fiber.Ctx, v any) bool {
	return len(c.Body()) > 0 && json.Unmarshal(c.Body(), v) == nil
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Login valida usuario y contraseña. Usuario inexistente, cuenta inactiva o bloqueada y contraseña errónea dan LA MISMA
// respuesta y hacen la misma comparación bcrypt (para que el tiempo no delate qué usuarios existen).
func (h *Handler) Login(c fiber.Ctx) error {
	var req LoginRequest
	if !parseBody(c, &req) {
		return kernel.BadRequest(c, "invalid_body", "Escriba su usuario y su contraseña.")
	}
	username := strings.ToLower(strings.TrimSpace(req.Username))
	if username == "" || req.Password == "" || len(username) > 60 {
		return kernel.BadRequest(c, "invalid_body", "Escriba su usuario y su contraseña.")
	}
	now := h.d.Now()
	pw := req.Password
	tooLong := len(pw) > kernel.PasswordMaxBytes // bcrypt solo lee 72 bytes: más largo nunca fue una clave válida
	if tooLong {
		pw = pw[:kernel.PasswordMaxBytes]
	}

	acc, err := h.r.AccountByUsername(username)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if acc == nil {
		kernel.DummyCheck(pw)
		return invalidCredentials(c)
	}
	match := kernel.CheckPassword(acc.PasswordHash, pw) && !tooLong
	locked := acc.LockedUntil != nil && acc.LockedUntil.After(now)
	if !acc.Active || locked {
		return invalidCredentials(c)
	}
	if !match {
		if err := h.r.RecordFailure(acc.ID, now, h.d.Cfg.LockAfterFailures, h.d.Cfg.LockDuration); err != nil {
			return kernel.ServerError(c, err)
		}
		return invalidCredentials(c)
	}
	// Clave temporal vencida: solo se le dice a quien ya demostró conocerla.
	if acc.MustChangePassword && acc.TempPasswordExpiresAt != nil && now.After(*acc.TempPasswordExpiresAt) {
		return kernel.Fail(c, fiber.StatusUnauthorized, "temp_password_expired",
			"La clave temporal venció. Pida una nueva al estudio.")
	}

	dev := req.Device
	dev.UID, dev.Platform = clip(strings.TrimSpace(dev.UID), 100), clip(dev.Platform, 20)
	dev.AppVersion, dev.OSVersion, dev.Label = clip(dev.AppVersion, 30), clip(dev.OSVersion, 30), clip(dev.Label, 100)

	plain, hash, err := kernel.NewRefreshToken()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	sess := store.ClientSession{
		ID: kernel.NewID(), ClientAccountID: acc.ID, RefreshHash: hash, RefreshFamily: kernel.NewID(),
		ExpiresAt: now.Add(h.d.Cfg.RefreshTTL), LastUsedAt: now, CreatedAt: now,
		IP: kernel.RemoteIP(c), UserAgent: clip(c.Get("User-Agent"), 255),
	}
	if err := h.r.CreateSession(&sess, dev, now); err != nil {
		return kernel.ServerError(c, err)
	}
	if err := h.r.RecordSuccess(acc.ID, now); err != nil {
		return kernel.ServerError(c, err)
	}
	access, expires, err := h.d.Tokens.IssueAccess(acc.ID, sess.ID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	kernel.MarkAuthOK(c)
	return kernel.OK(c, TokenResponse{
		AccessToken: access, TokenType: "Bearer", ExpiresIn: expires, RefreshToken: plain,
		MustChangePassword: acc.MustChangePassword, TermsAccepted: acc.TermsAcceptedAt != nil && acc.PrivacyAcceptedAt != nil,
	})
}

// Refresh rota el refresh token. Presentar uno ya usado revoca toda la familia (el token fue copiado).
func (h *Handler) Refresh(c fiber.Ctx) error {
	var req RefreshRequest
	if !parseBody(c, &req) || strings.TrimSpace(req.RefreshToken) == "" {
		return kernel.BadRequest(c, "invalid_body", "Falta el token de renovación.")
	}
	now := h.d.Now()
	hash := kernel.HashRefresh(strings.TrimSpace(req.RefreshToken))
	invalid := func(code string) error {
		kernel.MarkAuthFailed(c)
		return kernel.Fail(c, fiber.StatusUnauthorized, code, "Su sesión no es válida. Inicie sesión de nuevo.")
	}

	sess, err := h.r.SessionByRefresh(hash)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if sess == nil {
		old, err := h.r.SessionByPrevRefresh(hash)
		if err != nil {
			return kernel.ServerError(c, err)
		}
		if old != nil {
			if err := h.r.RevokeFamily(old.RefreshFamily, "refresh_reused", now); err != nil {
				return kernel.ServerError(c, err)
			}
			return invalid("refresh_reused")
		}
		return invalid("refresh_invalid")
	}
	if sess.RevokedAt != nil || !sess.ExpiresAt.After(now) {
		return invalid("session_expired")
	}
	acc, err := h.r.AccountByID(sess.ClientAccountID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if acc == nil || !acc.Active {
		_ = h.r.RevokeSession(sess.ID, "account_inactive", now)
		return invalid("account_inactive")
	}
	plain, newHash, err := kernel.NewRefreshToken()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	rotated, err := h.r.Rotate(sess, hash, newHash, now.Add(h.d.Cfg.RefreshTTL), now) // ventana deslizante de 60 días
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !rotated { // otra petición lo rotó primero
		return invalid("refresh_invalid")
	}
	access, expires, err := h.d.Tokens.IssueAccess(acc.ID, sess.ID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, TokenResponse{
		AccessToken: access, TokenType: "Bearer", ExpiresIn: expires, RefreshToken: plain,
		MustChangePassword: acc.MustChangePassword, TermsAccepted: acc.TermsAcceptedAt != nil && acc.PrivacyAcceptedAt != nil,
	})
}

// ChangePassword cambia la contraseña (la actual o la temporal) y cierra las demás sesiones de la cuenta.
func (h *Handler) ChangePassword(c fiber.Ctx) error {
	var req ChangePasswordRequest
	if !parseBody(c, &req) || req.CurrentPassword == "" || req.NewPassword == "" {
		return kernel.BadRequest(c, "invalid_body", "Escriba su contraseña actual y la nueva.")
	}
	now := h.d.Now()
	acc, err := h.r.AccountByID(kernel.AccountID(c))
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if acc == nil {
		return kernel.Fail(c, fiber.StatusUnauthorized, "account_inactive", "Su acceso ya no está activo. Consulte con el estudio.")
	}
	cur := req.CurrentPassword
	if len(cur) > kernel.PasswordMaxBytes {
		cur = cur[:kernel.PasswordMaxBytes]
	}
	if !kernel.CheckPassword(acc.PasswordHash, cur) || len(req.CurrentPassword) > kernel.PasswordMaxBytes {
		_ = h.r.RecordFailure(acc.ID, now, h.d.Cfg.LockAfterFailures, h.d.Cfg.LockDuration)
		kernel.MarkAuthFailed(c)
		return kernel.Fail(c, fiber.StatusUnauthorized, "invalid_credentials", "La contraseña actual no es correcta.")
	}
	if acc.MustChangePassword && acc.TempPasswordExpiresAt != nil && now.After(*acc.TempPasswordExpiresAt) {
		return kernel.Fail(c, fiber.StatusUnauthorized, "temp_password_expired", "La clave temporal venció. Pida una nueva al estudio.")
	}
	if req.NewPassword == req.CurrentPassword {
		return kernel.BadRequest(c, "password_policy", "La contraseña nueva debe ser distinta de la actual.")
	}
	if err := kernel.ValidateNewPassword(req.NewPassword, acc.Username); err != nil {
		msg, _ := kernel.IsPasswordPolicyError(err)
		return kernel.BadRequest(c, "password_policy", msg)
	}
	hash, err := h.hash(req.NewPassword)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if err := h.r.SetPassword(acc.ID, hash, now); err != nil {
		return kernel.ServerError(c, err)
	}
	if err := h.r.RevokeOtherSessions(acc.ID, kernel.SessionID(c), "password_changed", now); err != nil {
		return kernel.ServerError(c, err)
	}
	kernel.MarkAuthOK(c)
	return kernel.OK(c, OKResponse{OK: true})
}

// AcceptTerms registra la aceptación de términos y de la política de privacidad (Ley N.° 29733).
func (h *Handler) AcceptTerms(c fiber.Ctx) error {
	var req AcceptTermsRequest
	if !parseBody(c, &req) || !req.Terms || !req.Privacy {
		return kernel.BadRequest(c, "terms_required", "Debe aceptar los términos y la política de privacidad para continuar.")
	}
	if err := h.r.AcceptTerms(kernel.AccountID(c), h.d.Now()); err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, OKResponse{OK: true})
}

// Logout cierra la sesión actual.
func (h *Handler) Logout(c fiber.Ctx) error {
	if err := h.r.RevokeSession(kernel.SessionID(c), "logout", h.d.Now()); err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, OKResponse{OK: true})
}

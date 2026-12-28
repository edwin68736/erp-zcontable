package kernel

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

// Deps lo que recibe cada paquete de pantalla desde la raíz de composición (clientapi.Wire). La conexión se inyecta:
// el módulo no usa el database.DB global del ERP.
type Deps struct {
	DB     *gorm.DB
	Cfg    Config
	Tokens *Tokens
	// Now reloj (se fija en pruebas).
	Now    func() time.Time
	Guards Guards
	// Files almacenamiento privado (puede estar deshabilitado: ver PrivateStore.Enabled).
	Files *PrivateStore
}

// Guards los middleware del módulo, ya construidos.
type Guards struct {
	// Session exige una sesión válida y rechaza (403 password_change_required) a quien debe cambiar su clave.
	Session fiber.Handler
	// SessionPending exige una sesión válida pero permite a quien debe cambiar su clave (solo /auth/change-password,
	// /auth/logout y /me).
	SessionPending fiber.Handler
	// Company valida la empresa activa (X-Company-Id). Va después de Session.
	Company fiber.Handler
	// AuthLimit límite de intentos fallidos por IP y por usuario en /auth/*.
	AuthLimit fiber.Handler
	Limiter   *Limiter
}

// NewDeps arma las dependencias comunes. now = nil usa el reloj real.
func NewDeps(db *gorm.DB, cfg Config, now func() time.Time) *Deps {
	if now == nil {
		now = time.Now
	}
	d := &Deps{DB: db, Cfg: cfg, Now: now, Tokens: NewTokens(cfg, now), Files: NewPrivateStore(cfg.PrivatePath)}
	lim := NewLimiter(cfg.RateMax, cfg.RateWindow, now)
	d.Guards = Guards{
		Session:        sessionMiddleware(d, false),
		SessionPending: sessionMiddleware(d, true),
		Company:        ActiveCompany(d),
		AuthLimit:      RateLimit(lim),
		Limiter:        lim,
	}
	return d
}

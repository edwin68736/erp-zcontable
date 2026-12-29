// Package clientapi es el módulo de la API de la app Android de clientes («ZContable Clientes»).
//
// Es independiente de Contabilidad y Administración: cada pantalla es un paquete (handler.go, reader.go, dto.go) con su
// propia consulta y su propio DTO; ninguno importa controladores, servicios, rutas ni middleware del ERP, ni se llaman
// entre sí. Comparten solo kernel (transversal), rules (reglas puras) y store (tablas client_*). Esta es la raíz de
// composición: el único lugar que conoce a todos los paquetes. La prueba independence_test.go lo vigila.
package clientapi

import (
	"log"
	"path/filepath"
	"strings"
	"time"

	"miappfiber/clientapi/access"
	"miappfiber/clientapi/alerts"
	"miappfiber/clientapi/auth"
	"miappfiber/clientapi/compliance"
	"miappfiber/clientapi/devices"
	"miappfiber/clientapi/duedates"
	"miappfiber/clientapi/home"
	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/manage"
	"miappfiber/clientapi/me"
	"miappfiber/clientapi/notifications"
	"miappfiber/clientapi/payinfo"
	"miappfiber/clientapi/settings"
	"miappfiber/clientapi/settlements"
	"miappfiber/clientapi/statement"
	"miappfiber/clientapi/store"
	"miappfiber/clientapi/team"
	"miappfiber/config"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

// NewDeps dependencias comunes del módulo a partir de la configuración del servidor. ok=false (y el motivo en el registro)
// si CLIENT_JWT_SECRET no está configurado o es débil: entonces el módulo NO monta nada, pero el ERP arranca igual.
func NewDeps(db *gorm.DB, cfg *config.Config, now func() time.Time) (*kernel.Deps, bool) {
	if cfg == nil || config.WeakClientJWTSecret(cfg.ClientJWTSecret, cfg.JWTSecret) {
		log.Print("clientapi: CLIENT_JWT_SECRET no está configurado o es débil (mínimo 32 caracteres y distinto de JWT_SECRET): " +
			"la API de la app de clientes (/api/client/v1) y la gestión de accesos NO se montan.")
		return nil, false
	}
	kc := kernel.DefaultConfig(cfg.ClientJWTSecret)
	kc.StoragePath = cfg.StoragePath
	kc.PrivatePath = privatePath(cfg)
	return kernel.NewDeps(db, kc, now), true
}

// privatePath carpeta privada del módulo: CLIENT_PRIVATE_PATH o, por defecto, «<STORAGE_PATH>-private» (hermana de la carpeta
// pública /storage, que el servidor sí sirve como estática: la privada jamás cuelga de ella).
func privatePath(cfg *config.Config) string {
	if p := strings.TrimSpace(cfg.ClientPrivatePath); p != "" {
		return p
	}
	sp := strings.TrimSpace(cfg.StoragePath)
	if sp == "" {
		return ""
	}
	return filepath.Clean(sp) + "-private"
}

// Hooks ganchos que el ERP dispara hacia el módulo (ver services/client_hooks.go): main.go los conecta a
// services.OnSettlementIssued y services.OnPaymentRegistered. Ninguno propaga errores ni pánicos.
type Hooks struct {
	// SettlementIssued una liquidación pasó a «emitida»: guarda su PDF (D-40) y avisa al cliente.
	SettlementIssued func(companyID, settlementID uint)
	// PaymentRegistered se registró un pago: avisa al cliente.
	PaymentRegistered func(companyID, paymentID uint)
}

// NewHooks arma los ganchos con las dependencias del módulo.
func NewHooks(d *kernel.Deps) *Hooks {
	return &Hooks{
		SettlementIssued:  func(companyID, id uint) { settlements.OnIssued(d, companyID, id) },
		PaymentRegistered: func(companyID, id uint) { alerts.PaymentRegistered(d, companyID, id) },
	}
}

// Wire monta la API del cliente bajo /api/client/v1. DEBE llamarse ANTES de routes.Setup: el grupo /api del personal
// instala su JWT sobre todo el prefijo /api, y las rutas del cliente (que usan otro secreto) tienen que resolverse antes.
// Devuelve false si no se montó (secreto sin configurar). Usa Setup si además necesita los ganchos.
func Wire(app *fiber.App, db *gorm.DB, cfg *config.Config) bool {
	return Setup(app, db, cfg) != nil
}

// Setup hace lo mismo que Wire y devuelve los ganchos que el ERP debe conectar (nil si no se montó). Además deja programada la
// rutina diaria (avisos de vencimiento y depuración; se apaga con CLIENT_JOBS=false).
func Setup(app *fiber.App, db *gorm.DB, cfg *config.Config) *Hooks {
	d, ok := NewDeps(db, cfg, nil)
	if !ok {
		return nil
	}
	if err := store.EnsureDefaults(db); err != nil {
		log.Printf("clientapi: no se pudo crear la configuración inicial de la app: %v", err)
	}
	// Los comunicados publicados antes de existir client_announcements se agrupan una sola vez (idempotente).
	if n, err := store.BackfillAnnouncements(db); err != nil {
		log.Printf("clientapi: no se pudieron agrupar los comunicados anteriores: %v", err)
	} else if n > 0 {
		log.Printf("clientapi: %d comunicados anteriores agrupados en el historial", n)
	}
	Mount(app, d)
	log.Print("clientapi: API de la app de clientes montada en " + kernel.APIPrefix)
	if d.Files.Enabled() {
		log.Print("clientapi: archivos privados en " + d.Cfg.PrivatePath + " (configure CLIENT_PRIVATE_PATH en un volumen persistente)")
	}
	alerts.StartDaily(d)
	return NewHooks(d)
}

// Mount registra las rutas con las dependencias ya construidas (lo usan Wire y las pruebas).
func Mount(app *fiber.App, d *kernel.Deps) {
	g := app.Group(kernel.APIPrefix)
	auth.Register(g, d)
	me.Register(g, d)
	devices.Register(g, d)
	home.Register(g, d)
	statement.Register(g, d)
	settlements.Register(g, d)
	payinfo.Register(g, d)
	duedates.Register(g, d)
	compliance.Register(g, d)
	notifications.Register(g, d)
	team.Register(g, d)
	settings.Register(g, d)
	// Lo que no existe bajo /api/client/v1 responde 404 propio, sin caer en el JWT del personal.
	g.All("/*", func(c fiber.Ctx) error { return kernel.NotFound(c) })
}

// RegisterStaffRoutes monta la gestión de accesos del PERSONAL sobre un router que ya trae el JWT del personal y el permiso
// estudio.client_access.manage (lo aplica routes.go sobre /api/client-access). Si el módulo no está configurado, no monta nada.
func RegisterStaffRoutes(r fiber.Router, db *gorm.DB, cfg *config.Config) bool {
	d, ok := NewDeps(db, cfg, nil)
	if !ok {
		return false
	}
	access.Register(r, d)
	manage.Register(r, d)
	return true
}

// Package clientapi es el módulo de la API de la app Android de clientes («ZContable Clientes»).
//
// Es independiente de Contabilidad y Administración: cada pantalla es un paquete (handler.go, reader.go, dto.go) con su
// propia consulta y su propio DTO; ninguno importa controladores, servicios, rutas ni middleware del ERP, ni se llaman
// entre sí. Comparten solo kernel (transversal), rules (reglas puras) y store (tablas client_*). Esta es la raíz de
// composición: el único lugar que conoce a todos los paquetes. La prueba independence_test.go lo vigila.
package clientapi

import (
	"log"
	"time"

	"miappfiber/clientapi/access"
	"miappfiber/clientapi/auth"
	"miappfiber/clientapi/compliance"
	"miappfiber/clientapi/devices"
	"miappfiber/clientapi/duedates"
	"miappfiber/clientapi/home"
	"miappfiber/clientapi/kernel"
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
	return kernel.NewDeps(db, kernel.DefaultConfig(cfg.ClientJWTSecret), now), true
}

// Wire monta la API del cliente bajo /api/client/v1. DEBE llamarse ANTES de routes.Setup: el grupo /api del personal
// instala su JWT sobre todo el prefijo /api, y las rutas del cliente (que usan otro secreto) tienen que resolverse antes.
// Devuelve false si no se montó (secreto sin configurar).
func Wire(app *fiber.App, db *gorm.DB, cfg *config.Config) bool {
	d, ok := NewDeps(db, cfg, nil)
	if !ok {
		return false
	}
	if err := store.EnsureDefaults(db); err != nil {
		log.Printf("clientapi: no se pudo crear la configuración inicial de la app: %v", err)
	}
	Mount(app, d)
	log.Print("clientapi: API de la app de clientes montada en " + kernel.APIPrefix)
	return true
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
// client_access.manage (lo aplica routes.go sobre /api/client-access). Si el módulo no está configurado, no monta nada.
func RegisterStaffRoutes(r fiber.Router, db *gorm.DB, cfg *config.Config) bool {
	d, ok := NewDeps(db, cfg, nil)
	if !ok {
		return false
	}
	access.Register(r, d)
	return true
}

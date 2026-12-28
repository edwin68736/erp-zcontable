package controllers

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"miappfiber/database"
	"miappfiber/middleware"
	"miappfiber/models"
)

// areaParam área que filtra un listado: el parámetro `area` (contabilidad | administracion). Sin parámetro se usa
// Contabilidad, porque los listados generales (Pagos, Comprobantes) son de esa área y cada área ve solo sus registros.
// «todas» devuelve "" (sin filtro), para reportes que necesiten ambas.
func areaParam(c fiber.Ctx) string {
	v := strings.ToLower(strings.TrimSpace(c.Query("area", "")))
	if v == "todas" || v == "all" {
		// «Todas», pero solo las áreas en las que el usuario tiene permiso en esa ruta.
		return middleware.ScopedArea(c)
	}
	return models.NormalizeProductArea(v)
}

// paymentOutsideContabilidad devuelve un mensaje si el pago pertenece a otra área: desde Pagos (Contabilidad) no se
// editan ni eliminan los pagos de Administración (esos son ventas y se gestionan desde Ventas).
func paymentOutsideContabilidad(id uint) string {
	var area string
	database.DB.Model(&models.Payment{}).Where("id = ?", id).Select("area").Scan(&area)
	if area != "" && models.NormalizeProductArea(area) != models.ProductAreaContabilidad {
		return "Este pago pertenece a Administración (ventas): no se edita ni se elimina desde Pagos de Contabilidad"
	}
	return ""
}

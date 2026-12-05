package controllers

import (
	"strconv"

	"miappfiber/downloads"

	"github.com/gofiber/fiber/v3"
)

// DownloadFile sirve un instalador del ERP (auxiliar de Windows o extensión del navegador). Es público a propósito: se pide desde un
// enlace de descarga, que no puede enviar el token, y los archivos no tienen nada secreto (su código está en el repositorio).
// Solo se sirven los nombres de la lista cerrada de `downloads.Files`.
func DownloadFile(c fiber.Ctx) error {
	f, ok := downloads.Files[c.Params("name")]
	if !ok {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Archivo no encontrado"})
	}
	c.Set(fiber.HeaderContentType, f.ContentType)
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="`+f.Name+`"`)
	c.Set(fiber.HeaderContentLength, strconv.Itoa(len(f.Data)))
	// Se pide la versión vigente cada vez: tras una actualización no debe quedar una copia vieja en caché.
	c.Set(fiber.HeaderCacheControl, "no-cache")
	return c.Send(f.Data)
}

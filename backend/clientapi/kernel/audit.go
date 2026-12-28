package kernel

import (
	"log"

	"miappfiber/clientapi/store"

	"github.com/gofiber/fiber/v3"
)

// Audit deja constancia en client_access_log de una lectura sensible (estado de cuenta, liquidaciones, datos de pago).
// Solo registra respuestas exitosas; nunca guarda contenido, contraseñas ni datos personales.
func Audit(d *Deps, action string) fiber.Handler {
	return func(c fiber.Ctx) error {
		err := c.Next()
		if err != nil || c.Response().StatusCode() >= 400 {
			return err
		}
		company := CompanyID(c)
		row := store.ClientAccessLog{
			ClientAccountID: AccountID(c),
			SessionID:       SessionID(c),
			Action:          action,
			Resource:        c.Route().Path,
			ResourceID:      c.Params("id"),
			IP:              RemoteIP(c),
			CreatedAt:       d.Now(),
		}
		if company != 0 {
			row.CompanyID = &company
		}
		if e := d.DB.Create(&row).Error; e != nil {
			log.Printf("clientapi: bitácora: %v", e)
		}
		return nil
	}
}

package controllers

import (
	"strconv"
	"strings"
	"time"

	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// SunatInboxNotificationsAPI GET /api/supervisors/activity-modules/sunat-inbox/notifications?week_start=&company_ids=1,2
// La semana (lunes a sábado) de notificaciones de SUNAT sincronizadas de las empresas que muestra la tabla.
func (ctrl *SupervisorController) SunatInboxNotificationsAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
	}
	var ids []uint
	for _, p := range strings.Split(c.Query("company_ids"), ",") {
		if n, e := strconv.ParseUint(strings.TrimSpace(p), 10, 64); e == nil && n > 0 && len(ids) < 200 {
			ids = append(ids, uint(n))
		}
	}
	out, err := services.SharedSunatBuzonService().WeekNotifications(services.BuzonWeekParams{
		WeekStart:         c.Query("week_start", ""),
		CompanyIDs:        ids,
		AllowedCompanyIDs: allowed,
	}, time.Now())
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(out)
}

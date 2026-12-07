package controllers

import (
	"time"

	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// SunatInboxNotificationsAPI GET /api/supervisors/activity-modules/sunat-inbox/notifications?week_start=&q=&status=
// La semana (lunes a sábado) con las notificaciones de SUNAT sincronizadas de cada empresa del alcance.
func (ctrl *SupervisorController) SunatInboxNotificationsAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
	}
	page, perPage := paginationFromQuery(c)
	out, err := services.SharedSunatBuzonService().WeekNotifications(services.BuzonWeekParams{
		WeekStart:         c.Query("week_start", ""),
		Q:                 c.Query("q", ""),
		Status:            c.Query("status", ""),
		AssistantUserID:   queryUserID(c, "assistant_user_id"),
		SupervisorUserID:  queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
	}, time.Now())
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(out)
}

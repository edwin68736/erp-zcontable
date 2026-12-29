package controllers

import (
	"strconv"
	"strings"

	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// AdminController área Administración: control de cumpleaños de gerentes y calendario propio.
type AdminController struct {
	svc *services.AdminService
}

func NewAdminController() *AdminController {
	return &AdminController{svc: services.NewAdminService()}
}

func adminEventID(c fiber.Ctx) (uint, error) {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "ID de evento inválido")
	}
	return uint(id), nil
}

// adminEventError traduce los errores del servicio (mensajes en español para la persona) a un código HTTP.
func adminEventError(c fiber.Ctx, err error) error {
	status := fiber.StatusBadRequest
	if strings.Contains(err.Error(), "no encontrado") {
		status = fiber.StatusNotFound
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}

func (ctrl *AdminController) BirthdaysAPI(c fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage, _ := strconv.Atoi(c.Query("per_page", "20"))
	out, err := ctrl.svc.ListBirthdays(services.BirthdayListParams{
		Q:       c.Query("q", ""),
		Filter:  c.Query("filter", "all"),
		Today:   c.Query("today", ""),
		Page:    page,
		PerPage: perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{
		"data":        out.Rows,
		"total":       out.Total,
		"page":        out.Page,
		"per_page":    out.PerPage,
		"total_pages": out.TotalPages,
		"counts":      out.Counts,
	})
}

func (ctrl *AdminController) ListEventsAPI(c fiber.Ctx) error {
	rows, err := ctrl.svc.ListEvents(c.Query("from", ""), c.Query("to", ""))
	if err != nil {
		return adminEventError(c, err)
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *AdminController) CreateEventAPI(c fiber.Ctx) error {
	var body services.AdminEventInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, _ := getUserID(c)
	ev, err := ctrl.svc.CreateEvent(body, uid)
	if err != nil {
		return adminEventError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": ev})
}

func (ctrl *AdminController) UpdateEventAPI(c fiber.Ctx) error {
	id, err := adminEventID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	var body services.AdminEventInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	ev, err := ctrl.svc.UpdateEvent(id, body)
	if err != nil {
		return adminEventError(c, err)
	}
	return c.JSON(fiber.Map{"data": ev})
}

func (ctrl *AdminController) DeleteEventAPI(c fiber.Ctx) error {
	id, err := adminEventID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if err := ctrl.svc.DeleteEvent(id); err != nil {
		return adminEventError(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
}

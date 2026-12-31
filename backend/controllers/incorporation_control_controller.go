package controllers

import (
	"miappfiber/rbac"
	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// Control de Constitución de empresas (fase 5). Tablero y lista de atención: ver. Pausas: gestionar. Umbrales: catálogo.
// Productividad: supervisar. Resultados (dinero y márgenes): finanzas.

func (ctrl *IncorporationController) ControlDashboardAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	d, err := ctrl.svc.Dashboard(c.Query("plan", ""), services.Authz().HasPermission(uid, rbac.IncorporationFinance))
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) ControlListAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	r, err := ctrl.svc.ControlList(services.IncorporationControlParams{
		Kind: c.Query("kind", ""), PlanCode: c.Query("plan", ""), ResponsibleID: queryUint(c, "responsible_id"), Page: page, PerPage: perPage,
	})
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(r)
}

func (ctrl *IncorporationController) ProductivityAPI(c fiber.Ctx) error {
	r, err := ctrl.svc.Productivity(c.Query("month", ""), c.Query("plan", ""))
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": r})
}

func (ctrl *IncorporationController) ResultsAPI(c fiber.Ctx) error {
	r, err := ctrl.svc.Results(c.Query("from", ""), c.Query("to", ""), c.Query("plan", ""))
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": r})
}

func (ctrl *IncorporationController) SaveThresholdsAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var in services.IncorporationThresholds
	if err := c.Bind().Body(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos no válidos"})
	}
	r, err := ctrl.svc.SaveThresholds(in, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": r})
}

func (ctrl *IncorporationController) PauseReasonsAPI(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"data": ctrl.svc.PauseReasons()})
}

func (ctrl *IncorporationController) FilePausesAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	r, err := ctrl.svc.FilePauses(id)
	if err != nil {
		return incServerErr(c, err)
	}
	return c.JSON(fiber.Map{"data": r})
}

func (ctrl *IncorporationController) StartPauseAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var in services.IncorporationPauseInput
	if err := c.Bind().Body(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos no válidos"})
	}
	d, err := ctrl.svc.StartPause(id, in, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) EndPauseAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	d, err := ctrl.svc.EndPause(id, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

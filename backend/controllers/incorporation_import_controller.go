package controllers

import (
	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// Carga inicial del corte (fase 6): requiere el permiso de catálogo (lo usa quien pone en marcha el módulo).

func (ctrl *IncorporationController) ImportColumnsAPI(c fiber.Ctx) error {
	cols, err := ctrl.svc.ImportColumns(c.Query("plan", ""))
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": cols})
}

func (ctrl *IncorporationController) ImportAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var in services.IncorporationImportInput
	if err := c.Bind().Body(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos no válidos"})
	}
	r, err := ctrl.svc.ImportFiles(in, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": r})
}

// Cambio de plan (D9): vista previa (qué pasaría) y confirmación. Gestionar.

func (ctrl *IncorporationController) PlanChangePreviewAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	pv, err := ctrl.svc.PreviewPlanChange(id, c.Query("plan", ""))
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": pv})
}

func (ctrl *IncorporationController) PlanChangeAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var in services.IncorporationPlanChangeInput
	if err := c.Bind().Body(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	d, err := ctrl.svc.ChangePlan(id, in, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

// Tarifario editable: ver (cualquiera con acceso al módulo), editar (catálogo).

func (ctrl *IncorporationController) TariffAPI(c fiber.Ctx) error {
	t, err := ctrl.svc.Tariff()
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": t})
}

func (ctrl *IncorporationController) SaveTiersAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var in struct {
		Tiers []services.IncorporationTierDTO `json:"tiers"`
	}
	if err := c.Bind().Body(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	if err := ctrl.svc.SaveTiers(c.Params("plan"), in.Tiers, uid); err != nil {
		return incFail(c, err)
	}
	return ctrl.TariffAPI(c)
}

func (ctrl *IncorporationController) SaveCatalogPricesAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var in services.IncorporationCatalogPriceInput
	if err := c.Bind().Body(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	if err := ctrl.svc.SaveCatalogPrices(in, uid); err != nil {
		return incFail(c, err)
	}
	return ctrl.TariffAPI(c)
}

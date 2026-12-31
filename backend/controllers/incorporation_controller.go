package controllers

import (
	"errors"
	"strconv"
	"strings"

	"miappfiber/models"
	"miappfiber/rbac"
	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

// IncorporationController área Administración → Constitución de empresas: expedientes, etapas por plan y solicitantes.
type IncorporationController struct {
	svc *services.IncorporationService
}

func NewIncorporationController() *IncorporationController {
	return &IncorporationController{svc: services.NewIncorporationService()}
}

func incFail(c fiber.Ctx, err error) error {
	var conflict *services.IncorporationConflictError
	if errors.As(err, &conflict) {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": conflict.Error(), "code": "CONFLICT", "current": conflict.Current})
	}
	status := fiber.StatusBadRequest
	if strings.Contains(err.Error(), "no encontrad") {
		status = fiber.StatusNotFound
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}

func incServerErr(c fiber.Ctx, err error) error {
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
}

func incID(c fiber.Ctx) (uint, error) {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "ID inválido")
	}
	return uint(id), nil
}

func (ctrl *IncorporationController) PlansAPI(c fiber.Ctx) error {
	rows, err := ctrl.svc.ListPlans(c.Query("active", "") == "1")
	if err != nil {
		return incServerErr(c, err)
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *IncorporationController) NotariesAPI(c fiber.Ctx) error {
	rows, err := ctrl.svc.ListNotaries(c.Query("active", "") == "1")
	if err != nil {
		return incServerErr(c, err)
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *IncorporationController) SaveNotaryAPI(c fiber.Ctx) error {
	var id uint
	if c.Params("id") != "" {
		v, err := incID(c)
		if err != nil {
			return err
		}
		id = v
	}
	var body services.IncorporationNotaryInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	n, err := ctrl.svc.SaveNotary(id, body)
	if err != nil {
		return incFail(c, err)
	}
	status := fiber.StatusOK
	if id == 0 {
		status = fiber.StatusCreated
	}
	return c.Status(status).JSON(fiber.Map{"data": n})
}

func (ctrl *IncorporationController) ResponsiblesAPI(c fiber.Ctx) error {
	rows, err := ctrl.svc.ListResponsibles()
	if err != nil {
		return incServerErr(c, err)
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *IncorporationController) ApplicantsAPI(c fiber.Ctx) error {
	rows, err := ctrl.svc.SearchApplicants(c.Query("q", ""))
	if err != nil {
		return incServerErr(c, err)
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *IncorporationController) ListFilesAPI(c fiber.Ctx) error {
	page, perPage := pageParams(c)
	out, err := ctrl.svc.ListFiles(services.IncorporationListParams{
		PlanCode: c.Query("plan", ""), Q: c.Query("q", ""), Status: c.Query("status", ""),
		ResponsibleID: queryUint(c, "responsible_id"), Order: c.Query("order", ""), Page: page, PerPage: perPage,
	})
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(out)
}

func (ctrl *IncorporationController) GetFileAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	d, err := ctrl.svc.GetFile(id)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) CreateFileAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var body services.IncorporationCreateInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	d, err := ctrl.svc.CreateFile(body, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": d})
}

// UpdateFileAPI guardado por celda: cambia campos y/o etapas de UN expediente con control de versión (409 si otra persona lo tocó).
func (ctrl *IncorporationController) UpdateFileAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var body services.IncorporationUpdateInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	d, err := ctrl.svc.UpdateFile(id, body, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

// StatusAPI abandonar (quien edita expedientes), anular o reabrir (solo supervisión).
func (ctrl *IncorporationController) StatusAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var body services.IncorporationStatusInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	if body.Status != models.IncorporationStatusAbandonado && !services.Authz().HasPermission(uid, rbac.IncorporationSupervise) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Solo la supervisión puede anular o reabrir un expediente"})
	}
	d, err := ctrl.svc.ChangeStatus(id, body, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) LinkCompanyAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	var body struct {
		CompanyID uint `json:"company_id"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	d, err := ctrl.svc.LinkCompany(id, body.CompanyID, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

func (ctrl *IncorporationController) CreateCompanyAPI(c fiber.Ctx) error {
	id, err := incID(c)
	if err != nil {
		return err
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	d, err := ctrl.svc.CreateCompany(id, uid)
	if err != nil {
		return incFail(c, err)
	}
	return c.JSON(fiber.Map{"data": d})
}

package controllers

import (
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"miappfiber/rbac"
	"miappfiber/services"

	"github.com/gofiber/fiber/v3"
)

type SupervisorController struct {
	svc    *services.SupervisorService
	access *services.AccessService
}

func NewSupervisorController() *SupervisorController {
	return &SupervisorController{
		svc:    services.NewSupervisorService(),
		access: services.NewAccessService(),
	}
}

func (ctrl *SupervisorController) allowedCompanyIDs(c fiber.Ctx) ([]uint, error) {
	if hasStudioScope(c) {
		return nil, nil
	}
	uid, err := getUserID(c)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "No autenticado")
	}
	return ctrl.access.GetAllowedCompanyIDs(uid)
}

func (ctrl *SupervisorController) ensureControlCompany(c fiber.Ctx, controlID uint) error {
	if controlID == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "control requerido")
	}
	ctrlRow, err := ctrl.svc.GetControl(controlID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Control no encontrado")
	}
	if hasStudioScope(c) {
		return nil
	}
	uid, err := getUserID(c)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "No autenticado")
	}
	ok, err := ctrl.svc.CanAccessCompany(uid, ctrlRow.CompanyID, false)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "Error de acceso")
	}
	if !ok {
		return fiber.NewError(fiber.StatusForbidden, "Sin acceso a esta empresa")
	}
	return nil
}

func (ctrl *SupervisorController) ensureDeclarationCompany(c fiber.Ctx, declarationID uint) error {
	controlID, err := ctrl.svc.ControlIDForDeclaration(declarationID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Declaración no encontrada")
	}
	return ctrl.ensureControlCompany(c, controlID)
}

func (ctrl *SupervisorController) ensureHistoryEntityAccess(c fiber.Ctx, entityType string, entityID uint) error {
	switch entityType {
	case "monthly_control", "control":
		return ctrl.ensureControlCompany(c, entityID)
	case "declaration":
		return ctrl.ensureDeclarationCompany(c, entityID)
	default:
		return fiber.NewError(fiber.StatusBadRequest, "entity_type no soportado")
	}
}

func (ctrl *SupervisorController) ensureObservationScope(c fiber.Ctx, controlID, declarationID uint) error {
	if controlID > 0 {
		return ctrl.ensureControlCompany(c, controlID)
	}
	if declarationID > 0 {
		return ctrl.ensureDeclarationCompany(c, declarationID)
	}
	return fiber.NewError(fiber.StatusBadRequest, "control_id o declaration_id requerido")
}

func parseDatePtr(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func paginationFromQuery(c fiber.Ctx) (page, perPage int) {
	page, perPage = 1, 20
	if v := c.Query("page", "1"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			page = p
		}
	}
	if v := c.Query("per_page", "20"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			perPage = n
		}
	}
	return page, perPage
}

// DashboardAPI GET /api/supervisors/dashboard?period_ym=YYYY-MM
// dashboardParamsFromQuery arma los filtros comunes del dashboard (período, empresa, estado
// general, riesgo, responsable, supervisor, alcance) — compartido por DashboardAPI y
// PdtSummaryAPI para que ambos endpoints respeten exactamente los mismos filtros.
func (ctrl *SupervisorController) dashboardParamsFromQuery(c fiber.Ctx) (services.SupervisorDashboardParams, error) {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		return services.SupervisorDashboardParams{}, err
	}
	p := services.SupervisorDashboardParams{
		PeriodYM:          c.Query("period_ym", time.Now().Format("2006-01")),
		GeneralStatus:     c.Query("general_status", ""),
		RiskLevel:         c.Query("risk_level", ""),
		AllowedCompanyIDs: allowed,
	}
	if v := c.Query("company_id", ""); v != "" {
		if id, e := strconv.ParseUint(v, 10, 32); e == nil {
			p.CompanyID = uint(id)
		}
	}
	if v := c.Query("responsible_user_id", ""); v != "" {
		if id, e := strconv.ParseUint(v, 10, 32); e == nil {
			p.ResponsibleUserID = uint(id)
		}
	}
	if v := c.Query("supervisor_user_id", ""); v != "" {
		if id, e := strconv.ParseUint(v, 10, 32); e == nil {
			p.SupervisorUserID = uint(id)
		}
	}
	return p, nil
}

func (ctrl *SupervisorController) DashboardAPI(c fiber.Ctx) error {
	p, err := ctrl.dashboardParamsFromQuery(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	data, err := ctrl.svc.Dashboard(p)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// PdtSummaryAPI GET /api/supervisors/dashboard/pdt-summary — resumen agregado PDT 601/621 del
// período (una consulta agrupada en el servidor, mismos filtros que DashboardAPI). Reemplaza la
// agregación que antes hacía el navegador trayendo todos los controles + declaraciones del
// período uno por uno.
func (ctrl *SupervisorController) PdtSummaryAPI(c fiber.Ctx) error {
	p, err := ctrl.dashboardParamsFromQuery(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	data, err := ctrl.svc.PdtDashboardSummary(p)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// PdtAssistantPerformanceAPI GET /api/supervisors/dashboard/pdt-assistant-performance — desglosa
// PdtSummaryAPI por asistente (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §12.3), mismos filtros.
func (ctrl *SupervisorController) PdtAssistantPerformanceAPI(c fiber.Ctx) error {
	p, err := ctrl.dashboardParamsFromQuery(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	data, err := ctrl.svc.PdtAssistantPerformance(p)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// PdtBucketCompaniesAPI GET /api/supervisors/dashboard/pdt-bucket-companies — lista de empresas
// detrás de un bucket puntual de una tarjeta PDT 601/621 del dashboard (p. ej. "Vencidas": 21 →
// clic → esta lista), mismos filtros que DashboardAPI/PdtSummaryAPI más declaration_type y bucket.
func (ctrl *SupervisorController) PdtBucketCompaniesAPI(c fiber.Ctx) error {
	p, err := ctrl.dashboardParamsFromQuery(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	declarationType := c.Query("declaration_type", "")
	bucket := c.Query("bucket", "")
	search := c.Query("q", "")
	page, perPage := paginationFromQuery(c)
	data, total, err := ctrl.svc.ListPdtBucketCompanies(p, declarationType, bucket, search, page, perPage)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{
		"data": data,
		"pagination": fiber.Map{
			"page": page, "per_page": perPage, "total": total,
			"total_pages": (total + int64(perPage) - 1) / int64(perPage),
		},
	})
}

// ComplianceTrendAPI GET /api/supervisors/dashboard/compliance-trend — cumplimiento mensual de
// los últimos `months` (default 6) meses terminando en period_ym, mismos filtros que DashboardAPI.
func (ctrl *SupervisorController) ComplianceTrendAPI(c fiber.Ctx) error {
	p, err := ctrl.dashboardParamsFromQuery(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	months := 6
	if v := c.Query("months", ""); v != "" {
		if n, e := strconv.Atoi(v); e == nil && n > 0 {
			months = n
		}
	}
	data, err := ctrl.svc.ComplianceTrend(p, months)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// Periods
func (ctrl *SupervisorController) ListPeriodsAPI(c fiber.Ctx) error {
	page, perPage := paginationFromQuery(c)
	rows, total, err := ctrl.svc.ListPeriods(page, perPage)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{
		"data": rows,
		"pagination": fiber.Map{
			"page": page, "per_page": perPage, "total": total,
			"total_pages": (total + int64(perPage) - 1) / int64(perPage),
		},
	})
}

func (ctrl *SupervisorController) CreatePeriodAPI(c fiber.Ctx) error {
	var body struct {
		PeriodYM          string `json:"period_ym"`
		Notes             string `json:"notes"`
		BootstrapControls bool   `json:"bootstrap_controls"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "JSON inválido"})
	}
	p, err := ctrl.svc.CreatePeriod(body.PeriodYM, body.Notes)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	resp := fiber.Map{"data": p}
	if body.BootstrapControls {
		allowed, aerr := ctrl.allowedCompanyIDs(c)
		if aerr != nil {
			if e, ok := aerr.(*fiber.Error); ok {
				return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
			}
		}
		boot, berr := ctrl.svc.BootstrapControlsForPeriod(p.PeriodYM, allowed)
		if berr != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": berr.Error(), "data": p})
		}
		resp["bootstrap"] = boot
	}
	return c.Status(fiber.StatusCreated).JSON(resp)
}

func (ctrl *SupervisorController) BootstrapPeriodAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	allowed, aerr := ctrl.allowedCompanyIDs(c)
	if aerr != nil {
		if e, ok := aerr.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	boot, berr := ctrl.svc.BootstrapControlsForPeriodID(uint(id), allowed)
	if berr != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": berr.Error()})
	}
	return c.JSON(fiber.Map{"data": boot})
}

func (ctrl *SupervisorController) UpdatePeriodAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	var body struct {
		Notes string `json:"notes"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "JSON inválido"})
	}
	p, err := ctrl.svc.UpdatePeriod(uint(id), body.Notes)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": p})
}

func (ctrl *SupervisorController) DeletePeriodAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.svc.DeletePeriod(uint(id)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (ctrl *SupervisorController) ClosePeriodAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	p, err := ctrl.svc.ClosePeriod(uint(id), uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": p})
}

// Controls
func (ctrl *SupervisorController) ListControlsAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	page, perPage := paginationFromQuery(c)
	p := services.SupervisorListParams{
		PeriodYM:          c.Query("period_ym", ""),
		GeneralStatus:     c.Query("general_status", ""),
		RiskLevel:         c.Query("risk_level", ""),
		Q:                 c.Query("q", ""),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
	}
	if v := c.Query("company_id", ""); v != "" {
		if id, e := strconv.ParseUint(v, 10, 32); e == nil && id > 0 {
			p.CompanyID = uint(id)
		}
	}
	rows, total, err := ctrl.svc.ListControls(p)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{
		"data": rows,
		"pagination": fiber.Map{
			"page": page, "per_page": perPage, "total": total,
			"total_pages": (total + int64(perPage) - 1) / int64(perPage),
		},
	})
}

func (ctrl *SupervisorController) GetControlAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	row, err := ctrl.svc.GetControl(uint(id))
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "No encontrado"})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) bindControlInput(c fiber.Ctx) (services.SupervisorControlInput, error) {
	var body struct {
		CompanyID         uint    `json:"company_id"`
		PeriodYM          string  `json:"period_ym"`
		TaxRegime         string  `json:"tax_regime"`
		ResponsibleUserID *uint   `json:"responsible_user_id"`
		SupervisorUserID  *uint   `json:"supervisor_user_id"`
		DueDate           *string `json:"due_date"`
		GeneralStatus     string  `json:"general_status"`
		RiskLevel         string  `json:"risk_level"`
		Observations      string  `json:"observations"`
		InfoReceivedAt    *string `json:"info_received_at"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return services.SupervisorControlInput{}, err
	}
	in := services.SupervisorControlInput{
		CompanyID:         body.CompanyID,
		PeriodYM:          body.PeriodYM,
		TaxRegime:         body.TaxRegime,
		ResponsibleUserID: body.ResponsibleUserID,
		SupervisorUserID:  body.SupervisorUserID,
		GeneralStatus:     body.GeneralStatus,
		RiskLevel:         body.RiskLevel,
		Observations:      body.Observations,
	}
	if body.DueDate != nil {
		t, err := parseDatePtr(*body.DueDate)
		if err != nil {
			return in, err
		}
		in.DueDate = t
	}
	if body.InfoReceivedAt != nil {
		t, err := time.Parse(time.RFC3339, *body.InfoReceivedAt)
		if err != nil {
			t2, err2 := parseDatePtr(*body.InfoReceivedAt)
			if err2 != nil {
				return in, err
			}
			in.InfoReceivedAt = t2
		} else {
			in.InfoReceivedAt = &t
		}
	}
	return in, nil
}

func (ctrl *SupervisorController) CreateControlAPI(c fiber.Ctx) error {
	in, err := ctrl.bindControlInput(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "JSON inválido"})
	}
	if !hasStudioScope(c) {
		uid, e := getUserID(c)
		if e != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, e := ctrl.svc.CanAccessCompany(uid, in.CompanyID, false)
		if e != nil || !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	row, err := ctrl.svc.CreateControl(in)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) UpdateControlAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	in, err := ctrl.bindControlInput(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "JSON inválido"})
	}
	row, err := ctrl.svc.UpdateControl(uint(id), in)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) RegisterInfoReceivedAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	row, err := ctrl.svc.RegisterInfoReceived(uint(id))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) DeleteControlAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	if err := ctrl.svc.DeleteControl(uint(id)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

// Declarations
func (ctrl *SupervisorController) ListDeclarationsAPI(c fiber.Ctx) error {
	cid, err := strconv.ParseUint(c.Params("controlId"), 10, 32)
	if err != nil || cid == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "controlId inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(cid)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	rows, err := ctrl.svc.ListDeclarations(uint(cid))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *SupervisorController) UpdateDeclarationAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureDeclarationCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	var body struct {
		Status            string  `json:"status"`
		Notes             string  `json:"notes"`
		ResponsibleUserID *uint   `json:"responsible_user_id"`
		ApproverUserID    *uint   `json:"approver_user_id"`
		ProgressPct       *int    `json:"progress_pct"`
		Priority          string  `json:"priority"`
		DueDate           *string `json:"due_date"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "JSON inválido"})
	}
	in := services.SupervisorDeclarationInput{
		Status: body.Status, Notes: body.Notes,
		ResponsibleUserID: body.ResponsibleUserID, ApproverUserID: body.ApproverUserID,
		ProgressPct: body.ProgressPct, Priority: body.Priority,
	}
	if body.DueDate != nil {
		t, e := parseDatePtr(*body.DueDate)
		if e != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "fecha inválida"})
		}
		in.DueDate = t
	}
	uid, _ := getUserID(c)
	row, err := ctrl.svc.UpdateDeclaration(uint(id), in, uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) ApproveDeclarationAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureDeclarationCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.ApproveDeclaration(uint(id), uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) ObserveDeclarationAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureDeclarationCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	var body struct {
		Notes string `json:"notes"`
	}
	_ = c.Bind().Body(&body)
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.ObserveDeclaration(uint(id), uid, body.Notes)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// ReopenDeclarationAPI POST /api/supervisors/declarations/:id/reopen — revierte una declaración
// pdt_601/pdt_621 "entregada" de vuelta a "por_revisar" (docs/diseno-estados-pdt601-pdt621-2026-09-16.md
// §7). Permiso dedicado (supervisors.declarations_reopen), separado de Approve/Observe/Update.
func (ctrl *SupervisorController) ReopenDeclarationAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureDeclarationCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.Bind().Body(&body)
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.ReopenDeclaration(uint(id), uid, body.Reason)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) DeleteDeclarationAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	if err := ctrl.ensureDeclarationCompany(c, uint(id)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	if err := ctrl.svc.DeleteDeclaration(uint(id)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

// Liquidation
func (ctrl *SupervisorController) GetLiquidationAPI(c fiber.Ctx) error {
	cid, err := strconv.ParseUint(c.Params("controlId"), 10, 32)
	if err != nil || cid == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "controlId inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(cid)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	row, err := ctrl.svc.GetLiquidationByControl(uint(cid))
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "No encontrado"})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) UpdateLiquidationAPI(c fiber.Ctx) error {
	cid, err := strconv.ParseUint(c.Params("controlId"), 10, 32)
	if err != nil || cid == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "controlId inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(cid)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	var body struct {
		IGV               float64 `json:"igv"`
		RentaMensual      float64 `json:"renta_mensual"`
		OtrosTributos     float64 `json:"otros_tributos"`
		ResponsibleUserID *uint   `json:"responsible_user_id"`
		ApproverUserID    *uint   `json:"approver_user_id"`
		ValidationStatus  string  `json:"validation_status"`
		Notes             string  `json:"notes"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "JSON inválido"})
	}
	in := services.SupervisorLiquidationInput{
		IGV: body.IGV, RentaMensual: body.RentaMensual, OtrosTributos: body.OtrosTributos,
		ResponsibleUserID: body.ResponsibleUserID, ApproverUserID: body.ApproverUserID,
		ValidationStatus: body.ValidationStatus, Notes: body.Notes,
	}
	row, err := ctrl.svc.UpdateLiquidation(uint(cid), in)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) ApproveLiquidationAPI(c fiber.Ctx) error {
	cid, err := strconv.ParseUint(c.Params("controlId"), 10, 32)
	if err != nil || cid == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "controlId inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(cid)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.ApproveLiquidation(uint(cid), uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) ObserveLiquidationAPI(c fiber.Ctx) error {
	cid, err := strconv.ParseUint(c.Params("controlId"), 10, 32)
	if err != nil || cid == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "controlId inválido"})
	}
	if err := ctrl.ensureControlCompany(c, uint(cid)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	var body struct {
		Notes string `json:"notes"`
	}
	_ = c.Bind().Body(&body)
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.ObserveLiquidation(uint(cid), uid, body.Notes)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// Reports
func (ctrl *SupervisorController) reportListParams(c fiber.Ctx) (services.SupervisorReportListParams, int, int, error) {
	ym := c.Query("period_ym", "")
	if ym == "" {
		return services.SupervisorReportListParams{}, 0, 0, fiber.NewError(fiber.StatusBadRequest, "period_ym requerido")
	}
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		return services.SupervisorReportListParams{}, 0, 0, err
	}
	page, perPage := paginationFromQuery(c)
	return services.SupervisorReportListParams{
		PeriodYM: ym, Q: c.Query("q", ""), AllowedCompanyIDs: allowed, Page: page, PerPage: perPage,
	}, page, perPage, nil
}

func (ctrl *SupervisorController) ReportMonthlyAPI(c fiber.Ctx) error {
	params, page, perPage, err := ctrl.reportListParams(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	kind := c.Query("kind", "monthly")
	if kind == "productivity" {
		rows, err := ctrl.svc.ReportProductivity(services.SupervisorDashboardParams{
			PeriodYM: params.PeriodYM, AllowedCompanyIDs: params.AllowedCompanyIDs,
		})
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}
		if rows == nil {
			rows = []services.SupervisorProductivityRow{}
		}
		return c.JSON(fiber.Map{"data": rows})
	}
	if kind == "observations" {
		rows, total, err := ctrl.svc.ReportObservationsHistory(params)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}
		if rows == nil {
			rows = []services.SupervisorObservationReportRow{}
		}
		return c.JSON(fiber.Map{
			"data": rows,
			"pagination": fiber.Map{
				"page": page, "per_page": perPage, "total": total,
				"total_pages": (total + int64(perPage) - 1) / int64(perPage),
			},
		})
	}
	rows, total, err := ctrl.svc.ReportList(kind, params)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if rows == nil {
		rows = []services.SupervisorReportRow{}
	}
	return c.JSON(fiber.Map{
		"data": rows,
		"pagination": fiber.Map{
			"page": page, "per_page": perPage, "total": total,
			"total_pages": (total + int64(perPage) - 1) / int64(perPage),
		},
	})
}

func (ctrl *SupervisorController) ListHistoryAPI(c fiber.Ctx) error {
	entityType := c.Query("entity_type", "")
	eid, err := strconv.ParseUint(c.Query("entity_id", "0"), 10, 32)
	if entityType == "" || err != nil || eid == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "entity_type y entity_id requeridos"})
	}
	if err := ctrl.ensureHistoryEntityAccess(c, entityType, uint(eid)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	rows, err := ctrl.svc.ListChangeHistory(entityType, uint(eid))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *SupervisorController) ListObservationsAPI(c fiber.Ctx) error {
	cid, _ := strconv.ParseUint(c.Query("control_id", "0"), 10, 32)
	did, _ := strconv.ParseUint(c.Query("declaration_id", "0"), 10, 32)
	if err := ctrl.ensureObservationScope(c, uint(cid), uint(did)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	rows, err := ctrl.svc.ListObservations(uint(cid), uint(did))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *SupervisorController) CreateObservationAPI(c fiber.Ctx) error {
	var body struct {
		MonthlyControlID uint   `json:"monthly_control_id"`
		DeclarationID    uint   `json:"declaration_id"`
		Body             string `json:"body"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "JSON inválido"})
	}
	if err := ctrl.ensureObservationScope(c, body.MonthlyControlID, body.DeclarationID); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.CreateObservation(body.MonthlyControlID, body.DeclarationID, uid, body.Body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) ListAttachmentsAPI(c fiber.Ctx) error {
	cid, _ := strconv.ParseUint(c.Query("control_id", "0"), 10, 32)
	did, _ := strconv.ParseUint(c.Query("declaration_id", "0"), 10, 32)
	if err := ctrl.ensureObservationScope(c, uint(cid), uint(did)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	rows, err := ctrl.svc.ListAttachments(uint(cid), uint(did))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *SupervisorController) UploadAttachmentAPI(c fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "archivo requerido"})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	cid, _ := strconv.ParseUint(c.FormValue("control_id", "0"), 10, 32)
	did, _ := strconv.ParseUint(c.FormValue("declaration_id", "0"), 10, 32)
	if cid == 0 && did == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "control_id o declaration_id requerido"})
	}
	if err := ctrl.ensureObservationScope(c, uint(cid), uint(did)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	// El archivo PDT 621 lo carga solo el supervisor (quien puede aprobar declaraciones), nunca el
	// asistente — mismo criterio que la recepción del archivador (Pdt621RecepcionarAPI).
	if did > 0 && !services.Authz().HasPermission(uid, rbac.SupervisorsDeclarationsApprove) && ctrl.svc.IsPdt621Declaration(uint(did)) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "el archivo PDT 621 lo carga solo el supervisor"})
	}
	if err := ctrl.svc.EnsureAttachmentTargetUnlocked(uint(cid), uint(did)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if fh.Size > 10*1024*1024 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "archivo máximo 10 MB"})
	}
	f, err := fh.Open()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	defer f.Close()
	data := make([]byte, fh.Size)
	// io.ReadFull (no f.Read directo): un solo Read() no garantiza llenar el buffer completo —
	// para archivos grandes puede devolver menos bytes de los pedidos sin error, guardando el
	// archivo truncado en silencio (se sube "OK" pero queda corrupto/no abre al descargar).
	if _, err := io.ReadFull(f, data); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	url, err := ctrl.svc.StoreSupervisorUpload(fh.Filename, data)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	row, err := ctrl.svc.SaveAttachment(uint(cid), uint(did), uid, fh.Filename, url)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": row})
}

func (ctrl *SupervisorController) DeleteAttachmentAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "id inválido"})
	}
	att, err := ctrl.svc.GetAttachmentByID(uint(id))
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "adjunto no encontrado"})
	}
	var cid, did uint
	if att.MonthlyControlID != nil {
		cid = *att.MonthlyControlID
	}
	if att.DeclarationID != nil {
		did = *att.DeclarationID
	}
	if err := ctrl.ensureObservationScope(c, cid, did); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
	}
	if err := ctrl.svc.EnsureAttachmentTargetUnlocked(cid, did); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if err := ctrl.svc.DeleteAttachment(uint(id)); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (ctrl *SupervisorController) ListNotificationsAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	unread := c.Query("unread", "") == "1"
	rows, err := ctrl.svc.ListNotifications(uid, unread, 80)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

func (ctrl *SupervisorController) MarkNotificationReadAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	if err := ctrl.svc.MarkNotificationRead(uint(id), uid); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"ok": true})
}

// PreliminarVentasListAPI GET /api/supervisors/activity-modules/preliminar-ventas
func (ctrl *SupervisorController) PreliminarVentasListAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	page, perPage := paginationFromQuery(c)
	rows, total, err := ctrl.svc.ListPreliminarVentas(services.PreliminarVentasListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Q:                 c.Query("q", ""),
		Status:            c.Query("status", ""),
		AssistantUserID:  queryUserID(c, "assistant_user_id"),
		SupervisorUserID: queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if rows == nil {
		rows = []services.PreliminarVentasListRow{}
	}
	return c.JSON(fiber.Map{
		"data": rows,
		"pagination": fiber.Map{
			"page": page, "per_page": perPage, "total": total,
			"total_pages": (total + int64(perPage) - 1) / int64(perPage),
		},
	})
}

// PreliminarVentasExportAPI GET /api/supervisors/activity-modules/preliminar-ventas/export
// Mismos filtros que el listado, sin paginar — para el reporte Excel.
func (ctrl *SupervisorController) PreliminarVentasExportAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	rows, _, err := ctrl.svc.ListPreliminarVentas(services.PreliminarVentasListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Q:                 c.Query("q", ""),
		Status:            c.Query("status", ""),
		AssistantUserID:  queryUserID(c, "assistant_user_id"),
		SupervisorUserID: queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		All:               true,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if rows == nil {
		rows = []services.PreliminarVentasListRow{}
	}
	return c.JSON(fiber.Map{"data": rows})
}

// preliminarVentasSlotFromParams valida :slotIndex (1 o 2) del path.
func preliminarVentasSlotFromParams(c fiber.Ctx) (int, error) {
	slot, err := strconv.Atoi(c.Params("slotIndex"))
	if err != nil || (slot != 1 && slot != 2) {
		return 0, errors.New("entrega inválida (use 1 o 2)")
	}
	return slot, nil
}

// PreliminarVentasSlotDetailAPI GET .../preliminar-ventas/companies/:companyId/slots/:slotIndex
func (ctrl *SupervisorController) PreliminarVentasSlotDetailAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	slotIndex, err := preliminarVentasSlotFromParams(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	row, err := ctrl.svc.EnsurePreliminarVentasSlot(uint(companyID), periodYM, slotIndex)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// PreliminarVentasSlotSaveAPI PUT .../preliminar-ventas/companies/:companyId/slots/:slotIndex
func (ctrl *SupervisorController) PreliminarVentasSlotSaveAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	slotIndex, err := preliminarVentasSlotFromParams(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	var body services.PreliminarVentasRecordInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	row, err := ctrl.svc.SavePreliminarVentasSlotRecord(uint(companyID), periodYM, slotIndex, body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// PreliminarVentasSlotMarkSentAPI POST .../preliminar-ventas/companies/:companyId/slots/:slotIndex/sent
func (ctrl *SupervisorController) PreliminarVentasSlotMarkSentAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	slotIndex, err := preliminarVentasSlotFromParams(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	uid, uerr := getUserID(c)
	if uerr != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	if !hasStudioScope(c) {
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	row, err := ctrl.svc.MarkPreliminarVentasSlotSent(uint(companyID), periodYM, slotIndex, uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// InformeDeudasListAPI GET /api/supervisors/activity-modules/informe-deudas
func (ctrl *SupervisorController) InformeDeudasListAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	page, perPage := paginationFromQuery(c)
	out, err := ctrl.svc.ListInformeDeudas(services.InformeDeudasListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Q:                 c.Query("q", ""),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if out.Rows == nil {
		out.Rows = []services.InformeDeudasListRow{}
	}
	return c.JSON(fiber.Map{
		"data": out.Rows,
		"pagination": fiber.Map{
			"page": out.Page, "per_page": out.PerPage, "total": out.Total, "total_pages": out.TotalPages,
		},
	})
}

// DetraccionesListAPI GET /api/supervisors/activity-modules/detracciones
func (ctrl *SupervisorController) DetraccionesListAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	page, perPage := paginationFromQuery(c)
	out, err := ctrl.svc.ListDetracciones(services.DetraccionesListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		AssistantUserID:  queryUserID(c, "assistant_user_id"),
		SupervisorUserID: queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if out.Rows == nil {
		out.Rows = []services.DetraccionesListRow{}
	}
	return c.JSON(fiber.Map{
		"data":           out.Rows,
		"period_enabled": services.ActivityPeriodEnabled(strings.TrimSpace(c.Query("period_ym", ""))),
		"pagination": fiber.Map{
			"page": out.Page, "per_page": out.PerPage, "total": out.Total, "total_pages": out.TotalPages,
		},
	})
}

// DetraccionesExportAPI GET /api/supervisors/activity-modules/detracciones/export
// Devuelve, en una sola respuesta, TODAS las empresas que matchean los filtros (sin paginar) —
// usado por el reporte Excel del listado.
func (ctrl *SupervisorController) DetraccionesExportAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	rows, err := ctrl.svc.ExportDetracciones(services.DetraccionesListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		AssistantUserID:  queryUserID(c, "assistant_user_id"),
		SupervisorUserID: queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if rows == nil {
		rows = []services.DetraccionesListRow{}
	}
	return c.JSON(fiber.Map{"data": rows})
}

// DetraccionesDetailAPI GET /api/supervisors/activity-modules/detracciones/companies/:companyId
func (ctrl *SupervisorController) DetraccionesDetailAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	row, err := ctrl.svc.EnsureDetracciones(uint(companyID), periodYM)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// DetraccionesSetSuspendidaAPI PUT /api/supervisors/activity-modules/detracciones/companies/:companyId/suspendida
// Único endpoint de todo el sistema que marca/desmarca "suspendida" (docs/diseno-limpieza-control-
// detail-2026-09-16.md §5.9.7) — PDT 601, PDT 621 y Buzón SOL solo la leen, nunca la escriben.
func (ctrl *SupervisorController) DetraccionesSetSuspendidaAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	var body struct {
		Suspendida bool `json:"suspendida"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	if !services.ActivityPeriodEnabled(periodYM) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": services.ActivityPeriodNotEnabledError(periodYM).Error()})
	}
	row, err := ctrl.svc.SetDetraccionesSuspendida(uint(companyID), periodYM, body.Suspendida)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// CompanySetSuspendidaAPI PUT /api/supervisors/activity-modules/companies/:companyId/suspendida?period_ym=
// Marca/desmarca a una empresa como suspendida en el período desde CUALQUIER módulo de actividades (Buzón
// SOL, Preliminar, Detracciones, PDT 601/621…): la marca es global del control mensual, así que queda
// igual en todos. Mismo permiso y mismo control de acceso a la empresa que el endpoint de Detracciones.
func (ctrl *SupervisorController) CompanySetSuspendidaAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	uid, uerr := getUserID(c)
	if uerr != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	if !hasStudioScope(c) {
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	var body struct {
		Suspendida bool `json:"suspendida"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	suspendida, err := ctrl.svc.SetCompanySuspendida(uint(companyID), periodYM, body.Suspendida, uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"company_id": companyID, "period_ym": periodYM, "suspendida": suspendida}})
}

// DetraccionesSuspensionCarryOverStatusAPI GET /api/supervisors/activity-modules/detracciones/suspension-carry-over
// Modal de arrastre de suspensión entre períodos (docs/diseno-limpieza-control-detail-2026-09-16.md
// §5.9.9) — sin restricción de permiso más allá de poder ver Detracciones (§5.9.9.3, confirmado con
// el usuario: "por ahora debería trabajar sin permiso").
func (ctrl *SupervisorController) DetraccionesSuspensionCarryOverStatusAPI(c fiber.Ctx) error {
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	out, err := ctrl.svc.GetSuspensionCarryOverStatus(periodYM, allowed)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": out})
}

// DetraccionesApplySuspensionCarryOverAPI POST /api/supervisors/activity-modules/detracciones/suspension-carry-over/apply
// Aplica la decisión del modal — compare-and-swap atómico sobre `suspension_carry_over_resolved`
// (§5.9.9.4): si otro usuario ya lo resolvió, el servicio devuelve error y no toca ningún dato.
func (ctrl *SupervisorController) DetraccionesApplySuspensionCarryOverAPI(c fiber.Ctx) error {
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	var body struct {
		KeepSuspendedCompanyIDs []uint `json:"keep_suspended_company_ids"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	if err := ctrl.svc.ApplySuspensionCarryOver(periodYM, body.KeepSuspendedCompanyIDs, allowed); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"resolved": true}})
}

// NotApplicableSetAPI PUT /api/supervisors/activity-modules/not-applicable
// Marca o quita «No corresponde» de una actividad para una empresa en un periodo.
func (ctrl *SupervisorController) NotApplicableSetAPI(c fiber.Ctx) error {
	var body struct {
		Activity      string `json:"activity"`
		CompanyID     uint   `json:"company_id"`
		PeriodYM      string `json:"period_ym"`
		NotApplicable bool   `json:"not_applicable"`
	}
	if err := c.Bind().Body(&body); err != nil || body.CompanyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	if !hasStudioScope(c) {
		ok, aerr := ctrl.svc.CanAccessCompany(uid, body.CompanyID, false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	periodYM := strings.TrimSpace(body.PeriodYM)
	if !services.NotApplicablePeriodEnabled(body.Activity, periodYM) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": services.ActivityPeriodNotEnabledError(periodYM).Error()})
	}
	if err := ctrl.svc.SetNotApplicable(body.Activity, body.CompanyID, periodYM, body.NotApplicable, uid); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"company_id": body.CompanyID, "period_ym": periodYM, "not_applicable": body.NotApplicable}})
}

// NotApplicableCarryOverAPI GET /api/supervisors/activity-modules/not-applicable/carry-over?activity=&period_ym=
func (ctrl *SupervisorController) NotApplicableCarryOverAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	activity := strings.TrimSpace(c.Query("activity", ""))
	if !services.NotApplicablePeriodEnabled(activity, periodYM) {
		return c.JSON(fiber.Map{"data": services.NotApplicableCarryOver{Companies: []services.SuspensionCarryOverRow{}}})
	}
	out, err := ctrl.svc.GetNotApplicableCarryOver(activity, periodYM, allowed)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": out})
}

// NotApplicableApplyCarryOverAPI POST /api/supervisors/activity-modules/not-applicable/carry-over
func (ctrl *SupervisorController) NotApplicableApplyCarryOverAPI(c fiber.Ctx) error {
	var body struct {
		Activity         string `json:"activity"`
		PeriodYM         string `json:"period_ym"`
		KeepCompanyIDs   []uint `json:"keep_company_ids"`
		ReviewCompanyIDs []uint `json:"review_company_ids"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	periodYM := strings.TrimSpace(body.PeriodYM)
	if !services.NotApplicablePeriodEnabled(body.Activity, periodYM) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": services.ActivityPeriodNotEnabledError(periodYM).Error()})
	}
	out, err := ctrl.svc.ApplyNotApplicableCarryOver(body.Activity, periodYM, body.KeepCompanyIDs, body.ReviewCompanyIDs, allowed, uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": out})
}

// DetraccionesValidateAPI POST /api/supervisors/activity-modules/detracciones/declarations/:declarationId/validate
func (ctrl *SupervisorController) DetraccionesValidateAPI(c fiber.Ctx) error {
	declarationID, err := strconv.ParseUint(c.Params("declarationId"), 10, 32)
	if err != nil || declarationID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "declaración inválida"})
	}
	if err := ctrl.ensureDeclarationCompany(c, uint(declarationID)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if err := ctrl.svc.EnsureDetraccionesDeclarationType(uint(declarationID)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if ym, perr := ctrl.svc.DeclarationPeriodYM(uint(declarationID)); perr == nil && !services.ActivityPeriodEnabled(ym) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": services.ActivityPeriodNotEnabledError(ym).Error()})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.ValidateDetracciones(uint(declarationID), uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// DetraccionesUploadAPI POST /api/supervisors/activity-modules/detracciones/companies/:companyId/upload
func (ctrl *SupervisorController) DetraccionesUploadAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "archivo requerido"})
	}
	if fh.Size > 10*1024*1024 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "archivo máximo 10 MB"})
	}
	f, err := fh.Open()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	defer f.Close()
	data := make([]byte, fh.Size)
	// io.ReadFull (no f.Read directo): un solo Read() no garantiza llenar el buffer completo —
	// para archivos grandes puede devolver menos bytes de los pedidos sin error, guardando el
	// archivo truncado en silencio (se sube "OK" pero queda corrupto/no abre al descargar).
	if _, err := io.ReadFull(f, data); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	if !services.ActivityPeriodEnabled(periodYM) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": services.ActivityPeriodNotEnabledError(periodYM).Error()})
	}
	row, err := ctrl.svc.UploadDetraccionesPDF(uint(companyID), periodYM, fh.Filename, data, uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": row})
}

// DetraccionesVerifyAPI POST /api/supervisors/activity-modules/detracciones/declarations/:declarationId/verify
func (ctrl *SupervisorController) DetraccionesVerifyAPI(c fiber.Ctx) error {
	declarationID, err := strconv.ParseUint(c.Params("declarationId"), 10, 32)
	if err != nil || declarationID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "declaración inválida"})
	}
	if err := ctrl.ensureDeclarationCompany(c, uint(declarationID)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if err := ctrl.svc.EnsureDetraccionesDeclarationType(uint(declarationID)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if ym, perr := ctrl.svc.DeclarationPeriodYM(uint(declarationID)); perr == nil && !services.ActivityPeriodEnabled(ym) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": services.ActivityPeriodNotEnabledError(ym).Error()})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.ValidateDetracciones(uint(declarationID), uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// DetraccionesSetStatusAPI PUT /api/supervisors/activity-modules/detracciones/declarations/:declarationId/status
func (ctrl *SupervisorController) DetraccionesSetStatusAPI(c fiber.Ctx) error {
	declarationID, err := strconv.ParseUint(c.Params("declarationId"), 10, 32)
	if err != nil || declarationID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "declaración inválida"})
	}
	if err := ctrl.ensureDeclarationCompany(c, uint(declarationID)); err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if err := ctrl.svc.EnsureDetraccionesDeclarationType(uint(declarationID)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if ym, perr := ctrl.svc.DeclarationPeriodYM(uint(declarationID)); perr == nil && !services.ActivityPeriodEnabled(ym) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": services.ActivityPeriodNotEnabledError(ym).Error()})
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.SetDetraccionesSupervisorStatus(uint(declarationID), body.Status, uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// SunatInboxListAPI GET /api/supervisors/activity-modules/sunat-inbox
func (ctrl *SupervisorController) SunatInboxListAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	page, perPage := paginationFromQuery(c)
	out, err := ctrl.svc.ListSunatInbox(services.SunatInboxListParams{
		PeriodYM:          c.Query("period_ym", ""),
		WeekStart:         c.Query("week_start", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		AssistantUserID:  queryUserID(c, "assistant_user_id"),
		SupervisorUserID: queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
		NotifSinLeer:      c.Query("notif_sin_leer") == "1",
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if out.Rows == nil {
		out.Rows = []services.SunatInboxListRow{}
	}
	return c.JSON(fiber.Map{
		"meta": out.Meta,
		"data": out.Rows,
		"pagination": fiber.Map{
			"page": out.Page, "per_page": out.PerPage, "total": out.Total, "total_pages": out.TotalPages,
		},
	})
}

// SunatInboxExportAPI GET /api/supervisors/activity-modules/sunat-inbox/export
// Devuelve, en una sola respuesta, TODAS las empresas del período que matchean los filtros (q, status)
// con sus capturas de TODAS las semanas — usado por el reporte Excel (evita N llamadas, una por semana).
func (ctrl *SupervisorController) SunatInboxExportAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	out, err := ctrl.svc.ExportSunatInbox(services.SunatInboxListParams{
		PeriodYM:          c.Query("period_ym", ""),
		WeekStart:         c.Query("week_start", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		AssistantUserID:  queryUserID(c, "assistant_user_id"),
		SupervisorUserID: queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		Scope:             c.Query("scope", ""),
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if out.Rows == nil {
		out.Rows = []services.SunatInboxExportRow{}
	}
	return c.JSON(fiber.Map{
		"meta": out.Meta,
		"data": out.Rows,
	})
}

// SunatInboxMonthListAPI GET /api/supervisors/activity-modules/sunat-inbox/month
// Vista "Mes completo": igual que SunatInboxListAPI pero cada fila trae las capturas de TODAS las
// semanas del período (en vez de una sola), paginada del mismo modo.
func (ctrl *SupervisorController) SunatInboxMonthListAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	page, perPage := paginationFromQuery(c)
	out, err := ctrl.svc.ListSunatInboxMonth(services.SunatInboxListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		AssistantUserID:  queryUserID(c, "assistant_user_id"),
		SupervisorUserID: queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if out.Rows == nil {
		out.Rows = []services.SunatInboxExportRow{}
	}
	return c.JSON(fiber.Map{
		"meta": out.Meta,
		"data": out.Rows,
		"pagination": fiber.Map{
			"page": out.Page, "per_page": out.PerPage, "total": out.Total, "total_pages": out.TotalPages,
		},
	})
}

// SunatInboxDetailAPI GET /api/supervisors/activity-modules/sunat-inbox/companies/:companyId
func (ctrl *SupervisorController) SunatInboxDetailAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	weekStart := strings.TrimSpace(c.Query("week_start", ""))
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	row, err := ctrl.svc.EnsureSunatInbox(uint(companyID), periodYM, weekStart)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// SunatInboxUploadAPI POST /api/supervisors/activity-modules/sunat-inbox/companies/:companyId/slots/:slotIndex/upload
func (ctrl *SupervisorController) SunatInboxUploadAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	slotIndex, err := strconv.Atoi(strings.TrimSpace(c.Params("slotIndex")))
	if err != nil || slotIndex < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "slot_index inválido"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	weekStart := strings.TrimSpace(c.Query("week_start", ""))
	mailboxType := strings.TrimSpace(c.FormValue("mailbox_type", ""))
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "archivo requerido"})
	}
	if fh.Size > 10*1024*1024 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "archivo máximo 10 MB"})
	}
	f, err := fh.Open()
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	defer f.Close()
	data := make([]byte, fh.Size)
	// io.ReadFull (no f.Read directo): un solo Read() no garantiza llenar el buffer completo —
	// para archivos grandes puede devolver menos bytes de los pedidos sin error, guardando el
	// archivo truncado en silencio (se sube "OK" pero queda corrupto/no abre al descargar).
	if _, err := io.ReadFull(f, data); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.UploadMailboxCapture(uint(companyID), periodYM, weekStart, slotIndex, mailboxType, fh.Filename, data, uid)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": row})
}

// SunatInboxVerifySlotAPI POST /api/supervisors/activity-modules/sunat-inbox/slots/:slotId/verify
func (ctrl *SupervisorController) SunatInboxVerifySlotAPI(c fiber.Ctx) error {
	slotID, err := strconv.ParseUint(c.Params("slotId"), 10, 32)
	if err != nil || slotID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "slot inválido"})
	}
	var body struct {
		MailboxType string `json:"mailbox_type"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.VerifyMailboxCapture(uint(slotID), body.MailboxType, uid, allowed)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// SunatInboxObserveSlotAPI POST /api/supervisors/activity-modules/sunat-inbox/slots/:slotId/observe
// El supervisor devuelve una captura cargada con un motivo; el asistente la levanta subiendo la corregida.
func (ctrl *SupervisorController) SunatInboxObserveSlotAPI(c fiber.Ctx) error {
	slotID, err := strconv.ParseUint(c.Params("slotId"), 10, 32)
	if err != nil || slotID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "slot inválido"})
	}
	var body struct {
		MailboxType string `json:"mailbox_type"`
		Observation string `json:"observation"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		return fiberErrorJSON(c, err)
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.ObserveMailboxCapture(uint(slotID), body.MailboxType, body.Observation, uid, allowed)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// Pdt601ListAPI GET /api/supervisors/activity-modules/pdt-601
func (ctrl *SupervisorController) Pdt601ListAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	page, perPage := paginationFromQuery(c)
	assistantID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("assistant_user_id", "")), 10, 64)
	out, err := ctrl.svc.ListPdt601(services.Pdt601ListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		Dig:               c.Query("dig", ""),
		AssistantUserID:   uint(assistantID),
		SupervisorUserID:  queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if out.Rows == nil {
		out.Rows = []services.Pdt601ListRow{}
	}
	return c.JSON(fiber.Map{
		"data": out.Rows,
		"pagination": fiber.Map{
			"page": out.Page, "per_page": out.PerPage, "total": out.Total, "total_pages": out.TotalPages,
		},
	})
}

// Pdt601ExportAPI GET /api/supervisors/activity-modules/pdt-601/export
// Devuelve, en una sola respuesta, TODAS las empresas que matchean los filtros (sin paginar) —
// usado por el reporte Excel del listado.
func (ctrl *SupervisorController) Pdt601ExportAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	assistantID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("assistant_user_id", "")), 10, 64)
	rows, err := ctrl.svc.ExportPdt601(services.Pdt601ListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		Dig:               c.Query("dig", ""),
		AssistantUserID:   uint(assistantID),
		SupervisorUserID:  queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if rows == nil {
		rows = []services.Pdt601ListRow{}
	}
	return c.JSON(fiber.Map{"data": rows})
}

// Pdt601DetailAPI GET /api/supervisors/activity-modules/pdt-601/companies/:companyId
func (ctrl *SupervisorController) Pdt601DetailAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	row, err := ctrl.svc.EnsurePdt601(uint(companyID), periodYM)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// Pdt601PlanillaOnlyAPI GET /api/supervisors/activity-modules/pdt-601/companies/:companyId/planilla
// Lectura pura (sin lazy create) para otras pantallas que necesiten "jalar" datos de la planilla.
func (ctrl *SupervisorController) Pdt601PlanillaOnlyAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	planilla, err := ctrl.svc.GetPdt601PlanillaOnly(uint(companyID), periodYM)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": planilla})
}

// Pdt601SavePlanillaAPI PUT /api/supervisors/activity-modules/pdt-601/companies/:companyId/planilla
func (ctrl *SupervisorController) Pdt601SavePlanillaAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	var body services.Pdt601PlanillaInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	row, err := ctrl.svc.SavePdt601Planilla(uint(companyID), periodYM, body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// Pdt621ExportAPI GET /api/supervisors/activity-modules/pdt-621/export
// Devuelve, en una sola respuesta, TODAS las empresas que matchean los filtros (sin paginar) —
// usado por el reporte Excel del listado.
func (ctrl *SupervisorController) Pdt621ExportAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	assistantID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("assistant_user_id", "")), 10, 64)
	rows, err := ctrl.svc.ExportPdt621(services.Pdt621ListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		Dig:               c.Query("dig", ""),
		AssistantUserID:   uint(assistantID),
		SupervisorUserID:  queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if rows == nil {
		rows = []services.Pdt621ListRow{}
	}
	return c.JSON(fiber.Map{"data": rows})
}

// Pdt621ListAPI GET /api/supervisors/activity-modules/pdt-621
func (ctrl *SupervisorController) Pdt621ListAPI(c fiber.Ctx) error {
	allowed, err := ctrl.allowedCompanyIDs(c)
	if err != nil {
		if e, ok := err.(*fiber.Error); ok {
			return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	page, perPage := paginationFromQuery(c)
	assistantID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("assistant_user_id", "")), 10, 64)
	out, err := ctrl.svc.ListPdt621(services.Pdt621ListParams{
		PeriodYM:          c.Query("period_ym", ""),
		Status:            c.Query("status", ""),
		Q:                 c.Query("q", ""),
		Dig:               c.Query("dig", ""),
		AssistantUserID:   uint(assistantID),
		SupervisorUserID:  queryUserID(c, "supervisor_user_id"),
		AllowedCompanyIDs: allowed,
		Page:              page,
		PerPage:           perPage,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if out.Rows == nil {
		out.Rows = []services.Pdt621ListRow{}
	}
	return c.JSON(fiber.Map{
		"data": out.Rows,
		"pagination": fiber.Map{
			"page": out.Page, "per_page": out.PerPage, "total": out.Total, "total_pages": out.TotalPages,
		},
	})
}

// Pdt621DetailAPI GET /api/supervisors/activity-modules/pdt-621/companies/:companyId
func (ctrl *SupervisorController) Pdt621DetailAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	row, err := ctrl.svc.EnsurePdt621(uint(companyID), periodYM)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// Pdt621RecordOnlyAPI GET /api/supervisors/activity-modules/pdt-621/companies/:companyId/record
// Lectura pura (sin lazy create) para otras pantallas que necesiten consultar el registro.
func (ctrl *SupervisorController) Pdt621RecordOnlyAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	record, err := ctrl.svc.GetPdt621Record(uint(companyID), periodYM)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": record})
}

// Pdt621SaveRecordAPI PUT /api/supervisors/activity-modules/pdt-621/companies/:companyId/record
func (ctrl *SupervisorController) Pdt621SaveRecordAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, uint(companyID), false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	var body services.Pdt621RecordInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	row, err := ctrl.svc.SavePdt621Record(uint(companyID), periodYM, body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// Pdt621ServerTimeAPI GET /api/supervisors/activity-modules/pdt-621/server-time
// Hora actual del servidor (Lima) para mostrarla en el modal de recepción.
func (ctrl *SupervisorController) Pdt621ServerTimeAPI(c fiber.Ctx) error {
	now := services.Pdt621ServerNow()
	return c.JSON(fiber.Map{"data": fiber.Map{
		"epoch_ms": now.UnixMilli(),
		"fecha":    now.Format("2006-01-02"),
		"hora":     now.Format("15:04:05"),
	}})
}

// Pdt621RecepcionarAPI POST /api/supervisors/activity-modules/pdt-621/companies/:companyId/recepcionar
// Sin cuerpo: la fecha/hora de recepción la fija el servidor. Solo el supervisor asignado a la
// empresa (la validación vive en el servicio).
func (ctrl *SupervisorController) Pdt621RecepcionarAPI(c fiber.Ctx) error {
	companyID, err := strconv.ParseUint(c.Params("companyId"), 10, 32)
	if err != nil || companyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "empresa inválida"})
	}
	periodYM := strings.TrimSpace(c.Query("period_ym", ""))
	if periodYM == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "period_ym requerido"})
	}
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	row, err := ctrl.svc.RecepcionarPdt621(uint(companyID), periodYM, uid)
	if err != nil {
		if errors.Is(err, services.ErrPdt621RecepcionNoAsignado) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": err.Error()})
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": row})
}

// CreateTaxSettlementAPI POST /api/supervisors/tax-settlements — borrador inicial sin líneas (Finanzas completa después).
func (ctrl *SupervisorController) CreateTaxSettlementAPI(c fiber.Ctx) error {
	var body services.SupervisorTaxSettlementCreateInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	if body.CompanyID == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "company_id requerido"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, body.CompanyID, false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	taxSvc := services.NewTaxSettlementService()
	rec, err := taxSvc.CreateSupervisorInitialDraft(body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": rec})
}

// TaxSettlementDraftsByCompaniesAPI GET /api/supervisors/tax-settlements/drafts-by-companies?company_ids=1,2,3
func (ctrl *SupervisorController) TaxSettlementDraftsByCompaniesAPI(c fiber.Ctx) error {
	raw := strings.TrimSpace(c.Query("company_ids"))
	if raw == "" {
		return c.JSON(fiber.Map{"data": map[uint]services.SupervisorCompanyLiquidationDraft{}})
	}
	parts := strings.Split(raw, ",")
	companyIDs := make([]uint, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil || n == 0 {
			continue
		}
		companyIDs = append(companyIDs, uint(n))
	}
	if len(companyIDs) == 0 {
		return c.JSON(fiber.Map{"data": map[uint]services.SupervisorCompanyLiquidationDraft{}})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		filtered := make([]uint, 0, len(companyIDs))
		for _, cid := range companyIDs {
			ok, aerr := ctrl.svc.CanAccessCompany(uid, cid, false)
			if aerr != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
			}
			if ok {
				filtered = append(filtered, cid)
			}
		}
		companyIDs = filtered
	}
	taxSvc := services.NewTaxSettlementService()
	periodYM := strings.TrimSpace(c.Query("liquidation_period"))
	m, err := taxSvc.SupervisorDraftByCompanies(companyIDs, periodYM)
	if err != nil {
		if strings.Contains(err.Error(), "periodo") {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": m})
}

// GetTaxSettlementAPI GET /api/supervisors/tax-settlements/:id
func (ctrl *SupervisorController) GetTaxSettlementAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	taxSvc := services.NewTaxSettlementService()
	rec, err := taxSvc.GetByID(uint(id))
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Liquidación no encontrada"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, rec.CompanyID, false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Liquidación no encontrada"})
		}
	}
	return c.JSON(fiber.Map{"data": rec})
}

// UpdateTaxSettlementAPI PUT /api/supervisors/tax-settlements/:id
func (ctrl *SupervisorController) UpdateTaxSettlementAPI(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID inválido"})
	}
	var body services.SupervisorTaxSettlementUpdateInput
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Datos inválidos"})
	}
	taxSvc := services.NewTaxSettlementService()
	existing, err := taxSvc.GetByID(uint(id))
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Liquidación no encontrada"})
	}
	if !hasStudioScope(c) {
		uid, uerr := getUserID(c)
		if uerr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
		}
		ok, aerr := ctrl.svc.CanAccessCompany(uid, existing.CompanyID, false)
		if aerr != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Sin acceso a esta empresa"})
		}
	}
	rec, err := taxSvc.UpdateSupervisorDraft(uint(id), body)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rec})
}

// DashboardOverviewAPI GET /api/supervisors/dashboard/overview — datos del dashboard rediseñado
// (cola por revisar, resumen por módulo, cumplimiento por supervisor/asistente, vencimientos
// próximos). El alcance sale del propio usuario: el administrador (alcance de estudio) ve todo y
// el supervisor solo las empresas asignadas; de los demás solo recibe el agregado del estudio.
func (ctrl *SupervisorController) DashboardOverviewAPI(c fiber.Ctx) error {
	// Mismo alcance que el avance (por asignación de empresas): lo que se ve arriba y esta cola hablan de las mismas empresas.
	p, err := ctrl.dashboardProgressParams(c)
	if err != nil {
		return fiberErrorJSON(c, err)
	}
	data, err := ctrl.svc.DashboardOverview(p, hasStudioScope(c))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// AssistantOverviewAPI GET /api/supervisors/assistant/overview — "Mi panel" del asistente: su lista de
// trabajo, avance por módulo, cumplimiento y vencimientos. Para asistentes y supervisores es siempre sobre SUS
// empresas asignadas. Quien tiene alcance de todo el estudio (administrador) ve el estudio completo y puede filtrar
// por `assistant_user_id` y `supervisor_user_id` (asignación de cada empresa).
func (ctrl *SupervisorController) AssistantOverviewAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	periodYM := c.Query("period_ym", time.Now().Format("2006-01"))
	moduleKey := strings.TrimSpace(c.Query("module_key", ""))

	if hasStudioScope(c) {
		ids, info, assistantOf, err := ctrl.svc.StudioAssistantScope(queryUserID(c, "assistant_user_id"), queryUserID(c, "supervisor_user_id"))
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		// Vista del estudio: además de las tareas de los asistentes entran las del supervisor (declaración del PDT 621).
		data, err := ctrl.svc.AssistantOverview(services.SupervisorDashboardParams{
			PeriodYM: periodYM, AllowedCompanyIDs: ids, IncludeSupervisorTasks: true, ModuleKey: moduleKey,
		})
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}
		data.Studio = info
		for i := range data.Work {
			data.Work[i].Assistant = assistantOf[data.Work[i].CompanyID]
		}
		return c.JSON(fiber.Map{"data": data})
	}

	ids, team, err := ctrl.ownAssistantScope(uid, queryUserID(c, "assistant_user_id"))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
	}
	data, err := ctrl.svc.AssistantOverview(services.SupervisorDashboardParams{PeriodYM: periodYM, AllowedCompanyIDs: ids, ModuleKey: moduleKey})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	data.Team = team
	return c.JSON(fiber.Map{"data": data})
}

// AssistantModuleDetailAPI GET /api/supervisors/assistant/module-detail — una fila por empresa de un módulo en el periodo
// (entregadas dentro y fuera de plazo, vencidas y por vencer), para el modal del módulo. Mismo alcance y filtros que el panel.
func (ctrl *SupervisorController) AssistantModuleDetailAPI(c fiber.Ctx) error {
	uid, err := getUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "No autenticado"})
	}
	periodYM := c.Query("period_ym", time.Now().Format("2006-01"))
	moduleKey := strings.TrimSpace(c.Query("module_key", ""))
	if moduleKey == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Indique el módulo."})
	}
	p := services.SupervisorDashboardParams{PeriodYM: periodYM, ModuleKey: moduleKey}
	if hasStudioScope(c) {
		ids, _, _, err := ctrl.svc.StudioAssistantScope(queryUserID(c, "assistant_user_id"), queryUserID(c, "supervisor_user_id"))
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		p.AllowedCompanyIDs, p.IncludeSupervisorTasks = ids, true
	} else {
		ids, _, err := ctrl.ownAssistantScope(uid, queryUserID(c, "assistant_user_id"))
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Error de acceso"})
		}
		p.AllowedCompanyIDs = ids
	}
	data, err := ctrl.svc.AssistantModuleDetail(p)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// DashboardIndicatorsAPI GET /api/supervisors/dashboard/indicators — indicadores de supervisión (KPI de
// planillas, archivadores, declaraciones, balances y buzones por asistente) con el mismo alcance y
// filtros del dashboard: el supervisor ve su cartera; el administrador ve el estudio o filtra por uno.
func (ctrl *SupervisorController) DashboardIndicatorsAPI(c fiber.Ctx) error {
	p, err := ctrl.dashboardParamsFromQuery(c)
	if err != nil {
		return fiberErrorJSON(c, err)
	}
	data, err := ctrl.svc.SupervisorIndicators(p)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// dashboardProgressParams el alcance del dashboard del supervisor, por ASIGNACIÓN de empresas (companies.supervisor_user_id): quien
// tiene alcance de estudio (administrador) ve todo y puede mirar como un supervisor concreto (`supervisor_user_id`); el resto ve solo
// sus empresas. `company_id` limita a una empresa. Las tareas del supervisor (declaración del PDT 621) siempre entran.
func (ctrl *SupervisorController) dashboardProgressParams(c fiber.Ctx) (services.SupervisorDashboardParams, error) {
	p := services.SupervisorDashboardParams{
		PeriodYM:               c.Query("period_ym", time.Now().Format("2006-01")),
		CompanyID:              queryUserID(c, "company_id"),
		IncludeSupervisorTasks: true,
	}
	assistantID := queryUserID(c, "assistant_user_id")
	if hasStudioScope(c) {
		ids, _, _, err := ctrl.svc.StudioAssistantScope(assistantID, queryUserID(c, "supervisor_user_id"))
		if err != nil {
			return p, fiber.NewError(fiber.StatusInternalServerError, "Error de acceso")
		}
		p.AllowedCompanyIDs = ids // nil = todo el estudio
		return p, nil
	}
	uid, err := getUserID(c)
	if err != nil {
		return p, fiber.NewError(fiber.StatusUnauthorized, "No autenticado")
	}
	ids, _, err := ctrl.ownAssistantScope(uid, assistantID)
	if err != nil {
		return p, fiber.NewError(fiber.StatusInternalServerError, "Error de acceso")
	}
	p.AllowedCompanyIDs = ids
	return p, nil
}

// ownAssistantScope las empresas que ve quien NO tiene alcance de estudio (su cartera), limitadas al asistente elegido si hay uno, y la
// lista de sus asistentes para el filtro. Sin empresas devuelve una lista vacía (no «todas»).
func (ctrl *SupervisorController) ownAssistantScope(uid, assistantID uint) ([]uint, *services.AssistantStudioInfo, error) {
	allowed, err := ctrl.access.GetAllowedCompanyIDs(uid)
	if err != nil {
		return nil, nil, err
	}
	if allowed == nil {
		allowed = []uint{}
	}
	filtered, team, _, err := ctrl.svc.AssistantScopeWithin(assistantID, 0, allowed)
	if err != nil {
		return nil, nil, err
	}
	if filtered == nil { // sin filtro de asistente: toda su cartera
		filtered = allowed
	}
	return filtered, team, nil
}

// DashboardProgressAPI GET /api/supervisors/dashboard/progress — el avance del periodo con las mismas reglas que el panel del asistente
// (avance, tablas por dígito de RUC, carga de planillas, buzones por asistente, suspendidas, tendencia de 6 meses).
func (ctrl *SupervisorController) DashboardProgressAPI(c fiber.Ctx) error {
	p, err := ctrl.dashboardProgressParams(c)
	if err != nil {
		return fiberErrorJSON(c, err)
	}
	data, err := ctrl.svc.DashboardProgress(p)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// DashboardModuleDetailAPI GET /api/supervisors/dashboard/module-detail — una fila por empresa de una actividad (con su estado en el
// periodo), para listar las empresas de un número del dashboard. Mismo alcance que DashboardProgressAPI.
func (ctrl *SupervisorController) DashboardModuleDetailAPI(c fiber.Ctx) error {
	moduleKey := strings.TrimSpace(c.Query("module_key", ""))
	if moduleKey == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Indique el módulo."})
	}
	p, err := ctrl.dashboardProgressParams(c)
	if err != nil {
		return fiberErrorJSON(c, err)
	}
	p.ModuleKey = moduleKey
	data, err := ctrl.svc.AssistantModuleDetail(p)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": data})
}

// queryUserID lee un id de usuario de la query (assistant_user_id / supervisor_user_id); 0 si falta o no es válido.
func queryUserID(c fiber.Ctx, name string) uint {
	id, _ := strconv.ParseUint(strings.TrimSpace(c.Query(name, "")), 10, 64)
	return uint(id)
}

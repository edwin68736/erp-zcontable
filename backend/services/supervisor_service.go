package services

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

type SupervisorService struct {
	access *AccessService
}

func NewSupervisorService() *SupervisorService {
	return &SupervisorService{access: NewAccessService()}
}

type SupervisorListParams struct {
	PeriodYM          string
	CompanyID         uint
	GeneralStatus     string
	RiskLevel         string
	ResponsibleUserID uint
	SupervisorUserID  uint
	AllowedCompanyIDs []uint
	Q                 string
	Page              int
	PerPage           int
}

type SupervisorAlert struct {
	Kind      string `json:"kind"`
	Message   string `json:"message"`
	CompanyID uint   `json:"company_id,omitempty"`
	ControlID uint   `json:"control_id,omitempty"`
	PeriodYM  string `json:"period_ym,omitempty"`
}

type SupervisorDashboard struct {
	TotalActiveCompanies    int64   `json:"total_active_companies"`
	CompaniesAlDia          int64   `json:"companies_al_dia"`
	CompaniesPendiente      int64   `json:"companies_pendiente"`
	CompaniesVencido        int64   `json:"companies_vencido"`
	CompaniesWithoutControl int64   `json:"companies_without_control"`
	ControlsAlDia           int64   `json:"controls_al_dia"`
	ControlsPendiente       int64   `json:"controls_pendiente"`
	ControlsVencido         int64   `json:"controls_vencido"`
	ControlsObservado       int64   `json:"controls_observado"`
	ControlsCerrado         int64   `json:"controls_cerrado"`
	DeclarationsObserved    int64   `json:"declarations_observed"`
	MonthlyCompliancePct    float64 `json:"monthly_compliance_pct"`
	// ComplianceBreakdown desglose en vivo de 5 categorías (§5.9.3) detrás de MonthlyCompliancePct —
	// alimenta el donut "Distribución por estado" rediseñado. Etapa 1: solo PDT 601/621 +
	// Detracciones (§5.9.5) — Buzón SOL se suma en la etapa 2.
	ComplianceBreakdown ComplianceSummary `json:"compliance_breakdown"`
	// OperationalCompliancePct / OperationalBreakdown el cumplimiento OPERATIVO (Buzón SOL, archivador, Preliminar de ventas, informe
	// y balances): va aparte del tributario para que ninguno oculte al otro.
	OperationalCompliancePct float64                     `json:"operational_compliance_pct"`
	OperationalBreakdown     ComplianceSummary           `json:"operational_breakdown"`
	ByStatus                 map[string]int64            `json:"by_status"`
	Alerts                   []SupervisorAlert           `json:"alerts"`
	Productivity             []SupervisorProductivityRow `json:"productivity"`
}

type SupervisorBootstrapResult struct {
	Created int `json:"created"`
	Skipped int `json:"skipped"`
}

func validPeriodYM(ym string) bool {
	return len(ym) == 7 && ym[4] == '-'
}

func periodDefaultDueDate(ym string) time.Time {
	y, m := 0, 0
	fmt.Sscanf(ym, "%d-%d", &y, &m)
	nm, ny := m+1, y
	if nm > 12 {
		nm = 1
		ny++
	}
	return time.Date(ny, time.Month(nm), 20, 0, 0, 0, 0, time.Local)
}

// applyCompanyScope filtra por las empresas permitidas. OJO: `nil` y `[]uint{}` NO son lo mismo
// acá — `nil` significa "alcance de estudio, sin restricción" (allowedCompanyIDs lo devuelve así
// para usuarios con AccessStudio); un slice no-nil pero vacío significa "usuario sin ninguna
// empresa asignada", y debe filtrar a CERO resultados, no a todos. Por eso se compara contra
// `nil` explícitamente y no contra `len(allowed) == 0` (bug ya corregido: antes ambos casos
// tomaban la misma rama "sin filtro").
func (s *SupervisorService) applyCompanyScope(q *gorm.DB, allowed []uint) *gorm.DB {
	if allowed == nil {
		return q
	}
	return q.Where("supervisor_monthly_controls.company_id IN ?", allowed)
}

func (s *SupervisorService) CanAccessCompany(userID uint, companyID uint, studio bool) (bool, error) {
	if studio {
		return true, nil
	}
	return s.access.CanAccessCompany(userID, companyID)
}

// ControlIDForDeclaration devuelve el control mensual de una declaración.
func (s *SupervisorService) ControlIDForDeclaration(declarationID uint) (uint, error) {
	var d models.SupervisorDeclaration
	if err := database.DB.Select("monthly_control_id").First(&d, declarationID).Error; err != nil {
		return 0, err
	}
	return d.MonthlyControlID, nil
}

// CompanyIDForControl devuelve la empresa asociada a un control mensual.
func (s *SupervisorService) CompanyIDForControl(controlID uint) (uint, error) {
	var ctrl models.SupervisorMonthlyControl
	if err := database.DB.Select("company_id").First(&ctrl, controlID).Error; err != nil {
		return 0, err
	}
	return ctrl.CompanyID, nil
}

func (s *SupervisorService) ensureControlAccess(controlID uint, userID uint, studio bool) (*models.SupervisorMonthlyControl, error) {
	var ctrl models.SupervisorMonthlyControl
	if err := database.DB.First(&ctrl, controlID).Error; err != nil {
		return nil, err
	}
	ok, err := s.CanAccessCompany(userID, ctrl.CompanyID, studio)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("sin acceso a esta empresa")
	}
	return &ctrl, nil
}

func (s *SupervisorService) bootstrapControlChildren(tx *gorm.DB, controlID uint) error {
	types := []string{
		models.SupervisorDeclPDT601,
		models.SupervisorDeclPDT621,
		models.SupervisorDeclSIRE,
		models.SupervisorDeclRentaAnual,
	}
	for _, t := range types {
		d := models.SupervisorDeclaration{
			MonthlyControlID: controlID,
			DeclarationType:  t,
			Status:           models.SupervisorDeclPendiente,
			Priority:         models.SupervisorPriorityMedia,
		}
		if err := tx.Create(&d).Error; err != nil {
			return err
		}
	}
	now := time.Now()
	liq := models.SupervisorTaxLiquidation{
		MonthlyControlID: controlID,
		ValidationStatus: models.SupervisorLiqPendiente,
		CalculatedAt:     &now,
	}
	return tx.Create(&liq).Error
}

// ---- Dashboard ----

func (s *SupervisorService) SyncOverdueControls(periodYM string, allowed []uint) (int64, error) {
	if !validPeriodYM(periodYM) {
		return 0, errors.New("período inválido")
	}
	today := time.Now()
	q := database.DB.Model(&models.SupervisorMonthlyControl{}).
		Where("period_ym = ?", periodYM).
		Where("due_date IS NOT NULL AND due_date < ?", today).
		Where("general_status IN ?", []string{models.SupervisorControlPendiente, models.SupervisorControlAlDia})
	q = s.applyCompanyScope(q, allowed)
	res := q.Update("general_status", models.SupervisorControlVencido)
	return res.RowsAffected, res.Error
}

// buildDashboardAlerts recibe los mismos filtros que el resto del dashboard — antes solo recibía
// período + alcance de empresas, así que las alertas individuales de "control vencido" (qOD)
// seguían listando empresas fuera del filtro de empresa/riesgo/responsable/supervisor aplicado en
// el resto de la pantalla.
func (s *SupervisorService) buildDashboardAlerts(p SupervisorDashboardParams, out *SupervisorDashboard) {
	if out == nil {
		return
	}
	periodYM := p.PeriodYM
	allowed := p.AllowedCompanyIDs
	alerts := make([]SupervisorAlert, 0, 16)

	if out.ControlsVencido > 0 {
		alerts = append(alerts, SupervisorAlert{
			Kind: "overdue_controls", PeriodYM: periodYM,
			Message: fmt.Sprintf("%d empresa(s) con control vencido en %s", out.ControlsVencido, periodYM),
		})
	}
	if out.DeclarationsObserved > 0 {
		alerts = append(alerts, SupervisorAlert{
			Kind: "observed_declarations", PeriodYM: periodYM,
			Message: fmt.Sprintf("%d declaración(es) observadas", out.DeclarationsObserved),
		})
	}
	var missing int64
	qMiss := database.DB.Model(&models.Company{}).Where("status = ?", "activo")
	if allowed != nil {
		qMiss = qMiss.Where("id IN ?", allowed)
	}
	if p.CompanyID > 0 {
		qMiss = qMiss.Where("id = ?", p.CompanyID)
	}
	sub := database.DB.Model(&models.SupervisorMonthlyControl{}).Select("company_id").Where("period_ym = ?", periodYM)
	if allowed != nil {
		sub = sub.Where("company_id IN ?", allowed)
	}
	_ = qMiss.Where("id NOT IN (?)", sub).Count(&missing).Error
	if missing > 0 {
		alerts = append(alerts, SupervisorAlert{
			Kind: "missing_controls", PeriodYM: periodYM,
			Message: fmt.Sprintf("%d empresa(s) activa(s) sin control en %s", missing, periodYM),
		})
	}

	var overdueRows []struct {
		ID        uint
		CompanyID uint
	}
	qOD := database.DB.Model(&models.SupervisorMonthlyControl{}).
		Select("id, company_id").
		Where("period_ym = ? AND general_status = ?", periodYM, models.SupervisorControlVencido).
		Limit(8)
	if p.CompanyID > 0 {
		qOD = qOD.Where("company_id = ?", p.CompanyID)
	}
	if p.RiskLevel != "" {
		qOD = qOD.Where("risk_level = ?", p.RiskLevel)
	}
	if p.ResponsibleUserID > 0 {
		qOD = qOD.Where("responsible_user_id = ?", p.ResponsibleUserID)
	}
	if p.SupervisorUserID > 0 {
		qOD = qOD.Where("supervisor_user_id = ?", p.SupervisorUserID)
	}
	qOD = s.applyCompanyScope(qOD, allowed)
	_ = qOD.Scan(&overdueRows).Error
	for _, r := range overdueRows {
		alerts = append(alerts, SupervisorAlert{
			Kind: "overdue_control", PeriodYM: periodYM, ControlID: r.ID, CompanyID: r.CompanyID,
			Message: fmt.Sprintf("Control #%d vencido (empresa %d)", r.ID, r.CompanyID),
		})
	}
	out.Alerts = alerts
}

func (s *SupervisorService) dashboardControlsQuery(p SupervisorDashboardParams) *gorm.DB {
	// Solo empresas activas: antes esta consulta (base de Al día/Pendiente/Vencido/Observado y de
	// "Empresas vencidas") no filtraba por Company.status, a diferencia de "Empresas activas" y
	// "Sin control en período" (líneas arriba/abajo) que sí lo hacen — una empresa desactivada podía
	// arrastrar un control viejo sin cerrar y aparecer contada en "Vencidas" aunque ya no fuera
	// cliente activo, inflando ese número por encima del total de activas (confirmado en producción:
	// 286 vencidas vs 272 activas). Si se reactiva una empresa, vuelve a entrar acá sola.
	activeCompanyIDs := database.DB.Model(&models.Company{}).Select("id").Where("client_type = ? AND status = ?", models.CompanyClientTypeEstudio, "activo")
	q := database.DB.Model(&models.SupervisorMonthlyControl{}).
		Where("period_ym = ?", p.PeriodYM).
		Where("company_id IN (?)", activeCompanyIDs)
	if p.CompanyID > 0 {
		q = q.Where("company_id = ?", p.CompanyID)
	}
	if p.GeneralStatus != "" {
		q = q.Where("general_status = ?", p.GeneralStatus)
	}
	if p.RiskLevel != "" {
		q = q.Where("risk_level = ?", p.RiskLevel)
	}
	if p.ResponsibleUserID > 0 {
		q = q.Where("responsible_user_id = ?", p.ResponsibleUserID)
	}
	if p.SupervisorUserID > 0 {
		q = q.Where("supervisor_user_id = ?", p.SupervisorUserID)
	}
	return s.applyCompanyScope(q, p.AllowedCompanyIDs)
}

func (s *SupervisorService) Dashboard(p SupervisorDashboardParams) (*SupervisorDashboard, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, errors.New("período inválido (use YYYY-MM)")
	}
	_, _ = s.SyncOverdueControls(p.PeriodYM, p.AllowedCompanyIDs)
	out := &SupervisorDashboard{ByStatus: map[string]int64{}, Alerts: []SupervisorAlert{}}

	qCompanies := database.DB.Model(&models.Company{}).Where("client_type = ? AND status = ?", models.CompanyClientTypeEstudio, "activo")
	if p.AllowedCompanyIDs != nil {
		qCompanies = qCompanies.Where("id IN ?", p.AllowedCompanyIDs)
	}
	if p.CompanyID > 0 {
		qCompanies = qCompanies.Where("id = ?", p.CompanyID)
	}
	// Estado/riesgo/responsable/supervisor solo existen en el CONTROL del período (no en la
	// empresa) — antes "Empresas activas" ignoraba estos 4 filtros y siempre mostraba el total del
	// estudio completo, aunque el resto del dashboard (y "Sin control en período" más abajo) sí
	// quedara acotado. Cuando alguno está activo, pasa a contar "activas Y con un control en el
	// período que matchea ese filtro" — mismo criterio que dashboardControlsQuery.
	if p.GeneralStatus != "" || p.RiskLevel != "" || p.ResponsibleUserID > 0 || p.SupervisorUserID > 0 {
		qCompanies = qCompanies.Where("id IN (?)", s.dashboardControlsQuery(p).Select("supervisor_monthly_controls.company_id"))
	}
	_ = qCompanies.Count(&out.TotalActiveCompanies).Error

	countStatus := func(st string, dest *int64) {
		q := s.dashboardControlsQuery(p).Where("general_status = ?", st)
		_ = q.Count(dest).Error
	}
	countStatus(models.SupervisorControlAlDia, &out.ControlsAlDia)
	countStatus(models.SupervisorControlPendiente, &out.ControlsPendiente)
	countStatus(models.SupervisorControlVencido, &out.ControlsVencido)
	countStatus(models.SupervisorControlObservado, &out.ControlsObservado)

	countDistinctCompanies := func(status string, dest *int64) {
		q := s.dashboardControlsQuery(p)
		if status != "" {
			q = q.Where("general_status = ?", status)
		}
		_ = q.Select("COUNT(DISTINCT company_id)").Scan(dest).Error
	}
	countDistinctCompanies(models.SupervisorControlAlDia, &out.CompaniesAlDia)
	var companiesCerrado int64
	countDistinctCompanies(models.SupervisorControlCerrado, &companiesCerrado)
	out.CompaniesAlDia += companiesCerrado
	countDistinctCompanies(models.SupervisorControlPendiente, &out.CompaniesPendiente)
	countDistinctCompanies(models.SupervisorControlVencido, &out.CompaniesVencido)

	subCtrl := database.DB.Model(&models.SupervisorMonthlyControl{}).Select("company_id").Where("period_ym = ?", p.PeriodYM)
	subCtrl = s.applyCompanyScope(subCtrl, p.AllowedCompanyIDs)
	if p.CompanyID > 0 {
		subCtrl = subCtrl.Where("company_id = ?", p.CompanyID)
	}
	if p.GeneralStatus != "" || p.RiskLevel != "" {
		// Una empresa SIN control no puede matchear un filtro de estado/riesgo (ambos solo existen
		// en el control que no tiene todavía) — el conjunto es vacío por definición.
		out.CompaniesWithoutControl = 0
	} else {
		qMissing := database.DB.Model(&models.Company{}).Where("client_type = ? AND status = ?", models.CompanyClientTypeEstudio, "activo")
		if p.AllowedCompanyIDs != nil {
			qMissing = qMissing.Where("id IN ?", p.AllowedCompanyIDs)
		}
		if p.CompanyID > 0 {
			qMissing = qMissing.Where("id = ?", p.CompanyID)
		}
		// Sin control todavía no hay responsable/supervisor DE CONTROL que leer — se usa la
		// asignación por defecto de la empresa (mismo dato que bootstrapea el control al crearse).
		if p.ResponsibleUserID > 0 {
			qMissing = qMissing.Where("accountant_user_id = ?", p.ResponsibleUserID)
		}
		if p.SupervisorUserID > 0 {
			qMissing = qMissing.Where("supervisor_user_id = ?", p.SupervisorUserID)
		}
		_ = qMissing.Where("id NOT IN (?)", subCtrl).Count(&out.CompaniesWithoutControl).Error
	}

	var controlsCerrado int64
	countStatus(models.SupervisorControlCerrado, &controlsCerrado)
	out.ByStatus[models.SupervisorControlCerrado] = controlsCerrado
	out.ControlsCerrado = controlsCerrado

	// "Cumplimiento %" en vivo (docs/diseno-limpieza-control-detail-2026-09-16.md §5.9) — ya NO se
	// calcula desde general_status (campo manual, 0% de uso real, §5.5); se agrega desde los
	// veredictos de puntualidad de PDT 601/621 + Detracciones (etapa 1, §5.9.5). `base`/
	// `controlsCerrado` quedan arriba solo para los conteos de "Controles por estado", que sí siguen
	// leyendo general_status (no es parte de este rediseño, §5.9.3 "lo que NO cambia").
	if both, err := s.monthlyComplianceBoth(p); err == nil {
		out.MonthlyCompliancePct = both.Tax.CompliancePct
		out.ComplianceBreakdown = both.Tax
		out.OperationalCompliancePct = both.Ops.CompliancePct
		out.OperationalBreakdown = both.Ops
	}

	// qDecl comparte los mismos filtros de alcance que el resto del dashboard (empresa, estado
	// general, riesgo, responsable, supervisor).
	applyDashboardFilters := func(q *gorm.DB, companyCol, riskCol, respCol, supCol string) *gorm.DB {
		if p.CompanyID > 0 {
			q = q.Where(companyCol+" = ?", p.CompanyID)
		}
		if p.GeneralStatus != "" {
			q = q.Where("supervisor_monthly_controls.general_status = ?", p.GeneralStatus)
		}
		if p.RiskLevel != "" {
			q = q.Where(riskCol+" = ?", p.RiskLevel)
		}
		if p.ResponsibleUserID > 0 {
			q = q.Where(respCol+" = ?", p.ResponsibleUserID)
		}
		if p.SupervisorUserID > 0 {
			q = q.Where(supCol+" = ?", p.SupervisorUserID)
		}
		return q
	}

	qDecl := database.DB.Model(&models.SupervisorDeclaration{}).
		Joins("JOIN supervisor_monthly_controls ON supervisor_monthly_controls.id = supervisor_declarations.monthly_control_id").
		Where("supervisor_monthly_controls.period_ym = ? AND supervisor_declarations.status = ?", p.PeriodYM, models.SupervisorDeclObservado)
	qDecl = applyDashboardFilters(qDecl,
		"supervisor_monthly_controls.company_id", "supervisor_monthly_controls.risk_level",
		"supervisor_monthly_controls.responsible_user_id", "supervisor_monthly_controls.supervisor_user_id")
	qDecl = s.applyCompanyScope(qDecl, p.AllowedCompanyIDs)
	_ = qDecl.Count(&out.DeclarationsObserved).Error

	out.ByStatus[models.SupervisorControlAlDia] = out.ControlsAlDia
	out.ByStatus[models.SupervisorControlPendiente] = out.ControlsPendiente
	out.ByStatus[models.SupervisorControlVencido] = out.ControlsVencido
	out.ByStatus[models.SupervisorControlObservado] = out.ControlsObservado
	s.buildDashboardAlerts(p, out)
	// Productividad DEL SUPERVISOR (no del responsable/contador) — ver comentario en
	// SupervisorComplianceRanking.
	if prod, err := s.SupervisorComplianceRanking(p); err == nil {
		out.Productivity = prod
	}
	if out.Productivity == nil {
		out.Productivity = []SupervisorProductivityRow{}
	}
	return out, nil
}

// PdtTypeSummary conteo de declaraciones PDT 601/621 del período por bucket — mismas 4
// categorías y misma prioridad de clasificación (observado > completado > vencido > pendiente)
// que antes calculaba el navegador en utils/pdtClientAggregation.ts trayendo TODOS los controles
// y declaraciones del período (1 listControls + N listDeclarations, hasta ~9 queries cada una).
type PdtTypeSummary struct {
	Pendiente   int64 `json:"pendiente"`
	Observado   int64 `json:"observado"`
	Vencido     int64 `json:"vencido"`
	Completado  int64 `json:"completado"`
	SinPlanilla int64 `json:"sin_planilla"`
	Suspendida  int64 `json:"suspendida"`
	// NoCorresponde marcadas «No corresponde» en la actividad (PDT 621); en PDT 601 es «sin planilla».
	NoCorresponde int64 `json:"no_corresponde"`
	Total         int64 `json:"total"`
	// EntregadoATiempo/EntregadoFueraDeFecha (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §12.1):
	// apertura de "Completado" por puntualidad — solo aplica a pdt_601/pdt_621 (el único tipo que
	// entra a esta consulta con el estado "entregado" nuevo). Suman exactamente Completado para estos
	// dos tipos; no reemplazan el campo, se muestran como desglose adicional.
	EntregadoATiempo      int64 `json:"entregado_a_tiempo"`
	EntregadoFueraDeFecha int64 `json:"entregado_fuera_de_fecha"`
}

// pdtBucketConditions arma, para cada bucket (sin_planilla, suspendida, observado, completado,
// vencido, pendiente, entregado_a_tiempo, entregado_fuera_de_fecha), la MISMA expresión booleana
// SQL que antes vivía solo inline dentro de pdtBucketsSelectSQL — ahora extraída para poder
// reusarla también como WHERE de "lista de empresas de este bucket" (PdtBucketCompanies) sin
// arriesgarse a que la lista y el conteo de la tarjeta del dashboard diverjan con el tiempo. El
// caller debe traer los mismos alias que pdtBucketsSelectSQL: `d` (supervisor_declarations), `c`
// (supervisor_monthly_controls), `pl` (LEFT JOIN supervisor_pdt601_planillas) y `r` (LEFT JOIN
// supervisor_pdt621_records).
func pdtBucketConditions(periodYM string) map[string]string {
	sq := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	isSinPlanilla := fmt.Sprintf("(d.declaration_type = %s AND COALESCE(pl.sin_planilla, 0) = 1)", sq(models.SupervisorDeclPDT601))
	isSuspendida := "COALESCE(c.suspendida, 0) = 1"
	isNoCorresponde := "d.status = " + sq(models.SupervisorDetraccionNoCorresponde)
	isExempt := "(" + isSinPlanilla + " OR " + isSuspendida + " OR " + isNoCorresponde + ")"
	completadoStatuses := fmt.Sprintf("(%s, %s, %s, %s)",
		sq(models.SupervisorDeclAprobado), sq(models.SupervisorDeclPresentado), sq(models.SupervisorDeclCerrado), sq(models.SupervisorDeclEntregado))
	observadoStatus := sq(models.SupervisorDeclObservado)

	pdt601OnTime, pdt601Late := "1=1", "1=0"
	if dueCase, ok := pdt601DueDateSQLCase(periodYM, "c.company_id"); ok {
		pdt601OnTime = fmt.Sprintf("(pl.fecha_entrega IS NULL OR %s IS NULL OR pl.fecha_entrega <= %s)", dueCase, dueCase)
		pdt601Late = fmt.Sprintf("(pl.fecha_entrega IS NOT NULL AND %s IS NOT NULL AND pl.fecha_entrega > %s)", dueCase, dueCase)
	}
	pdt621OnTime, pdt621Late := "1=1", "1=0"
	// Fecha + hora de la recepción (reglas "hasta las HH:MM"), ver pdt621PuntualidadSQL.
	if onTime, late, ok := pdt621PuntualidadSQL(periodYM, "c.company_id"); ok {
		pdt621OnTime, pdt621Late = onTime, late
	}
	todayLit := sq(time.Now().Format("2006-01-02"))
	entregadoStatus := sq(models.SupervisorDeclEntregado)
	isEntregadoATiempo := fmt.Sprintf(
		"(d.status = %s AND ((d.declaration_type = %s AND %s) OR (d.declaration_type = %s AND %s)))",
		entregadoStatus, sq(models.SupervisorDeclPDT601), pdt601OnTime, sq(models.SupervisorDeclPDT621), pdt621OnTime,
	)
	isEntregadoFueraDeFecha := fmt.Sprintf(
		"(d.status = %s AND ((d.declaration_type = %s AND %s) OR (d.declaration_type = %s AND %s)))",
		entregadoStatus, sq(models.SupervisorDeclPDT601), pdt601Late, sq(models.SupervisorDeclPDT621), pdt621Late,
	)

	oldDue := "COALESCE(d.due_date, c.due_date)"
	pdt601Vencido := fmt.Sprintf("(%s IS NOT NULL AND %s < %s)", oldDue, oldDue, todayLit)
	if dueCase, ok := pdt601DueDateSQLCase(periodYM, "c.company_id"); ok {
		pdt601Vencido = fmt.Sprintf("(%s IS NOT NULL AND %s < %s)", dueCase, dueCase, todayLit)
	}
	pdt621Vencido := fmt.Sprintf("(%s IS NOT NULL AND %s < %s)", oldDue, oldDue, todayLit)
	if dueCase, ok := pdt621DueDateSQLCase(periodYM, "c.company_id"); ok {
		pdt621Vencido = fmt.Sprintf("(%s IS NOT NULL AND %s < %s)", dueCase, dueCase, todayLit)
	}
	isVencidoAbierto := fmt.Sprintf(
		"((d.declaration_type = %s AND %s) OR (d.declaration_type = %s AND %s))",
		sq(models.SupervisorDeclPDT601), pdt601Vencido, sq(models.SupervisorDeclPDT621), pdt621Vencido,
	)

	notExempt := "NOT " + isExempt
	return map[string]string{
		"sin_planilla":             isSinPlanilla,
		"suspendida":               isSuspendida,
		"no_corresponde":           "NOT " + isSinPlanilla + " AND NOT " + isSuspendida + " AND " + isNoCorresponde,
		"observado":                notExempt + " AND d.status = " + observadoStatus,
		"completado":               notExempt + " AND d.status IN " + completadoStatuses,
		"vencido":                  notExempt + " AND d.status NOT IN " + completadoStatuses + " AND " + isVencidoAbierto,
		"pendiente":                notExempt + " AND d.status NOT IN " + completadoStatuses + " AND NOT " + isVencidoAbierto,
		"entregado_a_tiempo":       notExempt + " AND " + isEntregadoATiempo,
		"entregado_fuera_de_fecha": notExempt + " AND " + isEntregadoFueraDeFecha,
	}
}

// pdtBucketsSelectSQL arma las columnas de conteo por bucket (sin_planilla, suspendida, observado,
// completado, vencido, pendiente, ent_a_tiempo, ent_fuera_de_fecha, total) — reutilizada tanto por
// PdtDashboardSummary (total del portafolio) como por PdtAssistantPerformance (desglose por
// asistente, docs/diseno-estados-pdt601-pdt621-2026-09-16.md §12.3). El caller debe traer los alias
// `d` (supervisor_declarations), `c` (supervisor_monthly_controls), `pl` (LEFT JOIN
// supervisor_pdt601_planillas) y `r` (LEFT JOIN supervisor_pdt621_records) — mismos JOINs en los dos
// casos, esta función no los agrega.
//
// "Sin planilla" (planilla PDT 601 marcada por el supervisor/asistente, ver Pdt601DetailPage) es
// un bucket propio, NO "pendiente": una empresa sin planilla no tiene nada que declarar en PDT
// 601, así que clasificarla como pendiente la hacía ver "atrasada" para siempre (incluso
// "vencida" una vez pasada la fecha límite, porque d.status se queda en "pendiente" — sin_planilla
// no es un status de la declaración, ver combinedStatusValue en el frontend). Se prioriza el flag
// de planilla sobre d.status para autocorregir registros previos a este fix que hayan quedado con
// un status desalineado (p. ej. "observado" antes de marcarse sin planilla).
//
// La fecha límite de cada declaración es la suya propia si la tiene, si no la de su control
// (mismo criterio que resolvePdt601DueDate en el frontend). "Vencido" solo aplica a
// declaraciones que siguen abiertas (ni observadas ni ya completadas) y cuya fecha límite
// resuelta ya pasó. pl.sin_planilla es dato del CONTROL vía PDT 601 (una planilla por control, no
// por declaración) — el LEFT JOIN trae la misma fila para pdt_601 Y pdt_621 de ese control, así
// que hay que exigir declaration_type = pdt_601 para no contar "sin planilla" también para PDT 621.
// "Suspendida" (docs/diseno-limpieza-control-detail-2026-09-16.md §5.9.7), en cambio, es global por
// control desde la Sección 5.9 — ya no distingue tipo de declaración, aplica igual a pdt_601 y
// pdt_621 de un mismo control.
//
// Los nombres de tipo/estado de declaración (SupervisorDeclXxx) son constantes Go del propio
// código — nunca vienen del request — así que se insertan directo en el SQL (fmt.Sprintf) en
// vez de como parámetros `?`: evita tener que contar y ordenar a mano una veintena de
// placeholders posicionales repetidos, sin ningún riesgo de inyección (no hay input externo acá).
func pdtBucketsSelectSQL(periodYM string) string {
	cond := pdtBucketConditions(periodYM)
	return fmt.Sprintf(`
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS sin_planilla,
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS suspendida,
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS no_corresponde,
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS observado,
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS completado,
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS vencido,
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS pendiente,
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS ent_a_tiempo,
		SUM(CASE WHEN %s THEN 1 ELSE 0 END) AS ent_fuera_de_fecha,
		COUNT(*) AS total`,
		cond["sin_planilla"], cond["suspendida"], cond["no_corresponde"], cond["observado"], cond["completado"],
		cond["vencido"], cond["pendiente"], cond["entregado_a_tiempo"], cond["entregado_fuera_de_fecha"],
	)
}

// PdtDashboardSummary calcula el resumen PDT 601/621 en el servidor con una sola consulta
// agrupada — reemplaza la agregación 1+N que hacía el navegador. Acepta los mismos filtros que
// el resto del dashboard (empresa, estado general, riesgo, responsable, supervisor, alcance).
// Ver pdtBucketsSelectSQL arriba para el detalle de cómo se clasifica cada bucket.
func (s *SupervisorService) PdtDashboardSummary(p SupervisorDashboardParams) (map[string]PdtTypeSummary, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, errors.New("período inválido (use YYYY-MM)")
	}

	type row struct {
		DeclarationType string
		Pendiente       int64
		Observado       int64
		Vencido         int64
		Completado      int64
		SinPlanilla     int64
		Suspendida      int64
		NoCorresponde   int64
		Total           int64
		EntATiempo      int64
		EntFueraDeFecha int64
	}

	q := database.DB.Table("supervisor_declarations AS d").
		Select("d.declaration_type AS declaration_type, "+pdtBucketsSelectSQL(p.PeriodYM)).
		Joins("JOIN supervisor_monthly_controls c ON c.id = d.monthly_control_id").
		Joins("LEFT JOIN supervisor_pdt601_planillas pl ON pl.monthly_control_id = c.id AND pl.deleted_at IS NULL").
		Joins("LEFT JOIN supervisor_pdt621_records r ON r.monthly_control_id = c.id AND r.deleted_at IS NULL").
		Where("c.period_ym = ? AND d.declaration_type IN ?", p.PeriodYM, []string{models.SupervisorDeclPDT601, models.SupervisorDeclPDT621}).
		// Mismo criterio que dashboardControlsQuery: sin esto, una empresa desactivada con un
		// control viejo sin cerrar seguía sumando en Pendiente/Vencido/etc. de este resumen.
		Where("c.company_id IN (?)", database.DB.Model(&models.Company{}).Select("id").Where("client_type = ? AND status = ?", models.CompanyClientTypeEstudio, "activo"))

	if p.CompanyID > 0 {
		q = q.Where("c.company_id = ?", p.CompanyID)
	}
	if p.GeneralStatus != "" {
		q = q.Where("c.general_status = ?", p.GeneralStatus)
	}
	if p.RiskLevel != "" {
		q = q.Where("c.risk_level = ?", p.RiskLevel)
	}
	if p.ResponsibleUserID > 0 {
		q = q.Where("c.responsible_user_id = ?", p.ResponsibleUserID)
	}
	if p.SupervisorUserID > 0 {
		q = q.Where("c.supervisor_user_id = ?", p.SupervisorUserID)
	}
	if p.AllowedCompanyIDs != nil {
		q = q.Where("c.company_id IN ?", p.AllowedCompanyIDs)
	}

	var rows []row
	if err := q.Group("d.declaration_type").Scan(&rows).Error; err != nil {
		return nil, err
	}

	out := map[string]PdtTypeSummary{
		models.SupervisorDeclPDT601: {},
		models.SupervisorDeclPDT621: {},
	}
	for _, r := range rows {
		out[r.DeclarationType] = PdtTypeSummary{
			Pendiente: r.Pendiente, Observado: r.Observado, Vencido: r.Vencido,
			Completado: r.Completado, SinPlanilla: r.SinPlanilla, Suspendida: r.Suspendida, NoCorresponde: r.NoCorresponde, Total: r.Total,
			EntregadoATiempo: r.EntATiempo, EntregadoFueraDeFecha: r.EntFueraDeFecha,
		}
	}
	return out, nil
}

// PdtBucketCompanyRow una fila de la lista de empresas detrás de un bucket de la tarjeta PDT
// 601/621 del dashboard (p. ej. "Vencidas": 21 → clic → esta lista con esas 21 empresas).
type PdtBucketCompanyRow struct {
	CompanyID    uint   `json:"company_id"`
	Code         string `json:"code"`
	BusinessName string `json:"business_name"`
	RUC          string `json:"ruc"`
}

// ListPdtBucketCompanies devuelve las empresas detrás de un bucket puntual de PdtDashboardSummary
// (mismo período/tipo/filtros) — reusa pdtBucketConditions para que la lista SIEMPRE coincida con
// el número de la tarjeta, nunca diverge por mantenerse por separado. search filtra por razón
// social o RUC; page/perPage paginan (perPage se acota a [1, 200]).
func (s *SupervisorService) ListPdtBucketCompanies(p SupervisorDashboardParams, declarationType, bucket, search string, page, perPage int) ([]PdtBucketCompanyRow, int64, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, 0, errors.New("período inválido (use YYYY-MM)")
	}
	if declarationType != models.SupervisorDeclPDT601 && declarationType != models.SupervisorDeclPDT621 {
		return nil, 0, errors.New("declaration_type inválido")
	}
	cond, ok := pdtBucketConditions(p.PeriodYM)[bucket]
	if !ok {
		return nil, 0, fmt.Errorf("bucket desconocido: %s", bucket)
	}
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}
	if perPage > 200 {
		perPage = 200
	}

	q := database.DB.Table("supervisor_declarations AS d").
		Joins("JOIN supervisor_monthly_controls c ON c.id = d.monthly_control_id").
		Joins("JOIN companies comp ON comp.id = c.company_id AND "+companyStudioVisibleSQL("comp")).
		Joins("LEFT JOIN supervisor_pdt601_planillas pl ON pl.monthly_control_id = c.id AND pl.deleted_at IS NULL").
		Joins("LEFT JOIN supervisor_pdt621_records r ON r.monthly_control_id = c.id AND r.deleted_at IS NULL").
		Where("c.period_ym = ? AND d.declaration_type = ?", p.PeriodYM, declarationType).
		Where(cond)

	if p.CompanyID > 0 {
		q = q.Where("c.company_id = ?", p.CompanyID)
	}
	if p.GeneralStatus != "" {
		q = q.Where("c.general_status = ?", p.GeneralStatus)
	}
	if p.RiskLevel != "" {
		q = q.Where("c.risk_level = ?", p.RiskLevel)
	}
	if p.ResponsibleUserID > 0 {
		q = q.Where("c.responsible_user_id = ?", p.ResponsibleUserID)
	}
	if p.SupervisorUserID > 0 {
		q = q.Where("c.supervisor_user_id = ?", p.SupervisorUserID)
	}
	if p.AllowedCompanyIDs != nil {
		q = q.Where("c.company_id IN ?", p.AllowedCompanyIDs)
	}
	if search = strings.TrimSpace(search); search != "" {
		like := "%" + search + "%"
		q = q.Where("comp.business_name LIKE ? OR comp.ruc LIKE ?", like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []PdtBucketCompanyRow
	err := q.Select("comp.id AS company_id, comp.internal_code AS code, comp.business_name, comp.ruc").
		Order("comp.business_name ASC").
		Limit(perPage).Offset((page - 1) * perPage).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// PdtAssistantSummary desempeño de un asistente en un tipo de declaración (PDT 601 o PDT 621) del
// período — misma clasificación por bucket que PdtTypeSummary, una fila por (asistente, tipo).
type PdtAssistantSummary struct {
	AssistantUserID   uint   `json:"assistant_user_id"`
	AssistantUsername string `json:"assistant_username"`
	DeclarationType   string `json:"declaration_type"`
	PdtTypeSummary
}

// PdtAssistantPerformance desglosa PdtDashboardSummary por asistente — "¿cómo viene cada uno de mis
// asistentes?" (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §12.3), no solo el total del
// portafolio. Mismos filtros/alcance que PdtDashboardSummary — en particular, `p.AllowedCompanyIDs`
// acota a las empresas del supervisor que llama, igual que en el resto del dashboard; este método no
// agrega ninguna restricción propia de scope, confía en que el controlador ya la resuelve
// (ver PdtSummaryAPI/ctrl.allowedCompanyIDs).
func (s *SupervisorService) PdtAssistantPerformance(p SupervisorDashboardParams) ([]PdtAssistantSummary, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, errors.New("período inválido (use YYYY-MM)")
	}

	type row struct {
		AssistantUserID   uint
		AssistantUsername string
		DeclarationType   string
		Pendiente         int64
		Observado         int64
		Vencido           int64
		Completado        int64
		SinPlanilla       int64
		Suspendida        int64
		NoCorresponde     int64
		Total             int64
		EntATiempo        int64
		EntFueraDeFecha   int64
	}

	q := database.DB.Table("supervisor_declarations AS d").
		Select("co.assistant_user_id AS assistant_user_id, COALESCE(u.username, '') AS assistant_username, "+
			"d.declaration_type AS declaration_type, "+pdtBucketsSelectSQL(p.PeriodYM)).
		Joins("JOIN supervisor_monthly_controls c ON c.id = d.monthly_control_id").
		Joins("JOIN companies co ON co.id = c.company_id AND "+companyStudioVisibleSQL("co")).
		Joins("LEFT JOIN users u ON u.id = co.assistant_user_id").
		Joins("LEFT JOIN supervisor_pdt601_planillas pl ON pl.monthly_control_id = c.id AND pl.deleted_at IS NULL").
		Joins("LEFT JOIN supervisor_pdt621_records r ON r.monthly_control_id = c.id AND r.deleted_at IS NULL").
		Where("c.period_ym = ? AND d.declaration_type IN ?", p.PeriodYM, []string{models.SupervisorDeclPDT601, models.SupervisorDeclPDT621}).
		// Empresas sin asistente asignado no aportan a ningún desempeño individual.
		Where("co.assistant_user_id IS NOT NULL")

	if p.CompanyID > 0 {
		q = q.Where("c.company_id = ?", p.CompanyID)
	}
	if p.GeneralStatus != "" {
		q = q.Where("c.general_status = ?", p.GeneralStatus)
	}
	if p.RiskLevel != "" {
		q = q.Where("c.risk_level = ?", p.RiskLevel)
	}
	if p.ResponsibleUserID > 0 {
		q = q.Where("c.responsible_user_id = ?", p.ResponsibleUserID)
	}
	if p.SupervisorUserID > 0 {
		q = q.Where("c.supervisor_user_id = ?", p.SupervisorUserID)
	}
	if p.AllowedCompanyIDs != nil {
		q = q.Where("c.company_id IN ?", p.AllowedCompanyIDs)
	}

	var rows []row
	if err := q.Group("co.assistant_user_id, u.username, d.declaration_type").
		Order("u.username ASC, d.declaration_type ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	out := make([]PdtAssistantSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, PdtAssistantSummary{
			AssistantUserID:   r.AssistantUserID,
			AssistantUsername: r.AssistantUsername,
			DeclarationType:   r.DeclarationType,
			PdtTypeSummary: PdtTypeSummary{
				Pendiente: r.Pendiente, Observado: r.Observado, Vencido: r.Vencido,
				Completado: r.Completado, SinPlanilla: r.SinPlanilla, Suspendida: r.Suspendida, NoCorresponde: r.NoCorresponde, Total: r.Total,
				EntregadoATiempo: r.EntATiempo, EntregadoFueraDeFecha: r.EntFueraDeFecha,
			},
		})
	}
	return out, nil
}

// ComplianceTrendPoint cumplimiento mensual de un período — misma fórmula que
// SupervisorDashboard.MonthlyCompliancePct ((al_dia + cerrado) / total de controles).
type ComplianceTrendPoint struct {
	PeriodYM      string  `json:"period_ym"`
	CompliancePct float64 `json:"compliance_pct"`
	TotalControls int64   `json:"total_controls"`
	// Desglose del período (mismas 5 categorías de ComplianceSummary) — alimenta las mini-tendencias del
	// dashboard y la referencia del estudio.
	OnTime  int64 `json:"on_time"`
	Late    int64 `json:"late"`
	Missing int64 `json:"missing"`
	Pending int64 `json:"pending"`
	Exempt  int64 `json:"exempt"`
	// HasData el mes tiene entregas (a tiempo o fuera de plazo): sin ninguna la pantalla dice «sin datos» en vez de 0 %.
	HasData bool `json:"has_data"`
	// El mismo punto para el cumplimiento operativo.
	OperationalPct     float64 `json:"operational_pct"`
	OperationalHasData bool    `json:"operational_has_data"`
}

// trailingPeriods devuelve los últimos `months` períodos AAAA-MM terminando en `periodYM`
// (incluido), en orden cronológico ascendente. nil si periodYM no parsea.
func trailingPeriods(periodYM string, months int) []string {
	var y, m int
	if _, err := fmt.Sscanf(periodYM, "%d-%d", &y, &m); err != nil || m < 1 || m > 12 {
		return nil
	}
	out := make([]string, months)
	for i := months - 1; i >= 0; i-- {
		out[i] = fmt.Sprintf("%04d-%02d", y, m)
		m--
		if m < 1 {
			m = 12
			y--
		}
	}
	return out
}

// ComplianceTrend cumplimiento en vivo (§5.9, ComplianceSummary — ya no general_status) de los
// últimos `months` meses terminando en p.PeriodYM (incluido), mismos filtros que el resto del
// dashboard. Una llamada a MonthlyComplianceSummary por período (antes no existía ninguna vista de
// tendencia: solo se podía ver un mes a la vez).
func (s *SupervisorService) ComplianceTrend(p SupervisorDashboardParams, months int) ([]ComplianceTrendPoint, error) {
	return s.complianceTrendWith(p, months, s.monthlyComplianceBoth)
}

// complianceTrendWith igual que ComplianceTrend pero con el cálculo mensual a elección (el panel del
// asistente usa su propio conjunto de módulos, ver assistantComplianceSummary).
func (s *SupervisorService) complianceTrendWith(p SupervisorDashboardParams, months int, monthly func(SupervisorDashboardParams) (complianceBoth, error)) ([]ComplianceTrendPoint, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, errors.New("período inválido (use YYYY-MM)")
	}
	if months <= 0 {
		months = 6
	}
	if months > 24 {
		months = 24
	}
	periods := trailingPeriods(p.PeriodYM, months)
	if periods == nil {
		return nil, errors.New("período inválido (use YYYY-MM)")
	}

	// Los períodos son independientes (solo lectura): se calculan en paralelo, cada uno en su posición.
	out := make([]ComplianceTrendPoint, len(periods))
	tasks := make([]func() error, len(periods))
	for i, ym := range periods {
		i, ym := i, ym
		tasks[i] = func() error {
			periodParams := p
			periodParams.PeriodYM = ym
			both, err := monthly(periodParams)
			if err != nil {
				return err
			}
			cs, ops := both.Tax, both.Ops
			out[i] = ComplianceTrendPoint{PeriodYM: ym, CompliancePct: cs.CompliancePct, TotalControls: cs.Total,
				OnTime: cs.OnTime, Late: cs.Late, Missing: cs.Missing, Pending: cs.Pending, Exempt: cs.Exempt,
				// «Sin datos» = nadie entregó nada ese mes (el sistema aún no se usaba): tener tareas vencidas sin ninguna entrega no es un 0 % real.
				HasData:        cs.OnTime+cs.Late > 0,
				OperationalPct: ops.CompliancePct, OperationalHasData: ops.OnTime+ops.Late > 0}
			return nil
		}
	}
	if err := runParallel(6, tasks); err != nil {
		return nil, err
	}
	return out, nil
}

// ---- Periods ----

func (s *SupervisorService) ListPeriods(page, perPage int) ([]models.SupervisorPeriod, int64, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}
	if perPage > 200 {
		perPage = 200
	}
	var total int64
	if err := database.DB.Model(&models.SupervisorPeriod{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []models.SupervisorPeriod
	err := database.DB.Order("period_ym DESC").Limit(perPage).Offset((page - 1) * perPage).Find(&rows).Error
	return rows, total, err
}

func (s *SupervisorService) CreatePeriod(periodYM, notes string) (*models.SupervisorPeriod, error) {
	periodYM = strings.TrimSpace(periodYM)
	if !validPeriodYM(periodYM) {
		return nil, errors.New("período inválido (YYYY-MM)")
	}
	var n int64
	if err := database.DB.Model(&models.SupervisorPeriod{}).Where("period_ym = ?", periodYM).Count(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, errors.New("ya existe ese período")
	}
	p := models.SupervisorPeriod{PeriodYM: periodYM, Status: models.SupervisorPeriodOpen, Notes: strings.TrimSpace(notes)}
	if err := database.DB.Create(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

// BootstrapControlsForPeriod crea controles mensuales para empresas activas que aún no tienen control en el período.
func (s *SupervisorService) BootstrapControlsForPeriod(periodYM string, allowed []uint) (*SupervisorBootstrapResult, error) {
	periodYM = strings.TrimSpace(periodYM)
	if !validPeriodYM(periodYM) {
		return nil, errors.New("período inválido (YYYY-MM)")
	}
	var p models.SupervisorPeriod
	if err := database.DB.Where("period_ym = ?", periodYM).First(&p).Error; err != nil {
		return nil, errors.New("período no encontrado; créelo primero")
	}
	if p.Status == models.SupervisorPeriodClosed {
		return nil, errors.New("el período está cerrado")
	}

	q := database.DB.Model(&models.Company{}).Where("status = ?", "activo")
	if len(allowed) > 0 {
		q = q.Where("id IN ?", allowed)
	}
	var companies []models.Company
	if err := q.Order("business_name ASC").Find(&companies).Error; err != nil {
		return nil, err
	}

	due := periodDefaultDueDate(periodYM)
	res := &SupervisorBootstrapResult{}
	for _, co := range companies {
		var n int64
		if err := database.DB.Model(&models.SupervisorMonthlyControl{}).
			Where("company_id = ? AND period_ym = ?", co.ID, periodYM).Count(&n).Error; err != nil {
			return nil, err
		}
		if n > 0 {
			res.Skipped++
			continue
		}
		err := database.DB.Transaction(func(tx *gorm.DB) error {
			ctrl := models.SupervisorMonthlyControl{
				CompanyID:         co.ID,
				PeriodYM:          periodYM,
				ResponsibleUserID: co.AccountantUserID,
				SupervisorUserID:  co.SupervisorUserID,
				DueDate:           &due,
				GeneralStatus:     models.SupervisorControlPendiente,
				RiskLevel:         models.SupervisorRiskBajo,
			}
			if err := tx.Create(&ctrl).Error; err != nil {
				return err
			}
			return s.bootstrapControlChildren(tx, ctrl.ID)
		})
		if err != nil {
			return nil, err
		}
		res.Created++
	}
	return res, nil
}

func (s *SupervisorService) BootstrapControlsForPeriodID(periodID uint, allowed []uint) (*SupervisorBootstrapResult, error) {
	var p models.SupervisorPeriod
	if err := database.DB.First(&p, periodID).Error; err != nil {
		return nil, errors.New("período no encontrado")
	}
	return s.BootstrapControlsForPeriod(p.PeriodYM, allowed)
}

func (s *SupervisorService) UpdatePeriod(id uint, notes string) (*models.SupervisorPeriod, error) {
	var p models.SupervisorPeriod
	if err := database.DB.First(&p, id).Error; err != nil {
		return nil, err
	}
	if p.Status == models.SupervisorPeriodClosed {
		return nil, errors.New("el período está cerrado")
	}
	p.Notes = strings.TrimSpace(notes)
	if err := database.DB.Save(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *SupervisorService) DeletePeriod(id uint) error {
	var p models.SupervisorPeriod
	if err := database.DB.First(&p, id).Error; err != nil {
		return err
	}
	if p.Status == models.SupervisorPeriodClosed {
		return errors.New("no se puede eliminar un período cerrado")
	}
	var n int64
	if err := database.DB.Model(&models.SupervisorMonthlyControl{}).Where("period_ym = ?", p.PeriodYM).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errors.New("hay controles mensuales en este período")
	}
	return database.DB.Delete(&p).Error
}

func (s *SupervisorService) ClosePeriod(id uint, userID uint) (*models.SupervisorPeriod, error) {
	var p models.SupervisorPeriod
	if err := database.DB.First(&p, id).Error; err != nil {
		return nil, err
	}
	if p.Status == models.SupervisorPeriodClosed {
		return nil, errors.New("el período ya está cerrado")
	}
	if err := s.validatePeriodCloseReady(p.PeriodYM); err != nil {
		return nil, err
	}
	var open int64
	if err := database.DB.Model(&models.SupervisorMonthlyControl{}).
		Where("period_ym = ? AND general_status NOT IN ?", p.PeriodYM, []string{models.SupervisorControlCerrado, models.SupervisorControlAlDia}).
		Count(&open).Error; err != nil {
		return nil, err
	}
	if open > 0 {
		return nil, errors.New("hay controles sin cerrar o al día; complete el cierre mensual")
	}
	now := time.Now()
	p.Status = models.SupervisorPeriodClosed
	p.ClosedAt = &now
	p.ClosedByUserID = &userID
	if err := database.DB.Save(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

// ---- Controls ----

func (s *SupervisorService) ListControls(p SupervisorListParams) ([]models.SupervisorMonthlyControl, int64, error) {
	if p.PeriodYM != "" {
		_, _ = s.SyncOverdueControls(p.PeriodYM, p.AllowedCompanyIDs)
	}
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PerPage <= 0 {
		p.PerPage = 20
	}
	if p.PerPage > 200 {
		p.PerPage = 200
	}
	q := database.DB.Model(&models.SupervisorMonthlyControl{})
	// Solo controles de empresas visibles (activas y no eliminadas); la suspendida sigue siendo visible.
	q = q.Where("supervisor_monthly_controls.company_id IN (?)", visibleStudioCompanyIDs())
	if p.PeriodYM != "" {
		q = q.Where("period_ym = ?", p.PeriodYM)
	}
	if p.CompanyID > 0 {
		q = q.Where("company_id = ?", p.CompanyID)
	}
	if p.GeneralStatus != "" {
		q = q.Where("general_status = ?", p.GeneralStatus)
	}
	if p.RiskLevel != "" {
		q = q.Where("risk_level = ?", p.RiskLevel)
	}
	if p.ResponsibleUserID > 0 {
		q = q.Where("responsible_user_id = ?", p.ResponsibleUserID)
	}
	if p.SupervisorUserID > 0 {
		q = q.Where("supervisor_user_id = ?", p.SupervisorUserID)
	}
	if p.Q != "" {
		like := "%" + strings.TrimSpace(p.Q) + "%"
		q = q.Joins("JOIN companies ON companies.id = supervisor_monthly_controls.company_id AND "+companyStudioVisibleSQL("companies")).
			Where("companies.business_name LIKE ? OR companies.ruc LIKE ?", like, like)
	}
	q = s.applyCompanyScope(q, p.AllowedCompanyIDs)

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []models.SupervisorMonthlyControl
	err := q.Preload("Company").Preload("Responsible").Preload("Supervisor").
		Order("supervisor_monthly_controls.id DESC").
		Limit(p.PerPage).Offset((p.Page - 1) * p.PerPage).
		Find(&rows).Error
	return rows, total, err
}

type SupervisorControlInput struct {
	CompanyID         uint
	PeriodYM          string
	TaxRegime         string
	ResponsibleUserID *uint
	SupervisorUserID  *uint
	DueDate           *time.Time
	GeneralStatus     string
	RiskLevel         string
	Observations      string
	InfoReceivedAt    *time.Time
}

func (s *SupervisorService) CreateControl(in SupervisorControlInput) (*models.SupervisorMonthlyControl, error) {
	in.PeriodYM = strings.TrimSpace(in.PeriodYM)
	if !validPeriodYM(in.PeriodYM) {
		return nil, errors.New("período inválido")
	}
	if in.CompanyID == 0 {
		return nil, errors.New("empresa requerida")
	}
	var n int64
	if err := database.DB.Model(&models.SupervisorMonthlyControl{}).
		Where("company_id = ? AND period_ym = ?", in.CompanyID, in.PeriodYM).Count(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, errors.New("ya existe control para esta empresa y período")
	}
	if in.GeneralStatus == "" {
		in.GeneralStatus = models.SupervisorControlPendiente
	}
	if in.RiskLevel == "" {
		in.RiskLevel = models.SupervisorRiskBajo
	}
	var created models.SupervisorMonthlyControl
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		ctrl := models.SupervisorMonthlyControl{
			CompanyID:         in.CompanyID,
			PeriodYM:          in.PeriodYM,
			TaxRegime:         strings.TrimSpace(in.TaxRegime),
			ResponsibleUserID: in.ResponsibleUserID,
			SupervisorUserID:  in.SupervisorUserID,
			DueDate:           in.DueDate,
			GeneralStatus:     in.GeneralStatus,
			RiskLevel:         in.RiskLevel,
			Observations:      strings.TrimSpace(in.Observations),
			InfoReceivedAt:    in.InfoReceivedAt,
		}
		if err := tx.Create(&ctrl).Error; err != nil {
			return err
		}
		if err := s.bootstrapControlChildren(tx, ctrl.ID); err != nil {
			return err
		}
		created = ctrl
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetControl(created.ID)
}

func (s *SupervisorService) GetControl(id uint) (*models.SupervisorMonthlyControl, error) {
	var ctrl models.SupervisorMonthlyControl
	err := database.DB.Preload("Company").Preload("Responsible").Preload("Supervisor").
		First(&ctrl, id).Error
	if err != nil {
		return nil, err
	}
	return &ctrl, nil
}

func (s *SupervisorService) RegisterInfoReceived(controlID uint) (*models.SupervisorMonthlyControl, error) {
	ctrl, err := s.GetControl(controlID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	ctrl.InfoReceivedAt = &now
	if ctrl.GeneralStatus == models.SupervisorControlPendiente {
		ctrl.GeneralStatus = models.SupervisorControlAlDia
	}
	if err := database.DB.Save(ctrl).Error; err != nil {
		return nil, err
	}
	return s.GetControl(controlID)
}

func (s *SupervisorService) UpdateControl(id uint, in SupervisorControlInput) (*models.SupervisorMonthlyControl, error) {
	ctrl, err := s.GetControl(id)
	if err != nil {
		return nil, err
	}
	ctrl.TaxRegime = strings.TrimSpace(in.TaxRegime)
	ctrl.ResponsibleUserID = in.ResponsibleUserID
	ctrl.SupervisorUserID = in.SupervisorUserID
	ctrl.DueDate = in.DueDate
	if in.GeneralStatus != "" {
		ctrl.GeneralStatus = in.GeneralStatus
	}
	if in.RiskLevel != "" {
		ctrl.RiskLevel = in.RiskLevel
	}
	ctrl.Observations = strings.TrimSpace(in.Observations)
	ctrl.InfoReceivedAt = in.InfoReceivedAt
	if err := database.DB.Save(ctrl).Error; err != nil {
		return nil, err
	}
	return s.GetControl(id)
}

func (s *SupervisorService) DeleteControl(id uint) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("monthly_control_id = ?", id).Delete(&models.SupervisorDeclaration{}).Error; err != nil {
			return err
		}
		if err := tx.Where("monthly_control_id = ?", id).Delete(&models.SupervisorTaxLiquidation{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.SupervisorMonthlyControl{}, id).Error
	})
}

// ---- Declarations ----

func (s *SupervisorService) ListDeclarations(controlID uint) ([]models.SupervisorDeclaration, error) {
	var rows []models.SupervisorDeclaration
	err := database.DB.Where("monthly_control_id = ?", controlID).
		Preload("Responsible").Preload("Approver").
		Order("id ASC").Find(&rows).Error
	return rows, err
}

type SupervisorDeclarationInput struct {
	Status            string
	Notes             string
	ResponsibleUserID *uint
	ApproverUserID    *uint
	ProgressPct       *int
	Priority          string
	DueDate           *time.Time
}

func declarationProgressFromStatus(status string) int {
	switch status {
	case models.SupervisorDeclPendiente:
		return 0
	case models.SupervisorDeclEnElaboracion, models.SupervisorDeclEnRevision, models.SupervisorDeclPorRevisar:
		return 65
	case models.SupervisorDeclObservado:
		return 40
	case models.SupervisorDeclAprobado:
		return 85
	case models.SupervisorDeclPresentado, models.SupervisorDeclCerrado, models.SupervisorDeclEntregado:
		return 100
	default:
		return 0
	}
}

func (s *SupervisorService) UpdateDeclaration(id uint, in SupervisorDeclarationInput, userID uint) (*models.SupervisorDeclaration, error) {
	var d models.SupervisorDeclaration
	if err := database.DB.First(&d, id).Error; err != nil {
		return nil, err
	}
	if err := activityLock(d.MonthlyControlID, d.DeclarationType); err != nil {
		return nil, err
	}
	oldStatus := d.Status
	if in.Status != "" && in.Status != oldStatus {
		if in.Status == models.SupervisorDetraccionNoCorresponde || oldStatus == models.SupervisorDetraccionNoCorresponde {
			return nil, errors.New("use la acción «No corresponde» para poner o quitar esta marca")
		}
		if isDetraccionesDeclarationType(d.DeclarationType) {
			if err := s.validateDetraccionesStatusTransition(&d, oldStatus, in.Status, in.Notes); err != nil {
				return nil, err
			}
			d.Status = in.Status
			if in.ProgressPct == nil {
				d.ProgressPct = detraccionesProgressFromStatus(in.Status)
			}
		} else if isReducedStatusDeclarationType(d.DeclarationType) {
			if err := validatePdt601Pdt621StatusTransition(oldStatus, in.Status); err != nil {
				return nil, err
			}
			d.Status = in.Status
			if in.ProgressPct == nil {
				d.ProgressPct = declarationProgressFromStatus(in.Status)
			}
		} else {
			d.Status = in.Status
			if in.ProgressPct == nil {
				d.ProgressPct = declarationProgressFromStatus(in.Status)
			}
		}
	} else if in.Status != "" {
		d.Status = in.Status
	}
	if in.Notes != "" {
		d.Notes = strings.TrimSpace(in.Notes)
	}
	if in.ResponsibleUserID != nil {
		if *in.ResponsibleUserID == 0 {
			d.ResponsibleUserID = nil
		} else {
			d.ResponsibleUserID = in.ResponsibleUserID
		}
	}
	if in.ApproverUserID != nil {
		if *in.ApproverUserID == 0 {
			d.ApproverUserID = nil
		} else {
			d.ApproverUserID = in.ApproverUserID
		}
	}
	if in.ProgressPct != nil {
		pct := *in.ProgressPct
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		d.ProgressPct = pct
	}
	if in.Priority != "" {
		d.Priority = in.Priority
	}
	if in.DueDate != nil {
		d.DueDate = in.DueDate
	}
	if err := database.DB.Save(&d).Error; err != nil {
		return nil, err
	}
	if userID > 0 && in.Status != "" && in.Status != oldStatus {
		s.LogChange("declaration", id, "status", oldStatus, in.Status, userID)
	}
	if userID > 0 && in.ProgressPct != nil {
		s.LogChange("declaration", id, "progress_pct", fmt.Sprintf("%d", declarationProgressFromStatus(oldStatus)), fmt.Sprintf("%d", d.ProgressPct), userID)
	}
	return &d, nil
}

func (s *SupervisorService) ApproveDeclaration(id uint, approverID uint) (*models.SupervisorDeclaration, error) {
	if err := s.EnsureDeclarationUnlocked(id); err != nil {
		return nil, err
	}
	var d models.SupervisorDeclaration
	if err := database.DB.Select("declaration_type").First(&d, id).Error; err != nil {
		return nil, err
	}
	if isReducedStatusDeclarationType(d.DeclarationType) {
		return s.approvePdt601Pdt621Declaration(id, approverID)
	}
	pct := 85
	return s.UpdateDeclaration(id, SupervisorDeclarationInput{
		Status: models.SupervisorDeclAprobado, ApproverUserID: &approverID, ProgressPct: &pct,
	}, approverID)
}

func (s *SupervisorService) ObserveDeclaration(id uint, approverID uint, notes string) (*models.SupervisorDeclaration, error) {
	if err := s.EnsureDeclarationUnlocked(id); err != nil {
		return nil, err
	}
	var d models.SupervisorDeclaration
	if err := database.DB.Select("declaration_type").First(&d, id).Error; err != nil {
		return nil, err
	}
	if isDetraccionesDeclarationType(d.DeclarationType) {
		return s.observeDetraccionesDeclaration(id, approverID, notes)
	}
	if isReducedStatusDeclarationType(d.DeclarationType) {
		return s.observePdt601Pdt621Declaration(id, approverID, notes)
	}
	pct := 40
	updated, err := s.UpdateDeclaration(id, SupervisorDeclarationInput{
		Status: models.SupervisorDeclObservado, Notes: notes, ApproverUserID: &approverID, ProgressPct: &pct,
	}, approverID)
	if err != nil {
		return nil, err
	}
	_ = database.DB.Model(&models.SupervisorMonthlyControl{}).
		Where("id = ?", updated.MonthlyControlID).
		Update("general_status", models.SupervisorControlObservado).Error
	if strings.TrimSpace(notes) != "" {
		did := id
		_, _ = s.CreateObservation(updated.MonthlyControlID, did, approverID, notes)
	}
	return updated, nil
}

// approvePdt601Pdt621Declaration (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §9): solo se puede
// aprobar desde "por_revisar". No calcula puntualidad acá — "Entregado" vs "Entregado fuera de fecha"
// es un label calculado en lectura (FechaEntrega/PrimeraEntregaFecha ya guardada vs. calendario
// interno del período), nunca un valor de estado distinto, así que no hace falta nada más al aprobar.
func (s *SupervisorService) approvePdt601Pdt621Declaration(id uint, approverID uint) (*models.SupervisorDeclaration, error) {
	var d models.SupervisorDeclaration
	if err := database.DB.First(&d, id).Error; err != nil {
		return nil, err
	}
	if d.Status != models.SupervisorDeclPorRevisar {
		return nil, errors.New("solo se puede aprobar una declaración en estado \"Por revisar\"")
	}
	d.Status = models.SupervisorDeclEntregado
	d.ApproverUserID = &approverID
	d.ProgressPct = declarationProgressFromStatus(models.SupervisorDeclEntregado)
	if err := database.DB.Save(&d).Error; err != nil {
		return nil, err
	}
	s.LogChange("declaration", id, "status", models.SupervisorDeclPorRevisar, models.SupervisorDeclEntregado, approverID)
	return &d, nil
}

// observePdt601Pdt621Declaration (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §9): solo se puede
// observar desde "por_revisar" (para reabrir algo ya "entregado" primero hay que usar Reabrir, que
// vuelve a "por_revisar" — no se observa directo desde "entregado"). Motivo obligatorio, a diferencia
// del camino genérico de arriba que hoy lo deja opcional.
func (s *SupervisorService) observePdt601Pdt621Declaration(id uint, approverID uint, notes string) (*models.SupervisorDeclaration, error) {
	notes = strings.TrimSpace(notes)
	if notes == "" {
		return nil, errors.New("el motivo de la observación es obligatorio")
	}
	var d models.SupervisorDeclaration
	if err := database.DB.First(&d, id).Error; err != nil {
		return nil, err
	}
	if d.Status != models.SupervisorDeclPorRevisar {
		return nil, errors.New("solo se puede observar una declaración en estado \"Por revisar\"")
	}
	d.Status = models.SupervisorDeclObservado
	d.ApproverUserID = &approverID
	d.Notes = notes
	d.ProgressPct = declarationProgressFromStatus(models.SupervisorDeclObservado)
	if err := database.DB.Save(&d).Error; err != nil {
		return nil, err
	}
	s.LogChange("declaration", id, "status", models.SupervisorDeclPorRevisar, models.SupervisorDeclObservado, approverID)
	_ = database.DB.Model(&models.SupervisorMonthlyControl{}).
		Where("id = ?", d.MonthlyControlID).
		Update("general_status", models.SupervisorControlObservado).Error
	_, _ = s.CreateObservation(d.MonthlyControlID, id, approverID, notes)
	return &d, nil
}

// ReopenDeclaration (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §7): revierte una declaración
// pdt_601/pdt_621 "entregada" de vuelta a "por_revisar", con motivo obligatorio y auditoría
// (ReopenedAt/ReopenedBy/ReopenReason) — mismo patrón que Payment.VoidedAt/VoidedBy/VoidReason y
// Document.WriteoffAt/WriteoffBy/WriteoffReason. El permiso dedicado (supervisors.declarations_reopen)
// se valida en el controlador, no acá.
func (s *SupervisorService) ReopenDeclaration(id uint, userID uint, reason string) (*models.SupervisorDeclaration, error) {
	if err := ensureNotSuspended(id); err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errors.New("el motivo de la reapertura es obligatorio")
	}
	var d models.SupervisorDeclaration
	if err := database.DB.First(&d, id).Error; err != nil {
		return nil, err
	}
	if !isReducedStatusDeclarationType(d.DeclarationType) {
		return nil, errors.New("reabrir solo aplica a PDT 601/621, Informe detracciones y Siscont balances")
	}
	if d.Status != models.SupervisorDeclEntregado {
		return nil, errors.New("solo se puede reabrir una declaración en estado \"Entregado\"")
	}
	now := time.Now()
	d.Status = models.SupervisorDeclPorRevisar
	d.ReopenedAt = &now
	d.ReopenedBy = &userID
	d.ReopenReason = reason
	d.ProgressPct = declarationProgressFromStatus(models.SupervisorDeclPorRevisar)
	if err := database.DB.Save(&d).Error; err != nil {
		return nil, err
	}
	s.LogChange("declaration", id, "status", models.SupervisorDeclEntregado, models.SupervisorDeclPorRevisar, userID)
	return &d, nil
}

func (s *SupervisorService) DeleteDeclaration(id uint) error {
	return database.DB.Delete(&models.SupervisorDeclaration{}, id).Error
}

// ---- Liquidations ----

func (s *SupervisorService) GetLiquidationByControl(controlID uint) (*models.SupervisorTaxLiquidation, error) {
	var liq models.SupervisorTaxLiquidation
	err := database.DB.Where("monthly_control_id = ?", controlID).
		Preload("Responsible").Preload("Approver").First(&liq).Error
	if err != nil {
		return nil, err
	}
	return &liq, nil
}

type SupervisorLiquidationInput struct {
	IGV               float64
	RentaMensual      float64
	OtrosTributos     float64
	ResponsibleUserID *uint
	ApproverUserID    *uint
	ValidationStatus  string
	Notes             string
}

func (s *SupervisorService) recalcLiquidation(liq *models.SupervisorTaxLiquidation) {
	liq.TotalPagar = math.Round((liq.IGV+liq.RentaMensual+liq.OtrosTributos)*100) / 100
	now := time.Now()
	liq.CalculatedAt = &now
}

func (s *SupervisorService) UpdateLiquidation(controlID uint, in SupervisorLiquidationInput) (*models.SupervisorTaxLiquidation, error) {
	liq, err := s.GetLiquidationByControl(controlID)
	if err != nil {
		return nil, err
	}
	liq.IGV = in.IGV
	liq.RentaMensual = in.RentaMensual
	liq.OtrosTributos = in.OtrosTributos
	s.recalcLiquidation(liq)
	if in.ValidationStatus != "" {
		liq.ValidationStatus = in.ValidationStatus
	}
	liq.Notes = strings.TrimSpace(in.Notes)
	if in.ResponsibleUserID != nil {
		if *in.ResponsibleUserID == 0 {
			liq.ResponsibleUserID = nil
		} else {
			liq.ResponsibleUserID = in.ResponsibleUserID
		}
	}
	if in.ApproverUserID != nil {
		if *in.ApproverUserID == 0 {
			liq.ApproverUserID = nil
		} else {
			liq.ApproverUserID = in.ApproverUserID
		}
	}
	if err := database.DB.Save(liq).Error; err != nil {
		return nil, err
	}
	return liq, nil
}

func (s *SupervisorService) ApproveLiquidation(controlID uint, approverID uint) (*models.SupervisorTaxLiquidation, error) {
	liq, err := s.GetLiquidationByControl(controlID)
	if err != nil {
		return nil, err
	}
	liq.ValidationStatus = models.SupervisorLiqAprobada
	liq.ApproverUserID = &approverID
	if err := database.DB.Save(liq).Error; err != nil {
		return nil, err
	}
	return liq, nil
}

func (s *SupervisorService) ObserveLiquidation(controlID uint, approverID uint, notes string) (*models.SupervisorTaxLiquidation, error) {
	liq, err := s.GetLiquidationByControl(controlID)
	if err != nil {
		return nil, err
	}
	liq.ValidationStatus = models.SupervisorLiqObservada
	liq.ApproverUserID = &approverID
	if notes != "" {
		liq.Notes = strings.TrimSpace(notes)
	}
	if err := database.DB.Save(liq).Error; err != nil {
		return nil, err
	}
	_ = database.DB.Model(&models.SupervisorMonthlyControl{}).
		Where("id = ?", controlID).
		Update("general_status", models.SupervisorControlObservado).Error
	if strings.TrimSpace(notes) != "" {
		_, _ = s.CreateObservation(controlID, 0, approverID, notes)
	}
	return liq, nil
}

// EnsureMonthlyPeriodOpen crea el período del mes si no existe (automatización).
func (s *SupervisorService) EnsureMonthlyPeriodOpen(periodYM string) (*models.SupervisorPeriod, error) {
	periodYM = strings.TrimSpace(periodYM)
	if !validPeriodYM(periodYM) {
		return nil, errors.New("período inválido")
	}
	var p models.SupervisorPeriod
	err := database.DB.Where("period_ym = ?", periodYM).First(&p).Error
	if err == nil {
		return &p, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.CreatePeriod(periodYM, "Período abierto automáticamente")
	}
	return nil, err
}

// RunMonthlyAutomations asegura período abierto, controles faltantes, vencidos y notificaciones.
func (s *SupervisorService) RunMonthlyAutomations(periodYM string) error {
	if !validPeriodYM(periodYM) {
		return nil
	}
	p, err := s.EnsureMonthlyPeriodOpen(periodYM)
	if err != nil {
		return err
	}
	if p.Status == models.SupervisorPeriodOpen {
		if _, err := s.BootstrapControlsForPeriod(periodYM, nil); err != nil {
			return err
		}
	}
	_, _ = s.SyncOverdueControls(periodYM, nil)
	return s.RunAutomations(periodYM)
}

func notifyUserIDForControl(ctrl *models.SupervisorMonthlyControl) uint {
	if ctrl == nil {
		return 0
	}
	if ctrl.SupervisorUserID != nil && *ctrl.SupervisorUserID > 0 {
		return *ctrl.SupervisorUserID
	}
	if ctrl.ResponsibleUserID != nil && *ctrl.ResponsibleUserID > 0 {
		return *ctrl.ResponsibleUserID
	}
	return 0
}

// ---- Reports ----

type SupervisorReportRow struct {
	CompanyName   string  `json:"company_name"`
	CompanyRUC    string  `json:"company_ruc"`
	PeriodYM      string  `json:"period_ym"`
	GeneralStatus string  `json:"general_status"`
	RiskLevel     string  `json:"risk_level"`
	CompliancePct float64 `json:"compliance_pct"`
	TotalPagar    float64 `json:"total_pagar"`
	ControlID     uint    `json:"control_id,omitempty"`
}

type SupervisorReportListParams struct {
	PeriodYM          string
	Q                 string
	AllowedCompanyIDs []uint
	Page              int
	PerPage           int
}

func (s *SupervisorService) reportMonthlyQuery(p SupervisorReportListParams) *gorm.DB {
	declAvgSQL := `(SELECT COALESCE(AVG(sd.progress_pct), 0) FROM supervisor_declarations sd WHERE sd.monthly_control_id = supervisor_monthly_controls.id AND sd.deleted_at IS NULL)`
	q := database.DB.Table("supervisor_monthly_controls").
		Select(`companies.business_name AS company_name, companies.ruc AS company_ruc,
			supervisor_monthly_controls.period_ym, supervisor_monthly_controls.general_status,
			supervisor_monthly_controls.risk_level,
			supervisor_monthly_controls.id AS control_id,
			`+declAvgSQL+` AS compliance_pct,
			COALESCE(supervisor_tax_liquidations.total_pagar, 0) AS total_pagar`).
		Joins("JOIN companies ON companies.id = supervisor_monthly_controls.company_id").
		Joins("LEFT JOIN supervisor_tax_liquidations ON supervisor_tax_liquidations.monthly_control_id = supervisor_monthly_controls.id").
		Where("supervisor_monthly_controls.period_ym = ?", p.PeriodYM).
		Where(companyStudioVisibleSQL("companies"))
	q = s.applyCompanyScope(q, p.AllowedCompanyIDs)
	if strings.TrimSpace(p.Q) != "" {
		like := "%" + strings.TrimSpace(p.Q) + "%"
		q = q.Where("companies.business_name LIKE ? OR companies.ruc LIKE ?", like, like)
	}
	return q
}

func (s *SupervisorService) ReportMonthly(p SupervisorReportListParams) ([]SupervisorReportRow, int64, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, 0, errors.New("período inválido (YYYY-MM)")
	}
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PerPage <= 0 {
		p.PerPage = 20
	}
	if p.PerPage > 500 {
		p.PerPage = 500
	}
	base := s.reportMonthlyQuery(p)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []SupervisorReportRow
	err := base.Order("companies.business_name ASC").
		Limit(p.PerPage).Offset((p.Page - 1) * p.PerPage).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	applyComplianceToReportRows(rows)
	return rows, total, nil
}

func applyComplianceToReportRows(rows []SupervisorReportRow) {
	for i := range rows {
		if rows[i].CompliancePct <= 0 {
			rows[i].CompliancePct = compliancePctFromControlStatus(rows[i].GeneralStatus)
		} else {
			rows[i].CompliancePct = math.Round(rows[i].CompliancePct*10) / 10
		}
	}
}

func compliancePctFromControlStatus(st string) float64 {
	switch st {
	case models.SupervisorControlAlDia, models.SupervisorControlCerrado:
		return 100
	case models.SupervisorControlPendiente:
		return 55
	case models.SupervisorControlObservado:
		return 35
	case models.SupervisorControlVencido:
		return 15
	default:
		return 0
	}
}

func (s *SupervisorService) ReportList(kind string, p SupervisorReportListParams) ([]SupervisorReportRow, int64, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, 0, errors.New("período inválido (YYYY-MM)")
	}
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PerPage <= 0 {
		p.PerPage = 20
	}
	if p.PerPage > 500 {
		p.PerPage = 500
	}
	base := s.reportMonthlyQuery(p)
	switch kind {
	case "monthly", "":
	case "overdue":
		base = base.Where("supervisor_monthly_controls.general_status = ?", models.SupervisorControlVencido)
	case "pending_declarations":
		base = base.Where(`EXISTS (
			SELECT 1 FROM supervisor_declarations sd
			WHERE sd.monthly_control_id = supervisor_monthly_controls.id
			AND sd.deleted_at IS NULL
			AND sd.status IN ?)`, []string{
			models.SupervisorDeclPendiente, models.SupervisorDeclEnElaboracion, models.SupervisorDeclEnRevision,
		})
	default:
		return nil, 0, errors.New("tipo de reporte inválido")
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []SupervisorReportRow
	err := base.Order("companies.business_name ASC").Limit(p.PerPage).Offset((p.Page - 1) * p.PerPage).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	applyComplianceToReportRows(rows)
	return rows, total, nil
}

// complianceRankingBy agrupa el cumplimiento de controles mensuales por la columna indicada
// (siempre una constante interna — "responsible_user_id" o "supervisor_user_id", nunca algo
// derivado de un request, así que no hay riesgo de inyección al concatenarla). Acepta los mismos
// filtros que el resto del dashboard (empresa, estado general, riesgo, responsable, supervisor).
func (s *SupervisorService) complianceRankingBy(p SupervisorDashboardParams, groupCol string) ([]SupervisorProductivityRow, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, errors.New("período inválido")
	}
	type agg struct {
		UserID uint
		Total  int64
		AlDia  int64
	}
	var raw []agg
	q := database.DB.Table("supervisor_monthly_controls").
		Select(groupCol+` AS user_id, COUNT(*) AS total,
			SUM(CASE WHEN general_status = ? THEN 1 ELSE 0 END) AS al_dia`, models.SupervisorControlAlDia).
		Where("period_ym = ? AND "+groupCol+" IS NOT NULL", p.PeriodYM)
	if p.CompanyID > 0 {
		q = q.Where("company_id = ?", p.CompanyID)
	}
	if p.GeneralStatus != "" {
		q = q.Where("general_status = ?", p.GeneralStatus)
	}
	if p.RiskLevel != "" {
		q = q.Where("risk_level = ?", p.RiskLevel)
	}
	if p.ResponsibleUserID > 0 {
		q = q.Where("responsible_user_id = ?", p.ResponsibleUserID)
	}
	if p.SupervisorUserID > 0 {
		q = q.Where("supervisor_user_id = ?", p.SupervisorUserID)
	}
	q = s.applyCompanyScope(q, p.AllowedCompanyIDs)
	if err := q.Group(groupCol).Scan(&raw).Error; err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return []SupervisorProductivityRow{}, nil
	}

	// Resuelve todos los nombres de una sola consulta en vez de una por fila (N+1).
	userIDs := make([]uint, 0, len(raw))
	for _, r := range raw {
		userIDs = append(userIDs, r.UserID)
	}
	var users []models.User
	_ = database.DB.Select("id", "name", "username").Where("id IN ?", userIDs).Find(&users).Error
	nameByID := make(map[uint]string, len(users))
	for _, u := range users {
		name := u.Name
		if name == "" {
			name = u.Username
		}
		nameByID[u.ID] = name
	}

	out := make([]SupervisorProductivityRow, 0, len(raw))
	for _, r := range raw {
		pct := float64(0)
		if r.Total > 0 {
			pct = math.Round((float64(r.AlDia)/float64(r.Total))*1000) / 10
		}
		out = append(out, SupervisorProductivityRow{
			UserID: r.UserID, UserName: nameByID[r.UserID], Total: r.Total, AlDia: r.AlDia, CompliancePct: pct,
		})
	}
	return out, nil
}

// ReportProductivity cumplimiento por RESPONSABLE (el contador/asistente que prepara la
// información de cada control) — la usa /supervisors/reports ("Cumplimiento por analista
// responsable en el período").
func (s *SupervisorService) ReportProductivity(p SupervisorDashboardParams) ([]SupervisorProductivityRow, error) {
	return s.complianceRankingBy(p, "responsible_user_id")
}

// SupervisorComplianceRanking cumplimiento EN VIVO por SUPERVISOR (§5.9 — ya no general_status vía
// complianceRankingBy; ReportProductivity, por responsable, no cambió, sigue usando ese criterio
// viejo, fuera del alcance de §5.9.5). Alimenta el widget "Productividad" del dashboard del
// supervisor: como el resto de la pantalla ya está acotado a las empresas del supervisor que la
// está viendo, acá ve su PROPIO avance (un supervisor con alcance de estudio sin restricción, en
// cambio, ve una fila por cada supervisor — útil para comparar entre ellos).
//
// Reutiliza MonthlyComplianceSummary una vez por supervisor encontrado en el período (en vez de
// duplicar su SQL agrupado por supervisor_user_id) — el costo total de trabajo por empresa es el
// mismo (cada empresa pertenece a un solo supervisor), solo cambia en cuántas llamadas se reparte.
func (s *SupervisorService) SupervisorComplianceRanking(p SupervisorDashboardParams) ([]SupervisorProductivityRow, error) {
	if !validPeriodYM(p.PeriodYM) {
		return nil, errors.New("período inválido")
	}

	var supervisorIDs []uint
	if err := s.dashboardControlsQuery(p).
		Where("supervisor_user_id IS NOT NULL").
		Distinct().
		Pluck("supervisor_user_id", &supervisorIDs).Error; err != nil {
		return nil, err
	}
	if len(supervisorIDs) == 0 {
		return []SupervisorProductivityRow{}, nil
	}

	var users []models.User
	_ = database.DB.Select("id", "name", "username").Where("id IN ?", supervisorIDs).Find(&users).Error
	nameByID := make(map[uint]string, len(users))
	for _, u := range users {
		name := u.Name
		if name == "" {
			name = u.Username
		}
		nameByID[u.ID] = name
	}

	out := make([]SupervisorProductivityRow, 0, len(supervisorIDs))
	for _, uid := range supervisorIDs {
		scoped := p
		scoped.SupervisorUserID = uid
		cs, err := s.MonthlyComplianceSummary(scoped)
		if err != nil {
			return nil, err
		}
		// Total/AlDia se reusan con el nuevo significado en vivo (on_time+late+missing / on_time) —
		// mismo shape de SupervisorProductivityRow que ya consume el frontend, para no duplicar el tipo.
		out = append(out, SupervisorProductivityRow{
			UserID: uid, UserName: nameByID[uid],
			Total: cs.OnTime + cs.Late + cs.Missing, AlDia: cs.OnTime,
			CompliancePct: cs.CompliancePct,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserName < out[j].UserName })
	return out, nil
}

func (s *SupervisorService) ReportObservationsHistory(p SupervisorReportListParams) ([]SupervisorObservationReportRow, int64, error) {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PerPage <= 0 {
		p.PerPage = 20
	}
	q := database.DB.Table("supervisor_observations").
		Select(`supervisor_observations.id, supervisor_observations.body, supervisor_observations.created_at,
			supervisor_observations.monthly_control_id,
			companies.business_name AS company_name, companies.ruc AS company_ruc,
			supervisor_monthly_controls.period_ym,
			COALESCE(users.name, users.username) AS author_name`).
		Joins("LEFT JOIN supervisor_monthly_controls ON supervisor_monthly_controls.id = supervisor_observations.monthly_control_id").
		Joins("LEFT JOIN companies ON companies.id = supervisor_monthly_controls.company_id").
		Joins("LEFT JOIN users ON users.id = supervisor_observations.user_id").
		Where("supervisor_monthly_controls.period_ym = ?", p.PeriodYM).
		Where(companyStudioVisibleSQL("companies"))
	if strings.TrimSpace(p.Q) != "" {
		like := "%" + strings.TrimSpace(p.Q) + "%"
		q = q.Where("companies.business_name LIKE ? OR companies.ruc LIKE ? OR supervisor_observations.body LIKE ?", like, like, like)
	}
	q = s.applyCompanyScope(q, p.AllowedCompanyIDs)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []SupervisorObservationReportRow
	err := q.Order("supervisor_observations.id DESC").Limit(p.PerPage).Offset((p.Page - 1) * p.PerPage).Scan(&rows).Error
	return rows, total, err
}

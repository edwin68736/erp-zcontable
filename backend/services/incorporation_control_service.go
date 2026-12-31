package services

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Control de Constitución de empresas (fase 5): pausas del cliente, umbrales de alerta, tablero, productividad y resultados.
// Reemplaza RESUMEN PRODUCTIVIDAD y E.RESULTADOS del Excel con consultas en vez de fórmulas con rangos escritos a mano.

// ─────────────────────────────── Umbrales (D16) ───────────────────────────────

const (
	incSetTarget       = "target_days"   // plazo total esperado (verde ≤, rojo >)
	incSetDormantWarn  = "dormant_warn"  // sin movimiento: amarillo
	incSetDormantAlert = "dormant_alert" // sin movimiento: rojo
	incSetAbandonAsk   = "abandon_ask"   // «¿abandonar?»
)

// IncorporationThresholds umbrales en días. Valores iniciales de la decisión D16.
type IncorporationThresholds struct {
	TargetDays   int `json:"target_days"`
	DormantWarn  int `json:"dormant_warn"`
	DormantAlert int `json:"dormant_alert"`
	AbandonAsk   int `json:"abandon_ask"`
}

func incDefaultThresholds() IncorporationThresholds {
	return IncorporationThresholds{TargetDays: 30, DormantWarn: 7, DormantAlert: 14, AbandonAsk: 60}
}

func loadThresholds(db *gorm.DB) IncorporationThresholds {
	t := incDefaultThresholds()
	var rows []models.IncorporationSetting
	db.Find(&rows)
	for _, r := range rows {
		switch r.Key {
		case incSetTarget:
			t.TargetDays = r.Value
		case incSetDormantWarn:
			t.DormantWarn = r.Value
		case incSetDormantAlert:
			t.DormantAlert = r.Value
		case incSetAbandonAsk:
			t.AbandonAsk = r.Value
		}
	}
	return t
}

func (s *IncorporationService) Thresholds() IncorporationThresholds {
	return loadThresholds(database.DB)
}

// SaveThresholds guarda los cuatro umbrales. Deben ser días enteros razonables y ordenados (aviso < alerta < abandonar).
func (s *IncorporationService) SaveThresholds(in IncorporationThresholds, userID uint) (IncorporationThresholds, error) {
	for _, v := range []int{in.TargetDays, in.DormantWarn, in.DormantAlert, in.AbandonAsk} {
		if v < 1 || v > 365 {
			return IncorporationThresholds{}, errors.New("Cada umbral debe estar entre 1 y 365 días")
		}
	}
	if in.DormantWarn >= in.DormantAlert {
		return IncorporationThresholds{}, errors.New("El aviso por inactividad debe ser menor que la alerta")
	}
	if in.AbandonAsk <= in.TargetDays {
		return IncorporationThresholds{}, errors.New("Los días para preguntar «¿abandonar?» deben superar el plazo total")
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		for k, v := range map[string]int{incSetTarget: in.TargetDays, incSetDormantWarn: in.DormantWarn, incSetDormantAlert: in.DormantAlert, incSetAbandonAsk: in.AbandonAsk} {
			row := models.IncorporationSetting{Key: k, Value: v, UpdatedBy: &userID, UpdatedAt: time.Now()}
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return IncorporationThresholds{}, err
	}
	return in, nil
}

// ─────────────────────────────── Pausas del cliente (D15) ───────────────────────────────

var incPauseReasons = []IncorporationCatalogItem{
	{Key: "falta_dni", Label: "Falta el DNI o un documento"},
	{Key: "falta_objeto", Label: "Falta el objeto social"},
	{Key: "falta_formulario", Label: "Falta un formulario o datos"},
	{Key: "falta_bienes", Label: "Faltan los bienes del aporte"},
	{Key: "falta_pago", Label: "Falta el pago del cliente"},
	{Key: "otro", Label: "Otro (explique)"},
}

func (s *IncorporationService) PauseReasons() []IncorporationCatalogItem { return incPauseReasons }

type IncorporationPauseDTO struct {
	ID        uint   `json:"id"`
	Reason    string `json:"reason"`
	Label     string `json:"label"`
	Note      string `json:"note"`
	StartedAt string `json:"started_at"`
	EndedAt   string `json:"ended_at"`
	Days      int    `json:"days"`
	Open      bool   `json:"open"`
	UserName  string `json:"user_name"`
}

type IncorporationPauseInput struct {
	Reason string `json:"reason"`
	Note   string `json:"note"`
}

// StartPause pone el expediente «esperando al cliente». Solo expedientes en curso y de a una pausa.
func (s *IncorporationService) StartPause(id uint, in IncorporationPauseInput, userID uint) (*IncorporationFileDTO, error) {
	note, err := incTrim(in.Note, 255, "La nota")
	if err != nil {
		return nil, err
	}
	if !catalogHas(incPauseReasons, in.Reason) {
		return nil, errors.New("Elija qué se está esperando del cliente")
	}
	if in.Reason == "otro" && note == "" {
		return nil, errors.New("Explique qué se espera del cliente")
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		f, err := lockOpenFile(tx, id, true)
		if err != nil {
			return err
		}
		if f.Status != models.IncorporationStatusEnCurso {
			return errors.New("Solo un expediente en curso puede esperar al cliente")
		}
		var open int64
		tx.Model(&models.IncorporationPause{}).Where("file_id = ? AND ended_at IS NULL", id).Count(&open)
		if open > 0 {
			return errors.New("El expediente ya está esperando al cliente")
		}
		if err := tx.Create(&models.IncorporationPause{FileID: id, Reason: in.Reason, Note: note, StartedAt: time.Now(), StartedBy: &userID}).Error; err != nil {
			return err
		}
		detail := catalogLabel(incPauseReasons, in.Reason)
		if note != "" {
			detail += ": " + note
		}
		return incAudit(tx, id, userID, "pause", "", detail)
	})
	if err != nil {
		return nil, err
	}
	return s.dtoByID(id)
}

// EndPause reanuda el expediente: desde ahora vuelven a correr los días del estudio.
func (s *IncorporationService) EndPause(id uint, userID uint) (*IncorporationFileDTO, error) {
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockOpenFile(tx, id, false); err != nil {
			return err
		}
		var p models.IncorporationPause
		if err := tx.Where("file_id = ? AND ended_at IS NULL", id).First(&p).Error; err != nil {
			return errors.New("El expediente no está esperando al cliente")
		}
		now := time.Now()
		p.EndedAt, p.EndedBy = &now, &userID
		if err := tx.Save(&p).Error; err != nil {
			return err
		}
		return incAudit(tx, id, userID, "pause_end", catalogLabel(incPauseReasons, p.Reason), fmt.Sprintf("%d días", pauseDays(p, now)))
	})
	if err != nil {
		return nil, err
	}
	return s.dtoByID(id)
}

// FilePauses historial de pausas del expediente, de la más reciente a la más antigua.
func (s *IncorporationService) FilePauses(id uint) ([]IncorporationPauseDTO, error) {
	var ps []models.IncorporationPause
	if err := database.DB.Where("file_id = ?", id).Order("id DESC").Find(&ps).Error; err != nil {
		return nil, err
	}
	ids := map[uint]bool{}
	for _, p := range ps {
		if p.StartedBy != nil {
			ids[*p.StartedBy] = true
		}
	}
	names := userNames(database.DB, ids)
	now := time.Now()
	out := make([]IncorporationPauseDTO, 0, len(ps))
	for _, p := range ps {
		d := IncorporationPauseDTO{ID: p.ID, Reason: p.Reason, Label: catalogLabel(incPauseReasons, p.Reason), Note: p.Note,
			StartedAt: p.StartedAt.In(incLimaLoc).Format(incDateLayout), Days: pauseDays(p, now), Open: p.EndedAt == nil}
		if p.EndedAt != nil {
			d.EndedAt = p.EndedAt.In(incLimaLoc).Format(incDateLayout)
		}
		if p.StartedBy != nil {
			d.UserName = names[*p.StartedBy]
		}
		out = append(out, d)
	}
	return out, nil
}

// pauseDays días calendario de una pausa (hasta hoy si sigue abierta).
func pauseDays(p models.IncorporationPause, now time.Time) int {
	end := now
	if p.EndedAt != nil {
		end = *p.EndedAt
	}
	return daysBetween(dateOnly(p.StartedAt.In(incLimaLoc)), dateOnly(end.In(incLimaLoc)))
}

// ─────────────────────────────── Estado de control de cada expediente ───────────────────────────────

// IncorporationControlDTO lo que el tablero y la grilla necesitan saber de los plazos de un expediente.
type IncorporationControlDTO struct {
	PausedDays  int    `json:"paused_days"`  // días que esperó al cliente (total)
	NetDays     int    `json:"net_days"`     // días abierto sin contar las pausas
	PausedNow   string `json:"paused_now"`   // motivo de la pausa abierta ("" = no pausado)
	PausedSince string `json:"paused_since"` // desde cuándo
	IdleDays    int    `json:"idle_days"`    // días sin movimiento (solo en curso y sin pausa)
	Late        bool   `json:"late"`         // pasó el plazo total esperado
	Dormant     string `json:"dormant"`      // "" | amarillo | rojo
	AskAbandon  bool   `json:"ask_abandon"`  // lleva tanto tiempo abierto que conviene decidir
}

// controlFor calcula el control de varios expedientes con tres consultas (pausas, último movimiento y umbrales).
func controlFor(db *gorm.DB, files []models.IncorporationFile, th IncorporationThresholds, daysOpen map[uint]int) map[uint]IncorporationControlDTO {
	out := make(map[uint]IncorporationControlDTO, len(files))
	if len(files) == 0 {
		return out
	}
	ids := make([]uint, 0, len(files))
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	var pauses []models.IncorporationPause
	db.Where("file_id IN ?", ids).Find(&pauses)
	byFile := map[uint][]models.IncorporationPause{}
	for _, p := range pauses {
		byFile[p.FileID] = append(byFile[p.FileID], p)
	}
	lastMove := map[uint]time.Time{}
	var audits []models.IncorporationAudit
	db.Select("file_id, created_at").Where("file_id IN ?", ids).Order("created_at DESC").Find(&audits)
	for _, a := range audits {
		if _, ok := lastMove[a.FileID]; !ok {
			lastMove[a.FileID] = a.CreatedAt
		}
	}
	now := time.Now()
	today := todayLima()
	for _, f := range files {
		c := IncorporationControlDTO{}
		for _, p := range byFile[f.ID] {
			end := now
			if p.EndedAt != nil {
				end = *p.EndedAt
			}
			// Una pausa no cuenta más allá del cierre del expediente.
			if f.FinishedAt != nil && end.After(*f.FinishedAt) {
				end = f.FinishedAt.Add(24 * time.Hour)
			}
			if f.StatusAt != nil && f.Status != models.IncorporationStatusEnCurso && end.After(*f.StatusAt) {
				end = *f.StatusAt
			}
			if end.After(p.StartedAt) {
				c.PausedDays += daysBetween(dateOnly(p.StartedAt.In(incLimaLoc)), dateOnly(end.In(incLimaLoc)))
			}
			if p.EndedAt == nil {
				c.PausedNow = catalogLabel(incPauseReasons, p.Reason)
				c.PausedSince = p.StartedAt.In(incLimaLoc).Format(incDateLayout)
			}
		}
		open := daysOpen[f.ID]
		c.NetDays = open - c.PausedDays
		if c.NetDays < 0 {
			c.NetDays = 0
		}
		if f.Status == models.IncorporationStatusEnCurso {
			c.Late = c.NetDays > th.TargetDays
			c.AskAbandon = open >= th.AbandonAsk
			if c.PausedNow == "" {
				moved := f.UpdatedAt
				if t, ok := lastMove[f.ID]; ok && t.After(moved) {
					moved = t
				}
				c.IdleDays = daysBetween(dateOnly(moved.In(incLimaLoc)), today)
				switch {
				case c.IdleDays >= th.DormantAlert:
					c.Dormant = "rojo"
				case c.IdleDays >= th.DormantWarn:
					c.Dormant = "amarillo"
				}
			}
		}
		out[f.ID] = c
	}
	return out
}

// ─────────────────────────────── Tablero ───────────────────────────────

type IncorporationDashboard struct {
	Thresholds    IncorporationThresholds   `json:"thresholds"`
	InProgress    int                       `json:"in_progress"`
	Late          int                       `json:"late"`
	Dormant       int                       `json:"dormant"`
	AskAbandon    int                       `json:"ask_abandon"`
	Paused        int                       `json:"paused"`
	ToConvert     int64                     `json:"to_convert"` // terminados cuya empresa aún no es cliente del estudio
	NoCompany     int64                     `json:"no_company"` // terminados con RUC y sin empresa enlazada
	ByPlan        []IncorporationPlanCount  `json:"by_plan"`
	ByStage       []IncorporationStageCount `json:"by_stage"`               // en curso por etapa actual (solo con un plan elegido)
	Commercial    []IncorporationStageCount `json:"commercial"`             // terminados según el contrato contable (Plan Socio)
	IncomeMonth   *float64                  `json:"income_month,omitempty"` // cobrado menos devuelto en el mes (solo con permiso de finanzas)
	FinishedMonth int                       `json:"finished_month"`
}

type IncorporationStageCount struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type IncorporationPlanCount struct {
	PlanCode   string `json:"plan_code"`
	PlanName   string `json:"plan_name"`
	InProgress int    `json:"in_progress"`
	Late       int    `json:"late"`
}

func (s *IncorporationService) loadInProgress(planCode string, responsibleID uint) ([]models.IncorporationFile, error) {
	q := database.DB.Where("status = ?", models.IncorporationStatusEnCurso)
	if planCode != "" {
		p, err := s.planByCode(planCode)
		if err != nil {
			return nil, err
		}
		q = q.Where("plan_id = ?", p.ID)
	}
	if responsibleID > 0 {
		q = q.Where("responsible_id = ?", responsibleID)
	}
	var files []models.IncorporationFile
	return files, q.Order("opened_at ASC, id ASC").Find(&files).Error
}

func (s *IncorporationService) Dashboard(planCode string, withMoney bool) (*IncorporationDashboard, error) {
	th := s.Thresholds()
	files, err := s.loadInProgress(planCode, 0)
	if err != nil {
		return nil, err
	}
	today := todayLima()
	open := map[uint]int{}
	for _, f := range files {
		open[f.ID] = daysBetween(f.OpenedAt, today)
	}
	ctl := controlFor(database.DB, files, th, open)
	d := &IncorporationDashboard{Thresholds: th, InProgress: len(files), ByPlan: []IncorporationPlanCount{}}
	var plans []models.IncorporationPlan
	database.DB.Order("sort ASC, id ASC").Find(&plans)
	idx := map[uint]int{}
	for _, p := range plans {
		if p.Active {
			idx[p.ID] = len(d.ByPlan)
			d.ByPlan = append(d.ByPlan, IncorporationPlanCount{PlanCode: p.Code, PlanName: p.Name})
		}
	}
	for _, f := range files {
		c := ctl[f.ID]
		i, ok := idx[f.PlanID]
		if ok {
			d.ByPlan[i].InProgress++
		}
		if c.Late {
			d.Late++
			if ok {
				d.ByPlan[i].Late++
			}
		}
		if c.Dormant != "" {
			d.Dormant++
		}
		if c.AskAbandon {
			d.AskAbandon++
		}
		if c.PausedNow != "" {
			d.Paused++
		}
	}
	d.ByStage, d.Commercial = s.stageBoard(planCode, files), []IncorporationStageCount{}
	if planCode != "" {
		d.Commercial = s.commercialResult(planCode)
	}
	var fin int64
	database.DB.Model(&models.IncorporationFile{}).Where("status = ? AND finished_at >= ?", models.IncorporationStatusTerminado, incMonthStart(today)).Count(&fin)
	d.FinishedMonth = int(fin)
	d.ToConvert = s.countFinishedWithCompany(planCode, "externo")
	d.NoCompany = s.countFinishedNoCompany(planCode)
	if withMoney {
		var paid, refunded float64
		start := incMonthStart(today)
		database.DB.Table("incorporation_payments").Select("COALESCE(SUM(amount),0)").Where("voided_at IS NULL AND paid_at >= ?", start).Scan(&paid)
		database.DB.Table("incorporation_refunds").Select("COALESCE(SUM(amount),0)").Where("status = ? AND decided_at >= ?", models.IncorporationRefundAprobada, start).Scan(&refunded)
		v := round2(paid - refunded)
		d.IncomeMonth = &v
	}
	return d, nil
}

// stageBoard expedientes en curso de un plan agrupados por su etapa actual: la primera etapa de estado (con opción «OK») que aún no está en OK.
// Sin plan elegido devuelve vacío: cada plan tiene un recorrido distinto.
func (s *IncorporationService) stageBoard(planCode string, files []models.IncorporationFile) []IncorporationStageCount {
	out := []IncorporationStageCount{}
	if planCode == "" || len(files) == 0 {
		return out
	}
	plan, err := s.planByCode(planCode)
	if err != nil {
		return out
	}
	var defs []models.IncorporationStageDef
	database.DB.Where("plan_id = ? AND active = ? AND kind = ?", plan.ID, true, models.StageKindStatus).Order("sort ASC, id ASC").Find(&defs)
	ordered := []models.IncorporationStageDef{}
	for _, d := range defs {
		for _, o := range d.Options {
			if o == "OK" {
				ordered = append(ordered, d)
				break
			}
		}
	}
	if len(ordered) == 0 {
		return out
	}
	ids := make([]uint, 0, len(files))
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	var rows []models.IncorporationFileStage
	database.DB.Where("file_id IN ?", ids).Find(&rows)
	val := map[uint]map[uint]string{}
	for _, r := range rows {
		if val[r.FileID] == nil {
			val[r.FileID] = map[uint]string{}
		}
		val[r.FileID][r.StageDefID] = r.Value
	}
	counts := make([]int, len(ordered))
	finish := 0
	for _, f := range files {
		placed := false
		for i, d := range ordered {
			if val[f.ID][d.ID] != "OK" {
				counts[i]++
				placed = true
				break
			}
		}
		if !placed {
			finish++
		}
	}
	for i, d := range ordered {
		out = append(out, IncorporationStageCount{Key: d.Key, Name: d.Name, Count: counts[i]})
	}
	if finish > 0 {
		out = append(out, IncorporationStageCount{Key: "listos", Name: "Solo falta cerrar", Count: finish})
	}
	return out
}

// commercialResult resultado comercial del Plan Socio: expedientes terminados según su contrato contable (firmó, pendiente, desistió, cambió de plan).
func (s *IncorporationService) commercialResult(planCode string) []IncorporationStageCount {
	out := []IncorporationStageCount{}
	plan, err := s.planByCode(planCode)
	if err != nil {
		return out
	}
	var def models.IncorporationStageDef
	if err := database.DB.Where(&models.IncorporationStageDef{PlanID: plan.ID, Key: "contrato_contable"}).First(&def).Error; err != nil {
		return out
	}
	var rows []struct {
		Value string
		N     int
	}
	database.DB.Table("incorporation_files AS f").
		Joins("LEFT JOIN incorporation_file_stages st ON st.file_id = f.id AND st.stage_def_id = ?", def.ID).
		Where("f.plan_id = ? AND f.status = ? AND f.deleted_at IS NULL", plan.ID, models.IncorporationStatusTerminado).
		Select("COALESCE(st.value, '') AS value, COUNT(*) AS n").Group("COALESCE(st.value, '')").Scan(&rows)
	byVal := map[string]int{}
	for _, r := range rows {
		byVal[r.Value] = r.N
	}
	for _, o := range append([]string{""}, def.Options...) {
		if n := byVal[o]; n > 0 {
			name := o
			if o == "" {
				name = "Sin dato"
			}
			out = append(out, IncorporationStageCount{Key: o, Name: name, Count: n})
		}
	}
	return out
}

func incMonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.Local)
}

func (s *IncorporationService) finishedQuery(planCode string) *gorm.DB {
	q := database.DB.Model(&models.IncorporationFile{}).Where("incorporation_files.status = ?", models.IncorporationStatusTerminado)
	if planCode != "" {
		if p, err := s.planByCode(planCode); err == nil {
			q = q.Where("incorporation_files.plan_id = ?", p.ID)
		}
	}
	return q
}

func (s *IncorporationService) countFinishedWithCompany(planCode, clientType string) int64 {
	var n int64
	s.finishedQuery(planCode).Joins("JOIN companies ON companies.id = incorporation_files.company_id").
		Where(companyVisibleSQL("companies")).Where("companies.client_type = ?", clientType).Count(&n)
	return n
}

func (s *IncorporationService) countFinishedNoCompany(planCode string) int64 {
	var n int64
	s.finishedQuery(planCode).Where("incorporation_files.company_id IS NULL AND incorporation_files.ruc <> ''").Count(&n)
	return n
}

// ─────────────────────────────── Lista de atención ───────────────────────────────

type IncorporationControlParams struct {
	Kind          string // atrasados | inactivos | abandonar | pausados | por_convertir | sin_empresa
	PlanCode      string
	ResponsibleID uint
	Page          int
	PerPage       int
}

type IncorporationControlRow struct {
	IncorporationFileDTO
	Control IncorporationControlDTO `json:"control"`
}

type IncorporationControlResult struct {
	Rows       []IncorporationControlRow `json:"data"`
	Total      int64                     `json:"total"`
	Page       int                       `json:"page"`
	PerPage    int                       `json:"per_page"`
	TotalPages int                       `json:"total_pages"`
}

func incPaging(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 200 {
		perPage = 25
	}
	return page, perPage
}

// ControlList expedientes que piden atención, paginados en el servidor. Los de plazo (atrasados, inactivos, a decidir, pausados)
// se calculan sobre los expedientes en curso —que son pocos—; los de conversión salen de una consulta directa.
func (s *IncorporationService) ControlList(p IncorporationControlParams) (*IncorporationControlResult, error) {
	page, perPage := incPaging(p.Page, p.PerPage)
	th := s.Thresholds()
	var files []models.IncorporationFile
	var total int64
	switch p.Kind {
	case "por_convertir", "sin_empresa":
		q := s.finishedQuery(p.PlanCode)
		if p.ResponsibleID > 0 {
			q = q.Where("incorporation_files.responsible_id = ?", p.ResponsibleID)
		}
		if p.Kind == "por_convertir" {
			q = q.Joins("JOIN companies ON companies.id = incorporation_files.company_id").Where(companyVisibleSQL("companies")).Where("companies.client_type = ?", "externo")
		} else {
			q = q.Where("incorporation_files.company_id IS NULL AND incorporation_files.ruc <> ''")
		}
		if err := q.Count(&total).Error; err != nil {
			return nil, err
		}
		if err := q.Order("incorporation_files.finished_at DESC, incorporation_files.id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&files).Error; err != nil {
			return nil, err
		}
	case "atrasados", "inactivos", "abandonar", "pausados":
		all, err := s.loadInProgress(p.PlanCode, p.ResponsibleID)
		if err != nil {
			return nil, err
		}
		today := todayLima()
		open := map[uint]int{}
		for _, f := range all {
			open[f.ID] = daysBetween(f.OpenedAt, today)
		}
		ctl := controlFor(database.DB, all, th, open)
		keep := all[:0:0]
		for _, f := range all {
			c := ctl[f.ID]
			ok := false
			switch p.Kind {
			case "atrasados":
				ok = c.Late
			case "inactivos":
				ok = c.Dormant != ""
			case "abandonar":
				ok = c.AskAbandon
			case "pausados":
				ok = c.PausedNow != ""
			}
			if ok {
				keep = append(keep, f)
			}
		}
		sort.SliceStable(keep, func(i, j int) bool { return open[keep[i].ID] > open[keep[j].ID] })
		total = int64(len(keep))
		from, to := (page-1)*perPage, page*perPage
		if from > len(keep) {
			from = len(keep)
		}
		if to > len(keep) {
			to = len(keep)
		}
		files = keep[from:to]
	default:
		return nil, errors.New("Lista no válida")
	}
	dtos, err := s.buildFileDTOs(files)
	if err != nil {
		return nil, err
	}
	open := map[uint]int{}
	for _, d := range dtos {
		open[d.ID] = d.DaysOpen
	}
	ctl := controlFor(database.DB, files, th, open)
	rows := make([]IncorporationControlRow, 0, len(dtos))
	for _, d := range dtos {
		rows = append(rows, IncorporationControlRow{IncorporationFileDTO: d, Control: ctl[d.ID]})
	}
	pages := int((total + int64(perPage) - 1) / int64(perPage))
	if pages < 1 {
		pages = 1
	}
	return &IncorporationControlResult{Rows: rows, Total: total, Page: page, PerPage: perPage, TotalPages: pages}, nil
}

// ─────────────────────────────── Productividad (D17) ───────────────────────────────

type IncorporationProductivityRow struct {
	UserID     uint    `json:"user_id"`
	UserName   string  `json:"user_name"`
	Assigned   int     `json:"assigned"`    // abiertos en el mes
	Finished   int     `json:"finished"`    // terminados en el mes (sin devolución)
	Abandoned  int     `json:"abandoned"`   // abandonados en el mes (aparte)
	WithRefund int     `json:"with_refund"` // terminados o abandonados con devolución: no cuentan en el promedio
	AvgNet     float64 `json:"avg_net"`     // promedio de días sin las pausas del cliente
	AvgGross   float64 `json:"avg_gross"`   // promedio de días corridos
	OnTime     int     `json:"on_time"`     // terminados dentro del plazo total esperado
	OnTimePct  float64 `json:"on_time_pct"`
}

type IncorporationProductivity struct {
	Month      string                         `json:"month"`
	TargetDays int                            `json:"target_days"`
	Rows       []IncorporationProductivityRow `json:"rows"`
	Totals     IncorporationProductivityRow   `json:"totals"`
}

func parseIncMonth(m string) (time.Time, time.Time, error) {
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(m), time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("Mes no válido (use AAAA-MM)")
	}
	return t, t.AddDate(0, 1, 0), nil
}

// Productivity por responsable y mes: asignados, terminados, abandonados y tiempo medio neto y bruto. Los expedientes con
// devolución aprobada no entran al promedio ni a la meta (antes se descontaban a mano con «-1»).
func (s *IncorporationService) Productivity(month, planCode string) (*IncorporationProductivity, error) {
	start, end, err := parseIncMonth(month)
	if err != nil {
		return nil, err
	}
	th := s.Thresholds()
	base := database.DB.Model(&models.IncorporationFile{}).Where("status <> ?", models.IncorporationStatusAnulado)
	if planCode != "" {
		p, err := s.planByCode(planCode)
		if err != nil {
			return nil, err
		}
		base = base.Where("plan_id = ?", p.ID)
	}
	var assigned, finished, abandoned []models.IncorporationFile
	if err := base.Session(&gorm.Session{}).Where("opened_at >= ? AND opened_at < ?", start, end).Find(&assigned).Error; err != nil {
		return nil, err
	}
	if err := base.Session(&gorm.Session{}).Where("status = ? AND finished_at >= ? AND finished_at < ?", models.IncorporationStatusTerminado, start, end).Find(&finished).Error; err != nil {
		return nil, err
	}
	if err := base.Session(&gorm.Session{}).Where("status = ? AND status_at >= ? AND status_at < ?", models.IncorporationStatusAbandonado, start, end).Find(&abandoned).Error; err != nil {
		return nil, err
	}
	ids := []uint{}
	for _, list := range [][]models.IncorporationFile{finished, abandoned} {
		for _, f := range list {
			ids = append(ids, f.ID)
		}
	}
	refunded := map[uint]float64{}
	if len(ids) > 0 {
		refunded = refundedByFile(database.DB, ids)
	}
	open := map[uint]int{}
	for _, f := range finished {
		open[f.ID] = daysBetween(f.OpenedAt, *f.FinishedAt)
	}
	ctl := controlFor(database.DB, finished, th, open)

	rows := map[uint]*IncorporationProductivityRow{}
	get := func(id uint) *IncorporationProductivityRow {
		if r, ok := rows[id]; ok {
			return r
		}
		r := &IncorporationProductivityRow{UserID: id}
		rows[id] = r
		return r
	}
	sumNet, sumGross := map[uint]int{}, map[uint]int{}
	for _, f := range assigned {
		get(f.ResponsibleID).Assigned++
	}
	for _, f := range abandoned {
		r := get(f.ResponsibleID)
		if refunded[f.ID] > 0 {
			r.WithRefund++
		} else {
			r.Abandoned++
		}
	}
	for _, f := range finished {
		r := get(f.ResponsibleID)
		if refunded[f.ID] > 0 {
			r.WithRefund++
			continue
		}
		r.Finished++
		net := ctl[f.ID].NetDays
		sumNet[f.ResponsibleID] += net
		sumGross[f.ResponsibleID] += open[f.ID]
		if net <= th.TargetDays {
			r.OnTime++
		}
	}
	uids := map[uint]bool{}
	for id := range rows {
		uids[id] = true
	}
	names := userNames(database.DB, uids)
	out := &IncorporationProductivity{Month: start.Format("2006-01"), TargetDays: th.TargetDays, Rows: []IncorporationProductivityRow{}}
	var totNet, totGross int
	for id, r := range rows {
		r.UserName = names[id]
		if r.Finished > 0 {
			r.AvgNet = round2(float64(sumNet[id]) / float64(r.Finished))
			r.AvgGross = round2(float64(sumGross[id]) / float64(r.Finished))
			r.OnTimePct = round2(float64(r.OnTime) * 100 / float64(r.Finished))
		}
		out.Totals.Assigned += r.Assigned
		out.Totals.Finished += r.Finished
		out.Totals.Abandoned += r.Abandoned
		out.Totals.WithRefund += r.WithRefund
		out.Totals.OnTime += r.OnTime
		totNet += sumNet[id]
		totGross += sumGross[id]
		out.Rows = append(out.Rows, *r)
	}
	if out.Totals.Finished > 0 {
		out.Totals.AvgNet = round2(float64(totNet) / float64(out.Totals.Finished))
		out.Totals.AvgGross = round2(float64(totGross) / float64(out.Totals.Finished))
		out.Totals.OnTimePct = round2(float64(out.Totals.OnTime) * 100 / float64(out.Totals.Finished))
	}
	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].UserName < out.Rows[j].UserName })
	return out, nil
}

// ─────────────────────────────── Estado de resultados ───────────────────────────────

type IncorporationResultRow struct {
	Month       string  `json:"month"`
	PlanCode    string  `json:"plan_code"`
	PlanName    string  `json:"plan_name"`
	Files       int     `json:"files"`
	Total       float64 `json:"total"`       // lo que se debía cobrar (costo base + cargos) de los expedientes no cerrados sin cobro
	Paid        float64 `json:"paid"`        // cobrado menos devuelto
	Balance     float64 `json:"balance"`     // por cobrar
	Cost        float64 `json:"cost"`        // egresos que paga el estudio
	Profit      float64 `json:"profit"`      // cobrado − costo
	Margin      float64 `json:"margin"`      // utilidad / cobrado, en %
	Unconfirmed int     `json:"unconfirmed"` // expedientes sin egresos confirmados (el costo puede estar incompleto)
}

type IncorporationResults struct {
	From   string                   `json:"from"`
	To     string                   `json:"to"`
	Rows   []IncorporationResultRow `json:"rows"`   // mes × plan
	Totals []IncorporationResultRow `json:"totals"` // un total por mes
}

// Results estado de resultados por mes de apertura y plan: ingresos reales (cobrado − devuelto) contra el costo real de los
// egresos del estudio. Reemplaza la hoja oculta E.RESULTADOS, que nunca llegó a calcular costos ni utilidad.
func (s *IncorporationService) Results(from, to, planCode string) (*IncorporationResults, error) {
	start, _, err := parseIncMonth(from)
	if err != nil {
		return nil, err
	}
	_, end, err := parseIncMonth(to)
	if err != nil {
		return nil, err
	}
	if !end.After(start) {
		return nil, errors.New("El rango de meses no es válido")
	}
	if end.After(start.AddDate(2, 0, 0)) {
		return nil, errors.New("El rango máximo es de 24 meses")
	}
	q := database.DB.Where("opened_at >= ? AND opened_at < ? AND status <> ?", start, end, models.IncorporationStatusAnulado)
	if planCode != "" {
		p, err := s.planByCode(planCode)
		if err != nil {
			return nil, err
		}
		q = q.Where("plan_id = ?", p.ID)
	}
	var files []models.IncorporationFile
	if err := q.Find(&files).Error; err != nil {
		return nil, err
	}
	ids := make([]uint, 0, len(files))
	for _, f := range files {
		ids = append(ids, f.ID)
	}
	var charges, paid, refunded, costs map[uint]float64
	if len(ids) > 0 {
		charges = sumByFile(database.DB, "incorporation_charges", ids, "")
		paid = sumByFile(database.DB, "incorporation_payments", ids, "")
		refunded = refundedByFile(database.DB, ids)
		costs = sumByFile(database.DB, "incorporation_expenses", ids, "paid_by = 'estudio'")
	}
	var plans []models.IncorporationPlan
	database.DB.Order("sort ASC, id ASC").Find(&plans)
	planOf := map[uint]models.IncorporationPlan{}
	for _, p := range plans {
		planOf[p.ID] = p
	}
	type key struct {
		Month string
		Plan  uint
	}
	acc := map[key]*IncorporationResultRow{}
	months := map[string]*IncorporationResultRow{}
	for _, f := range files {
		m := f.OpenedAt.Format("2006-01")
		k := key{m, f.PlanID}
		r := acc[k]
		if r == nil {
			r = &IncorporationResultRow{Month: m, PlanCode: planOf[f.PlanID].Code, PlanName: planOf[f.PlanID].Name}
			acc[k] = r
		}
		t := months[m]
		if t == nil {
			t = &IncorporationResultRow{Month: m}
			months[m] = t
		}
		tt := totalsFor(f, charges[f.ID], paid[f.ID], refunded[f.ID])
		net := paid[f.ID] - refunded[f.ID]
		for _, x := range []*IncorporationResultRow{r, t} {
			x.Files++
			x.Total += tt.Total
			x.Paid += net
			x.Balance += tt.Balance
			x.Cost += costs[f.ID]
			if f.ExpensesConfirmedAt == nil && f.Status != models.IncorporationStatusAbandonado {
				x.Unconfirmed++
			}
		}
	}
	finish := func(x *IncorporationResultRow) {
		x.Total, x.Paid, x.Balance, x.Cost = round2(x.Total), round2(x.Paid), round2(x.Balance), round2(x.Cost)
		x.Profit = round2(x.Paid - x.Cost)
		if x.Paid > 0 {
			x.Margin = round2(x.Profit * 100 / x.Paid)
		}
	}
	res := &IncorporationResults{From: start.Format("2006-01"), To: end.AddDate(0, -1, 0).Format("2006-01"), Rows: []IncorporationResultRow{}, Totals: []IncorporationResultRow{}}
	for _, r := range acc {
		finish(r)
		res.Rows = append(res.Rows, *r)
	}
	for _, t := range months {
		finish(t)
		res.Totals = append(res.Totals, *t)
	}
	sort.Slice(res.Rows, func(i, j int) bool {
		if res.Rows[i].Month != res.Rows[j].Month {
			return res.Rows[i].Month < res.Rows[j].Month
		}
		return res.Rows[i].PlanCode < res.Rows[j].PlanCode
	})
	sort.Slice(res.Totals, func(i, j int) bool { return res.Totals[i].Month < res.Totals[j].Month })
	return res, nil
}

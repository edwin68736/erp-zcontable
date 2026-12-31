package services

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Constitución de empresas (área Administración): expedientes con etapas definidas como datos, solicitantes reutilizables,
// historial de cambios y detección de ediciones simultáneas (row_version). Mensajes de error en español para la persona.

type IncorporationService struct{}

func NewIncorporationService() *IncorporationService { return &IncorporationService{} }

const (
	incMaxPerPage = 200
	incDateLayout = "2006-01-02"
)

var (
	incRUCRe        = regexp.MustCompile(`^(10|15|17|20)\d{9}$`)
	incSocietyTypes = map[string]bool{"SACS": true, "SAC": true, "SRL": true, "EIRL": true, "SA": true}
)

// IncorporationConflictError otra persona cambió el expediente mientras se editaba; lleva la fila vigente.
type IncorporationConflictError struct {
	Current *IncorporationFileDTO
}

func (e *IncorporationConflictError) Error() string {
	return "Este expediente cambió mientras lo editaba. Se cargaron los datos vigentes; revise y repita el cambio."
}

// ─────────────────────────────── Catálogos ───────────────────────────────

type IncorporationPlanDTO struct {
	models.IncorporationPlan
	Stages []models.IncorporationStageDef `json:"stages"`
}

// ListPlans planes con sus etapas activas, en orden. onlyActive deja solo los planes que ya se pueden usar.
func (s *IncorporationService) ListPlans(onlyActive bool) ([]IncorporationPlanDTO, error) {
	var plans []models.IncorporationPlan
	q := database.DB.Order("sort ASC, id ASC")
	if onlyActive {
		q = q.Where("active = ?", true)
	}
	if err := q.Find(&plans).Error; err != nil {
		return nil, err
	}
	var defs []models.IncorporationStageDef
	if err := database.DB.Where("active = ?", true).Order("sort ASC, id ASC").Find(&defs).Error; err != nil {
		return nil, err
	}
	byPlan := map[uint][]models.IncorporationStageDef{}
	for _, d := range defs {
		if d.Options == nil {
			d.Options = []string{}
		}
		byPlan[d.PlanID] = append(byPlan[d.PlanID], d)
	}
	out := make([]IncorporationPlanDTO, 0, len(plans))
	for _, p := range plans {
		st := byPlan[p.ID]
		if st == nil {
			st = []models.IncorporationStageDef{}
		}
		out = append(out, IncorporationPlanDTO{IncorporationPlan: p, Stages: st})
	}
	return out, nil
}

type IncorporationNotaryInput struct {
	Name   string `json:"name"`
	City   string `json:"city"`
	Active *bool  `json:"active"`
}

func (s *IncorporationService) ListNotaries(onlyActive bool) ([]models.Notary, error) {
	var rows []models.Notary
	q := database.DB.Order("name ASC")
	if onlyActive {
		q = q.Where("active = ?", true)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []models.Notary{}
	}
	return rows, nil
}

func (s *IncorporationService) SaveNotary(id uint, in IncorporationNotaryInput) (*models.Notary, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 120 {
		return nil, errors.New("Escriba el nombre de la notaría (hasta 120 caracteres)")
	}
	var dup int64
	q := database.DB.Model(&models.Notary{}).Where("LOWER(name) = ?", strings.ToLower(name))
	if id > 0 {
		q = q.Where("id <> ?", id)
	}
	if err := q.Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, errors.New("Ya existe una notaría con ese nombre")
	}
	n := models.Notary{Active: true}
	if id > 0 {
		if err := database.DB.First(&n, id).Error; err != nil {
			return nil, errors.New("Notaría no encontrada")
		}
	}
	n.Name, n.City = name, strings.TrimSpace(in.City)
	if in.Active != nil {
		n.Active = *in.Active
	}
	if err := database.DB.Save(&n).Error; err != nil {
		return nil, err
	}
	return &n, nil
}

// ─────────────────────────────── Solicitantes ───────────────────────────────

type IncorporationApplicantInput struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	Document string `json:"document"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
}

// SearchApplicants busca por nombre o documento (máximo 15), para no duplicar a un solicitante al abrir un expediente.
func (s *IncorporationService) SearchApplicants(q string) ([]models.IncorporationApplicant, error) {
	q = strings.TrimSpace(q)
	rows := []models.IncorporationApplicant{}
	if len([]rune(q)) < 2 {
		return rows, nil
	}
	like := "%" + escapeLike(q) + "%"
	err := database.DB.Where("name LIKE ? OR document LIKE ?", like, like).Order("name ASC").Limit(15).Find(&rows).Error
	return rows, err
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func normalizeApplicant(in IncorporationApplicantInput) (IncorporationApplicantInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Document = strings.TrimSpace(in.Document)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(in.Email)
	if in.Name == "" || len([]rune(in.Name)) > 150 {
		return in, errors.New("Escriba el nombre del solicitante (hasta 150 caracteres)")
	}
	if len(in.Document) > 20 || len(in.Phone) > 30 || len(in.Email) > 150 {
		return in, errors.New("El documento, celular o correo del solicitante es demasiado largo")
	}
	if in.Email != "" && !strings.Contains(in.Email, "@") {
		return in, errors.New("El correo del solicitante no es válido")
	}
	return in, nil
}

// resolveApplicant devuelve el solicitante pedido, reutilizando uno existente con el mismo documento.
func resolveApplicant(tx *gorm.DB, in IncorporationApplicantInput) (*models.IncorporationApplicant, error) {
	if in.ID > 0 {
		var a models.IncorporationApplicant
		if err := tx.First(&a, in.ID).Error; err != nil {
			return nil, errors.New("Solicitante no encontrado")
		}
		return &a, nil
	}
	in, err := normalizeApplicant(in)
	if err != nil {
		return nil, err
	}
	if in.Document != "" {
		var a models.IncorporationApplicant
		if err := tx.Where("document = ?", in.Document).First(&a).Error; err == nil {
			return &a, nil
		}
	}
	a := models.IncorporationApplicant{Name: in.Name, Document: in.Document, Phone: in.Phone, Email: in.Email}
	if err := tx.Create(&a).Error; err != nil {
		return nil, err
	}
	return &a, nil
}

// ─────────────────────────────── Responsables ───────────────────────────────

type IncorporationResponsibleDTO struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// ListResponsibles usuarios activos que pueden llevar expedientes: los de un rol de Administración y el Super usuario.
func (s *IncorporationService) ListResponsibles() ([]IncorporationResponsibleDTO, error) {
	out := []IncorporationResponsibleDTO{}
	err := database.DB.Raw(`
		SELECT DISTINCT u.id AS id, u.name AS name FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles r ON r.id = ur.role_id
		WHERE u.active = ? AND u.deleted_at IS NULL AND r.area IN ('administracion', 'todas')
		ORDER BY u.name ASC`, true).Scan(&out).Error
	return out, err
}

// ─────────────────────────────── Expedientes ───────────────────────────────

type IncorporationApplicantDTO struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	Document string `json:"document"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
}

type IncorporationStageValueDTO struct {
	Value string `json:"value"`
}

type IncorporationFileDTO struct {
	ID              uint                      `json:"id"`
	PlanID          uint                      `json:"plan_id"`
	PlanCode        string                    `json:"plan_code"`
	Number          int                       `json:"number"`
	Code            string                    `json:"code"`
	Kind            string                    `json:"kind"`
	BusinessName    string                    `json:"business_name"`
	OpenedAt        string                    `json:"opened_at"`
	FinishedAt      string                    `json:"finished_at"`
	Days            *int                      `json:"days"`      // plazo total (solo terminados)
	DaysOpen        int                       `json:"days_open"` // días abierto hasta hoy (o hasta terminar)
	SocietyType     string                    `json:"society_type"`
	Capital         *float64                  `json:"capital"`
	Province        string                    `json:"province"`
	NotaryID        *uint                     `json:"notary_id"`
	NotaryName      string                    `json:"notary_name"`
	RUC             string                    `json:"ruc"`
	Status          string                    `json:"status"`
	StatusStage     string                    `json:"status_stage"`
	StatusReason    string                    `json:"status_reason"`
	Notes           string                    `json:"notes"`
	Version         int                       `json:"row_version"`
	ResponsibleID   uint                      `json:"responsible_id"`
	ResponsibleName string                    `json:"responsible_name"`
	Applicant       IncorporationApplicantDTO `json:"applicant"`
	CompanyID       *uint                     `json:"company_id"`
	CompanyName     string                    `json:"company_name"`
	CompanyType     string                    `json:"company_type"`
	OtherFiles      int                       `json:"other_files"` // otros expedientes del mismo solicitante o empresa
	Stages          map[string]string         `json:"stages"`
	Money           IncorporationMoneyTotals  `json:"money"`
	Control         IncorporationControlDTO   `json:"control"`
}

type IncorporationHistoryDTO struct {
	Field     string `json:"field"`
	Label     string `json:"label"`
	OldValue  string `json:"old_value"`
	NewValue  string `json:"new_value"`
	UserName  string `json:"user_name"`
	CreatedAt string `json:"created_at"`
}

type IncorporationRelatedDTO struct {
	ID           uint   `json:"id"`
	Code         string `json:"code"`
	PlanName     string `json:"plan_name"`
	Kind         string `json:"kind"`
	BusinessName string `json:"business_name"`
	Status       string `json:"status"`
	OpenedAt     string `json:"opened_at"`
}

type IncorporationFileDetailDTO struct {
	IncorporationFileDTO
	Plan    IncorporationPlanDTO      `json:"plan"`
	History []IncorporationHistoryDTO `json:"history"`
	Related []IncorporationRelatedDTO `json:"related"`
}

// dateOnly medianoche LOCAL del día de t: el controlador MySQL (loc=Local) guarda en una columna DATE el día de esa hora local, así que
// construir las fechas en UTC las correría un día atrás.
func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

var incLimaLoc = func() *time.Location {
	if l, err := time.LoadLocation("America/Lima"); err == nil {
		return l
	}
	return time.FixedZone("America/Lima", -5*3600)
}()

// todayLima el día de hoy en Lima (el estudio trabaja en esa hora, sea cual sea la zona del servidor).
func todayLima() time.Time { return dateOnly(time.Now().In(incLimaLoc)) }

func daysBetween(from, to time.Time) int {
	return int(math.Round(dateOnly(to).Sub(dateOnly(from)).Hours() / 24))
}

func parseIncDate(v string) (time.Time, error) {
	p, err := time.Parse(incDateLayout, strings.TrimSpace(v))
	if err != nil {
		return time.Time{}, errors.New("Escriba la fecha como año-mes-día (por ejemplo 2026-12-29)")
	}
	if p.Year() < 2000 || p.Year() > 2100 {
		return time.Time{}, errors.New("La fecha está fuera de rango")
	}
	return dateOnly(p), nil
}

// buildFileDTOs arma las filas con todo lo que la grilla muestra, con una consulta por tabla (no una por fila).
func (s *IncorporationService) buildFileDTOs(files []models.IncorporationFile) ([]IncorporationFileDTO, error) {
	out := make([]IncorporationFileDTO, 0, len(files))
	if len(files) == 0 {
		return out, nil
	}
	ids := make([]uint, 0, len(files))
	planIDs, userIDs, applicantIDs, companyIDs, notaryIDs := map[uint]bool{}, map[uint]bool{}, map[uint]bool{}, map[uint]bool{}, map[uint]bool{}
	for _, f := range files {
		ids = append(ids, f.ID)
		planIDs[f.PlanID], userIDs[f.ResponsibleID], applicantIDs[f.ApplicantID] = true, true, true
		if f.CompanyID != nil {
			companyIDs[*f.CompanyID] = true
		}
		if f.NotaryID != nil {
			notaryIDs[*f.NotaryID] = true
		}
	}
	keys := func(m map[uint]bool) []uint {
		r := make([]uint, 0, len(m))
		for k := range m {
			r = append(r, k)
		}
		return r
	}
	db := database.DB

	plans := map[uint]models.IncorporationPlan{}
	var pl []models.IncorporationPlan
	if err := db.Where("id IN ?", keys(planIDs)).Find(&pl).Error; err != nil {
		return nil, err
	}
	for _, p := range pl {
		plans[p.ID] = p
	}
	var defs []models.IncorporationStageDef
	if err := db.Where("plan_id IN ?", keys(planIDs)).Find(&defs).Error; err != nil {
		return nil, err
	}
	defKey := map[uint]string{}
	for _, d := range defs {
		defKey[d.ID] = d.Key
	}
	var stages []models.IncorporationFileStage
	if err := db.Where("file_id IN ?", ids).Find(&stages).Error; err != nil {
		return nil, err
	}
	stageMap := map[uint]map[string]string{}
	for _, st := range stages {
		k, ok := defKey[st.StageDefID]
		if !ok || st.Value == "" {
			continue
		}
		if stageMap[st.FileID] == nil {
			stageMap[st.FileID] = map[string]string{}
		}
		stageMap[st.FileID][k] = st.Value
	}
	userName := map[uint]string{}
	var us []models.User
	if err := db.Unscoped().Select("id, name").Where("id IN ?", keys(userIDs)).Find(&us).Error; err != nil {
		return nil, err
	}
	for _, u := range us {
		userName[u.ID] = u.Name
	}
	apps := map[uint]models.IncorporationApplicant{}
	var as []models.IncorporationApplicant
	if err := db.Where("id IN ?", keys(applicantIDs)).Find(&as).Error; err != nil {
		return nil, err
	}
	for _, a := range as {
		apps[a.ID] = a
	}
	companies := map[uint]models.Company{}
	if len(companyIDs) > 0 {
		var cs []models.Company
		if err := db.Select("id, business_name, client_type").Where("id IN ?", keys(companyIDs)).Find(&cs).Error; err != nil {
			return nil, err
		}
		for _, c := range cs {
			companies[c.ID] = c
		}
	}
	notaries := map[uint]string{}
	if len(notaryIDs) > 0 {
		var ns []models.Notary
		if err := db.Where("id IN ?", keys(notaryIDs)).Find(&ns).Error; err != nil {
			return nil, err
		}
		for _, n := range ns {
			notaries[n.ID] = n.Name
		}
	}
	// Otros expedientes del mismo solicitante (el total del solicitante menos este).
	type cnt struct {
		ApplicantID uint
		N           int
	}
	var counts []cnt
	if err := db.Model(&models.IncorporationFile{}).Select("applicant_id, COUNT(*) AS n").
		Where("applicant_id IN ?", keys(applicantIDs)).Group("applicant_id").Scan(&counts).Error; err != nil {
		return nil, err
	}
	perApplicant := map[uint]int{}
	for _, c := range counts {
		perApplicant[c.ApplicantID] = c.N
	}

	today := todayLima()
	for _, f := range files {
		p := plans[f.PlanID]
		a := apps[f.ApplicantID]
		d := IncorporationFileDTO{
			ID: f.ID, PlanID: f.PlanID, PlanCode: p.Code, Number: f.Number, Code: fmt.Sprintf("%s-%d", p.Code, f.Number),
			Kind: f.Kind, BusinessName: f.BusinessName, OpenedAt: f.OpenedAt.Format(incDateLayout),
			SocietyType: f.SocietyType, Capital: f.Capital, Province: f.Province, NotaryID: f.NotaryID, RUC: f.RUC,
			Status: f.Status, StatusStage: f.StatusStage, StatusReason: f.StatusReason, Notes: f.Notes, Version: f.RowVersion,
			ResponsibleID: f.ResponsibleID, ResponsibleName: userName[f.ResponsibleID],
			Applicant: IncorporationApplicantDTO{ID: a.ID, Name: a.Name, Document: a.Document, Phone: a.Phone, Email: a.Email},
			CompanyID: f.CompanyID, OtherFiles: perApplicant[f.ApplicantID] - 1, Stages: stageMap[f.ID],
		}
		if d.Stages == nil {
			d.Stages = map[string]string{}
		}
		if f.NotaryID != nil {
			d.NotaryName = notaries[*f.NotaryID]
		}
		if f.CompanyID != nil {
			if c, ok := companies[*f.CompanyID]; ok {
				d.CompanyName, d.CompanyType = c.BusinessName, c.ClientType
			}
		}
		end := today
		if f.FinishedAt != nil {
			d.FinishedAt = f.FinishedAt.Format(incDateLayout)
			end = *f.FinishedAt
			n := daysBetween(f.OpenedAt, *f.FinishedAt)
			d.Days = &n
		}
		// Un expediente abandonado o anulado deja de sumar días desde que se cerró.
		if f.StatusAt != nil && (f.Status == models.IncorporationStatusAbandonado || f.Status == models.IncorporationStatusAnulado) {
			end = dateOnly(f.StatusAt.In(incLimaLoc))
		}
		d.DaysOpen = daysBetween(f.OpenedAt, end)
		out = append(out, d)
	}
	totals := moneyTotals(database.DB, files)
	daysOpen := make(map[uint]int, len(out))
	for _, d := range out {
		daysOpen[d.ID] = d.DaysOpen
	}
	ctl := controlFor(database.DB, files, loadThresholds(database.DB), daysOpen)
	for i := range out {
		out[i].Money = totals[out[i].ID]
		out[i].Control = ctl[out[i].ID]
	}
	return out, nil
}

type IncorporationListParams struct {
	PlanCode      string
	Q             string
	Status        string
	ResponsibleID uint
	Order         string // asc | desc (por correlativo)
	Page          int
	PerPage       int
}

type IncorporationListResult struct {
	Rows       []IncorporationFileDTO `json:"data"`
	Total      int64                  `json:"total"`
	Page       int                    `json:"page"`
	PerPage    int                    `json:"per_page"`
	TotalPages int                    `json:"total_pages"`
	Counts     map[string]int64       `json:"counts"`
}

func (s *IncorporationService) planByCode(code string) (*models.IncorporationPlan, error) {
	var p models.IncorporationPlan
	if err := database.DB.Where("code = ?", strings.ToUpper(strings.TrimSpace(code))).First(&p).Error; err != nil {
		return nil, errors.New("Plan no encontrado")
	}
	return &p, nil
}

func (s *IncorporationService) ListFiles(p IncorporationListParams) (*IncorporationListResult, error) {
	plan, err := s.planByCode(p.PlanCode)
	if err != nil {
		return nil, err
	}
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PerPage < 1 {
		p.PerPage = 50
	}
	if p.PerPage > incMaxPerPage {
		p.PerPage = incMaxPerPage
	}
	base := func() *gorm.DB {
		q := database.DB.Model(&models.IncorporationFile{}).Where("plan_id = ?", plan.ID)
		if p.ResponsibleID > 0 {
			q = q.Where("responsible_id = ?", p.ResponsibleID)
		}
		if t := strings.TrimSpace(p.Q); t != "" {
			like := "%" + escapeLike(t) + "%"
			cond := "business_name LIKE ? OR ruc LIKE ? OR applicant_id IN (SELECT id FROM incorporation_applicants WHERE name LIKE ? OR document LIKE ?)"
			args := []interface{}{like, like, like, like}
			if n, err := strconv.Atoi(t); err == nil {
				cond += " OR number = ?"
				args = append(args, n)
			}
			q = q.Where(cond, args...)
		}
		return q
	}

	counts := map[string]int64{"en_curso": 0, "terminado": 0, "abandonado": 0, "anulado": 0}
	var grouped []struct {
		Status string
		N      int64
	}
	if err := base().Select("status, COUNT(*) AS n").Group("status").Scan(&grouped).Error; err != nil {
		return nil, err
	}
	var all int64
	for _, g := range grouped {
		counts[g.Status] = g.N
		all += g.N
	}
	counts["todos"] = all

	q := base()
	if st := strings.TrimSpace(p.Status); st != "" && st != "todos" {
		q = q.Where("status = ?", st)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	order := "number DESC"
	if strings.EqualFold(p.Order, "asc") {
		order = "number ASC"
	}
	var files []models.IncorporationFile
	if err := q.Order(order).Offset((p.Page - 1) * p.PerPage).Limit(p.PerPage).Find(&files).Error; err != nil {
		return nil, err
	}
	rows, err := s.buildFileDTOs(files)
	if err != nil {
		return nil, err
	}
	pages := int((total + int64(p.PerPage) - 1) / int64(p.PerPage))
	if pages < 1 {
		pages = 1
	}
	return &IncorporationListResult{Rows: rows, Total: total, Page: p.Page, PerPage: p.PerPage, TotalPages: pages, Counts: counts}, nil
}

func (s *IncorporationService) loadFile(tx *gorm.DB, id uint) (*models.IncorporationFile, error) {
	var f models.IncorporationFile
	if err := tx.First(&f, id).Error; err != nil {
		return nil, errors.New("Expediente no encontrado")
	}
	return &f, nil
}

func (s *IncorporationService) dtoByID(id uint) (*IncorporationFileDTO, error) {
	f, err := s.loadFile(database.DB, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.buildFileDTOs([]models.IncorporationFile{*f})
	if err != nil {
		return nil, err
	}
	return &rows[0], nil
}

func (s *IncorporationService) GetFile(id uint) (*IncorporationFileDetailDTO, error) {
	dto, err := s.dtoByID(id)
	if err != nil {
		return nil, err
	}
	plans, err := s.ListPlans(false)
	if err != nil {
		return nil, err
	}
	det := &IncorporationFileDetailDTO{IncorporationFileDTO: *dto, History: []IncorporationHistoryDTO{}, Related: []IncorporationRelatedDTO{}}
	planName := map[uint]string{}
	for _, p := range plans {
		planName[p.ID] = p.Name
		if p.ID == dto.PlanID {
			det.Plan = p
		}
	}
	stageName := map[string]string{}
	for _, st := range det.Plan.Stages {
		stageName[st.Key] = st.Name
	}

	var audits []models.IncorporationAudit
	if err := database.DB.Where("file_id = ?", id).Order("id DESC").Limit(200).Find(&audits).Error; err != nil {
		return nil, err
	}
	uids := []uint{}
	for _, a := range audits {
		if a.UserID != nil {
			uids = append(uids, *a.UserID)
		}
	}
	names := map[uint]string{}
	if len(uids) > 0 {
		var us []models.User
		if err := database.DB.Unscoped().Select("id, name").Where("id IN ?", uids).Find(&us).Error; err != nil {
			return nil, err
		}
		for _, u := range us {
			names[u.ID] = u.Name
		}
	}
	// Los campos que guardan un id (responsable, empresa, notaría) se muestran con su nombre.
	refName := incHistoryNames(audits)
	for _, a := range audits {
		h := IncorporationHistoryDTO{Field: a.Field, Label: incFieldLabel(a.Field, stageName), OldValue: refName(a.Field, a.OldValue), NewValue: refName(a.Field, a.NewValue), CreatedAt: a.CreatedAt.Format(time.RFC3339)}
		if a.UserID != nil {
			h.UserName = names[*a.UserID]
		}
		det.History = append(det.History, h)
	}

	// Otros trámites del mismo solicitante o de la misma empresa.
	var rel []models.IncorporationFile
	q := database.DB.Where("id <> ?", id)
	if dto.CompanyID != nil {
		q = q.Where("applicant_id = ? OR company_id = ?", dto.ApplicantID(), *dto.CompanyID)
	} else {
		q = q.Where("applicant_id = ?", dto.ApplicantID())
	}
	if err := q.Order("opened_at DESC").Limit(50).Find(&rel).Error; err != nil {
		return nil, err
	}
	codes := map[uint]string{}
	for _, p := range plans {
		codes[p.ID] = p.Code
	}
	for _, r := range rel {
		det.Related = append(det.Related, IncorporationRelatedDTO{
			ID: r.ID, Code: fmt.Sprintf("%s-%d", codes[r.PlanID], r.Number), PlanName: planName[r.PlanID], Kind: r.Kind,
			BusinessName: r.BusinessName, Status: r.Status, OpenedAt: r.OpenedAt.Format(incDateLayout),
		})
	}
	return det, nil
}

// ApplicantID id del solicitante del expediente (azúcar para las consultas de relacionados).
func (d IncorporationFileDTO) ApplicantID() uint { return d.Applicant.ID }

var incFieldLabels = map[string]string{
	"business_name": "Razón social", "opened_at": "Fecha de apertura", "province": "Ciudad", "capital": "Monto de capital",
	"ruc": "RUC", "finished_at": "Fecha de finalización", "responsible_id": "Responsable", "notes": "Observaciones",
	"base_price": "Costo base", "payment": "Cobro", "payment_void": "Cobro anulado", "charge": "Cargo adicional", "charge_void": "Cargo anulado",
	"expense": "Egreso", "expense_void": "Egreso anulado", "expenses_confirmed": "Egresos", "refund": "Devolución",
	"society_type": "Tipo de sociedad", "notary_id": "Notaría", "status": "Estado del expediente", "company_id": "Empresa en el ERP",
	"created": "Expediente", "corporate_purpose": "Objeto social", "partner": "Socio", "checklist": "Checklist",
	"attachment": "Archivo", "attachment_void": "Archivo retirado", "document": "Documento", "sunarp": "Consulta SUNARP",
	"certificate": "Certificado digital", "certificate_void": "Certificado anulado", "import": "Carga inicial", "plan_change": "Cambio de plan", "pause": "Espera del cliente", "pause_end": "Fin de la espera",
}

func incFieldLabel(field string, stageName map[string]string) string {
	if strings.HasPrefix(field, "stage:") {
		if n, ok := stageName[strings.TrimPrefix(field, "stage:")]; ok {
			return n
		}
		return strings.TrimPrefix(field, "stage:")
	}
	if l, ok := incFieldLabels[field]; ok {
		return l
	}
	return field
}

// ─────────────────────────────── Alta ───────────────────────────────

type IncorporationCreateInput struct {
	PlanCode      string                      `json:"plan_code"`
	BusinessName  string                      `json:"business_name"`
	OpenedAt      string                      `json:"opened_at"`
	ResponsibleID uint                        `json:"responsible_id"`
	Applicant     IncorporationApplicantInput `json:"applicant"`
	Province      string                      `json:"province"`
	Capital       *float64                    `json:"capital"`
	BasePrice     *float64                    `json:"base_price"`
	SocietyType   string                      `json:"society_type"`
	CompanyID     *uint                       `json:"company_id"`
	Procedure     string                      `json:"procedure"` // trámite (solo planes de modificación)
	// Number fuerza el correlativo (solo la carga inicial del corte, que conserva los números del Excel); 0 = el siguiente del plan.
	Number int `json:"-"`
}

func (s *IncorporationService) checkResponsible(tx *gorm.DB, id uint) error {
	if id == 0 {
		return errors.New("Elija el responsable del expediente")
	}
	var n int64
	if err := tx.Model(&models.User{}).Where("id = ? AND active = ?", id, true).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errors.New("El responsable elegido no existe o está inactivo")
	}
	return nil
}

func validCapital(v *float64) error {
	if v == nil {
		return nil
	}
	if math.IsNaN(*v) || math.IsInf(*v, 0) || *v <= 0 || *v > 999999999 {
		return errors.New("El monto de capital debe ser un número mayor que cero")
	}
	return nil
}

// CreateFile abre un expediente con el siguiente correlativo del plan (sin huecos: se reserva dentro de la transacción).
func (s *IncorporationService) CreateFile(in IncorporationCreateInput, userID uint) (*IncorporationFileDTO, error) {
	name := strings.TrimSpace(in.BusinessName)
	if len([]rune(name)) > 200 { // vacía solo se admite en una modificación: la razón social sale de la empresa (se revisa dentro)
		return nil, errors.New("Escriba la razón social (hasta 200 caracteres); si aún no la tiene, anote «a la espera del nombre»")
	}
	opened := todayLima()
	if strings.TrimSpace(in.OpenedAt) != "" {
		t, err := parseIncDate(in.OpenedAt)
		if err != nil {
			return nil, err
		}
		opened = t
	}
	if err := validCapital(in.Capital); err != nil {
		return nil, err
	}
	if err := validPrice(in.BasePrice); err != nil {
		return nil, err
	}
	province := strings.TrimSpace(in.Province)
	if len([]rune(province)) > 80 {
		return nil, errors.New("La ciudad es demasiado larga")
	}
	var createdID uint
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var plan models.IncorporationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", strings.ToUpper(strings.TrimSpace(in.PlanCode))).First(&plan).Error; err != nil {
			return errors.New("Plan no encontrado")
		}
		if !plan.Active {
			return errors.New("Este plan todavía no está habilitado")
		}
		if err := s.checkResponsible(tx, in.ResponsibleID); err != nil {
			return err
		}
		app, err := resolveApplicant(tx, in.Applicant)
		if err != nil {
			return err
		}
		society := strings.ToUpper(strings.TrimSpace(in.SocietyType))
		if society == "" {
			society = plan.SocietyType
		}
		if society != "" && !incSocietyTypes[society] {
			return errors.New("Tipo de sociedad no válido")
		}
		kind, ruc := models.IncorporationKindConstitucion, ""
		if plan.Kind == models.IncorporationKindModificacion {
			// Una modificación es sobre una empresa que ya existe: se enlaza desde el inicio y de ella salen razón social y RUC.
			kind, society, in.Capital = models.IncorporationKindModificacion, "", nil
			if in.CompanyID == nil {
				return errors.New("Elija la empresa a la que se le hará el trámite")
			}
		}
		if in.CompanyID != nil {
			var c models.Company
			if err := tx.Select("id, business_name, ruc").First(&c, *in.CompanyID).Error; err != nil {
				return errors.New("La empresa elegida no existe")
			}
			if kind == models.IncorporationKindModificacion {
				name, ruc = c.BusinessName, c.RUC
			}
		}
		if name == "" {
			return errors.New("Escriba la razón social; si aún no la tiene, anote «a la espera del nombre»")
		}
		number, next := plan.NextNumber, plan.NextNumber+1
		if in.Number > 0 {
			var dup int64
			if err := tx.Unscoped().Model(&models.IncorporationFile{}).Where("plan_id = ? AND number = ?", plan.ID, in.Number).Count(&dup).Error; err != nil {
				return err
			}
			if dup > 0 {
				return fmt.Errorf("Ya existe el expediente %s-%d", plan.Code, in.Number)
			}
			number = in.Number
			if in.Number >= plan.NextNumber {
				next = in.Number + 1
			} else {
				next = plan.NextNumber
			}
		}
		f := models.IncorporationFile{
			PlanID: plan.ID, Number: number, Kind: kind, BusinessName: name, RUC: ruc,
			OpenedAt: opened, ApplicantID: app.ID, CompanyID: in.CompanyID, ResponsibleID: in.ResponsibleID,
			SocietyType: society, Capital: in.Capital, BasePrice: in.BasePrice, Province: province, Status: models.IncorporationStatusEnCurso,
			RowVersion: 1, CreatedBy: &userID,
		}
		if err := tx.Create(&f).Error; err != nil {
			return err
		}
		if err := tx.Model(&plan).Update("next_number", next).Error; err != nil {
			return err
		}
		createdID = f.ID
		if p := strings.TrimSpace(in.Procedure); p != "" && kind == models.IncorporationKindModificacion {
			var d models.IncorporationStageDef
			if err := tx.Where("plan_id = ? AND `key` = ? AND active = ?", plan.ID, "tramite", true).First(&d).Error; err != nil {
				return errors.New("Este plan no tiene la etapa «Trámite»")
			}
			val, err := normalizeStageValue(d, p)
			if err != nil {
				return err
			}
			if err := tx.Create(&models.IncorporationFileStage{FileID: f.ID, StageDefID: d.ID, Value: val, UpdatedBy: &userID}).Error; err != nil {
				return err
			}
		}
		return tx.Create(&models.IncorporationAudit{FileID: f.ID, UserID: &userID, Field: "created", NewValue: fmt.Sprintf("%s-%d", plan.Code, f.Number)}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.dtoByID(createdID)
}

// ─────────────────────────────── Edición por celda ───────────────────────────────

type IncorporationUpdateInput struct {
	Version int                    `json:"version"`
	Fields  map[string]interface{} `json:"fields"`
	Stages  map[string]string      `json:"stages"`
}

func incString(v interface{}) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		return strings.TrimSpace(t), nil
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), nil
	default:
		return "", errors.New("Valor no válido")
	}
}

func incFloat(v interface{}) (*float64, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case float64:
		return &t, nil
	case string:
		t = strings.TrimSpace(strings.ReplaceAll(t, ",", ""))
		if t == "" {
			return nil, nil
		}
		n, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return nil, errors.New("El monto de capital debe ser un número mayor que cero")
		}
		return &n, nil
	default:
		return nil, errors.New("Valor no válido")
	}
}

// validPrice el costo base debe ser un monto positivo (nil = sin definir).
func validPrice(v *float64) error {
	if v != nil {
		if err := checkAmount(*v, false); err != nil {
			return errors.New("El costo base debe ser un monto mayor que cero")
		}
		*v = round2(*v)
	}
	return nil
}

func fmtCapital(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func incFmtDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(incDateLayout)
}

func (s *IncorporationService) UpdateFile(id uint, in IncorporationUpdateInput, userID uint) (*IncorporationFileDTO, error) {
	if len(in.Fields) == 0 && len(in.Stages) == 0 {
		return nil, errors.New("No hay cambios que guardar")
	}
	var conflict bool
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var f models.IncorporationFile
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&f, id).Error; err != nil {
			return errors.New("Expediente no encontrado")
		}
		if f.Status == models.IncorporationStatusAnulado {
			return errors.New("El expediente está anulado y no se puede editar")
		}
		if in.Version != f.RowVersion {
			conflict = true
			return nil
		}
		audits := []models.IncorporationAudit{}
		log := func(field, old, nw string) {
			if old != nw {
				audits = append(audits, models.IncorporationAudit{FileID: f.ID, UserID: &userID, Field: field, OldValue: old, NewValue: nw})
			}
		}

		for field, raw := range in.Fields {
			switch field {
			case "business_name":
				v, err := incString(raw)
				if err != nil || v == "" || len([]rune(v)) > 200 {
					return errors.New("La razón social es obligatoria (hasta 200 caracteres)")
				}
				log(field, f.BusinessName, v)
				f.BusinessName = v
			case "province":
				v, err := incString(raw)
				if err != nil || len([]rune(v)) > 80 {
					return errors.New("La ciudad es demasiado larga")
				}
				log(field, f.Province, v)
				f.Province = v
			case "notes":
				v, err := incString(raw)
				if err != nil || len([]rune(v)) > 4000 {
					return errors.New("Las observaciones son demasiado largas")
				}
				log(field, f.Notes, v)
				f.Notes = v
			case "corporate_purpose":
				v, err := incString(raw)
				if err != nil {
					return err
				}
				v = strings.TrimSpace(v)
				if n := incWordCount(v); n > 1000 {
					return fmt.Errorf("El objeto social tiene %d palabras; el máximo es 1 000", n)
				}
				log(field, fmt.Sprintf("%d palabras", incWordCount(f.CorporatePurpose)), fmt.Sprintf("%d palabras", incWordCount(v)))
				f.CorporatePurpose = v
			case "opened_at":
				v, err := incString(raw)
				if err != nil || v == "" {
					return errors.New("La fecha de apertura es obligatoria")
				}
				t, err := parseIncDate(v)
				if err != nil {
					return err
				}
				if t.After(todayLima()) {
					return errors.New("La fecha de apertura no puede ser futura")
				}
				log(field, f.OpenedAt.Format(incDateLayout), v)
				f.OpenedAt = t
			case "finished_at":
				v, err := incString(raw)
				if err != nil {
					return err
				}
				old := incFmtDate(f.FinishedAt)
				if v == "" {
					f.FinishedAt = nil
				} else {
					t, err := parseIncDate(v)
					if err != nil {
						return err
					}
					if t.After(todayLima()) {
						return errors.New("La fecha de finalización no puede ser futura")
					}
					f.FinishedAt = &t
				}
				log(field, old, v)
			case "capital":
				n, err := incFloat(raw)
				if err != nil {
					return err
				}
				if err := validCapital(n); err != nil {
					return err
				}
				log(field, fmtCapital(f.Capital), fmtCapital(n))
				f.Capital = n
			case "base_price":
				n, err := incFloat(raw)
				if err != nil {
					return err
				}
				if err := validPrice(n); err != nil {
					return err
				}
				if n != nil {
					ids := []uint{f.ID}
					if paid := sumByFile(tx, "incorporation_payments", ids, "")[f.ID]; paid > *n+sumByFile(tx, "incorporation_charges", ids, "")[f.ID]+incMoneyTol {
						return fmt.Errorf("Ya se cobró %s: el costo no puede ser menor a lo cobrado", money(paid))
					}
				}
				log(field, fmtCapital(f.BasePrice), fmtCapital(n))
				f.BasePrice = n
			case "ruc":
				v, err := incString(raw)
				if err != nil {
					return err
				}
				if v != "" && !incRUCRe.MatchString(v) {
					return errors.New("El RUC debe tener 11 dígitos y empezar con 10, 15, 17 o 20")
				}
				log(field, f.RUC, v)
				f.RUC = v
			case "responsible_id":
				n, err := incFloat(raw)
				if err != nil || n == nil || *n < 1 {
					return errors.New("Elija el responsable del expediente")
				}
				if err := s.checkResponsible(tx, uint(*n)); err != nil {
					return err
				}
				log(field, strconv.Itoa(int(f.ResponsibleID)), strconv.Itoa(int(*n)))
				f.ResponsibleID = uint(*n)
			case "society_type":
				v, err := incString(raw)
				v = strings.ToUpper(v)
				if err != nil || (v != "" && !incSocietyTypes[v]) {
					return errors.New("Tipo de sociedad no válido")
				}
				log(field, f.SocietyType, v)
				f.SocietyType = v
			case "notary_id":
				n, err := incFloat(raw)
				if err != nil {
					return err
				}
				old := ""
				if f.NotaryID != nil {
					old = strconv.Itoa(int(*f.NotaryID))
				}
				if n == nil || *n == 0 {
					f.NotaryID = nil
					log(field, old, "")
				} else {
					var cnt int64
					if err := tx.Model(&models.Notary{}).Where("id = ?", uint(*n)).Count(&cnt).Error; err != nil || cnt == 0 {
						return errors.New("La notaría elegida no existe")
					}
					nid := uint(*n)
					f.NotaryID = &nid
					log(field, old, strconv.Itoa(int(nid)))
				}
			default:
				return fmt.Errorf("El campo «%s» no se puede editar así", field)
			}
		}
		if f.FinishedAt != nil && f.FinishedAt.Before(f.OpenedAt) {
			return errors.New("La fecha de finalización no puede ser anterior a la de apertura")
		}

		if len(in.Stages) > 0 {
			var defs []models.IncorporationStageDef
			if err := tx.Where("plan_id = ? AND active = ?", f.PlanID, true).Find(&defs).Error; err != nil {
				return err
			}
			byKey := map[string]models.IncorporationStageDef{}
			for _, d := range defs {
				byKey[d.Key] = d
			}
			for key, raw := range in.Stages {
				d, ok := byKey[key]
				if !ok || d.Field != "" {
					return fmt.Errorf("La etapa «%s» no existe en este plan", key)
				}
				val, err := normalizeStageValue(d, raw)
				if err != nil {
					return err
				}
				var cur models.IncorporationFileStage
				found := tx.Where("file_id = ? AND stage_def_id = ?", f.ID, d.ID).First(&cur).Error == nil
				if !found {
					cur = models.IncorporationFileStage{FileID: f.ID, StageDefID: d.ID}
				}
				log("stage:"+key, cur.Value, val)
				cur.Value, cur.UpdatedBy = val, &userID
				if err := tx.Save(&cur).Error; err != nil {
					return err
				}
			}
		}

		// Un expediente con RUC y fecha de finalización está terminado; si se borra alguno, vuelve a estar en curso.
		if f.Status == models.IncorporationStatusEnCurso || f.Status == models.IncorporationStatusTerminado {
			next := models.IncorporationStatusEnCurso
			if f.RUC != "" && f.FinishedAt != nil {
				next = models.IncorporationStatusTerminado
			}
			if next == models.IncorporationStatusTerminado && f.Status != next && f.ExpensesConfirmedAt == nil {
				return errors.New("Antes de terminar el expediente confirme los egresos (puede confirmar que no hubo ninguno)")
			}
			if next != f.Status {
				log("status", f.Status, next)
				f.Status = next
			}
		}
		if len(audits) == 0 {
			return nil
		}
		f.RowVersion++
		if err := tx.Save(&f).Error; err != nil {
			return err
		}
		return tx.Create(&audits).Error
	})
	if err != nil {
		return nil, err
	}
	cur, derr := s.dtoByID(id)
	if derr != nil {
		return nil, derr
	}
	if conflict {
		return nil, &IncorporationConflictError{Current: cur}
	}
	return cur, nil
}

func normalizeStageValue(d models.IncorporationStageDef, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	switch d.Kind {
	case models.StageKindStatus:
		for _, o := range d.Options {
			if strings.EqualFold(o, v) {
				return o, nil
			}
		}
		return "", fmt.Errorf("«%s» no es un valor válido para «%s»", v, d.Name)
	case models.StageKindNumber:
		if _, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", ""), 64); err != nil {
			return "", fmt.Errorf("«%s» debe ser un número", d.Name)
		}
		return v, nil
	case models.StageKindDate:
		t, err := parseIncDate(v)
		if err != nil {
			return "", err
		}
		return t.Format(incDateLayout), nil
	default:
		if len([]rune(v)) > 80 {
			return "", fmt.Errorf("«%s» es demasiado largo", d.Name)
		}
		return v, nil
	}
}

// ─────────────────────────────── Estado del expediente ───────────────────────────────

type IncorporationStatusInput struct {
	Version int    `json:"version"`
	Status  string `json:"status"` // abandonado | anulado | en_curso (reabrir)
	Stage   string `json:"stage"`
	Reason  string `json:"reason"`
}

// ChangeStatus abandona, anula o reabre un expediente. Abandonar y anular exigen motivo; el expediente abandonado no
// cuenta como «en curso». Quién puede hacerlo lo decide la ruta (anular y reabrir son del supervisor).
func (s *IncorporationService) ChangeStatus(id uint, in IncorporationStatusInput, userID uint) (*IncorporationFileDTO, error) {
	status := strings.TrimSpace(in.Status)
	reason := strings.TrimSpace(in.Reason)
	switch status {
	case models.IncorporationStatusAbandonado, models.IncorporationStatusAnulado:
		if reason == "" {
			return nil, errors.New("Escriba el motivo")
		}
		if len([]rune(reason)) > 255 {
			return nil, errors.New("El motivo es demasiado largo (máximo 255 caracteres)")
		}
	case models.IncorporationStatusEnCurso:
	default:
		return nil, errors.New("Estado no válido")
	}
	var conflict bool
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var f models.IncorporationFile
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&f, id).Error; err != nil {
			return errors.New("Expediente no encontrado")
		}
		if in.Version != f.RowVersion {
			conflict = true
			return nil
		}
		if status == f.Status {
			return errors.New("El expediente ya está en ese estado")
		}
		if f.Status == models.IncorporationStatusTerminado && status != models.IncorporationStatusAnulado {
			return errors.New("El expediente ya terminó; solo se puede anular")
		}
		now := time.Now()
		old := f.Status
		switch status {
		case models.IncorporationStatusEnCurso:
			f.Status, f.StatusStage, f.StatusReason, f.StatusAt = models.IncorporationStatusEnCurso, "", "", nil
			if f.RUC != "" && f.FinishedAt != nil {
				f.Status = models.IncorporationStatusTerminado
			}
		default:
			f.Status, f.StatusReason, f.StatusAt = status, reason, &now
			f.StatusStage = ""
			if status == models.IncorporationStatusAbandonado {
				f.StatusStage = strings.TrimSpace(in.Stage)
				if len(f.StatusStage) > 40 {
					return errors.New("Etapa no válida")
				}
			}
		}
		f.RowVersion++
		if err := tx.Save(&f).Error; err != nil {
			return err
		}
		detail := f.Status
		if reason != "" {
			detail += ": " + reason
		}
		if len(detail) > 255 {
			detail = detail[:255]
		}
		return tx.Create(&models.IncorporationAudit{FileID: f.ID, UserID: &userID, Field: "status", OldValue: old, NewValue: detail}).Error
	})
	if err != nil {
		return nil, err
	}
	cur, derr := s.dtoByID(id)
	if derr != nil {
		return nil, derr
	}
	if conflict {
		return nil, &IncorporationConflictError{Current: cur}
	}
	return cur, nil
}

// ─────────────────────────────── Empresa del ERP ───────────────────────────────

// LinkCompany enlaza el expediente con una empresa del ERP (companyID > 0) o quita el enlace (0).
func (s *IncorporationService) LinkCompany(id uint, companyID uint, userID uint) (*IncorporationFileDTO, error) {
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var f models.IncorporationFile
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&f, id).Error; err != nil {
			return errors.New("Expediente no encontrado")
		}
		old := ""
		if f.CompanyID != nil {
			old = strconv.Itoa(int(*f.CompanyID))
		}
		nw := ""
		if companyID == 0 {
			if f.Kind == models.IncorporationKindModificacion {
				return errors.New("Una modificación necesita su empresa: cámbiela por otra, pero no la quite")
			}
			f.CompanyID = nil
		} else {
			var c models.Company
			if err := tx.Select("id, business_name").First(&c, companyID).Error; err != nil {
				return errors.New("La empresa elegida no existe")
			}
			f.CompanyID = &companyID
			nw = strconv.Itoa(int(companyID))
		}
		if old == nw {
			return nil
		}
		f.RowVersion++
		if err := tx.Save(&f).Error; err != nil {
			return err
		}
		return tx.Create(&models.IncorporationAudit{FileID: f.ID, UserID: &userID, Field: "company_id", OldValue: old, NewValue: nw}).Error
	})
	if err != nil {
		return nil, err
	}
	return s.dtoByID(id)
}

// CreateCompany da de alta la empresa del expediente cuando ya tiene RUC: si ya existe una empresa con ese RUC la enlaza;
// si no, la crea como cliente externo (el paso a cliente del estudio es la conversión de siempre).
func (s *IncorporationService) CreateCompany(id uint, userID uint) (*IncorporationFileDTO, error) {
	f, err := s.loadFile(database.DB, id)
	if err != nil {
		return nil, err
	}
	if f.CompanyID != nil {
		return nil, errors.New("El expediente ya está enlazado con una empresa")
	}
	if !incRUCRe.MatchString(f.RUC) {
		return nil, errors.New("Primero registre el RUC del expediente")
	}
	var existing models.Company
	if err := database.DB.Select("id").Where("ruc = ?", f.RUC).First(&existing).Error; err == nil {
		return s.LinkCompany(id, existing.ID, userID)
	}
	c, err := NewCompanyService().CreateExternal(ExternalCompanyQuickInput{RUC: f.RUC, BusinessName: f.BusinessName})
	if err != nil {
		return nil, err
	}
	return s.LinkCompany(id, c.ID, userID)
}

// ─────────────────────────────── Datos iniciales ───────────────────────────────

// SeedIncorporation carga los planes y las etapas del piloto (SAC-S virtual) y las notarías conocidas, solo si todavía no hay
// planes. Los demás planes quedan creados pero sin habilitar: cada uno se activa cuando se le defina su recorrido.
func SeedIncorporation(db *gorm.DB) error {
	var n int64
	if err := db.Model(&models.IncorporationPlan{}).Count(&n).Error; err != nil || n > 0 {
		return err
	}
	plans := []models.IncorporationPlan{
		{Code: "ZA", Name: "SAC-S virtual", Scope: "Firma virtual, disponible para todo el Perú", SocietyType: "SACS", NextNumber: 4560, Active: true, Sort: 1},
		{Code: "ZI", Name: "Independiente Arequipa", Scope: "No incluye servicio de contabilidad", SocietyType: "SAC", NextNumber: 3294, Sort: 2},
		{Code: "ZS", Name: "Plan Socio Arequipa", Scope: "Con contrato de contabilidad por 6 meses", SocietyType: "SAC", NextNumber: 2498, Sort: 3},
		{Code: "ZL", Name: "Independiente Lima", Scope: "Distritos habilitados de Lima", SocietyType: "SAC", NextNumber: 6207, Sort: 4},
		{Code: "MF", Name: "Modificaciones", Scope: "Trámites sobre empresas ya constituidas", NextNumber: 5068, Sort: 5},
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for i := range plans {
			if err := tx.Create(&plans[i]).Error; err != nil {
				return err
			}
		}
		za := plans[0].ID
		status := func(o ...string) []string { return o }
		defs := []models.IncorporationStageDef{
			{Key: "links_validacion", Name: "Links de validación", Kind: models.StageKindStatus, Options: status("PENDIENTE", "EN PROCESO", "OK")},
			{Key: "validacion_identidad", Name: "Validación de identidad", Kind: models.StageKindStatus, Options: status("PENDIENTE", "OBSERVADO", "OK")},
			{Key: "objeto_social", Name: "Objeto social", Kind: models.StageKindStatus, Options: status("PENDIENTE", "EN PROCESO", "ENVIADO", "PENDIENTE CONFIRMACION", "OK")},
			{Key: "certificado_digital", Name: "Certificado digital descargado", Kind: models.StageKindStatus, Options: status("PENDIENTE", "OK")},
			{Key: "capital", Name: "Monto de capital", Kind: models.StageKindNumber, Field: "capital"},
			{Key: "acto_constitutivo", Name: "Acto constitutivo", Kind: models.StageKindStatus, Options: status("PENDIENTE", "BORRADOR ENVIADO", "ENVIADO", "OK")},
			{Key: "firma_digital", Name: "Firma digital", Kind: models.StageKindStatus, Options: status("PENDIENTE", "OK")},
			{Key: "pago_sunarp", Name: "Pago SUNARP", Kind: models.StageKindStatus, Options: status("PENDIENTE", "OK")},
			{Key: "titulo", Name: "N.º de título", Kind: models.StageKindText},
			{Key: "aprobado_rrpp", Name: "Aprobado RRPP", Kind: models.StageKindStatus, Options: status("PENDIENTE", "OBSERVADO", "LIQUIDADO", "REINGRESADO", "OK")},
			{Key: "ruc", Name: "RUC", Kind: models.StageKindText, Field: "ruc"},
			{Key: "fecha_finalizacion", Name: "Fecha de finalización", Kind: models.StageKindDate, Field: "finished_at"},
		}
		for i := range defs {
			defs[i].PlanID, defs[i].Sort, defs[i].Active = za, (i+1)*10, true
			if err := tx.Create(&defs[i]).Error; err != nil {
				return err
			}
		}
		for _, name := range []string{"Holgado", "Vilca", "Morote", "Más Cárdenas", "Begazo", "Torres", "Linares"} {
			if err := tx.Create(&models.Notary{Name: name, Active: true}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// incHistoryNames devuelve una función que traduce los ids guardados en el historial (responsable, empresa, notaría) a nombres.
func incHistoryNames(audits []models.IncorporationAudit) func(field, value string) string {
	ids := map[string]map[uint]bool{"responsible_id": {}, "company_id": {}, "notary_id": {}}
	for _, a := range audits {
		if set, ok := ids[a.Field]; ok {
			for _, v := range []string{a.OldValue, a.NewValue} {
				if n, err := strconv.ParseUint(v, 10, 64); err == nil && n > 0 {
					set[uint(n)] = true
				}
			}
		}
	}
	keys := func(m map[uint]bool) []uint {
		r := make([]uint, 0, len(m))
		for k := range m {
			r = append(r, k)
		}
		return r
	}
	names := map[string]map[uint]string{"responsible_id": {}, "company_id": {}, "notary_id": {}}
	if k := keys(ids["responsible_id"]); len(k) > 0 {
		var us []models.User
		database.DB.Unscoped().Select("id, name").Where("id IN ?", k).Find(&us)
		for _, u := range us {
			names["responsible_id"][u.ID] = u.Name
		}
	}
	if k := keys(ids["company_id"]); len(k) > 0 {
		var cs []models.Company
		database.DB.Unscoped().Select("id, business_name").Where("id IN ?", k).Find(&cs)
		for _, c := range cs {
			names["company_id"][c.ID] = c.BusinessName
		}
	}
	if k := keys(ids["notary_id"]); len(k) > 0 {
		var ns []models.Notary
		database.DB.Select("id, name").Where("id IN ?", k).Find(&ns)
		for _, n := range ns {
			names["notary_id"][n.ID] = n.Name
		}
	}
	return func(field, value string) string {
		if m, ok := names[field]; ok {
			if n, err := strconv.ParseUint(value, 10, 64); err == nil {
				if name, ok := m[uint(n)]; ok {
					return name
				}
			}
		}
		return value
	}
}

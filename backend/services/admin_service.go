package services

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Área Administración: control de cumpleaños de gerentes y calendario propio (independiente del contable).

type AdminService struct{}

func NewAdminService() *AdminService { return &AdminService{} }

// AdminBirthdayRow una empresa del estudio con su gerente y la fecha de nacimiento (vacía si no se registró).
type AdminBirthdayRow struct {
	CompanyID        uint   `json:"company_id"`
	Code             string `json:"code"`
	RUC              string `json:"ruc"`
	BusinessName     string `json:"business_name"`
	ManagerName      string `json:"manager_name"`
	ManagerBirthDate string `json:"manager_birth_date"`
}

// Cumpleaños: días hasta los que se avisa «próximamente» y tope de filas por página.
const (
	birthdaySoonDays   = 7
	birthdayMaxPerPage = 200
)

// BirthdayListParams filtros y paginación de la lista de cumpleaños. Today (AAAA-MM-DD) es la fecha del usuario en
// hora de Lima; si viene vacía o inválida se usa la de hoy en Lima.
type BirthdayListParams struct {
	Q       string
	Filter  string // all | today | week | month | missing
	Today   string
	Page    int
	PerPage int
}

// BirthdayCounts totales de las insignias de los filtros (sobre todas las empresas, sin la búsqueda).
type BirthdayCounts struct {
	All     int `json:"all"`
	Today   int `json:"today"`
	Soon    int `json:"soon"` // entre 1 y 7 días
	Missing int `json:"missing"`
}

type BirthdayListResult struct {
	Rows       []AdminBirthdayRow
	Total      int
	Page       int
	PerPage    int
	TotalPages int
	Counts     BirthdayCounts
}

// birthdayDaysUntil días que faltan para el próximo cumpleaños (0 = hoy); -1 si no hay fecha. Quien nació un 29 de
// febrero celebra el 28 en los años no bisiestos. Trabaja con fechas de calendario, sin hora ni zona.
func birthdayDaysUntil(birth string, today time.Time) int {
	b, err := time.Parse("2006-01-02", birth)
	if err != nil {
		return -1
	}
	day := func(year int) time.Time {
		d := b.Day()
		if b.Month() == time.February && d == 29 && !(year%4 == 0 && (year%100 != 0 || year%400 == 0)) {
			d = 28
		}
		return time.Date(year, b.Month(), d, 0, 0, 0, 0, time.UTC)
	}
	t := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	next := day(t.Year())
	if next.Before(t) {
		next = day(t.Year() + 1)
	}
	return int(next.Sub(t).Hours() / 24)
}

func birthdayToday(raw string) time.Time {
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(raw)); err == nil {
		return t
	}
	return time.Now().UTC().Add(-5 * time.Hour) // Lima = UTC-5, sin horario de verano
}

// ListBirthdays empresas visibles del estudio (activas, no eliminadas), con o sin fecha registrada: filtra, busca,
// ordena por próximo cumpleaños (las sin fecha al final, por razón social) y devuelve solo la página pedida.
func (s *AdminService) ListBirthdays(p BirthdayListParams) (*BirthdayListResult, error) {
	var companies []models.Company
	q := database.DB.Model(&models.Company{}).Select("id, internal_code, ruc, business_name, manager_name, manager_birth_date")
	q = scopeVisibleCompanies(q, "companies").Order("business_name ASC")
	if err := q.Find(&companies).Error; err != nil {
		return nil, err
	}

	today := birthdayToday(p.Today)
	type item struct {
		row  AdminBirthdayRow
		days int
	}
	var matched []item
	counts := BirthdayCounts{All: len(companies)}
	needle := strings.ToLower(strings.TrimSpace(p.Q))
	for _, c := range companies {
		row := AdminBirthdayRow{
			CompanyID:        c.ID,
			Code:             strings.TrimSpace(c.InternalCode),
			RUC:              strings.TrimSpace(c.RUC),
			BusinessName:     strings.TrimSpace(c.BusinessName),
			ManagerName:      strings.TrimSpace(c.ManagerName),
			ManagerBirthDate: formatManagerBirth(c.ManagerBirthDate),
		}
		days := birthdayDaysUntil(row.ManagerBirthDate, today)
		switch {
		case days < 0:
			counts.Missing++
		case days == 0:
			counts.Today++
		case days <= birthdaySoonDays:
			counts.Soon++
		}

		if needle != "" && !strings.Contains(strings.ToLower(row.BusinessName+" "+row.RUC+" "+row.ManagerName), needle) {
			continue
		}
		ok := true
		switch p.Filter {
		case "today":
			ok = days == 0
		case "week":
			ok = days >= 0 && days <= birthdaySoonDays
		case "month":
			ok = row.ManagerBirthDate != "" && row.ManagerBirthDate[5:7] == today.Format("01")
		case "missing":
			ok = days < 0
		}
		if ok {
			matched = append(matched, item{row, days})
		}
	}

	// Primero los próximos cumpleaños; al final las empresas sin fecha. A igual día se conserva el orden por razón social.
	sort.SliceStable(matched, func(i, j int) bool {
		a, b := matched[i].days, matched[j].days
		if a < 0 || b < 0 {
			return a >= 0 && b < 0
		}
		return a < b
	})

	perPage := p.PerPage
	if perPage <= 0 {
		perPage = 20
	}
	if perPage > birthdayMaxPerPage {
		perPage = birthdayMaxPerPage
	}
	total := len(matched)
	totalPages := (total + perPage - 1) / perPage
	page := p.Page
	if page < 1 {
		page = 1
	}
	if totalPages > 0 && page > totalPages {
		page = totalPages
	}
	from := (page - 1) * perPage
	if from > total {
		from = total
	}
	to := from + perPage
	if to > total {
		to = total
	}
	rows := make([]AdminBirthdayRow, 0, to-from)
	for _, it := range matched[from:to] {
		rows = append(rows, it.row)
	}
	return &BirthdayListResult{Rows: rows, Total: total, Page: page, PerPage: perPage, TotalPages: totalPages, Counts: counts}, nil
}

// ─────────────────────────── Calendario de Administración ───────────────────────────

var (
	adminEventColors = map[string]bool{"green": true, "blue": true, "amber": true, "red": true, "violet": true, "slate": true}
	adminEventTimeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

// AdminEventDTO evento tal como lo ve la pantalla (fecha como AAAA-MM-DD).
type AdminEventDTO struct {
	ID          uint   `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	EventDate   string `json:"event_date"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	Color       string `json:"color"`
}

// AdminEventInput datos de un evento nuevo o editado.
type AdminEventInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	EventDate   string `json:"event_date"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	Color       string `json:"color"`
}

func eventDTO(e models.AdminCalendarEvent) AdminEventDTO {
	return AdminEventDTO{
		ID: e.ID, Title: e.Title, Description: e.Description,
		EventDate: e.EventDate.In(time.Local).Format("2006-01-02"),
		StartTime: e.StartTime, EndTime: e.EndTime, Color: e.Color,
	}
}

func parseEventInput(in AdminEventInput) (*models.AdminCalendarEvent, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("escriba el título del evento")
	}
	if len([]rune(title)) > 200 {
		return nil, fmt.Errorf("el título es demasiado largo (máximo 200 caracteres)")
	}
	date, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.EventDate), time.Local)
	if err != nil {
		return nil, fmt.Errorf("la fecha del evento no es válida")
	}
	start, end := strings.TrimSpace(in.StartTime), strings.TrimSpace(in.EndTime)
	for _, t := range []string{start, end} {
		if t != "" && !adminEventTimeRe.MatchString(t) {
			return nil, fmt.Errorf("la hora debe tener el formato HH:MM")
		}
	}
	if start == "" && end != "" {
		return nil, fmt.Errorf("indique la hora de inicio")
	}
	if start != "" && end != "" && end < start {
		return nil, fmt.Errorf("la hora de fin no puede ser anterior a la de inicio")
	}
	color := strings.TrimSpace(in.Color)
	if color == "" {
		color = "green"
	}
	if !adminEventColors[color] {
		return nil, fmt.Errorf("el color no es válido")
	}
	return &models.AdminCalendarEvent{
		Title: title, Description: strings.TrimSpace(in.Description), EventDate: date,
		StartTime: start, EndTime: end, Color: color,
	}, nil
}

// ListEvents eventos entre dos fechas (AAAA-MM-DD, ambas incluidas), por fecha y hora.
func (s *AdminService) ListEvents(from, to string) ([]AdminEventDTO, error) {
	f, err1 := time.ParseInLocation("2006-01-02", strings.TrimSpace(from), time.Local)
	t, err2 := time.ParseInLocation("2006-01-02", strings.TrimSpace(to), time.Local)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("indique el rango de fechas (from y to, AAAA-MM-DD)")
	}
	if t.Before(f) {
		return nil, fmt.Errorf("el rango de fechas no es válido")
	}
	if t.Sub(f) > 400*24*time.Hour {
		return nil, fmt.Errorf("el rango de fechas es demasiado largo")
	}
	var rows []models.AdminCalendarEvent
	if err := database.DB.Where("event_date BETWEEN ? AND ?", f, t).
		Order("event_date ASC, start_time ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]AdminEventDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, eventDTO(r))
	}
	return out, nil
}

func (s *AdminService) CreateEvent(in AdminEventInput, userID uint) (*AdminEventDTO, error) {
	ev, err := parseEventInput(in)
	if err != nil {
		return nil, err
	}
	if userID > 0 {
		ev.CreatedBy = &userID
	}
	if err := database.DB.Create(ev).Error; err != nil {
		return nil, err
	}
	dto := eventDTO(*ev)
	return &dto, nil
}

func (s *AdminService) UpdateEvent(id uint, in AdminEventInput) (*AdminEventDTO, error) {
	next, err := parseEventInput(in)
	if err != nil {
		return nil, err
	}
	var ev models.AdminCalendarEvent
	if err := database.DB.First(&ev, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("evento no encontrado")
		}
		return nil, err
	}
	ev.Title, ev.Description, ev.EventDate = next.Title, next.Description, next.EventDate
	ev.StartTime, ev.EndTime, ev.Color = next.StartTime, next.EndTime, next.Color
	if err := database.DB.Save(&ev).Error; err != nil {
		return nil, err
	}
	dto := eventDTO(ev)
	return &dto, nil
}

func (s *AdminService) DeleteEvent(id uint) error {
	res := database.DB.Delete(&models.AdminCalendarEvent{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("evento no encontrado")
	}
	return nil
}

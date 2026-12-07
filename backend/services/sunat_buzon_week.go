package services

import (
	"os"
	"sort"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"
)

// Semana del Buzón SOL con las notificaciones sincronizadas (vista informativa: todavía NO alimenta los paneles de
// cumplimiento, que siguen midiendo las capturas subidas).
//
// Reglas (2026-12-07):
//   - Solo cuentan las NOTIFICACIONES (tipo 2); los mensajes son informativos.
//   - Cada corte (miércoles y sábado, o los del calendario) exige que no queden sin leer las publicadas hasta el día anterior.
//   - Una empresa sin nada que atender sale «sin novedades»: no se cuenta ni a favor ni en contra.
//   - Solo cuentan las publicadas desde BUZON_CONTROL_DESDE; las anteriores se muestran aparte.
//   - SUNAT no dice cuándo se leyó: vale la hora en que una sincronización lo detectó.

const (
	BuzonCorteProgramado   = "programado"    // todavía no llega y no hay nada que atender
	BuzonCortePendiente    = "pendiente"     // hay sin leer y el plazo no vence
	BuzonCorteCumplido     = "cumplido"      // todo leído antes del plazo
	BuzonCorteFueraDeHora  = "fuera_de_hora" // todo leído, pero se detectó después del plazo
	BuzonCorteVencido      = "vencido"       // plazo vencido y quedan sin leer
	BuzonCorteSinNovedades = "sin_novedades" // no hubo nada que atender
	BuzonCorteSinVerificar = "sin_verificar" // no hubo sincronización posterior al corte: no se puede saber
	BuzonCorteSinSync      = "sin_sync"      // la empresa no se puede sincronizar (sin clave o rechazada)
	BuzonCorteNoAplica     = "no_aplica"     // suspendida o «no corresponde»

	buzonControlDesdeDefault = "2026-12-07"
	buzonCorteHoraDefault    = 10*time.Hour + 30*time.Minute
	buzonWeekItemsMax        = 50
)

// BuzonControlDesde primer día cuyas notificaciones cuentan (variable BUZON_CONTROL_DESDE, AAAA-MM-DD).
func BuzonControlDesde() time.Time {
	for _, v := range []string{strings.TrimSpace(os.Getenv("BUZON_CONTROL_DESDE")), buzonControlDesdeDefault} {
		if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

type buzonCut struct {
	date, deadline time.Time
	periodYM       string
	slotIndex      int // casilla de captura (SUNAFIL) que le corresponde en su periodo
}

// buzonWeekCuts los cortes de la semana: las fechas del calendario (actividades de Buzón) y, si no hay ninguna, miércoles y
// sábado a las 10:30.
func buzonWeekCuts(weekStart time.Time) (cuts []buzonCut, fromCalendar bool) {
	end := businessWeekEnd(weekStart)
	periods := []string{weekStart.Format("2006-01")}
	if p := end.Format("2006-01"); p != periods[0] {
		periods = append(periods, p)
	}
	for _, period := range periods {
		acts, err := CalendarActivitiesForType(period, models.CalendarActivitySunatInbox)
		if err != nil {
			continue
		}
		var inWeek []buzonCut
		for _, a := range acts {
			d, err := dueDateForActivity(period, a.DueDay)
			if err != nil || d.Before(weekStart) || d.After(end) {
				continue
			}
			rule, _ := LoadActiveActivityRule(a.ActivityRuleID)
			inWeek = append(inWeek, buzonCut{date: d, deadline: BuildUploadDeadline(d, rule), periodYM: period})
		}
		sort.Slice(inWeek, func(i, j int) bool { return inWeek[i].date.Before(inWeek[j].date) })
		for i := range inWeek {
			inWeek[i].slotIndex = i + 1
		}
		cuts = append(cuts, inWeek...)
	}
	if len(cuts) > 0 {
		return cuts, true
	}
	for i, offset := range []int{2, 5} {
		d := weekStart.AddDate(0, 0, offset)
		cuts = append(cuts, buzonCut{date: d, deadline: d.Add(buzonCorteHoraDefault), periodYM: d.Format("2006-01"), slotIndex: i + 1})
	}
	return cuts, false
}

type buzonNotif struct {
	published time.Time
	read      bool
	readAt    *time.Time // nil con read=true: ya estaba leída cuando se empezó a registrar
}

// evaluateBuzonCut estado de un corte. `notifs` son las notificaciones que cuentan (desde el inicio del control). A cada corte le
// tocan las publicadas desde el día del corte anterior (`prev`) y las de antes que seguían sin leer cuando venció su plazo.
func evaluateBuzonCut(now time.Time, cut, prev buzonCut, notifs []buzonNotif, synced bool, lastSuccess *time.Time) string {
	if !synced {
		return BuzonCorteSinSync
	}
	total, unread := 0, 0
	var lastRead time.Time
	for _, n := range notifs {
		if !n.published.Before(cut.date) { // publicada el día del corte o después: es del siguiente
			continue
		}
		if n.published.Before(prev.date) && n.read && (n.readAt == nil || !n.readAt.After(prev.deadline)) {
			continue // ya se atendió en un corte anterior
		}
		total++
		switch {
		case !n.read:
			unread++
		case n.readAt != nil && n.readAt.After(lastRead):
			lastRead = *n.readAt
		}
	}
	syncedSince := func(t time.Time) bool { return lastSuccess != nil && !lastSuccess.Before(t) }
	switch {
	case total == 0 && now.Before(cut.date):
		return BuzonCorteProgramado
	case total == 0 && !syncedSince(cut.date):
		return BuzonCorteSinVerificar
	case total == 0:
		return BuzonCorteSinNovedades
	case unread == 0 && lastRead.After(cut.deadline):
		return BuzonCorteFueraDeHora
	case unread == 0:
		return BuzonCorteCumplido
	case !now.After(cut.deadline):
		return BuzonCortePendiente
	case !syncedSince(cut.deadline):
		return BuzonCorteSinVerificar
	default:
		return BuzonCorteVencido
	}
}

// ───────────────────────────── Listado semanal ─────────────────────────────

type BuzonWeekItem struct {
	Asunto   string     `json:"asunto"`
	Fecha    *time.Time `json:"fecha,omitempty"`
	Etiqueta string     `json:"etiqueta"`
	Leido    bool       `json:"leido"`
	Urgente  bool       `json:"urgente"`
}

type BuzonWeekDay struct {
	Leidas   int             `json:"leidas"`
	NoLeidas int             `json:"no_leidas"`
	Items    []BuzonWeekItem `json:"items"`
}

type BuzonWeekCutStatus struct {
	Sunat   string `json:"sunat"`
	Sunafil string `json:"sunafil"` // estado de la captura (pendiente, cargado, verificado, observado) o no_aplica
}

type BuzonWeekRow struct {
	CompanyID    uint       `json:"company_id"`
	Code         string     `json:"code"`
	BusinessName string     `json:"business_name"`
	RUC          string     `json:"ruc"`
	Assistant    string     `json:"assistant_username"`
	Synced       bool       `json:"synced"`
	SyncError    string     `json:"sync_error,omitempty"`
	LastSyncAt   *time.Time `json:"last_sync_at,omitempty"`
	// Days lunes a sábado (lo publicado el domingo se suma al sábado).
	Days [6]BuzonWeekDay `json:"days"`
	// Anteriores sin leer publicadas desde el inicio del control y antes de esta semana.
	Anteriores BuzonWeekDay         `json:"anteriores"`
	Antiguas   int                  `json:"antiguas"` // sin leer anteriores al inicio del control (no cuentan)
	Cuts       []BuzonWeekCutStatus `json:"cuts"`
}

type BuzonWeekCutInfo struct {
	Date     string    `json:"date"`
	Deadline time.Time `json:"deadline"`
}

type BuzonWeekMeta struct {
	WeekStart    string             `json:"week_start"`
	Days         []string           `json:"days"`
	Cuts         []BuzonWeekCutInfo `json:"cuts"`
	FromCalendar bool               `json:"from_calendar"`
	ControlDesde string             `json:"control_desde"`
}

type BuzonWeekTotals struct {
	Empresas      int `json:"empresas"`
	ConPendientes int `json:"con_pendientes"`
	Leidas        int `json:"leidas"`
	NoLeidas      int `json:"no_leidas"`
	Vencidas      int `json:"vencidas"`
	SinSync       int `json:"sin_sync"`
}

type BuzonWeekResult struct {
	Meta       BuzonWeekMeta   `json:"meta"`
	Totals     BuzonWeekTotals `json:"totals"`
	Data       []BuzonWeekRow  `json:"data"`
	Total      int             `json:"total"`
	Page       int             `json:"page"`
	PerPage    int             `json:"per_page"`
	TotalPages int             `json:"total_pages"`
}

// BuzonWeekParams filtros; Status: "" todas, "pendientes", "vencidas", "sin_sync".
type BuzonWeekParams struct {
	WeekStart         string
	Q                 string
	Status            string
	AssistantUserID   uint
	SupervisorUserID  uint
	AllowedCompanyIDs []uint
	Page, PerPage     int
}

func (r *BuzonWeekRow) unread() int {
	n := r.Anteriores.NoLeidas
	for _, d := range r.Days {
		n += d.NoLeidas
	}
	return n
}

func (r *BuzonWeekRow) published() int {
	n := 0
	for _, d := range r.Days {
		n += d.Leidas + d.NoLeidas
	}
	return n
}

func (r *BuzonWeekRow) overdue() bool {
	for _, c := range r.Cuts {
		if c.Sunat == BuzonCorteVencido {
			return true
		}
	}
	return false
}

func (d *BuzonWeekDay) add(m models.SunatBuzonMessage) {
	if m.Leido {
		d.Leidas++
	} else {
		d.NoLeidas++
	}
	if len(d.Items) < buzonWeekItemsMax {
		d.Items = append(d.Items, BuzonWeekItem{Asunto: m.Asunto, Fecha: m.FecPublica, Etiqueta: BuzonEtiquetas[m.CodEtiqueta], Leido: m.Leido, Urgente: m.Urgente})
	}
}

// WeekNotifications la semana de las empresas activas del alcance. Primero las que tienen notificaciones sin leer, luego las
// que recibieron alguna en la semana y al final el resto (por código).
func (s *SunatBuzonService) WeekNotifications(p BuzonWeekParams, now time.Time) (*BuzonWeekResult, error) {
	weekStart, err := parseWeekStart(p.WeekStart)
	if err != nil {
		return nil, err
	}
	desde := BuzonControlDesde()
	cuts, fromCalendar := buzonWeekCuts(weekStart)
	prevCuts, _ := buzonWeekCuts(weekStart.AddDate(0, 0, -7))
	lastPrevCut := prevCuts[len(prevCuts)-1]

	res := &BuzonWeekResult{Data: []BuzonWeekRow{}, Meta: BuzonWeekMeta{
		WeekStart: formatWeekStart(weekStart), FromCalendar: fromCalendar, ControlDesde: desde.Format("2006-01-02"),
	}}
	for i := 0; i < 6; i++ {
		res.Meta.Days = append(res.Meta.Days, formatWeekStart(weekStart.AddDate(0, 0, i)))
	}
	for _, c := range cuts {
		res.Meta.Cuts = append(res.Meta.Cuts, BuzonWeekCutInfo{Date: formatWeekStart(c.date), Deadline: c.deadline})
	}
	res.Page, res.PerPage = p.Page, p.PerPage
	if res.Page < 1 {
		res.Page = 1
	}
	if res.PerPage < 1 || res.PerPage > 200 {
		res.PerPage = 20
	}
	if p.AllowedCompanyIDs != nil && len(p.AllowedCompanyIDs) == 0 {
		return res, nil
	}

	q := database.DB.Model(&models.Company{}).Where("companies.client_type = ? AND companies.status = ?", models.CompanyClientTypeEstudio, "activo")
	q = applyCompanyOwnerFilters(q, "companies", p.AssistantUserID, p.SupervisorUserID)
	if p.AllowedCompanyIDs != nil {
		q = q.Where("companies.id IN ?", p.AllowedCompanyIDs)
	}
	if term := strings.TrimSpace(p.Q); len(term) >= 2 {
		like := "%" + term + "%"
		q = q.Where("companies.ruc LIKE ? OR companies.business_name LIKE ?", like, like)
	}
	var companies []models.Company
	if err := q.Preload("Assistant").Order("companies.internal_code ASC").Find(&companies).Error; err != nil {
		return nil, err
	}
	if len(companies) == 0 {
		return res, nil
	}
	ids := make([]uint, 0, len(companies))
	for _, c := range companies {
		ids = append(ids, c.ID)
	}

	states := map[uint]models.SunatBuzonSync{}
	var syncRows []models.SunatBuzonSync
	if err := database.DB.Where("company_id IN ?", ids).Find(&syncRows).Error; err != nil {
		return nil, err
	}
	for _, st := range syncRows {
		states[st.CompanyID] = st
	}

	// Lo sin leer (de cualquier fecha) y lo publicado desde el inicio del control o desde la semana consultada.
	from := desde
	if weekStart.Before(from) {
		from = weekStart
	}
	var msgs []models.SunatBuzonMessage
	if err := database.DB.Omit("raw").
		Where("company_id IN ? AND tipo = ? AND en_buzon = ?", ids, 2, true).
		Where("leido = ? OR fec_publica >= ?", false, from).
		Order("fec_publica DESC").Find(&msgs).Error; err != nil {
		return nil, err
	}
	byCompany := map[uint][]models.SunatBuzonMessage{}
	for _, m := range msgs {
		byCompany[m.CompanyID] = append(byCompany[m.CompanyID], m)
	}

	controls, sunafil, exempt, err := buzonWeekExtras(ids, weekStart, cuts)
	if err != nil {
		return nil, err
	}

	rows := make([]BuzonWeekRow, 0, len(companies))
	nextWeek := weekStart.AddDate(0, 0, 7)
	for _, co := range companies {
		row := BuzonWeekRow{
			CompanyID: co.ID, Code: strings.TrimSpace(co.InternalCode), BusinessName: strings.TrimSpace(co.BusinessName),
			RUC: strings.TrimSpace(co.RUC), Assistant: assistantUsername(co.Assistant),
		}
		st, ok := states[co.ID]
		switch {
		case !ok:
			row.SyncError = "Nunca se sincronizó"
		case st.Status == models.SunatBuzonStatusSinClave:
			row.SyncError = "Sin clave SOL"
		case st.Status == models.SunatBuzonStatusRechazadas:
			row.SyncError = "SUNAT rechazó la clave SOL"
		case st.LastSuccessAt == nil:
			row.SyncError = "Aún no se pudo sincronizar"
		default:
			row.Synced = true
		}
		row.LastSyncAt = st.LastSuccessAt

		var counted []buzonNotif
		for _, m := range byCompany[co.ID] {
			if m.FecPublica == nil {
				continue
			}
			pub := m.FecPublica.In(time.Local)
			if !pub.Before(desde) {
				counted = append(counted, buzonNotif{published: pub, read: m.Leido, readAt: m.LeidoDetectadoAt})
			}
			switch {
			case !pub.Before(weekStart) && pub.Before(nextWeek):
				day := int(pub.Sub(weekStart).Hours() / 24)
				if day > 5 {
					day = 5
				}
				row.Days[day].add(m)
			case pub.Before(weekStart) && !m.Leido && !pub.Before(desde):
				row.Anteriores.add(m)
			case pub.Before(desde) && !m.Leido:
				row.Antiguas++
			}
		}

		for _, cut := range cuts {
			status := BuzonWeekCutStatus{Sunafil: models.SupervisorMailboxStatusPendiente}
			if exempt[cut.periodYM][co.ID] {
				status.Sunat, status.Sunafil = BuzonCorteNoAplica, BuzonCorteNoAplica
			} else {
				switch {
				case cut.date.Before(desde):
					status.Sunat = BuzonCorteNoAplica
				default:
					prev := lastPrevCut
					for _, c := range cuts {
						if c.date.Before(cut.date) {
							prev = c
						}
					}
					status.Sunat = evaluateBuzonCut(now, cut, prev, counted, row.Synced, st.LastSuccessAt)
				}
				if slot, ok := sunafil[buzonSlotKey{controls[cut.periodYM][co.ID], cut.slotIndex}]; ok {
					status.Sunafil = slot
				}
			}
			row.Cuts = append(row.Cuts, status)
		}

		keep := true
		switch p.Status {
		case "pendientes":
			keep = row.unread() > 0
		case "vencidas":
			keep = row.overdue()
		case "sin_sync":
			keep = !row.Synced
		}
		if keep {
			rows = append(rows, row)
		}
	}

	rank := func(r *BuzonWeekRow) int {
		switch {
		case r.unread() > 0:
			return 0
		case r.published() > 0:
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rank(&rows[i]) < rank(&rows[j]) })

	for i := range rows {
		r := &rows[i]
		res.Totals.Empresas++
		if r.unread() > 0 {
			res.Totals.ConPendientes++
		}
		for _, d := range r.Days {
			res.Totals.Leidas += d.Leidas
			res.Totals.NoLeidas += d.NoLeidas
		}
		if r.overdue() {
			res.Totals.Vencidas++
		}
		if !r.Synced {
			res.Totals.SinSync++
		}
	}

	res.Total = len(rows)
	res.TotalPages = (res.Total + res.PerPage - 1) / res.PerPage
	start := (res.Page - 1) * res.PerPage
	if start > len(rows) {
		start = len(rows)
	}
	end := start + res.PerPage
	if end > len(rows) {
		end = len(rows)
	}
	res.Data = rows[start:end]
	return res, nil
}

type buzonSlotKey struct {
	controlID uint
	slotIndex int
}

// buzonWeekExtras controles del mes, estado de las capturas SUNAFIL de la semana y empresas que no aplican, por periodo.
func buzonWeekExtras(ids []uint, weekStart time.Time, cuts []buzonCut) (map[string]map[uint]uint, map[buzonSlotKey]string, map[string]map[uint]bool, error) {
	controls := map[string]map[uint]uint{}
	sunafil := map[buzonSlotKey]string{}
	exempt := map[string]map[uint]bool{}
	var controlIDs []uint
	for _, cut := range cuts {
		period := cut.periodYM
		if _, done := controls[period]; done {
			continue
		}
		controls[period] = map[uint]uint{}
		exempt[period] = notApplicableCompanies(period, models.SupervisorDeclSunatInbox, ids)
		var ctrls []models.SupervisorMonthlyControl
		if err := database.DB.Select("id", "company_id", "suspendida").Where("company_id IN ? AND period_ym = ?", ids, period).Find(&ctrls).Error; err != nil {
			return nil, nil, nil, err
		}
		for _, c := range ctrls {
			controls[period][c.CompanyID] = c.ID
			controlIDs = append(controlIDs, c.ID)
			if c.Suspendida {
				exempt[period][c.CompanyID] = true
			}
		}
	}
	if len(controlIDs) > 0 {
		var slots []models.SupervisorMailboxCaptureSlot
		if err := database.DB.Where("monthly_control_id IN ? AND week_start = ?", controlIDs, weekStart).Find(&slots).Error; err != nil {
			return nil, nil, nil, err
		}
		for _, sl := range slots {
			sunafil[buzonSlotKey{sl.MonthlyControlID, sl.SlotIndex}] = sl.SunafilStatus
		}
	}
	return controls, sunafil, exempt, nil
}

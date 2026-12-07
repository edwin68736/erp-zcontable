package services

import (
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// SUNAT en Buzón SOL se mide con las notificaciones sincronizadas (ya no con capturas): alimenta la tabla, el cumplimiento, los
// indicadores y las tareas del asistente. SUNAFIL sigue con captura. Las semanas anteriores a BUZON_CONTROL_DESDE no cambian.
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

type BuzonWeekRow struct {
	CompanyID  uint       `json:"company_id"`
	Synced     bool       `json:"synced"`
	SyncError  string     `json:"sync_error,omitempty"`
	LastSyncAt *time.Time `json:"last_sync_at,omitempty"`
	// Days lunes a sábado (lo publicado el domingo se suma al sábado).
	Days [6]BuzonWeekDay `json:"days"`
	// Anteriores sin leer publicadas desde el inicio del control y antes de esta semana.
	Anteriores BuzonWeekDay `json:"anteriores"`
	Antiguas   int          `json:"antiguas"` // sin leer anteriores al inicio del control (no cuentan)
	// Cuts estado de SUNAT en cada corte, en el mismo orden que Meta.Cuts.
	Cuts []string `json:"cuts"`
}

type BuzonWeekCutInfo struct {
	Date     string    `json:"date"`
	Deadline time.Time `json:"deadline"`
	// PeriodYM y SlotIndex: la casilla de la tabla de Buzón SOL a la que corresponde este corte.
	PeriodYM  string `json:"period_ym"`
	SlotIndex int    `json:"slot_index"`
}

type BuzonWeekMeta struct {
	WeekStart    string             `json:"week_start"`
	Days         []string           `json:"days"`
	Cuts         []BuzonWeekCutInfo `json:"cuts"`
	FromCalendar bool               `json:"from_calendar"`
	ControlDesde string             `json:"control_desde"`
}

type BuzonWeekResult struct {
	Meta BuzonWeekMeta  `json:"meta"`
	Data []BuzonWeekRow `json:"data"`
}

// BuzonWeekParams empresas a consultar (las que muestra la tabla), recortadas al alcance del usuario.
type BuzonWeekParams struct {
	WeekStart         string
	CompanyIDs        []uint
	AllowedCompanyIDs []uint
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

// BuzonUnreadCompanyIDs consulta de las empresas con notificaciones sin leer que ya cuentan (para filtrar la tabla).
func BuzonUnreadCompanyIDs() *gorm.DB {
	return database.DB.Model(&models.SunatBuzonMessage{}).Select("company_id").
		Where("tipo = ? AND leido = ? AND en_buzon = ? AND fec_publica >= ?", 2, false, true, BuzonControlDesde())
}

// WeekNotifications la semana de notificaciones de las empresas pedidas.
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
		res.Meta.Cuts = append(res.Meta.Cuts, BuzonWeekCutInfo{Date: formatWeekStart(c.date), Deadline: c.deadline, PeriodYM: c.periodYM, SlotIndex: c.slotIndex})
	}

	ids := p.CompanyIDs
	if p.AllowedCompanyIDs != nil {
		inScope := make(map[uint]bool, len(p.AllowedCompanyIDs))
		for _, id := range p.AllowedCompanyIDs {
			inScope[id] = true
		}
		ids = nil
		for _, id := range p.CompanyIDs {
			if inScope[id] {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return res, nil
	}

	// Lo sin leer (de cualquier fecha) y lo publicado desde el inicio del control o desde la semana consultada.
	from := desde
	if weekStart.Before(from) {
		from = weekStart
	}
	data, err := loadBuzonData(ids, from)
	if err != nil {
		return nil, err
	}

	exempt := buzonWeekExempt(ids, cuts)
	nextWeek := weekStart.AddDate(0, 0, 7)
	for _, id := range ids {
		row := BuzonWeekRow{CompanyID: id}
		row.Synced, row.SyncError, row.LastSyncAt = data.sync(id)

		for _, m := range data.msgs[id] {
			if m.FecPublica == nil {
				continue
			}
			pub := m.FecPublica.In(time.Local)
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

		counted := data.counted(id, desde)
		for _, cut := range cuts {
			if exempt[cut.periodYM][id] || cut.date.Before(desde) {
				row.Cuts = append(row.Cuts, BuzonCorteNoAplica)
				continue
			}
			row.Cuts = append(row.Cuts, evaluateBuzonCut(now, cut, previousCut(cuts, cut, lastPrevCut), counted, row.Synced, row.LastSyncAt))
		}
		res.Data = append(res.Data, row)
	}
	return res, nil
}

// buzonWeekExempt empresas suspendidas o marcadas «no corresponde», por periodo de los cortes.
func buzonWeekExempt(ids []uint, cuts []buzonCut) map[string]map[uint]bool {
	exempt := map[string]map[uint]bool{}
	for _, cut := range cuts {
		if _, done := exempt[cut.periodYM]; done {
			continue
		}
		exempt[cut.periodYM] = notApplicableCompanies(cut.periodYM, models.SupervisorDeclSunatInbox, ids)
		var suspended []uint
		_ = database.DB.Model(&models.SupervisorMonthlyControl{}).
			Where("company_id IN ? AND period_ym = ? AND suspendida = ?", ids, cut.periodYM, true).Pluck("company_id", &suspended).Error
		for _, id := range suspended {
			exempt[cut.periodYM][id] = true
		}
	}
	return exempt
}

// previousCut el corte anterior a `cut`: otro de la misma semana o el último de la semana pasada.
func previousCut(cuts []buzonCut, cut, lastOfPreviousWeek buzonCut) buzonCut {
	prev := lastOfPreviousWeek
	for _, c := range cuts {
		if c.date.Before(cut.date) {
			prev = c
		}
	}
	return prev
}

// buzonData notificaciones y estado de sincronización de un grupo de empresas.
type buzonData struct {
	states map[uint]models.SunatBuzonSync
	msgs   map[uint][]models.SunatBuzonMessage
}

// loadBuzonData lo sin leer (de cualquier fecha) y lo publicado desde `from`.
func loadBuzonData(ids []uint, from time.Time) (buzonData, error) {
	data := buzonData{states: map[uint]models.SunatBuzonSync{}, msgs: map[uint][]models.SunatBuzonMessage{}}
	var states []models.SunatBuzonSync
	if err := database.DB.Where("company_id IN ?", ids).Find(&states).Error; err != nil {
		return data, err
	}
	for _, st := range states {
		data.states[st.CompanyID] = st
	}
	var msgs []models.SunatBuzonMessage
	if err := database.DB.Omit("raw").
		Where("company_id IN ? AND tipo = ? AND en_buzon = ?", ids, 2, true).
		Where("leido = ? OR fec_publica >= ?", false, from).
		Order("fec_publica DESC").Find(&msgs).Error; err != nil {
		return data, err
	}
	for _, m := range msgs {
		data.msgs[m.CompanyID] = append(data.msgs[m.CompanyID], m)
	}
	return data, nil
}

// sync si la empresa se puede medir con el buzón y, si no, por qué.
func (d buzonData) sync(id uint) (synced bool, reason string, lastSuccess *time.Time) {
	st, ok := d.states[id]
	switch {
	case !ok:
		return false, "Nunca se sincronizó", nil
	case st.Status == models.SunatBuzonStatusSinClave:
		return false, "Sin clave SOL", st.LastSuccessAt
	case st.Status == models.SunatBuzonStatusRechazadas:
		return false, "SUNAT rechazó la clave SOL", st.LastSuccessAt
	case st.LastSuccessAt == nil:
		return false, "Aún no se pudo sincronizar", nil
	}
	return true, "", st.LastSuccessAt
}

// counted las notificaciones que cuentan para los cortes (publicadas desde el inicio del control).
func (d buzonData) counted(id uint, desde time.Time) []buzonNotif {
	var out []buzonNotif
	for _, m := range d.msgs[id] {
		if m.FecPublica == nil {
			continue
		}
		if pub := m.FecPublica.In(time.Local); !pub.Before(desde) {
			out = append(out, buzonNotif{published: pub, read: m.Leido, readAt: m.LeidoDetectadoAt})
		}
	}
	return out
}

// ───────────────────── SUNAT en las casillas y en el cumplimiento ─────────────────────

// SunatInboxStatusNoAplica lado SUNAT sin nada que atender: no cuenta en el resumen.
const SunatInboxStatusNoAplica = "no_aplica"

// buzonAutoWeek semanas en las que SUNAT ya no se captura: lo dicen las notificaciones.
func buzonAutoWeek(weekStart time.Time) bool {
	return !businessWeekEnd(weekStart).Before(BuzonControlDesde())
}

type buzonSunat struct {
	status   string // BuzonCorte*
	deadline time.Time
}

// buzonSunatByWeek estado de SUNAT según el buzón: semana (lunes) → empresa → número de carga. Solo trae las semanas
// que ya se miden con notificaciones; las que no están siguen con captura.
func buzonSunatByWeek(periodYM string, ids []uint, weekStarts []time.Time, now time.Time) map[string]map[uint]map[int]buzonSunat {
	out := map[string]map[uint]map[int]buzonSunat{}
	var auto []time.Time
	for _, ws := range weekStarts {
		if buzonAutoWeek(ws) {
			auto = append(auto, ws)
			out[formatWeekStart(ws)] = map[uint]map[int]buzonSunat{}
		}
	}
	if len(auto) == 0 || len(ids) == 0 {
		return out
	}
	desde := BuzonControlDesde()
	data, err := loadBuzonData(ids, desde)
	if err != nil {
		log.Printf("[sunat_inbox] no se pudieron leer las notificaciones: %v", err)
		return out
	}
	for _, ws := range auto {
		cuts, fromCalendar := buzonWeekCuts(ws)
		prevCuts, _ := buzonWeekCuts(ws.AddDate(0, 0, -7))
		exempt := buzonWeekExempt(ids, cuts)
		week := out[formatWeekStart(ws)]
		for _, id := range ids {
			synced, _, lastSuccess := data.sync(id)
			counted := data.counted(id, desde)
			slots := map[int]buzonSunat{}
			for _, cut := range cuts {
				// En una semana que cruza dos meses, cada periodo mira solo sus fechas del calendario.
				if fromCalendar && cut.periodYM != periodYM {
					continue
				}
				state := buzonSunat{status: BuzonCorteNoAplica, deadline: cut.deadline}
				if !exempt[cut.periodYM][id] && !cut.date.Before(desde) {
					state.status = evaluateBuzonCut(now, cut, previousCut(cuts, cut, prevCuts[len(prevCuts)-1]), counted, synced, lastSuccess)
				}
				slots[cut.slotIndex] = state
			}
			week[id] = slots
		}
	}
	return out
}

// buzonTimeliness el veredicto de cumplimiento que equivale a cada estado del buzón.
func buzonTimeliness(status string) string {
	switch status {
	case BuzonCorteCumplido:
		return TimelinessOnTime
	case BuzonCorteFueraDeHora:
		return TimelinessLate
	case BuzonCorteVencido:
		return TimelinessMissing
	case BuzonCorteSinNovedades, BuzonCorteNoAplica, "":
		return TimelinessExempt
	}
	// Por venir, con plazo, sin verificar o sin poder sincronizar: todavía no está hecho.
	return TimelinessPending
}

// side la casilla SUNAT tal como la muestra la tabla. Lo automático no lo verifica el supervisor.
func (b buzonSunat) side() SunatInboxMailboxSide {
	if b.status == "" {
		b.status = BuzonCorteNoAplica
	}
	status := models.SupervisorMailboxStatusPendiente
	switch b.status {
	case BuzonCorteCumplido, BuzonCorteFueraDeHora:
		status = models.SupervisorMailboxStatusVerificado
	case BuzonCorteSinNovedades, BuzonCorteNoAplica:
		status = SunatInboxStatusNoAplica
	}
	side := SunatInboxMailboxSide{Status: status, Buzon: b.status, Timeliness: UploadTimelinessDTO{Timeliness: buzonTimeliness(b.status)}}
	if !b.deadline.IsZero() {
		deadline := b.deadline
		side.Timeliness.DueAt = &deadline
	}
	return side
}

// applyBuzonSunat reemplaza el lado SUNAT de las casillas de una semana que ya se mide con notificaciones.
func applyBuzonSunat(slots []SunatInboxCaptureSlot, byWeek map[string]map[uint]map[int]buzonSunat, weekStart time.Time, companyID uint) {
	week, auto := byWeek[formatWeekStart(weekStart)]
	if !auto {
		return
	}
	for i := range slots {
		slots[i].Sunat = week[companyID][slots[i].SlotIndex].side()
	}
}

// withBuzonSunat lo mismo para la casilla que se devuelve tras subir, verificar u observar SUNAFIL.
func withBuzonSunat(dto SunatInboxCaptureSlot, periodYM string, companyID uint, weekStart time.Time) SunatInboxCaptureSlot {
	slots := []SunatInboxCaptureSlot{dto}
	applyBuzonSunat(slots, buzonSunatByWeek(periodYM, []uint{companyID}, []time.Time{weekStart}, time.Now()), weekStart, companyID)
	return slots[0]
}

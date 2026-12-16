package services

import (
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SUNAT en Buzón SOL se mide con las notificaciones sincronizadas (ya no con capturas): alimenta la tabla, el cumplimiento, los
// indicadores y las tareas del asistente. SUNAFIL sigue con captura. Las semanas anteriores a BUZON_CONTROL_DESDE no cambian.
//
// Reglas (2026-12-10): el control es DIARIO, de lunes a sábado (el domingo no se trabaja).
//   - Solo cuentan las NOTIFICACIONES (tipo 2); los mensajes son informativos.
//   - Cada notificación se atiende el día en que SUNAT la publica; si sale después de las 18:00 o en domingo, el siguiente día de
//     trabajo. Ese día termina a las 18:00.
//   - Leída ese día = cumplida. No hay «lectura tardía»: si se leyó al día siguiente, esa notificación queda como no leída ese
//     día (la hora de lectura se guarda y se muestra, para saber que sí se leyó, pero después).
//   - Un día sin notificaciones sale «sin novedades»: no se cuenta ni a favor ni en contra.
//   - Solo cuentan las publicadas desde BUZON_CONTROL_DESDE; las anteriores se muestran aparte.
//   - SUNAT no dice cuándo se leyó: vale la hora en que una sincronización lo detectó. La sincronización de la madrugada
//     (antes de las 7:00) cierra el día anterior, porque de noche nadie lee.
//   - Un día cerrado se guarda como foto (SunatBuzonDayLog) y ya no se recalcula: el historial no cambia después.

const (
	BuzonCorteProgramado   = "programado"    // día por venir sin nada que atender
	BuzonCortePendiente    = "pendiente"     // hay sin leer y el día aún no cierra
	BuzonCorteCumplido     = "cumplido"      // todo leído dentro del día
	BuzonCorteVencido      = "vencido"       // el día cerró y quedaron sin leer
	BuzonCorteSinNovedades = "sin_novedades" // no hubo nada que atender
	BuzonCorteSinVerificar = "sin_verificar" // no hubo sincronización posterior al cierre: no se puede saber
	BuzonCorteSinSync      = "sin_sync"      // la empresa no se puede sincronizar (sin clave o rechazada)
	BuzonCorteNoAplica     = "no_aplica"     // suspendida, «no corresponde» o antes del inicio del control

	buzonControlDesdeDefault = "2026-12-07"
	buzonCierre              = 18 * time.Hour // hora en que termina el día de control
	buzonGraciaCierre        = 13 * time.Hour // hasta las 7:00 del día siguiente se acepta la lectura que detecta la sincronización de la madrugada
	buzonWeekItemsMax        = 50
	buzonWeekDays            = 6 // lunes a sábado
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

// buzonDate el día calendario a medianoche (hora local).
func buzonDate(t time.Time) time.Time {
	y, m, d := t.In(time.Local).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// buzonDueDay el día en que hay que leer una notificación: el de su publicación; si salió después del cierre o en domingo, el
// siguiente día de trabajo.
func buzonDueDay(published time.Time) time.Time {
	pub := published.In(time.Local)
	day := buzonDate(pub)
	if !pub.Before(day.Add(buzonCierre)) {
		day = day.AddDate(0, 0, 1)
	}
	for day.Weekday() == time.Sunday {
		day = day.AddDate(0, 0, 1)
	}
	return day
}

// buzonWeekDates lunes a sábado de la semana que empieza en `weekStart`.
func buzonWeekDates(weekStart time.Time) [buzonWeekDays]time.Time {
	var out [buzonWeekDays]time.Time
	for i := range out {
		out[i] = weekStart.AddDate(0, 0, i)
	}
	return out
}

// buzonDayIndex posición (0 = lunes) de `day` en la semana; -1 si no es de esa semana, 5 para el domingo.
func buzonDayIndex(weekStart, day time.Time) int {
	for i := 0; i < 7; i++ {
		if weekStart.AddDate(0, 0, i).Format("2006-01-02") == day.Format("2006-01-02") {
			return min(i, buzonWeekDays-1)
		}
	}
	return -1
}

// buzonPeriodDays los días de control de un mes (lunes a sábado desde el inicio del control).
func buzonPeriodDays(periodYM string) []time.Time {
	first, err := time.ParseInLocation("2006-01", periodYM, time.Local)
	if err != nil {
		return nil
	}
	desde := BuzonControlDesde()
	var out []time.Time
	for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Sunday && !d.Before(desde) {
			out = append(out, d)
		}
	}
	return out
}

type buzonNotif struct {
	published time.Time
	read      bool
	readAt    *time.Time // nil con read=true: ya estaba leída cuando se empezó a registrar
}

// readInDay si la notificación estaba leída dentro del día que le tocaba (no hay lectura tardía).
func (n buzonNotif) readInDay(day time.Time) bool {
	return n.read && (n.readAt == nil || !n.readAt.After(day.Add(buzonCierre+buzonGraciaCierre)))
}

// evaluateBuzonDay estado de un día de control. `notifs` son las notificaciones que cuentan (desde el inicio del control).
func evaluateBuzonDay(now, day time.Time, notifs []buzonNotif, synced bool, lastSuccess *time.Time) string {
	if !synced {
		return BuzonCorteSinSync
	}
	total, unread := 0, 0
	for _, n := range notifs {
		if !buzonDueDay(n.published).Equal(day) {
			continue
		}
		total++
		if !n.readInDay(day) {
			unread++
		}
	}
	syncedSince := func(t time.Time) bool { return lastSuccess != nil && !lastSuccess.Before(t) }
	closing := day.Add(buzonCierre)
	switch {
	case total == 0 && now.Before(day):
		return BuzonCorteProgramado
	case total == 0 && !syncedSince(day):
		return BuzonCorteSinVerificar
	case total == 0:
		return BuzonCorteSinNovedades
	case unread == 0:
		return BuzonCorteCumplido
	case !now.After(closing):
		return BuzonCortePendiente
	case !syncedSince(closing):
		return BuzonCorteSinVerificar
	default:
		return BuzonCorteVencido
	}
}

// buzonWeekEstado la columna Estado: el de hoy en la semana en curso, el resumen de los días en una semana pasada y
// «programado» en una futura.
func buzonWeekEstado(days [buzonWeekDays]string, weekStart, now time.Time) string {
	today := buzonDate(now)
	if today.Before(weekStart) {
		return BuzonCorteProgramado
	}
	if i := buzonDayIndex(weekStart, today); i >= 0 {
		return days[i]
	}
	has := map[string]bool{}
	for _, s := range days {
		has[s] = true
	}
	for _, s := range []string{BuzonCorteVencido, BuzonCorteSinSync, BuzonCorteSinVerificar, BuzonCortePendiente, BuzonCorteCumplido, BuzonCorteSinNovedades} {
		if has[s] {
			return s
		}
	}
	if has[BuzonCorteProgramado] {
		return BuzonCorteProgramado
	}
	return BuzonCorteNoAplica
}

// ───────────────────────────── Listado semanal ─────────────────────────────

type BuzonWeekItem struct {
	Asunto   string     `json:"asunto"`
	Fecha    *time.Time `json:"fecha,omitempty"`
	Etiqueta string     `json:"etiqueta"`
	Leido    bool       `json:"leido"` // leída hoy en SUNAT
	// LeidoEnDia leída dentro del día que le tocaba; LeidoAt cuándo la detectó una sincronización (nil si no se sabe).
	LeidoEnDia bool       `json:"leido_en_dia"`
	LeidoAt    *time.Time `json:"leido_at,omitempty"`
	// YaLeida estaba leída cuando se empezó a registrar la empresa: no se sabe cuándo se leyó.
	YaLeida bool `json:"ya_leida,omitempty"`
	Urgente bool `json:"urgente"`
}

type BuzonWeekDay struct {
	// Leidas leídas dentro de su día; NoLeidas las demás (sin leer, o leídas después de su día).
	Leidas   int             `json:"leidas"`
	NoLeidas int             `json:"no_leidas"`
	Estado   string          `json:"estado"` // BuzonCorte*
	Items    []BuzonWeekItem `json:"items"`
}

type BuzonWeekRow struct {
	CompanyID  uint       `json:"company_id"`
	Synced     bool       `json:"synced"`
	SyncError  string     `json:"sync_error,omitempty"`
	LastSyncAt *time.Time `json:"last_sync_at,omitempty"`
	// Days lunes a sábado: lo publicado el domingo o después de las 18:00 cuenta para el siguiente día de trabajo.
	Days [buzonWeekDays]BuzonWeekDay `json:"days"`
	// Anteriores sin leer publicadas desde el inicio del control y antes de esta semana.
	Anteriores BuzonWeekDay `json:"anteriores"`
	Antiguas   int          `json:"antiguas"` // sin leer anteriores al inicio del control (no cuentan)
	// Estado el de hoy (semana en curso) o el resumen de la semana (semana pasada): BuzonCorte*.
	Estado string `json:"estado"`
}

type BuzonWeekMeta struct {
	WeekStart    string   `json:"week_start"`
	Days         []string `json:"days"`
	ControlDesde string   `json:"control_desde"`
	CierreHora   string   `json:"cierre_hora"` // «18:00»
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

func (d *BuzonWeekDay) add(m models.SunatBuzonMessage, due time.Time) {
	inDay := buzonNotif{read: m.Leido, readAt: m.LeidoDetectadoAt}.readInDay(due)
	if inDay {
		d.Leidas++
	} else {
		d.NoLeidas++
	}
	if len(d.Items) < buzonWeekItemsMax {
		d.Items = append(d.Items, BuzonWeekItem{
			Asunto: m.Asunto, Fecha: m.FecPublica, Etiqueta: BuzonEtiquetas[m.CodEtiqueta],
			Leido: m.Leido, LeidoEnDia: inDay, LeidoAt: m.LeidoDetectadoAt, YaLeida: m.Leido && m.LeidoDetectadoAt == nil, Urgente: m.Urgente,
		})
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
	dates := buzonWeekDates(weekStart)

	res := &BuzonWeekResult{Data: []BuzonWeekRow{}, Meta: BuzonWeekMeta{
		WeekStart: formatWeekStart(weekStart), ControlDesde: desde.Format("2006-01-02"),
		CierreHora: time.Time{}.Add(buzonCierre).Format("15:04"),
	}}
	for _, d := range dates {
		res.Meta.Days = append(res.Meta.Days, formatWeekStart(d))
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

	exempt := buzonExempt(ids, dates[:])
	logs := loadBuzonDayLogs(ids, dates[:])
	var newLogs []models.SunatBuzonDayLog
	for _, id := range ids {
		row := BuzonWeekRow{CompanyID: id}
		row.Synced, row.SyncError, row.LastSyncAt = data.sync(id)

		// Los días ya cerrados salen de su foto guardada, no de lo que hoy diga el buzón.
		var logged [buzonWeekDays]*models.SunatBuzonDayLog
		for i, day := range dates {
			if lg, ok := logs[id][day.Format("2006-01-02")]; ok && !exempt[day.Format("2006-01")][id] && !day.Before(desde) {
				lg := lg
				logged[i] = &lg
			}
		}

		for _, m := range data.msgs[id] {
			if m.FecPublica == nil {
				continue
			}
			pub := m.FecPublica.In(time.Local)
			due := buzonDueDay(pub)
			switch i := buzonDayIndex(weekStart, due); {
			case i >= 0 && due.Weekday() != time.Sunday:
				if logged[i] == nil {
					row.Days[i].add(m, due)
				}
			case due.Before(weekStart) && !m.Leido && !pub.Before(desde):
				row.Anteriores.add(m, due)
			case pub.Before(desde) && !m.Leido:
				row.Antiguas++
			}
		}

		counted := data.counted(id, desde)
		var states [buzonWeekDays]string
		for i, day := range dates {
			state := BuzonCorteNoAplica
			switch {
			case logged[i] != nil:
				state = logged[i].Estado
				row.Days[i] = dayFromLog(*logged[i])
			case !exempt[day.Format("2006-01")][id] && !day.Before(desde):
				state = evaluateBuzonDay(now, day, counted, row.Synced, row.LastSyncAt)
				if buzonDayFinal(now, day, state, row.LastSyncAt) {
					newLogs = append(newLogs, dayToLog(id, day, state, row.Days[i], row.LastSyncAt, now))
				}
			}
			row.Days[i].Estado, states[i] = state, state
		}
		row.Estado = buzonWeekEstado(states, weekStart, now)
		res.Data = append(res.Data, row)
	}
	saveBuzonDayLogs(newLogs)
	return res, nil
}

// buzonDayFinal si el día ya no puede cambiar: cerró (18:00 más la gracia de la madrugada) y una sincronización posterior al
// cierre confirmó cómo quedó.
func buzonDayFinal(now, day time.Time, estado string, lastSuccess *time.Time) bool {
	switch estado {
	case BuzonCorteCumplido, BuzonCorteVencido, BuzonCorteSinNovedades:
	default:
		return false
	}
	return now.After(day.Add(buzonCierre+buzonGraciaCierre)) && lastSuccess != nil && !lastSuccess.Before(day.Add(buzonCierre))
}

func dayToLog(companyID uint, day time.Time, estado string, d BuzonWeekDay, lastSync *time.Time, now time.Time) models.SunatBuzonDayLog {
	items, _ := json.Marshal(d.Items)
	return models.SunatBuzonDayLog{
		CompanyID: companyID, Day: day.Format("2006-01-02"), Estado: estado,
		Leidas: d.Leidas, NoLeidas: d.NoLeidas, Items: string(items), LastSync: lastSync, ClosedAt: now,
	}
}

func dayFromLog(lg models.SunatBuzonDayLog) BuzonWeekDay {
	d := BuzonWeekDay{Leidas: lg.Leidas, NoLeidas: lg.NoLeidas, Estado: lg.Estado}
	if lg.Items != "" {
		_ = json.Unmarshal([]byte(lg.Items), &d.Items)
	}
	return d
}

// loadBuzonDayLogs las fotos de los días pedidos: empresa → día (AAAA-MM-DD).
func loadBuzonDayLogs(ids []uint, days []time.Time) map[uint]map[string]models.SunatBuzonDayLog {
	out := map[uint]map[string]models.SunatBuzonDayLog{}
	keys := make([]string, 0, len(days))
	for _, d := range days {
		keys = append(keys, d.Format("2006-01-02"))
	}
	var rows []models.SunatBuzonDayLog
	if err := database.DB.Where("company_id IN ? AND day IN ?", ids, keys).Find(&rows).Error; err != nil {
		log.Printf("buzón: no se pudieron leer las fotos de días cerrados: %v", err)
		return out
	}
	for _, r := range rows {
		if out[r.CompanyID] == nil {
			out[r.CompanyID] = map[string]models.SunatBuzonDayLog{}
		}
		out[r.CompanyID][r.Day] = r
	}
	return out
}

// saveBuzonDayLogs guarda las fotos de los días que acaban de quedar cerrados. Si otra consulta ya la guardó, no se pisa.
func saveBuzonDayLogs(logs []models.SunatBuzonDayLog) {
	if len(logs) == 0 {
		return
	}
	if err := database.DB.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&logs, 200).Error; err != nil {
		log.Printf("buzón: no se pudieron guardar las fotos de días cerrados: %v", err)
	}
}

// buzonExempt empresas suspendidas o marcadas «no corresponde», por periodo de los días dados.
func buzonExempt(ids []uint, days []time.Time) map[string]map[uint]bool {
	exempt := map[string]map[uint]bool{}
	for _, day := range days {
		period := day.Format("2006-01")
		if _, done := exempt[period]; done {
			continue
		}
		exempt[period] = notApplicableCompanies(period, models.SupervisorDeclSunatInbox, ids)
		var suspended []uint
		_ = database.DB.Model(&models.SupervisorMonthlyControl{}).
			Where("company_id IN ? AND period_ym = ? AND suspendida = ?", ids, period, true).Pluck("company_id", &suspended).Error
		for _, id := range suspended {
			exempt[period][id] = true
		}
	}
	return exempt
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

// counted las notificaciones que cuentan para los días de control (publicadas desde el inicio del control).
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

// buzonAutoWeek semanas en las que SUNAT ya no se captura: lo dicen las notificaciones, día por día.
func buzonAutoWeek(weekStart time.Time) bool {
	return !businessWeekEnd(weekStart).Before(BuzonControlDesde())
}

// buzonTimeliness el veredicto de cumplimiento que equivale al estado de un día. Solo hay «tarea» los días con notificaciones.
func buzonTimeliness(status string) string {
	switch status {
	case BuzonCorteCumplido:
		return TimelinessOnTime
	case BuzonCorteVencido:
		return TimelinessMissing
	case BuzonCorteSinNovedades, BuzonCorteNoAplica, BuzonCorteProgramado, "":
		return TimelinessExempt
	}
	// Por leer, sin verificar o sin poder sincronizar: todavía no está hecho.
	return TimelinessPending
}

// verdictNone no hay unidad que contar (SUNAT de una semana medida por días: cada día se cuenta aparte).
const verdictNone = ""

// buzonDayVerdicts el veredicto de cada día de control del mes de cada empresa (solo los días que son tarea). Las empresas
// exentas (suspendidas o «no corresponde») no tienen.
func buzonDayVerdicts(periodYM string, ids []uint, exempt map[uint]bool, now time.Time) map[uint][]string {
	out := map[uint][]string{}
	days := buzonPeriodDays(periodYM)
	if len(days) == 0 || len(ids) == 0 {
		return out
	}
	desde := BuzonControlDesde()
	data, err := loadBuzonData(ids, desde)
	if err != nil {
		return out
	}
	for _, id := range ids {
		if exempt[id] {
			continue
		}
		synced, _, lastSuccess := data.sync(id)
		if !synced {
			// No se puede saber qué publicó SUNAT: queda UNA tarea pendiente (no una por día) hasta que se corrija la clave.
			out[id] = []string{TimelinessPending}
			continue
		}
		counted := data.counted(id, desde)
		for _, day := range days {
			if v := buzonTimeliness(evaluateBuzonDay(now, day, counted, synced, lastSuccess)); v != TimelinessExempt {
				out[id] = append(out[id], v)
			}
		}
	}
	return out
}

// buzonAutoSide el lado SUNAT de una casilla de una semana medida por días: no hay captura ni veredicto por casilla.
func buzonAutoSide() SunatInboxMailboxSide {
	return SunatInboxMailboxSide{
		Status:     SunatInboxStatusNoAplica,
		Buzon:      BuzonCorteNoAplica,
		Timeliness: UploadTimelinessDTO{Timeliness: TimelinessExempt},
	}
}

// applyBuzonSunat reemplaza el lado SUNAT de las casillas de una semana que ya se mide con notificaciones.
func applyBuzonSunat(slots []SunatInboxCaptureSlot, weekStart time.Time) {
	if !buzonAutoWeek(weekStart) {
		return
	}
	for i := range slots {
		slots[i].Sunat = buzonAutoSide()
	}
}

// withBuzonSunat lo mismo para la casilla que se devuelve tras subir, verificar u observar SUNAFIL.
func withBuzonSunat(dto SunatInboxCaptureSlot, weekStart time.Time) SunatInboxCaptureSlot {
	slots := []SunatInboxCaptureSlot{dto}
	applyBuzonSunat(slots, weekStart)
	return slots[0]
}

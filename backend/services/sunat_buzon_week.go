package services

import (
	"os"
	"sort"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Notificaciones sincronizadas dentro de la tabla de Buzón SOL (informativo: todavía NO alimenta los paneles de cumplimiento,
// que siguen midiendo las capturas subidas).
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

	exempt := buzonWeekExempt(ids, cuts)
	nextWeek := weekStart.AddDate(0, 0, 7)
	for _, id := range ids {
		row := BuzonWeekRow{CompanyID: id}
		st, ok := states[id]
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
		for _, m := range byCompany[id] {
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
			if exempt[cut.periodYM][id] || cut.date.Before(desde) {
				row.Cuts = append(row.Cuts, BuzonCorteNoAplica)
				continue
			}
			prev := lastPrevCut
			for _, c := range cuts {
				if c.date.Before(cut.date) {
					prev = c
				}
			}
			row.Cuts = append(row.Cuts, evaluateBuzonCut(now, cut, prev, counted, row.Synced, st.LastSuccessAt))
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

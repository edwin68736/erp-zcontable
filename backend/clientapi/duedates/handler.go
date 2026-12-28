package duedates

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"

	"github.com/gofiber/fiber/v3"
)

// Handler GET /due-dates.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /due-dates.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/due-dates", d.Guards.Session, d.Guards.Company, h.Get)
}

var monthNames = [...]string{"", "enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}

const iso = "2006-01-02"

// rangeFromQuery from y to (AAAA-MM-DD); por defecto desde hoy hasta 60 días después.
func rangeFromQuery(c fiber.Ctx, today time.Time) (time.Time, time.Time, bool) {
	loc := rules.LimaLocation()
	from, to := today, today.AddDate(0, 0, 60)
	if s := strings.TrimSpace(c.Query("from")); s != "" {
		t, err := time.ParseInLocation(iso, s, loc)
		if err != nil {
			return from, to, false
		}
		from = t
		to = t.AddDate(0, 0, 60)
	}
	if s := strings.TrimSpace(c.Query("to")); s != "" {
		t, err := time.ParseInLocation(iso, s, loc)
		if err != nil || t.Before(from) {
			return from, to, false
		}
		to = t
	}
	return from, to, true
}

// chargePeriod periodo (AAAA-MM) del que cuelga el vencimiento de un cargo: el de su liquidación; si no tiene, el mes de
// servicio; si tampoco, el mes de emisión.
func chargePeriod(ch chargeRow) string {
	if _, err := time.Parse("2006-01", ch.LiquidationPeriod); err == nil {
		return ch.LiquidationPeriod
	}
	if _, err := time.Parse("2006-01", ch.ServiceMonth); err == nil {
		return ch.ServiceMonth
	}
	return ch.IssueDate.In(rules.LimaLocation()).Format("2006-01")
}

// Get vencimientos de la empresa activa.
//
// SUNAT: sale del cronograma oficial (sunat_official_due_date_rows) por último dígito del RUC. Si el ERP todavía no tiene
// el cronograma del año (hoy solo está el 2026; la tabla no tiene columna de año) o no hay fechas en el rango, la lista de
// SUNAT queda vacía: nunca se inventan fechas.
// TODO: cuando el ERP cargue el cronograma 2027 y distinga las obligaciones (PDT 621, PLAME…), rotular cada fila con su obligación.
//
// Honorarios: cada cargo con saldo vence el último día del mes de su liquidación (o su due_date si algún flujo lo fijó). Los
// vencidos se listan siempre, aunque estén antes del rango.
func (h *Handler) Get(c fiber.Ctx) error {
	now := h.d.Now()
	today := rules.Today(now)
	from, to, ok := rangeFromQuery(c, today)
	if !ok {
		return kernel.BadRequest(c, "invalid_range", "El rango de fechas no es válido.")
	}
	companyID := kernel.CompanyID(c)
	ruc, found, err := h.r.RUC(companyID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !found {
		return kernel.NotFound(c)
	}
	out := DueDatesDTO{From: from.Format(iso), To: to.Format(iso), Items: []ItemDTO{}}

	if digit, ok := rules.RUCLastDigit(ruc); ok {
		out.RUCLastDigit = &digit
		rows, err := h.r.Cronograma()
		if err != nil {
			return kernel.ServerError(c, err)
		}
		for _, row := range rows {
			d, ok := rules.CronogramaDate(row.DatesJSON, digit)
			if !ok || d.Before(from) || d.After(to) {
				continue
			}
			info := rules.FeeDueInfo(d, today, 1) // el cronograma siempre «tiene saldo»: solo se quiere el rótulo de días
			out.Items = append(out.Items, ItemDTO{Kind: "sunat",
				Title: fmt.Sprintf("Declaración y pago mensual SUNAT · periodo %s", monthNames[row.Month%13]),
				Date:  d.Format(iso), Status: info.State, Label: info.Label, Days: info.Days})
		}
	}

	charges, err := h.r.PendingCharges(companyID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	for _, ch := range charges {
		var due time.Time
		if ch.DueDate != nil {
			due = rules.Today(*ch.DueDate)
		} else if d, ok := rules.FeeDueDate(chargePeriod(ch)); ok {
			due = d
		} else {
			continue
		}
		info := rules.FeeDueInfo(due, today, ch.BalanceAmount)
		if info.State == rules.DueNone {
			continue
		}
		if info.State != rules.DueOverdue && (due.Before(from) || due.After(to)) {
			continue
		}
		out.Items = append(out.Items, ItemDTO{Kind: "honorarios", Title: "Honorarios del estudio", Date: due.Format(iso),
			Status: info.State, Label: info.Label, Days: info.Days, Amount: rules.Money(ch.BalanceAmount), Number: ch.Number})
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Date < out.Items[j].Date })
	return kernel.OK(c, out)
}

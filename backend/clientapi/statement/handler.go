package statement

import (
	"fmt"
	"strings"
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"

	"github.com/gofiber/fiber/v3"
)

// Handler rutas /statement.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /statement y GET /statement/pdf.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/statement", d.Guards.Session, d.Guards.Company, kernel.Audit(d, "statement.view"), h.Get)
	r.Get("/statement/pdf", d.Guards.Session, d.Guards.Company, kernel.Audit(d, "statement.pdf"), h.PDF)
}

var monthNames = [...]string{"", "Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio", "Julio", "Agosto", "Septiembre", "Octubre", "Noviembre", "Diciembre"}

func monthLabel(t time.Time) string { return fmt.Sprintf("%s %d", monthNames[t.Month()], t.Year()) }

// resolvePeriod period=AAAA-MM o date_from/date_to; por defecto el mes actual en Lima. Devuelve el rango inclusive.
func resolvePeriod(c fiber.Ctx, now time.Time) (PeriodDTO, time.Time, time.Time, bool) {
	loc := rules.LimaLocation()
	const iso = "2006-01-02"
	if p := strings.TrimSpace(c.Query("period")); p != "" {
		t, err := time.ParseInLocation("2006-01", p, loc)
		if err != nil {
			return PeriodDTO{}, time.Time{}, time.Time{}, false
		}
		to := t.AddDate(0, 1, -1)
		return PeriodDTO{Kind: "month", Label: monthLabel(t), From: t.Format(iso), To: to.Format(iso)}, t, to, true
	}
	if f, tt := strings.TrimSpace(c.Query("date_from")), strings.TrimSpace(c.Query("date_to")); f != "" || tt != "" {
		from, err1 := time.ParseInLocation(iso, f, loc)
		to, err2 := time.ParseInLocation(iso, tt, loc)
		if err1 != nil || err2 != nil || to.Before(from) {
			return PeriodDTO{}, time.Time{}, time.Time{}, false
		}
		return PeriodDTO{Kind: "range", Label: from.Format("02/01/2006") + " – " + to.Format("02/01/2006"),
			From: from.Format(iso), To: to.Format(iso)}, from, to, true
	}
	n := rules.Today(now)
	first := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, loc)
	to := first.AddDate(0, 1, -1)
	return PeriodDTO{Kind: "month", Label: monthLabel(first), From: first.Format(iso), To: to.Format(iso)}, first, to, true
}

func strp(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// computed el estado de cuenta ya calculado para un periodo: todas las filas del periodo (sin paginar).
type computed struct {
	Company companyRow
	Summary SummaryDTO
	Rows    []MovementDTO
}

// compute arma el estado de cuenta de la empresa para el periodo [from, to]. found=false si la empresa no existe.
func (h *Handler) compute(companyID uint, from, to time.Time) (c computed, found bool, err error) {
	co, err := h.r.Company(companyID)
	if err != nil || co == nil {
		return computed{}, false, err
	}
	charges, err := h.r.Charges(companyID)
	if err != nil {
		return computed{}, false, err
	}
	ids := make([]uint, 0, len(charges))
	for _, ch := range charges {
		ids = append(ids, ch.ID)
	}
	details, err := h.r.ItemDetails(ids)
	if err != nil {
		return computed{}, false, err
	}
	allocs, err := h.r.Allocations(companyID, ids)
	if err != nil {
		return computed{}, false, err
	}

	ledger := buildLedger(charges, details, allocs)
	var opening, sumCharges, sumPayments float64
	var rows []MovementDTO
	running := 0.0
	for _, e := range ledger {
		running = rules.Round2(running + e.charge - e.payment)
		switch {
		case e.date.Before(from):
			opening = running
		case e.date.After(to):
			// posterior al periodo: no se muestra
		default:
			sumCharges += e.charge
			sumPayments += e.payment
			m := MovementDTO{Date: e.date.Format("2006-01-02"), Kind: e.kind, Number: strp(e.number), Detail: e.detail,
				Method: strp(e.method), Reference: strp(e.reference), Balance: rules.Money(running)}
			if e.charge > 0 {
				s := rules.Money(e.charge)
				m.Charge = &s
			}
			if e.payment > 0 {
				s := rules.Money(e.payment)
				m.Payment = &s
			}
			rows = append(rows, m)
		}
	}
	closing := rules.Round2(opening + sumCharges - sumPayments)
	return computed{Company: *co, Rows: rows, Summary: SummaryDTO{OpeningBalance: rules.Money(opening),
		Charges: rules.Money(sumCharges), Payments: rules.Money(sumPayments), ClosingBalance: rules.Money(closing)}}, true, nil
}

// Get estado de cuenta de la empresa activa.
func (h *Handler) Get(c fiber.Ctx) error {
	companyID := kernel.CompanyID(c)
	period, from, to, ok := resolvePeriod(c, h.d.Now())
	if !ok {
		return kernel.BadRequest(c, "invalid_period", "El periodo indicado no es válido.")
	}
	st, found, err := h.compute(companyID, from, to)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !found {
		return kernel.NotFound(c)
	}
	rows := st.Rows
	page, per := kernel.ParsePage(c)
	total := len(rows)
	start := (page - 1) * per
	if start > total {
		start = total
	}
	end := start + per
	if end > total {
		end = total
	}
	pageRows := rows[start:end]
	if pageRows == nil {
		pageRows = []MovementDTO{}
	}
	return kernel.OK(c, StatementDTO{
		Company:     CompanyDTO{RUC: st.Company.RUC, BusinessName: st.Company.BusinessName},
		Period:      period,
		Summary:     st.Summary,
		Movements:   pageRows,
		Pagination:  kernel.NewPagination(page, per, total),
		GeneratedAt: h.d.Now(),
	})
}

// PDF estado de cuenta en PDF del periodo pedido (mismos parámetros que GET /statement: period o date_from/date_to), generado en
// el servidor (D-4) con TODAS las filas del periodo, sin paginar. Solo honorarios; los impuestos no son deuda con el estudio.
func (h *Handler) PDF(c fiber.Ctx) error {
	companyID := kernel.CompanyID(c)
	period, from, to, ok := resolvePeriod(c, h.d.Now())
	if !ok {
		return kernel.BadRequest(c, "invalid_period", "El periodo indicado no es válido.")
	}
	data, found, err := h.buildPDF(companyID, period, from, to)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if !found {
		return kernel.NotFound(c)
	}
	return kernel.SendPDF(c, "estado-de-cuenta-"+period.From+".pdf", data)
}

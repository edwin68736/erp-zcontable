package settlements

import (
	"strconv"
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"

	"github.com/gofiber/fiber/v3"
)

// Handler rutas /settlements.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta las rutas de liquidaciones.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/settlements", d.Guards.Session, d.Guards.Company, h.List)
	r.Get("/settlements/:id", d.Guards.Session, d.Guards.Company, kernel.Audit(d, "settlement.view"), h.Detail)
	r.Get("/settlements/:id/pdf", d.Guards.Session, d.Guards.Company, h.PDF)
}

var monthNames = [...]string{"", "Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio", "Julio", "Agosto", "Septiembre", "Octubre", "Noviembre", "Diciembre"}

func periodDTO(ym, fallback string) PeriodDTO {
	if t, err := time.Parse("2006-01", ym); err == nil {
		return PeriodDTO{YM: ym, Label: monthNames[t.Month()] + " " + strconv.Itoa(t.Year())}
	}
	return PeriodDTO{YM: ym, Label: fallback}
}

func stateLabel(state string, moved bool) string {
	switch state {
	case rules.PayPagada:
		return "Pagada"
	case rules.PayParcial:
		return "Parcial"
	}
	if moved {
		return "Cerrada con saldo"
	}
	return "Pendiente"
}

func paymentDTO(s settlementRow, agg paymentAgg) PaymentDTO {
	p := rules.SettlementPaymentFor(rules.SettlementPaymentInput{
		Status: s.Status, TotalHonorarios: s.TotalHonorarios, LinkedCharges: agg.LinkedCharges,
		LinkedBalance: agg.LinkedBalance, LinkedPaid: agg.LinkedPaid, SnapshotBalance: agg.Snapshot,
	})
	out := PaymentDTO{State: p.State, StateLabel: stateLabel(p.State, p.MovedToNext), Total: rules.Money(p.Total),
		Paid: rules.Money(p.Paid), Balance: rules.Money(p.Balance), MovedToNext: p.MovedToNext}
	if p.MovedToNext {
		out.Note = "Liquidación cerrada: el saldo pasó a la siguiente liquidación."
	}
	if p.State == rules.PayPagada && agg.LastPaidAt != nil {
		d := rules.DateOnly(*agg.LastPaidAt)
		out.PaidAt = &d
	}
	return out
}

// List liquidaciones emitidas o cerradas de la empresa activa, con su estado de pago.
func (h *Handler) List(c fiber.Ctx) error {
	page, per := kernel.ParsePage(c)
	rows, total, err := h.r.List(kernel.CompanyID(c), c.Query("status"), page, per)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	ids := make([]uint, 0, len(rows))
	for _, s := range rows {
		ids = append(ids, s.ID)
	}
	aggs, err := h.r.Payments(ids)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := make([]ItemDTO, 0, len(rows))
	for _, s := range rows {
		out = append(out, ItemDTO{ID: s.ID, Number: s.Number, Period: periodDTO(s.LiquidationPeriod, s.PeriodLabel),
			Status: s.Status, IssuedAt: rules.DateOnly(s.IssueDate), Payment: paymentDTO(s, aggs[s.ID])})
	}
	return kernel.List(c, out, kernel.NewPagination(page, per, total))
}

func parseID(c fiber.Ctx) (uint, bool) {
	n, err := strconv.ParseUint(c.Params("id"), 10, 64)
	return uint(n), err == nil && n > 0
}

// Detail honorarios (con su estado de pago) e impuestos del mes (informativo). Borrador, anulada o de otra empresa: 404.
func (h *Handler) Detail(c fiber.Ctx) error {
	id, ok := parseID(c)
	if !ok {
		return kernel.NotFound(c)
	}
	s, err := h.r.One(kernel.CompanyID(c), id)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if s == nil {
		return kernel.NotFound(c)
	}
	lines, err := h.r.Lines(s.ID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	aggs, err := h.r.Payments([]uint{s.ID})
	if err != nil {
		return kernel.ServerError(c, err)
	}
	fl := make([]FeeLineDTO, 0, len(lines))
	for _, l := range lines {
		fl = append(fl, FeeLineDTO{Concept: l.Concept, Period: l.PeriodYM, Amount: rules.Money(l.Amount)})
	}
	out := DetailDTO{
		ID: s.ID, Number: s.Number, Period: periodDTO(s.LiquidationPeriod, s.PeriodLabel), Status: s.Status,
		IssuedAt: rules.DateOnly(s.IssueDate), Payment: paymentDTO(*s, aggs[s.ID]),
		Fees: FeesDTO{Lines: fl, Total: rules.Money(s.TotalHonorarios)},
	}
	if tx, ok := rules.ParseTaxes(s.Pdt621JSON); ok {
		t := &TaxesDTO{Informational: true, PaidTo: "SUNAT", Notice: "Estos impuestos se pagan en SUNAT, no al estudio.",
			SalesBase: rules.Money(tx.SalesBase), PurchasesBase: rules.Money(tx.PurchasesBase), IGV: rules.Money(tx.IGV),
			IncomeTax: rules.Money(tx.IncomeTax), Total: rules.Money(tx.Total)}
		if tx.Others > 0 {
			t.Others = rules.Money(tx.Others)
		}
		out.Taxes = t
	}
	return kernel.OK(c, out)
}

// PDF el PDF de la liquidación se guardará al emitirla (D-40) en una carpeta privada y este endpoint solo lo entregará.
// Hoy el ERP lo arma únicamente en el navegador y todavía no lo guarda al emitir, así que responde 404 con un mensaje
// claro (también para borrador, anulada o de otra empresa: la respuesta es la misma). TODO: servir el archivo guardado.
func (h *Handler) PDF(c fiber.Ctx) error {
	if id, ok := parseID(c); ok {
		if s, err := h.r.One(kernel.CompanyID(c), id); err != nil {
			return kernel.ServerError(c, err)
		} else if s != nil {
			return kernel.Fail(c, fiber.StatusNotFound, "pdf_not_available",
				"El PDF de esta liquidación aún no está disponible. Consulte el detalle en la pantalla.")
		}
	}
	return kernel.NotFound(c)
}

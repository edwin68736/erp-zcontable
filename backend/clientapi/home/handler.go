package home

import (
	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"

	"github.com/gofiber/fiber/v3"
)

// Handler GET /home.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /home.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/home", d.Guards.Session, d.Guards.Company, h.Get)
}

// Get honorarios pendientes (saldo), impuestos del mes (solo informativo) y avisos sin leer.
func (h *Handler) Get(c fiber.Ctx) error {
	companyID := kernel.CompanyID(c)
	co, err := h.r.Company(companyID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if co == nil {
		return kernel.NotFound(c)
	}
	charges, err := h.r.Charges(companyID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	pending, count := 0.0, 0
	for _, ch := range charges {
		if ch.CountsTowardBalance() {
			count++
		}
	}
	pending = rules.FeesBalance(charges)

	out := HomeDTO{
		Company:     CompanyDTO{ID: co.ID, RUC: co.RUC, BusinessName: co.BusinessName},
		Fees:        FeesDTO{Pending: rules.Money(pending), Charges: count},
		GeneratedAt: h.d.Now(),
	}
	st, err := h.r.LatestSettlement(companyID)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if st != nil {
		if tx, ok := rules.ParseTaxes(st.Pdt621JSON); ok {
			out.Taxes = &TaxesDTO{Informational: true, PaidTo: "SUNAT", Period: st.LiquidationPeriod,
				SettlementID: st.ID, Total: rules.Money(tx.Total)}
		}
	}
	out.UnreadNotifications, err = h.r.Unread(companyID, kernel.AccountID(c))
	if err != nil {
		return kernel.ServerError(c, err)
	}
	return kernel.OK(c, out)
}

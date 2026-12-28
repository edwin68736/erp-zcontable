package settings

import (
	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"

	"github.com/gofiber/fiber/v3"
)

// Handler GET /settings.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /settings (empresa activa obligatoria).
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/settings", d.Guards.Session, d.Guards.Company, h.Get)
}

func regimeLabel(code string) string {
	switch code {
	case "mype":
		return "MYPE"
	case "rer":
		return "RER"
	case "general":
		return "Régimen General"
	}
	return ""
}

// Get empresa, tipo de cambio y datos del estudio.
func (h *Handler) Get(c fiber.Ctx) error {
	co, err := h.r.Company(kernel.CompanyID(c))
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if co == nil {
		return kernel.NotFound(c)
	}
	firm, err := h.r.Firm()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	app, err := h.r.AppSettings()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	out := SettingsDTO{
		Company: CompanyDTO{RUC: co.RUC, BusinessName: co.BusinessName, TaxRegime: co.TaxRegime,
			TaxRegimeLbl: regimeLabel(co.TaxRegime), IgvRate: co.IgvRate},
		Studio: StudioDTO{Name: firm.Name, RUC: firm.RUC, Address: firm.Address, Phone: firm.Phone, Email: firm.Email,
			LogoURL: firm.LogoURL, WhatsappNumber: app.WhatsappNumber, OfficeHoursText: app.OfficeHoursText},
	}
	if rate, err := h.r.LatestExchangeRate("USD", rules.DateOnly(h.d.Now())); err != nil {
		return kernel.ServerError(c, err)
	} else if rate != nil {
		out.ExchangeRate = &ExchangeRateDTO{Currency: rate.Currency, Date: rate.Date,
			Buy: fmt4(rate.Buy), Sell: fmt4(rate.Sell)}
	}
	return kernel.OK(c, out)
}

func fmt4(v float64) string { return rules.Money4(v) }

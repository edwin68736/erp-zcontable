package compliance

import (
	"strings"
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"

	"github.com/gofiber/fiber/v3"
)

// Handler GET /compliance.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /compliance.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/compliance", d.Guards.Session, d.Guards.Company, h.Get)
}

func dateOrNil(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := rules.DateOnly(*t)
	return &s
}

// Get obligaciones del mes (PDT 621, PLAME/PDT 601 y SIRE) con su estado traducido. Una fila que todavía no existe (el
// control y las declaraciones se crean al abrirlas) se muestra «En proceso», nunca como error.
// TODO: agregar «Vence el …» con el cronograma de SUNAT cuando el ERP distinga las obligaciones y tenga el año 2027.
func (h *Handler) Get(c fiber.Ctx) error {
	ym := strings.TrimSpace(c.Query("period"))
	if ym == "" {
		ym = rules.Today(h.d.Now()).Format("2006-01")
	} else if _, err := time.Parse("2006-01", ym); err != nil {
		return kernel.BadRequest(c, "invalid_period", "El periodo debe tener el formato AAAA-MM.")
	}
	ctrl, err := h.r.Control(kernel.CompanyID(c), ym)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	status := map[string]string{}
	var suspended bool
	var p621 *pdt621Row
	var p601 *pdt601Row
	if ctrl != nil {
		suspended = ctrl.Suspendida
		decls, err := h.r.Declarations(ctrl.ID)
		if err != nil {
			return kernel.ServerError(c, err)
		}
		for _, d := range decls {
			status[d.DeclarationType] = d.Status
		}
		if p621, err = h.r.Pdt621(ctrl.ID); err != nil {
			return kernel.ServerError(c, err)
		}
		if p601, err = h.r.Pdt601(ctrl.ID); err != nil {
			return kernel.ServerError(c, err)
		}
	}

	var declared621, declaredSire, declared601 *time.Time
	if p621 != nil {
		declared621 = p621.FechaDeclaracion
		if strings.EqualFold(p621.EnvioSire, "si") {
			declaredSire = p621.FechaEnvioSire
		}
	}
	sinPlanilla := false
	if p601 != nil {
		declared601, sinPlanilla = p601.FechaDeclaracionPdt, p601.SinPlanilla
	}
	build := func(code, name string, declared *time.Time, sinPlan bool) ItemDTO {
		st := rules.DeclarationState(rules.DeclarationInput{Suspended: suspended, Status: status[code], SinPlanilla: sinPlan,
			Declared: declared != nil && !declared.IsZero()})
		it := ItemDTO{Code: code, Name: name, State: st, StateLabel: rules.DeclarationLabel(st)}
		if st == rules.DeclPresentado {
			it.DeclaredAt = dateOrNil(declared)
		}
		return it
	}
	items := []ItemDTO{
		build("pdt_621", "PDT 621 · IGV y Renta", declared621, false),
		build("pdt_601", "PLAME · Planilla (PDT 601)", declared601, sinPlanilla),
		build("sire", "SIRE · Ventas y compras", declaredSire, false),
	}
	sum := SummaryDTO{}
	for _, it := range items {
		if it.State == rules.DeclNoCorresponde {
			continue
		}
		sum.Total++
		if it.State == rules.DeclPresentado {
			sum.Done++
		}
	}
	return kernel.OK(c, ComplianceDTO{Period: ym, Items: items, Summary: sum})
}

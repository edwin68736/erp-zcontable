package services

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

// Constitución de empresas, fase 6 — Corte: carga inicial de los expedientes que siguen en curso el día del corte (D2).
// La persona pega desde el Excel las filas de UN plan; el sistema las valida con las mismas reglas de la grilla y, si todas
// están bien, las crea conservando el número del Excel. Solo se cargan expedientes en curso (los terminados quedan en el Excel).

const (
	incImportMaxRows  = 300
	incImportApplName = "Por completar (carga inicial)"
)

// IncorporationImportColumn una columna del pegado, en orden.
type IncorporationImportColumn struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"` // text | number | date | status | method
	Options []string `json:"options,omitempty"`
	Fixed   bool     `json:"fixed"`
	Hint    string   `json:"hint,omitempty"`
}

var incImportFixed = []IncorporationImportColumn{
	{Key: "number", Name: "N.º", Kind: "number", Fixed: true, Hint: "El del Excel; vacío = el siguiente del plan"},
	{Key: "business_name", Name: "Razón social", Kind: "text", Fixed: true},
	{Key: "opened_at", Name: "Fecha de apertura", Kind: "date", Fixed: true, Hint: "dd/mm/aaaa"},
	{Key: "province", Name: "Ciudad", Kind: "text", Fixed: true},
	{Key: "applicant", Name: "Solicitante", Kind: "text", Fixed: true, Hint: "Vacío = «Por completar»"},
	{Key: "base_price", Name: "Costo total", Kind: "number", Fixed: true},
	{Key: "advance", Name: "Adelanto cobrado", Kind: "number", Fixed: true, Hint: "Requiere costo total y método"},
	{Key: "advance_method", Name: "Método del adelanto", Kind: "method", Fixed: true, Options: []string{"Yape", "Transferencia", "Efectivo"}},
}

func (s *IncorporationService) importStageDefs(planID uint) ([]models.IncorporationStageDef, error) {
	var defs []models.IncorporationStageDef
	err := database.DB.Where("plan_id = ? AND active = ?", planID, true).Order("sort ASC, id ASC").Find(&defs).Error
	return defs, err
}

// ImportColumns devuelve el orden de columnas que se debe pegar para un plan.
func (s *IncorporationService) ImportColumns(planCode string) ([]IncorporationImportColumn, error) {
	var plan models.IncorporationPlan
	if err := database.DB.Where("code = ?", strings.ToUpper(strings.TrimSpace(planCode))).First(&plan).Error; err != nil {
		return nil, errors.New("Plan no encontrado")
	}
	if plan.Kind != models.IncorporationKindConstitucion {
		return nil, errors.New("La carga inicial es solo para planes de constitución")
	}
	defs, err := s.importStageDefs(plan.ID)
	if err != nil {
		return nil, err
	}
	cols := append([]IncorporationImportColumn{}, incImportFixed...)
	for _, d := range defs {
		c := IncorporationImportColumn{Key: d.Key, Name: d.Name, Kind: d.Kind, Options: d.Options}
		switch d.Field {
		case "finished_at":
			c.Hint = "Déjela vacía: solo se cargan expedientes en curso"
		case "capital":
			c.Kind = "number"
		}
		if d.Kind == models.StageKindDate {
			c.Hint = "dd/mm/aaaa"
		}
		cols = append(cols, c)
	}
	return cols, nil
}

type IncorporationImportInput struct {
	PlanCode      string     `json:"plan_code"`
	ResponsibleID uint       `json:"responsible_id"`
	ValidateOnly  bool       `json:"validate_only"`
	Rows          [][]string `json:"rows"`
}

type IncorporationImportRow struct {
	Line    int      `json:"line"`
	Label   string   `json:"label"`
	Errors  []string `json:"errors"`
	Created string   `json:"created,omitempty"` // código del expediente creado (p. ej. ZS-2480)
	FileID  uint     `json:"file_id,omitempty"`
}

type IncorporationImportResult struct {
	Total   int                      `json:"total"`
	Valid   int                      `json:"valid"`
	Created int                      `json:"created"`
	Rows    []IncorporationImportRow `json:"rows"`
}

var incImportDateRe = regexp.MustCompile(`^(\d{1,2})[/-](\d{1,2})[/-](\d{4})$`)

// incImportDate acepta dd/mm/aaaa (como lo pega Excel) o aaaa-mm-dd.
func incImportDate(v string) (string, error) {
	v = strings.TrimSpace(v)
	if m := incImportDateRe.FindStringSubmatch(v); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
		if t.Day() != d || int(t.Month()) != mo {
			return "", fmt.Errorf("«%s» no es una fecha válida", v)
		}
		v = t.Format(incDateLayout)
	}
	t, err := parseIncDate(v)
	if err != nil {
		return "", fmt.Errorf("«%s» no es una fecha válida (use dd/mm/aaaa)", v)
	}
	return t.Format(incDateLayout), nil
}

func incImportNumber(v string) (float64, error) {
	v = strings.TrimSpace(strings.NewReplacer("S/", "", "s/", "", " ", "", ",", "").Replace(v))
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("«%s» no es un número", v)
	}
	return n, nil
}

type incImportParsed struct {
	number    int
	name      string
	opened    string
	province  string
	applicant string
	price     *float64
	advance   float64
	method    string
	capital   *float64
	ruc       string
	stages    map[string]string
}

// parseImportRow valida una fila pegada contra las columnas del plan; devuelve la fila lista y la lista de problemas.
func parseImportRow(cells []string, plan models.IncorporationPlan, defs []models.IncorporationStageDef) (incImportParsed, []string) {
	var p incImportParsed
	var errs []string
	get := func(i int) string {
		if i < len(cells) {
			return strings.TrimSpace(cells[i])
		}
		return ""
	}
	add := func(format string, a ...interface{}) { errs = append(errs, fmt.Sprintf(format, a...)) }
	if len(cells) > len(incImportFixed)+len(defs) {
		add("Hay más columnas de las esperadas (%d); revise el orden", len(incImportFixed)+len(defs))
	}
	if v := strings.TrimPrefix(strings.ToUpper(get(0)), plan.Code+"-"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 99999999 {
			add("El N.º «%s» no es válido", get(0))
		} else {
			p.number = n
		}
	}
	p.name = get(1)
	if p.name == "" || len([]rune(p.name)) > 200 {
		add("Falta la razón social (hasta 200 caracteres)")
	}
	if d, err := incImportDate(get(2)); err != nil {
		add("Fecha de apertura: %s", err.Error())
	} else if t, _ := parseIncDate(d); t.After(todayLima()) {
		add("La fecha de apertura no puede ser futura")
	} else {
		p.opened = d
	}
	if p.province = get(3); len([]rune(p.province)) > 80 {
		add("La ciudad es demasiado larga")
	}
	if p.applicant = get(4); len([]rune(p.applicant)) > 150 {
		add("El solicitante es demasiado largo")
	}
	if v := get(5); v != "" {
		n, err := incImportNumber(v)
		if err != nil {
			add("Costo total: %s", err.Error())
		} else if err := validPrice(&n); err != nil {
			add("Costo total: %s", err.Error())
		} else {
			p.price = &n
		}
	}
	if v := get(6); v != "" {
		n, err := incImportNumber(v)
		if err != nil || n < 0 {
			add("Adelanto cobrado no es un monto válido")
		} else {
			p.advance = round2(n)
		}
	}
	if v := get(7); v != "" {
		for _, m := range incMethods {
			if strings.EqualFold(m.Label, v) || strings.EqualFold(m.Key, v) {
				p.method = m.Key
			}
		}
		if p.method == "" {
			add("Método del adelanto «%s»: use Yape, Transferencia o Efectivo", v)
		}
	}
	if p.advance > 0 {
		if p.price == nil || *p.price <= 0 {
			add("Con adelanto debe indicar el costo total")
		} else if p.advance > *p.price+incMoneyTol {
			add("El adelanto supera el costo total")
		}
		if p.method == "" {
			add("Con adelanto debe indicar el método (Yape, Transferencia o Efectivo)")
		}
	}
	p.stages = map[string]string{}
	for i, d := range defs {
		raw := get(len(incImportFixed) + i)
		if raw == "" {
			continue
		}
		if d.Kind == models.StageKindDate {
			dv, err := incImportDate(raw)
			if err != nil {
				add("%s: %s", d.Name, err.Error())
				continue
			}
			raw = dv
		}
		switch d.Field {
		case "finished_at":
			add("«%s»: solo se cargan expedientes en curso; déjela vacía", d.Name)
		case "capital":
			n, err := incImportNumber(raw)
			if err != nil {
				add("%s: %s", d.Name, err.Error())
			} else if err := validCapital(&n); err != nil {
				add("%s: %s", d.Name, err.Error())
			} else {
				p.capital = &n
			}
		case "ruc":
			if !incRUCRe.MatchString(raw) {
				add("RUC: debe tener 11 dígitos y empezar con 10, 15, 17 o 20")
			} else {
				p.ruc = raw
			}
		default:
			v, err := normalizeStageValue(d, raw)
			if err != nil {
				add("%s", err.Error())
			} else {
				p.stages[d.Key] = v
			}
		}
	}
	return p, errs
}

// ImportFiles valida (y, si no es solo validación y todo está bien, crea) los expedientes pegados.
func (s *IncorporationService) ImportFiles(in IncorporationImportInput, userID uint) (*IncorporationImportResult, error) {
	var plan models.IncorporationPlan
	if err := database.DB.Where("code = ?", strings.ToUpper(strings.TrimSpace(in.PlanCode))).First(&plan).Error; err != nil {
		return nil, errors.New("Plan no encontrado")
	}
	if plan.Kind != models.IncorporationKindConstitucion {
		return nil, errors.New("La carga inicial es solo para planes de constitución")
	}
	if !plan.Active {
		return nil, errors.New("Este plan todavía no está habilitado")
	}
	if err := s.checkResponsible(database.DB, in.ResponsibleID); err != nil {
		return nil, err
	}
	rows := make([][]string, 0, len(in.Rows))
	lines := make([]int, 0, len(in.Rows))
	for i, r := range in.Rows {
		blank := true
		for _, c := range r {
			if strings.TrimSpace(c) != "" {
				blank = false
				break
			}
		}
		if !blank {
			rows, lines = append(rows, r), append(lines, i+1)
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("No hay filas para cargar: pegue las filas copiadas del Excel")
	}
	if len(rows) > incImportMaxRows {
		return nil, fmt.Errorf("Se pueden cargar hasta %d filas a la vez", incImportMaxRows)
	}
	defs, err := s.importStageDefs(plan.ID)
	if err != nil {
		return nil, err
	}
	var existing []int
	if err := database.DB.Unscoped().Model(&models.IncorporationFile{}).Where("plan_id = ?", plan.ID).Pluck("number", &existing).Error; err != nil {
		return nil, err
	}
	taken := map[int]bool{}
	for _, n := range existing {
		taken[n] = true
	}
	res := &IncorporationImportResult{Total: len(rows), Rows: make([]IncorporationImportRow, len(rows))}
	parsed := make([]incImportParsed, len(rows))
	seen := map[int]int{}
	for i, cells := range rows {
		p, errs := parseImportRow(cells, plan, defs)
		parsed[i] = p
		if p.number > 0 {
			if taken[p.number] {
				errs = append(errs, fmt.Sprintf("Ya existe el expediente %s-%d", plan.Code, p.number))
			}
			if first, dup := seen[p.number]; dup {
				errs = append(errs, fmt.Sprintf("El N.º %d está repetido (fila %d)", p.number, first))
			} else {
				seen[p.number] = lines[i]
			}
		}
		label := p.name
		if label == "" {
			label = "(sin razón social)"
		}
		res.Rows[i] = IncorporationImportRow{Line: lines[i], Label: label, Errors: append([]string{}, errs...)}
		if len(errs) == 0 {
			res.Valid++
		}
	}
	if in.ValidateOnly || res.Valid != res.Total {
		return res, nil
	}
	// Se crean en orden de número (las filas sin número, al final, con el siguiente del plan).
	order := make([]int, len(parsed))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		na, nb := parsed[order[a]].number, parsed[order[b]].number
		if na == 0 || nb == 0 {
			return nb == 0 && na != 0
		}
		return na < nb
	})
	applID, err := s.importApplicantID()
	if err != nil {
		return nil, err
	}
	for _, i := range order {
		p := parsed[i]
		appl := IncorporationApplicantInput{ID: applID}
		if p.applicant != "" {
			appl = IncorporationApplicantInput{Name: p.applicant}
		}
		dto, err := s.CreateFile(IncorporationCreateInput{
			PlanCode: plan.Code, BusinessName: p.name, OpenedAt: p.opened, ResponsibleID: in.ResponsibleID, Applicant: appl,
			Province: p.province, Capital: p.capital, BasePrice: p.price, Number: p.number,
		}, userID)
		if err != nil {
			res.Rows[i].Errors = append(res.Rows[i].Errors, err.Error())
			continue
		}
		res.Rows[i].FileID, res.Rows[i].Created = dto.ID, dto.Code
		fields := map[string]interface{}{}
		if p.ruc != "" {
			fields["ruc"] = p.ruc
		}
		if len(fields) > 0 || len(p.stages) > 0 {
			if _, err := s.UpdateFile(dto.ID, IncorporationUpdateInput{Version: dto.Version, Fields: fields, Stages: p.stages}, userID); err != nil {
				res.Rows[i].Errors = append(res.Rows[i].Errors, "Se creó, pero no se pudieron guardar las etapas: "+err.Error())
			}
		}
		if p.advance > 0 {
			if err := s.AddPayment(dto.ID, IncorporationPaymentInput{Kind: models.IncorporationPaymentAdelanto, Amount: p.advance, PaidAt: p.opened, Method: p.method,
				Notes: "Carga inicial desde el Excel"}, userID); err != nil {
				res.Rows[i].Errors = append(res.Rows[i].Errors, "Se creó, pero no se pudo registrar el adelanto: "+err.Error())
			}
		}
		_ = database.DB.Transaction(func(tx *gorm.DB) error {
			return incAudit(tx, dto.ID, userID, "import", "", "Cargado desde el Excel el día del corte")
		})
		res.Created++
	}
	return res, nil
}

// importApplicantID solicitante genérico para las filas sin solicitante (se corrige después desde la ficha).
func (s *IncorporationService) importApplicantID() (uint, error) {
	var a models.IncorporationApplicant
	if err := database.DB.Where("name = ? AND (document = '' OR document IS NULL)", incImportApplName).First(&a).Error; err == nil {
		return a.ID, nil
	}
	a = models.IncorporationApplicant{Name: incImportApplName}
	if err := database.DB.Create(&a).Error; err != nil {
		return 0, err
	}
	return a.ID, nil
}

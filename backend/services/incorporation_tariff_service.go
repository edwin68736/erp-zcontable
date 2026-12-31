package services

import (
	"errors"
	"fmt"
	"strings"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Tarifario editable (pantalla Tarifario): precios por tramo de capital de cada plan, servicios sueltos (cargos) y costos estándar.

// incPriceOverrides montos editados de un scope (key → monto).
func incPriceOverrides(scope string) map[string]float64 {
	return incPriceOverridesDB(database.DB, scope)
}

// incPriceOverridesDB igual, sobre la conexión o transacción indicada.
func incPriceOverridesDB(db *gorm.DB, scope string) map[string]float64 {
	out := map[string]float64{}
	if db == nil {
		return out
	}
	var rows []models.IncorporationCatalogPrice
	if err := db.Where("scope = ?", scope).Find(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.Key] = r.Amount
	}
	return out
}

// withOverrides copia la lista y pone los montos editados.
func withOverrides(list []IncorporationCatalogItem, scope string) []IncorporationCatalogItem {
	ov := incPriceOverrides(scope)
	out := make([]IncorporationCatalogItem, len(list))
	for i, it := range list {
		if v, ok := ov[it.Key]; ok {
			it.Amount = v
		}
		out[i] = it
	}
	return out
}

// incChargeList cargos adicionales con los montos vigentes.
func incChargeList() []IncorporationCatalogItem { return withOverrides(incChargeConcepts, "charge") }

// incChargeAmount monto vigente de un cargo adicional.
func incChargeAmount(key string) float64 {
	for _, c := range incChargeList() {
		if c.Key == key {
			return c.Amount
		}
	}
	return 0
}

type IncorporationTierDTO struct {
	CapitalTo    float64  `json:"capital_to"`
	Price        float64  `json:"price"`
	ClausesPrice *float64 `json:"clauses_price"`
}

type IncorporationPlanTariffDTO struct {
	PlanCode string                  `json:"plan_code"`
	PlanName string                  `json:"plan_name"`
	Tiers    []IncorporationTierDTO  `json:"tiers"`
	Costs    []IncorporationCostItem `json:"costs"`
}

type IncorporationCostItem struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
}

type IncorporationTariffDTO struct {
	Plans   []IncorporationPlanTariffDTO `json:"plans"`
	Charges []IncorporationCatalogItem   `json:"charges"` // servicios sueltos con monto (los «al costo» no llevan)
}

// Tariff arma todo lo editable: tramos y costos estándar por plan de constitución, y los servicios sueltos.
func (s *IncorporationService) Tariff() (*IncorporationTariffDTO, error) {
	var plans []models.IncorporationPlan
	if err := database.DB.Where("kind = ?", models.IncorporationKindConstitucion).Order("sort ASC, id ASC").Find(&plans).Error; err != nil {
		return nil, err
	}
	out := &IncorporationTariffDTO{Plans: []IncorporationPlanTariffDTO{}, Charges: []IncorporationCatalogItem{}}
	for _, p := range plans {
		var tiers []models.IncorporationPriceTier
		database.DB.Where("plan_id = ?", p.ID).Order("capital_to ASC").Find(&tiers)
		pt := IncorporationPlanTariffDTO{PlanCode: p.Code, PlanName: p.Name, Tiers: []IncorporationTierDTO{}, Costs: []IncorporationCostItem{}}
		for _, t := range tiers {
			pt.Tiers = append(pt.Tiers, IncorporationTierDTO{CapitalTo: t.CapitalTo, Price: t.Price, ClausesPrice: t.ClausesPrice})
		}
		for _, c := range incStandardExpenses(p.Code) {
			pt.Costs = append(pt.Costs, IncorporationCostItem{Key: c.Key, Label: catalogLabel(incExpenseConcepts, c.Key), Amount: c.Amount})
		}
		out.Plans = append(out.Plans, pt)
	}
	for _, c := range incChargeList() {
		if c.Amount > 0 {
			out.Charges = append(out.Charges, c)
		}
	}
	return out, nil
}

// SaveTiers reemplaza los tramos de un plan. Valida: al menos uno, topes crecientes, precios positivos y el precio con cláusulas no menor.
func (s *IncorporationService) SaveTiers(planCode string, in []IncorporationTierDTO, userID uint) error {
	if len(in) == 0 || len(in) > 200 {
		return errors.New("Agregue al menos un tramo (hasta 200)")
	}
	last := 0.0
	for i, t := range in {
		if t.CapitalTo <= 0 || t.CapitalTo > 1e9 || t.CapitalTo <= last {
			return fmt.Errorf("Tramo %d: el capital tope debe ser mayor que el del tramo anterior", i+1)
		}
		if t.Price <= 0 || t.Price > incMaxAmount {
			return fmt.Errorf("Tramo %d: el precio debe ser mayor que cero", i+1)
		}
		if t.ClausesPrice != nil && (*t.ClausesPrice < t.Price || *t.ClausesPrice > incMaxAmount) {
			return fmt.Errorf("Tramo %d: el precio con cláusulas no puede ser menor que el precio normal", i+1)
		}
		last = t.CapitalTo
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		var plan models.IncorporationPlan
		if err := tx.Where("code = ? AND kind = ?", strings.ToUpper(strings.TrimSpace(planCode)), models.IncorporationKindConstitucion).First(&plan).Error; err != nil {
			return errors.New("Plan no encontrado")
		}
		if err := tx.Where("plan_id = ?", plan.ID).Delete(&models.IncorporationPriceTier{}).Error; err != nil {
			return err
		}
		for _, t := range in {
			row := models.IncorporationPriceTier{PlanID: plan.ID, CapitalTo: round2(t.CapitalTo), Price: round2(t.Price)}
			if t.ClausesPrice != nil {
				c := round2(*t.ClausesPrice)
				row.ClausesPrice = &c
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

type IncorporationCatalogPriceInput struct {
	Scope  string             `json:"scope"`   // charge | cost:<PLAN>
	Amount map[string]float64 `json:"amounts"` // clave → monto
}

// SaveCatalogPrices guarda los montos sugeridos de servicios sueltos (scope «charge») o costos estándar de un plan («cost:ZA»).
func (s *IncorporationService) SaveCatalogPrices(in IncorporationCatalogPriceInput, userID uint) error {
	var allowed []IncorporationCatalogItem
	switch {
	case in.Scope == "charge":
		allowed = incChargeConcepts
	case strings.HasPrefix(in.Scope, "cost:"):
		allowed = incStandardExpenses(strings.TrimPrefix(in.Scope, "cost:"))
	default:
		return errors.New("Lista no válida")
	}
	if len(in.Amount) == 0 {
		return errors.New("No hay montos para guardar")
	}
	for k, v := range in.Amount {
		if !catalogHas(allowed, k) {
			return fmt.Errorf("«%s» no es un concepto de esa lista", k)
		}
		if err := checkAmount(v, false); err != nil {
			return err
		}
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		for k, v := range in.Amount {
			row := models.IncorporationCatalogPrice{Scope: in.Scope, Key: k, Amount: round2(v), UpdatedBy: &userID}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "scope"}, {Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"amount", "updated_by"})}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

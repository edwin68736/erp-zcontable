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

// Constitución de empresas — cambio de plan (D9). Un expediente puede pasar de un plan de constitución a otro (Socio ↔ Independiente ↔ SAC-S…).
// Es un evento con fecha y motivo en el historial; el expediente toma el siguiente número del plan nuevo (conserva su historia), las
// etapas que el plan nuevo también tiene se trasladan y el precio se recalcula con el tarifario: SUBE por la diferencia de tramo; si
// BAJA (Independiente → Socio) no se aplica solo: baja cuando se firma el contrato contable (se ajusta desde Dinero).

type IncorporationPlanChangeInput struct {
	Version  int    `json:"version"`
	PlanCode string `json:"plan_code"`
	Reason   string `json:"reason"`
}

// IncorporationPlanChangePreview lo que pasaría al cambiar de plan (para mostrarlo antes de confirmar).
type IncorporationPlanChangePreview struct {
	FromCode    string   `json:"from_code"`
	ToCode      string   `json:"to_code"`
	ToName      string   `json:"to_name"`
	OldPrice    *float64 `json:"old_price"`
	NewPrice    *float64 `json:"new_price"`
	Difference  *float64 `json:"difference"`
	PriceNote   string   `json:"price_note"`
	Kept        []string `json:"kept"`    // etapas que se trasladan
	Dropped     []string `json:"dropped"` // etapas que el plan nuevo no tiene (o con otro valor); quedan anotadas en el historial
	NextNumber  int      `json:"next_number"`
	NewCodeText string   `json:"new_code"`
}

func tierPrice(db *gorm.DB, planID uint, capital float64) (float64, bool) {
	var t models.IncorporationPriceTier
	if err := db.Where("plan_id = ? AND capital_to >= ?", planID, capital).Order("capital_to ASC").First(&t).Error; err != nil {
		return 0, false
	}
	return t.Price, true
}

// planChangePlan calcula el cambio sin guardar nada. Los errores de regla salen en español.
func (s *IncorporationService) planChangePlan(db *gorm.DB, f *models.IncorporationFile, toCode string) (*IncorporationPlanChangePreview, *models.IncorporationPlan, error) {
	if f.Kind != models.IncorporationKindConstitucion {
		return nil, nil, errors.New("Solo los expedientes de constitución cambian de plan")
	}
	if f.Status != models.IncorporationStatusEnCurso {
		return nil, nil, errors.New("Solo se cambia de plan un expediente en curso")
	}
	var from, to models.IncorporationPlan
	if err := db.First(&from, f.PlanID).Error; err != nil {
		return nil, nil, errors.New("Plan no encontrado")
	}
	if err := db.Where("code = ?", strings.ToUpper(strings.TrimSpace(toCode))).First(&to).Error; err != nil {
		return nil, nil, errors.New("Elija el plan al que cambia")
	}
	if to.ID == from.ID {
		return nil, nil, errors.New("El expediente ya está en ese plan")
	}
	if !to.Active || to.Kind != models.IncorporationKindConstitucion {
		return nil, nil, errors.New("Ese plan no está habilitado para constitución")
	}
	pv := &IncorporationPlanChangePreview{FromCode: from.Code, ToCode: to.Code, ToName: to.Name, NextNumber: to.NextNumber,
		NewCodeText: fmt.Sprintf("%s-%d", to.Code, to.NextNumber), OldPrice: f.BasePrice, Kept: []string{}, Dropped: []string{}}

	// Precio por tarifario.
	switch {
	case f.Capital == nil || *f.Capital <= 0:
		pv.PriceNote = "Sin monto de capital no se puede recalcular el precio; revíselo en Dinero."
	case f.BasePrice == nil:
		pv.PriceNote = "El expediente no tenía costo definido; defínalo en Dinero según el nuevo plan."
	default:
		oldT, ok1 := tierPrice(db, from.ID, *f.Capital)
		newT, ok2 := tierPrice(db, to.ID, *f.Capital)
		if !ok1 || !ok2 {
			pv.PriceNote = "El tarifario no cubre ese capital en uno de los planes; ajuste el costo en Dinero."
			break
		}
		diff := round2(newT - oldT)
		pv.Difference = &diff
		switch {
		case diff > 0:
			np := round2(*f.BasePrice + diff)
			pv.NewPrice = &np
			pv.PriceNote = fmt.Sprintf("El costo sube %s (diferencia de tarifario entre %s y %s).", money(diff), from.Code, to.Code)
		case diff < 0:
			pv.PriceNote = "El costo no baja solo: el descuento del Plan Socio se aplica cuando se firma el contrato contable (ajústelo en Dinero con ese motivo)."
		default:
			pv.PriceNote = "El tarifario es igual en ambos planes: el costo no cambia."
		}
	}

	// Etapas: las que existen en el plan nuevo (misma clave y un valor válido para su tipo) se trasladan.
	var oldDefs, newDefs []models.IncorporationStageDef
	db.Where("plan_id = ? AND active = ?", from.ID, true).Order("sort ASC").Find(&oldDefs)
	db.Where("plan_id = ? AND active = ?", to.ID, true).Find(&newDefs)
	newByKey := map[string]models.IncorporationStageDef{}
	for _, d := range newDefs {
		newByKey[d.Key] = d
	}
	var vals []models.IncorporationFileStage
	db.Where("file_id = ?", f.ID).Find(&vals)
	valByDef := map[uint]string{}
	for _, v := range vals {
		valByDef[v.StageDefID] = v.Value
	}
	for _, od := range oldDefs {
		v := strings.TrimSpace(valByDef[od.ID])
		if od.Field != "" || v == "" {
			continue // los campos del expediente (capital, RUC…) no dependen del plan
		}
		nd, ok := newByKey[od.Key]
		if ok {
			if _, err := normalizeStageValue(nd, v); err == nil {
				pv.Kept = append(pv.Kept, od.Name)
				continue
			}
		}
		pv.Dropped = append(pv.Dropped, fmt.Sprintf("%s: %s", od.Name, v))
	}
	return pv, &to, nil
}

// PreviewPlanChange muestra qué pasaría (sin guardar).
func (s *IncorporationService) PreviewPlanChange(id uint, toCode string) (*IncorporationPlanChangePreview, error) {
	var f models.IncorporationFile
	if err := database.DB.First(&f, id).Error; err != nil {
		return nil, errors.New("Expediente no encontrado")
	}
	pv, _, err := s.planChangePlan(database.DB, &f, toCode)
	return pv, err
}

// ChangePlan cambia el expediente de plan: nuevo número, etapas trasladadas, precio recalculado y el evento en el historial.
func (s *IncorporationService) ChangePlan(id uint, in IncorporationPlanChangeInput, userID uint) (*IncorporationFileDTO, error) {
	reason, err := incTrim(in.Reason, 200, "El motivo")
	if err != nil {
		return nil, err
	}
	if reason == "" {
		return nil, errors.New("Escriba el motivo del cambio de plan")
	}
	var conflict bool
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var f models.IncorporationFile
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&f, id).Error; err != nil {
			return errors.New("Expediente no encontrado")
		}
		if in.Version != f.RowVersion {
			conflict = true
			return nil
		}
		var to models.IncorporationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", strings.ToUpper(strings.TrimSpace(in.PlanCode))).First(&to).Error; err != nil {
			return errors.New("Elija el plan al que cambia")
		}
		pv, _, err := s.planChangePlan(tx, &f, to.Code)
		if err != nil {
			return err
		}
		var oldPlan models.IncorporationPlan
		tx.First(&oldPlan, f.PlanID)

		// Etapas: reubicar las que se trasladan y quitar las demás.
		var oldDefs, newDefs []models.IncorporationStageDef
		tx.Where("plan_id = ?", f.PlanID).Find(&oldDefs)
		tx.Where("plan_id = ? AND active = ?", to.ID, true).Find(&newDefs)
		newByKey := map[string]models.IncorporationStageDef{}
		for _, d := range newDefs {
			newByKey[d.Key] = d
		}
		oldByID := map[uint]models.IncorporationStageDef{}
		for _, d := range oldDefs {
			oldByID[d.ID] = d
		}
		var vals []models.IncorporationFileStage
		tx.Where("file_id = ?", f.ID).Find(&vals)
		for _, v := range vals {
			od := oldByID[v.StageDefID]
			nd, ok := newByKey[od.Key]
			if ok && od.Field == "" && strings.TrimSpace(v.Value) != "" {
				if nv, err := normalizeStageValue(nd, v.Value); err == nil {
					if err := tx.Model(&models.IncorporationFileStage{}).Where("id = ?", v.ID).Updates(map[string]interface{}{"stage_def_id": nd.ID, "value": nv}).Error; err != nil {
						return err
					}
					continue
				}
			}
			if err := tx.Delete(&models.IncorporationFileStage{}, v.ID).Error; err != nil {
				return err
			}
		}

		oldCode := fmt.Sprintf("%s-%d", oldPlan.Code, f.Number)
		f.PlanID, f.Number = to.ID, to.NextNumber
		if to.SocietyType != "" && f.SocietyType == "" {
			f.SocietyType = to.SocietyType
		}
		if pv.NewPrice != nil {
			np := *pv.NewPrice
			f.BasePrice = &np
		}
		f.RowVersion++
		if err := tx.Save(&f).Error; err != nil {
			return err
		}
		if err := tx.Model(&to).Update("next_number", to.NextNumber+1).Error; err != nil {
			return err
		}
		if err := incAudit(tx, f.ID, userID, "plan_change", oldCode, fmt.Sprintf("%s-%d · %s", to.Code, f.Number, reason)); err != nil {
			return err
		}
		if pv.NewPrice != nil {
			if err := incAudit(tx, f.ID, userID, "base_price", fmtCapital(pv.OldPrice), fmtCapital(pv.NewPrice)); err != nil {
				return err
			}
		}
		if len(pv.Dropped) > 0 {
			return incAudit(tx, f.ID, userID, "plan_change", "Etapas que no pasaron al plan nuevo", strings.Join(pv.Dropped, "; "))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	cur, derr := s.dtoByID(id)
	if derr != nil {
		return nil, derr
	}
	if conflict {
		return nil, &IncorporationConflictError{Current: cur}
	}
	return cur, nil
}

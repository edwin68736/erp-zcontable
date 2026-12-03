package debt

import (
	"errors"
	"strings"
	"time"

	"miappfiber/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AddSettlementDebtTx agrega a una liquidación YA EMITIDA un cargo nuevo y su deuda, dentro de la transacción `tx` (la del pago que
// lo cobra). Es lo mismo que hace la liquidación al emitirse con una línea de ajuste: queda una línea `adjustment` con su deuda
// `LI` (origen = esa liquidación), y el total de la liquidación se recalcula para incluirla. Devuelve el id de la deuda creada.
func (s *Service) AddSettlementDebtTx(tx *gorm.DB, settlementID, companyID uint, issueDate time.Time, concept string, amount float64, periodYM string) (uint, error) {
	concept = strings.TrimSpace(concept)
	amount = roundMoney(amount)
	if concept == "" {
		return 0, errors.New("la nueva deuda requiere una descripción")
	}
	if amount <= MoneyEpsilon {
		return 0, errors.New("la nueva deuda requiere un monto mayor a 0")
	}
	var ts models.TaxSettlement
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&ts, settlementID).Error; err != nil {
		return 0, errors.New("liquidación inválida")
	}
	if ts.CompanyID != companyID {
		return 0, errors.New("la liquidación no corresponde a la empresa del pago")
	}
	if ts.Status != models.TaxSettlementStatusIssued {
		return 0, errors.New("solo se puede agregar una deuda a una liquidación emitida")
	}
	if len(concept) > 512 {
		concept = concept[:509] + "…"
	}
	periodYM = strings.TrimSpace(periodYM)
	if periodYM == "" {
		periodYM = strings.TrimSpace(ts.LiquidationPeriod)
	}
	var periodDate *time.Time
	if mo, yr, ok := ParseYYYYMM(periodYM); ok {
		d := time.Date(int(yr), time.Month(mo), 1, 0, 0, 0, 0, time.UTC)
		periodDate = &d
	}

	var maxOrder int
	if err := tx.Model(&models.TaxSettlementLine{}).Where("tax_settlement_id = ?", ts.ID).
		Select("COALESCE(MAX(sort_order),0)").Scan(&maxOrder).Error; err != nil {
		return 0, err
	}
	line := models.TaxSettlementLine{
		TaxSettlementID: ts.ID,
		LineType:        models.TaxSettlementLineAdjust,
		Concept:         concept,
		Amount:          amount,
		SortOrder:       maxOrder + 1,
		PeriodYM:        periodYM,
		PeriodDate:      periodDate,
	}
	if err := tx.Create(&line).Error; err != nil {
		return 0, err
	}
	docID, err := s.createSettlementDebtDocument(tx, ts.ID, companyID, issueDate, ts.LiquidationPeriod, settlementLineDebtInput{
		LineType:   models.TaxSettlementLineAdjust,
		Concept:    concept,
		Amount:     amount,
		PeriodYM:   periodYM,
		PeriodDate: periodDate,
	})
	if err != nil {
		return 0, err
	}
	if err := tx.Model(&models.TaxSettlementLine{}).Where("id = ?", line.ID).Update("document_id", docID).Error; err != nil {
		return 0, err
	}
	if err := s.RecomputeIssuedSettlementTotalsTx(tx, ts.ID); err != nil {
		return 0, err
	}
	return docID, nil
}

// RecomputeIssuedSettlementTotalsTx vuelve a calcular los totales de una liquidación emitida a partir de sus líneas (la misma fórmula
// con la que se calculan al emitir). Se llama cuando se agrega una línea a una liquidación ya emitida; en otros estados no hace nada.
func (s *Service) RecomputeIssuedSettlementTotalsTx(tx *gorm.DB, settlementID uint) error {
	var ts models.TaxSettlement
	if err := tx.Select("id", "status").First(&ts, settlementID).Error; err != nil {
		return err
	}
	if ts.Status != models.TaxSettlementStatusIssued {
		return nil
	}
	var lines []models.TaxSettlementLine
	if err := tx.Where("tax_settlement_id = ?", settlementID).Find(&lines).Error; err != nil {
		return err
	}
	var honorarios, impuestos float64
	for _, ln := range lines {
		switch ln.LineType {
		case models.TaxSettlementLineDocRef, models.TaxSettlementLineAdjust:
			honorarios += ln.Amount
		case models.TaxSettlementLineTaxManual:
			impuestos += ln.Amount
		}
	}
	honorarios, impuestos = roundMoney(honorarios), roundMoney(impuestos)
	return tx.Model(&models.TaxSettlement{}).Where("id = ?", settlementID).Updates(map[string]any{
		"total_honorarios": honorarios,
		"total_impuestos":  impuestos,
		"total_general":    roundMoney(honorarios + impuestos),
	}).Error
}

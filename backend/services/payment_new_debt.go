package services

import (
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"miappfiber/models"

	debtsvc "miappfiber/services/debt"

	"gorm.io/gorm"
)

// NewDebtInput deuda que se crea en el mismo pago que la cobra (línea «Nueva deuda» del formulario de pago).
type NewDebtInput struct {
	Description      string  `json:"description"`
	Amount           float64 `json:"amount"`
	AccountingPeriod string  `json:"accounting_period"` // AAAA-MM; vacío = el de la liquidación o el mes del pago
}

const (
	maxNewDebtsPerPayment = 10
	maxNewDebtDescRunes   = 500
	// Tipo de la deuda manual que se crea cuando el pago no está ligado a una liquidación (la lista de tipos de «Nueva deuda»).
	newDebtManualType = "nota_venta"
)

func hasNewDebts(lines []PaymentAllocationInput) bool {
	for _, l := range lines {
		if l.NewDebt != nil {
			return true
		}
	}
	return false
}

// validateNewDebtLines revisa las líneas antes de tocar la base: las existentes con deuda y monto, las nuevas con descripción y monto.
func validateNewDebtLines(lines []PaymentAllocationInput) error {
	n := 0
	for i := range lines {
		l := &lines[i]
		if l.NewDebt == nil {
			if l.DocumentID == 0 || l.Amount <= 0 {
				return errors.New("cada imputación requiere documento y monto válido")
			}
			continue
		}
		n++
		if l.DocumentID != 0 {
			return errors.New("una línea no puede ser a la vez una deuda existente y una nueva")
		}
		l.NewDebt.Description = strings.TrimSpace(l.NewDebt.Description)
		l.NewDebt.Amount = math.Round(l.NewDebt.Amount*100) / 100
		l.NewDebt.AccountingPeriod = strings.TrimSpace(l.NewDebt.AccountingPeriod)
		if l.NewDebt.Description == "" {
			return errors.New("la nueva deuda requiere una descripción")
		}
		if utf8.RuneCountInString(l.NewDebt.Description) > maxNewDebtDescRunes {
			return errors.New("la descripción de la nueva deuda es demasiado larga")
		}
		if l.NewDebt.Amount <= 0 {
			return errors.New("la nueva deuda requiere un monto mayor a 0")
		}
		if l.NewDebt.AccountingPeriod != "" {
			if _, err := time.Parse("2006-01", l.NewDebt.AccountingPeriod); err != nil {
				return errors.New("el periodo de la nueva deuda debe tener el formato AAAA-MM")
			}
		}
	}
	if n > maxNewDebtsPerPayment {
		return errors.New("un pago admite como máximo 10 deudas nuevas")
	}
	return nil
}

// createNewDebtsTx crea (dentro de `tx`) las deudas de las líneas «nueva deuda» y devuelve las líneas ya con su documento. Si el pago
// está ligado a una liquidación emitida, la deuda nace como parte de ella (línea de ajuste + deuda LI y total recalculado); si no,
// como una deuda manual de la empresa. Cualquier error deshace también el pago, porque todo corre en la misma transacción.
func (s *PaymentService) createNewDebtsTx(tx *gorm.DB, companyID uint, taxSettlementID *uint, date time.Time, lines []PaymentAllocationInput) ([]PaymentAllocationInput, error) {
	out := make([]PaymentAllocationInput, 0, len(lines))
	for _, l := range lines {
		if l.NewDebt == nil {
			out = append(out, l)
			continue
		}
		nd := l.NewDebt
		var docID uint
		var err error
		if taxSettlementID != nil && *taxSettlementID > 0 {
			docID, err = debtsvc.NewService().AddSettlementDebtTx(tx, *taxSettlementID, companyID, date, nd.Description, nd.Amount, nd.AccountingPeriod)
		} else {
			docID, err = createManualDebtTx(tx, companyID, date, nd)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, PaymentAllocationInput{DocumentID: docID, Amount: nd.Amount})
	}
	return out, nil
}

// createManualDebtTx crea una deuda manual de la empresa con un solo ítem (como las que se cargan desde Deudas).
func createManualDebtTx(tx *gorm.DB, companyID uint, date time.Time, nd *NewDebtInput) (uint, error) {
	period := nd.AccountingPeriod
	if period == "" {
		period = date.Format("2006-01")
	}
	num, err := allocateShortDebtNumber(tx, companyID)
	if err != nil {
		return 0, err
	}
	doc := models.Document{
		CompanyID:        companyID,
		Type:             newDebtManualType,
		Source:           "manual",
		Number:           num,
		IssueDate:        date,
		TotalAmount:      nd.Amount,
		Description:      nd.Description,
		ServiceMonth:     period,
		AccountingPeriod: period,
		Status:           "pendiente",
	}
	debtsvc.ApplyPeriodFromString(&doc, period)
	debtsvc.NewService().InitBalanceOnCreate(&doc)
	if err := tx.Omit("Items", "Company", "Payments", "Allocations", "TaxSettlement").Create(&doc).Error; err != nil {
		return 0, err
	}
	item := models.DocumentItem{DocumentID: doc.ID, Description: nd.Description, Quantity: 1, UnitPrice: nd.Amount, Amount: nd.Amount, SortOrder: 0}
	if err := tx.Create(&item).Error; err != nil {
		return 0, err
	}
	return doc.ID, nil
}

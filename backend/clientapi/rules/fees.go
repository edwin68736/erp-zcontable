package rules

import "strings"

// Estados de un cargo (documents.status).
const (
	StatusPendiente = "pendiente"
	StatusParcial   = "parcial"
	StatusPagado    = "pagado"
	StatusAnulado   = "anulado"
	StatusExonerado = "exonerado"
)

// Charge un cargo del estudio (fila de documents) con solo lo que las reglas necesitan.
type Charge struct {
	Status        string
	LegacyStatus  string // legacy_merged / archived: clones de una consolidación histórica, no cuentan
	BalanceAmount float64
	// TaxManual el cargo nació de una línea de liquidación «tax_manual» (impuesto cobrado por el estudio). En
	// producción no existe ninguna; si algún día existiera, NO se le cobra al cliente en la app (D-26 y D-36).
	TaxManual bool
}

// CountsTowardBalance true si el cargo suma al saldo de honorarios del cliente.
func (c Charge) CountsTowardBalance() bool {
	if c.TaxManual {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(c.LegacyStatus)) {
	case "legacy_merged", "archived":
		return false
	}
	switch strings.ToLower(strings.TrimSpace(c.Status)) {
	case StatusPendiente, StatusParcial:
		return true
	}
	return false
}

// FeesBalance saldo del cliente: SOLO honorarios y cargos del estudio, igual que SaldoDocumentado del ERP (suma de
// balance_amount de cargos pendientes o parciales). Los impuestos de la liquidación NUNCA se suman aquí.
func FeesBalance(charges []Charge) float64 {
	var total float64
	for _, c := range charges {
		if c.CountsTowardBalance() {
			total += c.BalanceAmount
		}
	}
	return Round2(total)
}

package rules

import "strings"

// Estados de una liquidación (tax_settlements.status).
const (
	SettlementBorrador = "borrador"
	SettlementEmitida  = "emitida"
	SettlementCerrada  = "cerrada"
	SettlementAnulada  = "anulada"
)

// SettlementVisibleToClient el cliente ve una liquidación solo si está emitida o cerrada (D-37). Nunca borrador ni
// anulada, aunque adivine el id.
func SettlementVisibleToClient(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case SettlementEmitida, SettlementCerrada:
		return true
	}
	return false
}

// SettlementVisibleStatuses los estados visibles, para usar en consultas.
func SettlementVisibleStatuses() []string { return []string{SettlementEmitida, SettlementCerrada} }

// Estados de pago de una liquidación, tal como los ve el cliente.
const (
	PayPendiente = "pendiente"
	PayParcial   = "parcial"
	PayPagada    = "pagada"
)

// SettlementPaymentInput datos para calcular el estado de pago de una liquidación.
type SettlementPaymentInput struct {
	Status          string  // emitida | cerrada
	TotalHonorarios float64 // tax_settlements.total_honorarios
	// LinkedCharges cargos activos (no anulados) enlazados a la liquidación por documents.tax_settlement_id.
	LinkedCharges int
	// LinkedBalance Σ balance_amount de esos cargos (emitida).
	LinkedBalance float64
	// LinkedPaid Σ de lo aplicado a esos cargos (payment_allocations de pagos vigentes).
	LinkedPaid float64
	// SnapshotBalance Σ document_balance_snapshot de las líneas (cerrada: el ERP congela el saldo al cerrar).
	SnapshotBalance float64
}

// SettlementPayment estado de pago de una liquidación.
type SettlementPayment struct {
	State   string
	Total   float64
	Paid    float64
	Balance float64
	// MovedToNext una liquidación cerrada con saldo: la deuda pasó a la siguiente liquidación.
	MovedToNext bool
	// NoCharges la liquidación no tiene cargos enlazados: no se puede saber lo pagado; se informa el total como
	// pendiente (ver el comentario en SettlementPaymentFor).
	NoCharges bool
}

// SettlementPaymentFor calcula el estado de pago:
//   - emitida: saldo = Σ balance_amount de los cargos enlazados (equivale a CanRegisterPayment del ERP). Pagada si el
//     saldo es 0; Parcial si hay saldo y algún pago aplicado; Pendiente si hay saldo y ningún pago.
//   - cerrada: saldo = Σ snapshots al cierre. 0 ⇒ Pagada; >0 ⇒ Pendiente con MovedToNext (el saldo pasó a la siguiente).
//   - emitida sin cargos enlazados (12 de 335 en producción al 2026-12-27): no hay deuda registrada que mirar; se
//     muestra Pendiente por el total de honorarios (es lo que el estudio le pidió pagar) y se marca NoCharges. Este
//     saldo NO entra en «Honorarios pendientes» del Inicio ni en el estado de cuenta, que solo suman cargos reales.
func SettlementPaymentFor(in SettlementPaymentInput) SettlementPayment {
	out := SettlementPayment{Total: Round2(in.TotalHonorarios)}
	switch strings.ToLower(strings.TrimSpace(in.Status)) {
	case SettlementCerrada:
		bal := Round2(in.SnapshotBalance)
		out.Balance = bal
		if bal <= Epsilon {
			out.State = PayPagada
			out.Balance = 0
			out.Paid = out.Total
			return out
		}
		out.State = PayPendiente
		out.MovedToNext = true
		out.Paid = Round2(out.Total - bal)
		return out
	default: // emitida
		if in.LinkedCharges == 0 {
			out.NoCharges = true
			out.Balance = out.Total
			if out.Total <= Epsilon {
				out.State = PayPagada
				out.Balance = 0
			} else {
				out.State = PayPendiente
			}
			return out
		}
		bal := Round2(in.LinkedBalance)
		out.Paid = Round2(in.LinkedPaid)
		if bal <= Epsilon {
			out.State = PayPagada
			out.Balance = 0
			return out
		}
		out.Balance = bal
		if out.Paid > Epsilon {
			out.State = PayParcial
		} else {
			out.State = PayPendiente
		}
		return out
	}
}

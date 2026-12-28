package services

import "log"

// Ganchos hacia el módulo de la app de clientes (clientapi). Son opcionales: valen nil por defecto y, mientras nadie los
// configure, el ERP se comporta exactamente igual que antes. main.go los rellena con los que entrega clientapi.Wire
// (la dirección de dependencia es siempre ERP → clientapi; clientapi nunca importa services).
//
// Se disparan DESPUÉS de que la operación del ERP ya terminó bien. Un error o un pánico dentro del gancho se registra y se
// ignora: la emisión de la liquidación o el registro del pago nunca fallan por culpa de la app.
var (
	// OnSettlementIssued se llama cuando una liquidación pasa a «emitida» (guarda su PDF y avisa al cliente).
	OnSettlementIssued func(companyID, settlementID uint)
	// OnPaymentRegistered se llama cuando se registra un pago (avisa al cliente).
	OnPaymentRegistered func(companyID, paymentID uint)
)

func fireClientHook(name string, fn func(companyID, id uint), companyID, id uint) {
	if fn == nil {
		return
	}
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("clientapi: gancho %s (empresa %d, id %d): %v", name, companyID, id, rec)
		}
	}()
	fn(companyID, id)
}

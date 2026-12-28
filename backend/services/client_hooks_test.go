package services

// Ganchos hacia la app de clientes: nil por defecto (el ERP no cambia), se disparan tras emitir una liquidación y tras
// registrar un pago, y un pánico dentro del gancho nunca rompe la operación del ERP.

import (
	"testing"
	"time"

	"miappfiber/models"
)

func resetClientHooks(t *testing.T) {
	t.Helper()
	OnSettlementIssued, OnPaymentRegistered = nil, nil
	t.Cleanup(func() { OnSettlementIssued, OnPaymentRegistered = nil, nil })
}

func TestFireClientHook_nilYPanico(t *testing.T) {
	fireClientHook("x", nil, 1, 2) // sin gancho: no hace nada
	calls := 0
	fireClientHook("x", func(c, id uint) { calls++; panic("falla del gancho") }, 1, 2)
	if calls != 1 {
		t.Errorf("el gancho debía llamarse una vez: %d", calls)
	}
}

func TestClientHooks_emitirYPagarDisparanElGancho_yUnPanicoNoLosRompe(t *testing.T) {
	resetClientHooks(t)
	db := setupOverpaymentTestDB(t)
	co := models.Company{RUC: "20910000077", BusinessName: "Hook Co"}
	db.Create(&co)

	// Sin ganchos configurados: el comportamiento de siempre.
	debt := seedOverpaymentDebt(t, db, co.ID, "H-0", 50)
	if _, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{CompanyID: co.ID, Amount: 50, Type: "applied", DocumentID: &debt.ID}); err != nil {
		t.Fatalf("pago sin gancho: %v", err)
	}

	var payGot, setGot [2]uint
	OnPaymentRegistered = func(c, id uint) { payGot = [2]uint{c, id}; panic("el gancho de pago falla") }
	OnSettlementIssued = func(c, id uint) { setGot = [2]uint{c, id}; panic("el gancho de liquidación falla") }

	debt2 := seedOverpaymentDebt(t, db, co.ID, "H-1", 80)
	id, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{CompanyID: co.ID, Amount: 80, Type: "applied", DocumentID: &debt2.ID})
	if err != nil || id == 0 {
		t.Fatalf("un pánico del gancho no debe romper el pago: %v", err)
	}
	if payGot != [2]uint{co.ID, id} {
		t.Errorf("gancho de pago: %v", payGot)
	}
	var pays int64
	db.Model(&models.Payment{}).Where("id = ?", id).Count(&pays)
	if pays != 1 {
		t.Errorf("el pago debía quedar guardado")
	}
	// Un pago que falla NO dispara el gancho.
	payGot = [2]uint{}
	if _, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{CompanyID: co.ID, Amount: -5, Type: "applied"}); err == nil {
		t.Fatal("un monto negativo debía fallar")
	}
	if payGot != ([2]uint{}) {
		t.Errorf("un pago fallido no debe avisar: %v", payGot)
	}

	ts := models.TaxSettlement{CompanyID: co.ID, IssueDate: time.Now(), LiquidationPeriod: "2026-12", PeriodLabel: "Diciembre 2026", Status: models.TaxSettlementStatusDraft}
	db.Create(&ts)
	db.Create(&models.TaxSettlementLine{TaxSettlementID: ts.ID, LineType: models.TaxSettlementLineAdjust, Concept: "Trámite", Amount: 100, PeriodYM: "2026-12"})
	out, err := NewTaxSettlementService().Emit(ts.ID)
	if err != nil || out == nil || out.Status != models.TaxSettlementStatusIssued {
		t.Fatalf("un pánico del gancho no debe romper la emisión: %v %+v", err, out)
	}
	if setGot != [2]uint{co.ID, ts.ID} {
		t.Errorf("gancho de liquidación: %v", setGot)
	}
	// Emitir de nuevo (ya está emitida) falla y no dispara el gancho.
	setGot = [2]uint{}
	if _, err := NewTaxSettlementService().Emit(ts.ID); err == nil {
		t.Fatal("no se puede emitir dos veces")
	}
	if setGot != ([2]uint{}) {
		t.Errorf("una emisión fallida no debe avisar: %v", setGot)
	}
}

package services

import (
	"miappfiber/database"
	"strings"
	"testing"

	"miappfiber/models"
)

func moneyFile(t *testing.T, price float64) (*IncorporationService, uint, *IncorporationFileDTO) {
	t.Helper()
	s, uid := setupIncorporationTest(t)
	f := newFile(t, s, uid, "33333333")
	d, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: f.Version, Fields: map[string]interface{}{"base_price": price}}, uid)
	if err != nil {
		t.Fatalf("costo base: %v", err)
	}
	return s, uid, d
}

func TestIncorporationMoney_CobrosYEstado(t *testing.T) {
	s, uid, f := moneyFile(t, 300)
	if f.Money.PayStatus != "sin_cobro" || f.Money.Total != 300 {
		t.Fatalf("estado inicial: %+v", f.Money)
	}
	// Sin precio no se cobra; con precio, el cobro no puede pasar del saldo.
	g := newFile(t, s, uid, "44444444")
	if err := s.AddPayment(g.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 100, Method: "yape"}, uid); err == nil || !strings.Contains(err.Error(), "costo") {
		t.Errorf("sin costo base no se cobra: %v", err)
	}
	if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 150, Method: "yape", VoucherType: "ticket", VoucherNumber: "TK-1"}, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "saldo", Amount: 200, Method: "efectivo"}, uid); err == nil {
		t.Error("un cobro mayor al saldo debía rechazarse")
	}
	if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "saldo", Amount: 50, Method: "pago raro"}, uid); err == nil {
		t.Error("el método debe ser del catálogo")
	}
	m, _ := s.GetMoney(f.ID, false)
	if m.PayStatus != "parcial" || m.Paid != 150 || m.Balance != 150 {
		t.Fatalf("parcial: %+v", m.IncorporationMoneyTotals)
	}
	// Un cargo adicional sube el total y el saldo; anularlo lo devuelve.
	if err := s.AddCharge(f.ID, IncorporationChargeInput{Concept: "nueva_reserva", Amount: 30}, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.AddCharge(f.ID, IncorporationChargeInput{Concept: "otro", Amount: 10}, uid); err == nil {
		t.Error("el cargo «otro» exige motivo")
	}
	m, _ = s.GetMoney(f.ID, false)
	if m.Total != 330 || m.Balance != 180 {
		t.Fatalf("con cargo: %+v", m.IncorporationMoneyTotals)
	}
	if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "saldo", Amount: 180, Method: "transferencia"}, uid); err != nil {
		t.Fatal(err)
	}
	m, _ = s.GetMoney(f.ID, false)
	if m.PayStatus != "cancelado" || m.Balance != 0 {
		t.Fatalf("cancelado: %+v", m.IncorporationMoneyTotals)
	}
	// No se puede anular el cargo si ya se cobró más que el nuevo total; sí se puede anular el cobro (con motivo).
	if err := s.VoidCharge(f.ID, m.Charges[0].ID, "error", uid); err == nil {
		t.Error("anular el cargo dejaría lo cobrado por encima del total")
	}
	if err := s.VoidPayment(f.ID, m.Payments[1].ID, "", uid); err == nil {
		t.Error("anular exige motivo")
	}
	if err := s.VoidPayment(f.ID, m.Payments[1].ID, "Yape equivocado", uid); err != nil {
		t.Fatal(err)
	}
	m, _ = s.GetMoney(f.ID, false)
	if m.Paid != 150 || m.PayStatus != "parcial" || !m.Payments[1].Voided {
		t.Fatalf("tras anular: %+v", m.IncorporationMoneyTotals)
	}
	// El costo base no puede quedar por debajo de lo cobrado.
	cur, _ := s.dtoByID(f.ID)
	if _, err := s.UpdateFile(f.ID, IncorporationUpdateInput{Version: cur.Version, Fields: map[string]interface{}{"base_price": 100}}, uid); err == nil {
		t.Error("el costo base no puede ser menor a lo cobrado")
	}
	// El historial muestra el dinero.
	det, _ := s.GetFile(f.ID)
	var seen bool
	for _, h := range det.History {
		if h.Field == "payment" && strings.Contains(h.NewValue, "150.00") {
			seen = true
		}
	}
	if !seen {
		t.Error("el cobro debe quedar en el historial")
	}
}

func TestIncorporationMoney_EgresosMargenYTerminar(t *testing.T) {
	s, uid, f := moneyFile(t, 300)
	if _, err := s.PreloadExpenses(f.ID, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PreloadExpenses(f.ID, uid); err == nil {
		t.Error("precargar dos veces debe avisar que ya están")
	}
	m, _ := s.GetMoney(f.ID, true)
	// SAC-S: reserva 18,70 + certificado 42.
	if len(m.Expenses) != 2 || m.ThirdPartyCost != 60.7 {
		t.Fatalf("costos estándar de SAC-S: %+v", m.Expenses)
	}
	if err := s.AddExpense(f.ID, IncorporationExpenseInput{Concept: "derechos_registrales", Amount: 100, PaidBy: "cliente"}, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 300, Method: "yape"}, uid); err != nil {
		t.Fatal(err)
	}
	m, _ = s.GetMoney(f.ID, true)
	// Lo que paga el cliente directo no cuenta como costo del estudio.
	if m.ThirdPartyCost != 60.7 || m.Margin == nil || m.Margin.Margin != 239.3 {
		t.Fatalf("margen: %+v %+v", m.ThirdPartyCost, m.Margin)
	}
	if m2, _ := s.GetMoney(f.ID, false); m2.Margin != nil {
		t.Error("sin permiso de finanzas no se muestra el margen")
	}
	// Terminar exige confirmar egresos; un egreso nuevo en curso pide reconfirmar.
	if err := s.ConfirmExpenses(f.ID, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.AddExpense(f.ID, IncorporationExpenseInput{Concept: "testimonio", Amount: 50}, uid); err != nil {
		t.Fatal(err)
	}
	if m, _ = s.GetMoney(f.ID, false); m.ExpensesConfirmed {
		t.Error("un egreso nuevo en un expediente en curso exige confirmar de nuevo")
	}
	if err := s.VoidExpense(f.ID, m.Expenses[3].ID, "", uid); err == nil {
		t.Error("anular el egreso exige motivo")
	}
}

func TestIncorporationMoney_DevolucionesYCotizador(t *testing.T) {
	s, uid, f := moneyFile(t, 300)
	s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 150, Method: "yape"}, uid)
	if err := s.RequestRefund(f.ID, IncorporationRefundInput{Amount: 100, Method: "yape", Reason: "x"}, uid); err == nil {
		t.Error("solo se devuelve de un expediente abandonado")
	}
	cur, _ := s.dtoByID(f.ID)
	if _, err := s.ChangeStatus(f.ID, IncorporationStatusInput{Version: cur.Version, Status: "abandonado", Stage: "objeto_social", Reason: "No respondió"}, uid); err != nil {
		t.Fatal(err)
	}
	m, _ := s.GetMoney(f.ID, false)
	// Abandonado: no es deuda y la retención sugerida es S/ 50 (mayor entre 50 y lo gastado).
	if m.PayStatus != "no_cobrable" || m.Balance != 0 || m.RefundSuggestion == nil || m.RefundSuggestion.Retention != 50 || m.RefundSuggestion.Refund != 100 {
		t.Fatalf("abandonado: %+v %+v", m.IncorporationMoneyTotals, m.RefundSuggestion)
	}
	if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "saldo", Amount: 10, Method: "yape"}, uid); err == nil {
		t.Error("un abandonado ya no admite cobros")
	}
	if err := s.RequestRefund(f.ID, IncorporationRefundInput{Amount: 200, Method: "yape", Reason: "x"}, uid); err == nil {
		t.Error("no se puede devolver más de lo cobrado")
	}
	if err := s.RequestRefund(f.ID, IncorporationRefundInput{Amount: 100, Method: "yape", Reason: "Cliente desiste"}, uid); err != nil {
		t.Fatal(err)
	}
	m, _ = s.GetMoney(f.ID, false)
	if err := s.DecideRefund(f.ID, m.Refunds[0].ID, true, "", uid); err == nil {
		t.Error("quien pidió la devolución no la aprueba")
	}
	other := models.User{Name: "Supervisor", Username: "sup", Password: "x", Active: true}
	if err := database.DB.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DecideRefund(f.ID, m.Refunds[0].ID, true, "", other.ID); err != nil {
		t.Fatal(err)
	}
	m, _ = s.GetMoney(f.ID, true)
	if m.Refunded != 100 || m.Margin.Income != 50 || m.RefundSuggestion.Refund != 0 {
		t.Fatalf("tras aprobar: %+v %+v", m.IncorporationMoneyTotals, m.Margin)
	}

	// Cotizador: SAC-S, capital 5 000 → 350; 100 000 → 1 300; el hueco 800–850 mil cae en el tramo siguiente; sobre el tarifario no cotiza.
	for _, c := range []struct{ capital, total float64 }{{1000, 250}, {5000, 350}, {5001, 470}, {100000, 1300}, {820000, 4150}} {
		q, err := s.Quote("ZA", c.capital, 0, false)
		if err != nil || q == nil || q.Total != c.total {
			t.Errorf("capital %.0f: %+v %v (esperado %.0f)", c.capital, q, err, c.total)
		}
	}
	if q, _ := s.Quote("ZA", 5000, 5, false); q == nil || q.Total != 450 || q.Advance != 225 {
		t.Errorf("5 socios = 2 adicionales (+100) y adelanto 50 %%: %+v", q)
	}
	if q, _ := s.Quote("ZA", 99999999, 0, false); q != nil {
		t.Error("un capital sobre el último tramo no se cotiza")
	}
	if q, _ := s.Quote("ZS", 5000, 0, true); q == nil || q.Total != 470 {
		t.Errorf("plan Socio con cláusulas: %+v", q)
	}
}

func TestIncorporationMoney_Cobranzas(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	mk := func(doc string, price float64, pay float64) *IncorporationFileDTO {
		f := newFile(t, s, uid, doc)
		f, _ = s.UpdateFile(f.ID, IncorporationUpdateInput{Version: f.Version, Fields: map[string]interface{}{"base_price": price}}, uid)
		if pay > 0 {
			s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: pay, Method: "yape"}, uid)
		}
		return f
	}
	a := mk("50000001", 300, 150) // debe 150
	mk("50000002", 300, 300)      // cancelado: no aparece
	mk("50000003", 400, 0)        // debe 400
	d := mk("50000004", 500, 0)   // abandonado: no es deuda
	s.ChangeStatus(d.ID, IncorporationStatusInput{Version: d.Version, Status: "abandonado", Reason: "x"}, uid)
	newFile(t, s, uid, "50000005") // sin precio: no aparece
	out, err := s.ListCollections(IncorporationCollectionsParams{PlanCode: "ZA", PerPage: 2})
	if err != nil {
		t.Fatal(err)
	}
	if out.Total != 2 || out.TotalBalance != 550 || len(out.Rows) != 2 || out.Rows[0].ID != a.ID {
		t.Fatalf("cobranzas: total=%d saldo=%.2f filas=%d", out.Total, out.TotalBalance, len(out.Rows))
	}
}

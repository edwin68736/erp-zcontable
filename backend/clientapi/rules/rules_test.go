package rules

import (
	"testing"
	"time"
)

func TestFeesBalance_soloHonorariosPendientesYParciales(t *testing.T) {
	charges := []Charge{
		{Status: "pendiente", BalanceAmount: 590},
		{Status: "parcial", BalanceAmount: 100.5},
		{Status: "pagado", BalanceAmount: 0},
		{Status: "anulado", BalanceAmount: 300},
		{Status: "exonerado", BalanceAmount: 300},
		{Status: "pendiente", LegacyStatus: "legacy_merged", BalanceAmount: 999},
		{Status: "pendiente", LegacyStatus: "archived", BalanceAmount: 999},
		{Status: "pendiente", TaxManual: true, BalanceAmount: 706}, // impuesto cobrable: nunca al cliente
	}
	if got := FeesBalance(charges); got != 690.5 {
		t.Fatalf("saldo = %v, esperado 690.5", got)
	}
}

func TestFeesBalance_vacio(t *testing.T) {
	if got := FeesBalance(nil); got != 0 {
		t.Fatalf("saldo vacío = %v", got)
	}
}

func TestMoney(t *testing.T) {
	cases := map[float64]string{590: "590.00", 0: "0.00", -0.0001: "0.00", 1432.005: "1432.01", 1.1: "1.10"}
	for in, want := range cases {
		if got := Money(in); got != want {
			t.Errorf("Money(%v) = %q, esperado %q", in, got, want)
		}
	}
}

func TestSettlementVisible(t *testing.T) {
	for st, want := range map[string]bool{"emitida": true, "cerrada": true, "Emitida": true, "borrador": false, "anulada": false, "": false} {
		if got := SettlementVisibleToClient(st); got != want {
			t.Errorf("visible(%q) = %v", st, got)
		}
	}
}

func TestSettlementPaymentFor(t *testing.T) {
	cases := []struct {
		name  string
		in    SettlementPaymentInput
		state string
		bal   float64
		moved bool
		noCh  bool
	}{
		{"emitida pendiente", SettlementPaymentInput{Status: "emitida", TotalHonorarios: 590, LinkedCharges: 2, LinkedBalance: 590}, PayPendiente, 590, false, false},
		{"emitida parcial", SettlementPaymentInput{Status: "emitida", TotalHonorarios: 590, LinkedCharges: 2, LinkedBalance: 290, LinkedPaid: 300}, PayParcial, 290, false, false},
		{"emitida pagada", SettlementPaymentInput{Status: "emitida", TotalHonorarios: 590, LinkedCharges: 2, LinkedBalance: 0, LinkedPaid: 590}, PayPagada, 0, false, false},
		{"cerrada sin saldo", SettlementPaymentInput{Status: "cerrada", TotalHonorarios: 590, LinkedCharges: 2, SnapshotBalance: 0}, PayPagada, 0, false, false},
		{"cerrada con saldo", SettlementPaymentInput{Status: "cerrada", TotalHonorarios: 590, SnapshotBalance: 200}, PayPendiente, 200, true, false},
		{"emitida sin cargos", SettlementPaymentInput{Status: "emitida", TotalHonorarios: 590}, PayPendiente, 590, false, true},
	}
	for _, c := range cases {
		got := SettlementPaymentFor(c.in)
		if got.State != c.state || got.Balance != c.bal || got.MovedToNext != c.moved || got.NoCharges != c.noCh {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestFeeDueDate_finDeMes(t *testing.T) {
	d, ok := FeeDueDate("2026-12")
	if !ok || d.Format("2006-01-02") != "2026-12-31" {
		t.Fatalf("dic 2026 = %v %v", d, ok)
	}
	d, _ = FeeDueDate("2028-02")
	if d.Format("2006-01-02") != "2028-02-29" {
		t.Fatalf("feb 2028 bisiesto = %v", d)
	}
	if _, ok := FeeDueDate("diciembre"); ok {
		t.Fatal("periodo inválido debió fallar")
	}
}

func TestFeeDueInfo(t *testing.T) {
	lima := LimaLocation()
	due := time.Date(2026, 12, 31, 0, 0, 0, 0, lima)
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 15, 0, 0, 0, lima) }
	cases := []struct {
		today   time.Time
		balance float64
		state   string
		days    int
		label   string
	}{
		{day(12, 26), 590, DueOnTime, 5, "en 5 días"},
		{day(12, 30), 590, DueOnTime, 1, "en 1 día"},
		{day(12, 31), 590, DueToday, 0, "vence hoy"},
		{time.Date(2027, 1, 3, 9, 0, 0, 0, lima), 590, DueOverdue, 3, "Vencido"},
		{day(12, 26), 0, DueNone, 0, ""},
	}
	for _, c := range cases {
		got := FeeDueInfo(due, c.today, c.balance)
		if got.State != c.state || got.Days != c.days || got.Label != c.label {
			t.Errorf("today=%v bal=%v: %+v", c.today, c.balance, got)
		}
	}
}

func TestRUCLastDigit(t *testing.T) {
	if d, ok := RUCLastDigit("20601234567"); !ok || d != 7 {
		t.Fatalf("digito = %d %v", d, ok)
	}
	if _, ok := RUCLastDigit(""); ok {
		t.Fatal("RUC vacío")
	}
	if _, ok := RUCLastDigit("2060123456X"); ok {
		t.Fatal("RUC con letra")
	}
}

func TestCronogramaDate(t *testing.T) {
	js := `["2027-01-08","2027-01-11","2027-01-12","2027-01-12","2027-01-13","2027-01-13","2027-01-14","2027-01-14","2027-01-15",""]`
	d, ok := CronogramaDate(js, 7)
	if !ok || d.Format("2006-01-02") != "2027-01-14" {
		t.Fatalf("dígito 7 = %v %v", d, ok)
	}
	if _, ok := CronogramaDate(js, 9); ok {
		t.Fatal("fecha vacía no es válida")
	}
	if _, ok := CronogramaDate("", 1); ok {
		t.Fatal("json vacío")
	}
	if _, ok := CronogramaDate("no es json", 1); ok {
		t.Fatal("json inválido")
	}
}

func TestDeclarationState(t *testing.T) {
	cases := []struct {
		name string
		in   DeclarationInput
		want string
	}{
		{"fila inexistente", DeclarationInput{}, DeclEnProceso},
		{"pendiente", DeclarationInput{Status: "pendiente"}, DeclEnProceso},
		{"por revisar", DeclarationInput{Status: "por_revisar"}, DeclEnProceso},
		{"observado no se filtra como falta información", DeclarationInput{Status: "observado"}, DeclEnProceso},
		{"entregado sin fecha de declaración no es presentado", DeclarationInput{Status: "entregado"}, DeclEnProceso},
		{"entregado con fecha", DeclarationInput{Status: "entregado", Declared: true}, DeclPresentado},
		{"estado viejo presentado", DeclarationInput{Status: "presentado"}, DeclPresentado},
		{"estado viejo en_revision", DeclarationInput{Status: "en_revision"}, DeclEnProceso},
		{"suspendida manda sobre todo", DeclarationInput{Suspended: true, Status: "entregado", Declared: true}, DeclSuspendido},
		{"no corresponde", DeclarationInput{Status: "no_corresponde"}, DeclNoCorresponde},
		{"sin planilla", DeclarationInput{SinPlanilla: true}, DeclNoCorresponde},
	}
	for _, c := range cases {
		if got := DeclarationState(c.in); got != c.want {
			t.Errorf("%s: %s, esperado %s", c.name, got, c.want)
		}
	}
	if DeclarationLabel(DeclSuspendido) != "Servicio suspendido" || DeclarationLabel(DeclPresentado) != "Presentado" || DeclarationLabel(DeclEnProceso) != "En proceso" {
		t.Fatal("rótulos")
	}
}

func TestParseTaxes(t *testing.T) {
	js := `{"version":1,"pdt621":{"enabled":true,"ventas_netas":{"base":9400,"impuesto":1692,"total":11092},
	"compras_18":{"base":6000},"compras_105":{"base":0},"impuesto_a_pagar":612,"renta_impuesto_a_pagar":94},
	"pdt601":{"enabled":false,"impuesto_a_pagar":50},"grand_total_impuesto_a_pagar":706}`
	tx, ok := ParseTaxes(js)
	if !ok {
		t.Fatal("debió leerse")
	}
	if tx.SalesBase != 9400 || tx.PurchasesBase != 6000 || tx.IGV != 612 || tx.IncomeTax != 94 || tx.Total != 706 || tx.Others != 0 {
		t.Fatalf("%+v", tx)
	}
	for _, bad := range []string{"", "null", "{}", "no json"} {
		if _, ok := ParseTaxes(bad); ok {
			t.Errorf("%q debió omitirse", bad)
		}
	}
}

package services

import (
	"testing"
)

// El número de operación de un pago que no es en efectivo es opcional: no se exige, y si se indica se conserva y va a la referencia.
func TestNormalizePosPayments_NumeroDeOperacionOpcional(t *testing.T) {
	in := &PosSaleIssueInput{Payments: []PosSalePaymentInput{
		{Method: "Yape", Amount: 30},
		{Method: "transferencia", Amount: 20, OperationNumber: "  OP-77 "},
		{Method: "efectivo", Amount: 50},
	}}
	out, method, ref, err := normalizePosPayments(in, 100)
	if err != nil {
		t.Fatalf("sin número de operación no debía fallar: %v", err)
	}
	if len(out) != 3 || out[0].OperationNumber != "" || out[1].OperationNumber != "OP-77" {
		t.Fatalf("pagos: %+v", out)
	}
	if method != "Yape + transferencia + efectivo" {
		t.Errorf("método: %q", method)
	}
	if ref != "OP-77" {
		t.Errorf("la referencia debía traer solo el número indicado: %q", ref)
	}

	// Un solo pago con tarjeta y sin número: antes se rechazaba.
	if _, _, ref, err := normalizePosPayments(&PosSaleIssueInput{Payments: []PosSalePaymentInput{{Method: "tarjeta", Amount: 10}}, PaymentReference: "Caja 2"}, 10); err != nil || ref != "Caja 2" {
		t.Fatalf("sin número debía usar la referencia general: %v %q", err, ref)
	}
}

// La nota de una línea se limpia (espacios y saltos de línea) y se recorta a 255 caracteres sin partir letras.
func TestNormalizePosItemNote(t *testing.T) {
	if got := normalizePosItemNote("  Entrega\n  en   oficina  "); got != "Entrega en oficina" {
		t.Errorf("limpieza: %q", got)
	}
	if got := normalizePosItemNote("   "); got != "" {
		t.Errorf("vacía: %q", got)
	}
	long := ""
	for i := 0; i < 300; i++ {
		long += "ñ"
	}
	if got := normalizePosItemNote(long); len([]rune(got)) != posItemNoteMaxLen {
		t.Errorf("largo: %d", len([]rune(got)))
	}
}

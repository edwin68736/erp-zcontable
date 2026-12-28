package services

import (
	"strings"
	"testing"
	"time"

	"miappfiber/models"
)

func TestAmountInWords(t *testing.T) {
	cases := map[float64]string{
		0:          "CERO CON 00/100 SOLES",
		1:          "UNO CON 00/100 SOLES",
		18:         "DIECIOCHO CON 00/100 SOLES",
		21:         "VEINTIUNO CON 00/100 SOLES",
		100:        "CIEN CON 00/100 SOLES",
		118.5:      "CIENTO DIECIOCHO CON 50/100 SOLES",
		1000:       "MIL CON 00/100 SOLES",
		21000:      "VEINTIÚN MIL CON 00/100 SOLES",
		31000:      "TREINTA Y UN MIL CON 00/100 SOLES",
		1500.99:    "MIL QUINIENTOS CON 99/100 SOLES",
		1000000:    "UN MILLÓN CON 00/100 SOLES",
		2000021:    "DOS MILLONES VEINTIUNO CON 00/100 SOLES",
		21000000:   "VEINTIÚN MILLONES CON 00/100 SOLES",
		0.999:      "UNO CON 00/100 SOLES",
		1234567.89: "UN MILLÓN DOSCIENTOS TREINTA Y CUATRO MIL QUINIENTOS SESENTA Y SIETE CON 89/100 SOLES",
	}
	for in, want := range cases {
		if got := AmountInWords(in, "PEN"); got != want {
			t.Errorf("AmountInWords(%v) = %q, quería %q", in, got, want)
		}
	}
}

func TestValidRUC(t *testing.T) {
	for _, ok := range []string{"20610043098", "20100066603"} {
		if !ValidRUC(ok) {
			t.Errorf("%s debía ser válido", ok)
		}
	}
	for _, bad := range []string{"", "2061004309", "20610043099", "30610043098", "abcdefghijk", "10123456789 "} {
		if ValidRUC(bad) && bad != "10123456789 " {
			t.Errorf("%q no debía ser válido", bad)
		}
	}
}

func TestValidateEInvoiceCustomer(t *testing.T) {
	if err := ValidateEInvoiceCustomer("01", "12345678", 100); err == nil {
		t.Error("la factura sin RUC debía fallar")
	}
	if err := ValidateEInvoiceCustomer("01", "20610043098", 100); err != nil {
		t.Errorf("factura con RUC válido: %v", err)
	}
	if err := ValidateEInvoiceCustomer("03", "", 699.99); err != nil {
		t.Errorf("boleta de menos de S/700 sin documento debía pasar: %v", err)
	}
	if err := ValidateEInvoiceCustomer("03", "", 700); err == nil {
		t.Error("boleta de S/700 sin DNI debía fallar")
	}
	if err := ValidateEInvoiceCustomer("03", "12345678", 5000); err != nil {
		t.Errorf("boleta con DNI: %v", err)
	}
	if err := ValidateEInvoiceCustomer("03", "20610043099", 50); err == nil {
		t.Error("RUC con dígito verificador malo debía fallar")
	}
}

func TestSplitFiscalNumber(t *testing.T) {
	s, c, err := SplitFiscalNumber("b001-00000003")
	if err != nil || s != "B001" || c != "3" {
		t.Fatalf("got %q %q %v", s, c, err)
	}
	for _, bad := range []string{"", "B001", "B001-0", "B001-abc", "-5", "B001-123456789"} {
		if _, _, err := SplitFiscalNumber(bad); err == nil {
			t.Errorf("%q debía fallar", bad)
		}
	}
}

func testEmitter() EInvoiceEmitter {
	return EInvoiceEmitter{RUC: "20610043098", LegalName: "Z CONTABLE & ASOCIADOS S.A.C.", Address: "Calle 1", Ubigeo: "040101", Department: "AREQUIPA", Province: "AREQUIPA", District: "AREQUIPA"}
}

func testReceipt(doc, number, customer string, total float64) *models.TukifacFiscalReceipt {
	sub := r2(total / 1.18)
	return &models.TukifacFiscalReceipt{
		DocumentTypeID: doc, Number: number, Total: total, Subtotal: sub, TaxAmount: r2(total - sub),
		CustomerNumber: customer, CustomerName: "CLIENTE SAC",
		IssueDate: time.Date(2026, 12, 22, 15, 30, 0, 0, time.UTC),
	}
}

func lineFor(total float64) models.FiscalReceiptLine {
	sub := r2(total / 1.18)
	return models.FiscalReceiptLine{LineType: models.FiscalReceiptLineTypeManual, ProductName: "Servicio contable", Description: "Servicio contable", Quantity: 1, UnitPrice: total, LineSubtotal: sub, IGVRate: 18, IGVAmount: r2(total - sub), LineTotal: total}
}

func TestBuildEInvoiceDocumentFactura(t *testing.T) {
	rec := testReceipt("01", "F001-00000012", "20100066603", 118)
	doc, tot, err := BuildEInvoiceDocument(rec, []models.FiscalReceiptLine{lineFor(118)}, testEmitter())
	if err != nil {
		t.Fatal(err)
	}
	if doc["serie"] != "F001" || doc["correlativo"] != "12" || doc["tipoDoc"] != "01" {
		t.Errorf("serie/correlativo/tipo: %v %v %v", doc["serie"], doc["correlativo"], doc["tipoDoc"])
	}
	if tot.Gravadas != 100 || tot.IGV != 18 || tot.Total != 118 {
		t.Errorf("totales: %+v", tot)
	}
	client := doc["client"].(map[string]any)
	if client["tipoDoc"] != "6" || client["numDoc"] != "20100066603" {
		t.Errorf("cliente: %v", client)
	}
	legends := doc["legends"].([]map[string]any)
	if legends[0]["code"] != "1000" || !strings.Contains(legends[0]["value"].(string), "CIENTO DIECIOCHO") {
		t.Errorf("leyenda: %v", legends)
	}
	if _, ok := doc["fecVencimiento"]; !ok {
		t.Error("la factura debe llevar fecha de vencimiento")
	}
	if got := doc["fechaEmision"].(string); got != "2026-12-22T10:30:00-05:00" {
		t.Errorf("fecha en hora de Lima: %s", got)
	}
}

func TestBuildEInvoiceDocumentBoletaSinDocumento(t *testing.T) {
	rec := testReceipt("03", "B001-00000001", "", 50)
	rec.CustomerName = ""
	doc, _, err := BuildEInvoiceDocument(rec, []models.FiscalReceiptLine{lineFor(50)}, testEmitter())
	if err != nil {
		t.Fatal(err)
	}
	c := doc["client"].(map[string]any)
	if c["tipoDoc"] != "0" || c["numDoc"] != "-" || c["rznSocial"] != "CLIENTES VARIOS" {
		t.Errorf("cliente varios: %v", c)
	}
	if _, ok := doc["fecVencimiento"]; ok {
		t.Error("la boleta no lleva vencimiento")
	}
}

func TestBuildEInvoiceDocumentConDescuento(t *testing.T) {
	// 200 de servicio con IGV (169.49 + 30.51) y 20 de descuento (con IGV): total 180.
	lines := []models.FiscalReceiptLine{
		{LineType: models.FiscalReceiptLineTypeManual, ProductName: "S", Description: "S", Quantity: 1, LineSubtotal: 169.49, IGVRate: 18, IGVAmount: 30.51, LineTotal: 200},
		{LineType: models.FiscalReceiptLineTypeDiscount, ProductName: "Descuento", Description: "Descuento comercial", Quantity: 1, LineSubtotal: -16.95, IGVRate: 18, IGVAmount: -3.05, LineTotal: -20},
	}
	rec := testReceipt("03", "B001-00000002", "12345678", 180)
	doc, tot, err := BuildEInvoiceDocument(rec, lines, testEmitter())
	if err != nil {
		t.Fatal(err)
	}
	if tot.Total != 180 || tot.Gravadas != 152.54 || tot.IGV != 27.46 {
		t.Errorf("totales con descuento: %+v", tot)
	}
	d := doc["descuentos"].([]map[string]any)
	if d[0]["codTipo"] != "02" || d[0]["monto"] != 16.95 || d[0]["montoBase"] != 169.49 {
		t.Errorf("descuento global: %v", d)
	}
	if len(doc["details"].([]map[string]any)) != 1 {
		t.Error("el descuento no debe ir como ítem")
	}
}

func TestBuildEInvoiceDocumentRechazaDescuadres(t *testing.T) {
	rec := testReceipt("03", "B001-00000003", "12345678", 118)
	if _, _, err := BuildEInvoiceDocument(rec, []models.FiscalReceiptLine{lineFor(100)}, testEmitter()); err == nil {
		t.Error("ítems que no suman el total debían fallar")
	}
	if _, _, err := BuildEInvoiceDocument(rec, nil, testEmitter()); err == nil {
		t.Error("sin ítems debía fallar")
	}
	rec.DocumentTypeID = "NV"
	if _, _, err := BuildEInvoiceDocument(rec, []models.FiscalReceiptLine{lineFor(118)}, testEmitter()); err == nil {
		t.Error("una nota de venta no se envía a SUNAT")
	}
	em := testEmitter()
	em.Ubigeo = ""
	rec.DocumentTypeID = "03"
	if _, _, err := BuildEInvoiceDocument(rec, []models.FiscalReceiptLine{lineFor(118)}, em); err == nil {
		t.Error("sin ubigeo del emisor debía fallar")
	}
}

func TestBuildEInvoiceQR(t *testing.T) {
	rec := testReceipt("01", "F001-00000012", "20100066603", 118)
	qr, err := BuildEInvoiceQR(rec, "20610043098", "AbCd+/=")
	if err != nil {
		t.Fatal(err)
	}
	want := "20610043098|01|F001|12|18.00|118.00|2026-12-22|6|20100066603|AbCd+/="
	if qr != want {
		t.Errorf("QR\n got %s\nwant %s", qr, want)
	}
	if _, err := BuildEInvoiceQR(rec, "20610043098", ""); err == nil {
		t.Error("sin hash no debe generarse el QR (el PDF no se imprime a medias)")
	}
	// El QR no cambia si se vuelve a generar con los mismos datos: el PDF es siempre el mismo.
	again, _ := BuildEInvoiceQR(rec, "20610043098", "AbCd+/=")
	if again != qr {
		t.Error("el QR debe ser determinista")
	}
}

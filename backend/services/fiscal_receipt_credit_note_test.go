package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"miappfiber/database"
	"miappfiber/models"
)

func creditNoteTestEmitter() EInvoiceEmitter {
	return EInvoiceEmitter{RUC: "20610043098", LegalName: "Z CONTABLE & ASOCIADOS S.A.C.", Address: "Calle 1",
		Ubigeo: "040101", Department: "AREQUIPA", Province: "AREQUIPA", District: "AREQUIPA"}
}

func creditNoteTestReceipt(total float64, lines []models.FiscalReceiptLine) *models.TukifacFiscalReceipt {
	return &models.TukifacFiscalReceipt{
		DocumentTypeID: models.FiscalDocTypeCreditNote, Number: "BC01-00000001", Total: total, IssueDate: time.Now(),
		CustomerNumber: "12345678", CustomerName: "JUAN PEREZ", NoteReasonCode: "01", NoteReason: "Anulación de la operación",
		AffectedDocType: "03", AffectedNumber: "B901-00000001",
	}
}

func TestBuildCreditNoteDocument(t *testing.T) {
	lines := []models.FiscalReceiptLine{{LineType: models.FiscalReceiptLineTypeManual, ProductName: "Servicio", Description: "Honorarios",
		Quantity: 1, LineSubtotal: 100, IGVRate: 18, IGVAmount: 18, LineTotal: 118}}
	rec := creditNoteTestReceipt(118, lines)
	doc, tot, err := BuildEInvoiceDocument(rec, lines, creditNoteTestEmitter())
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]any{"tipoDoc": "07", "serie": "BC01", "correlativo": "1", "codMotivo": "01",
		"tipDocAfectado": "03", "numDocfectado": "B901-1", "desMotivo": "Anulación de la operación", "mtoImpVenta": 118.0}
	for k, want := range checks {
		if doc[k] != want {
			t.Errorf("%s = %v, esperaba %v", k, doc[k], want)
		}
	}
	// Campos que solo existen en facturas/boletas: la nota no los lleva.
	for _, k := range []string{"tipoOperacion", "descuentos", "fecVencimiento"} {
		if _, ok := doc[k]; ok {
			t.Errorf("la nota de crédito no debe llevar %q", k)
		}
	}
	if tot.Total != 118 || tot.Gravadas != 100 || tot.IGV != 18 {
		t.Errorf("totales: %+v", tot)
	}
}

func TestBuildCreditNoteSpreadsGlobalDiscount(t *testing.T) {
	// Original: S/ 200 + IGV con descuento global de S/ 50 → base 150, IGV 27, total 177.
	lines := []models.FiscalReceiptLine{
		{LineType: models.FiscalReceiptLineTypeManual, Description: "A", Quantity: 1, LineSubtotal: 120, IGVRate: 18, IGVAmount: 21.6, LineTotal: 141.6},
		{LineType: models.FiscalReceiptLineTypeManual, Description: "B", Quantity: 1, LineSubtotal: 80, IGVRate: 18, IGVAmount: 14.4, LineTotal: 94.4},
		{LineType: models.FiscalReceiptLineTypeDiscount, Description: "Descuento", Quantity: 1, LineSubtotal: -50, IGVRate: 18, IGVAmount: -9, LineTotal: -59},
	}
	rec := creditNoteTestReceipt(177, lines)
	doc, tot, err := BuildEInvoiceDocument(rec, lines, creditNoteTestEmitter())
	if err != nil {
		t.Fatal(err)
	}
	if tot.Gravadas != 150 || tot.IGV != 27 || tot.Total != 177 {
		t.Fatalf("la nota debe acreditar exactamente lo cobrado: %+v", tot)
	}
	if _, ok := doc["descuentos"]; ok {
		t.Error("la nota no lleva descuento global: se reparte en las líneas")
	}
	if n := len(doc["details"].([]map[string]any)); n != 2 {
		t.Errorf("la línea de descuento no viaja como ítem: %d ítems", n)
	}
}

func TestBuildCreditNoteNeedsTheAffectedDocument(t *testing.T) {
	lines := []models.FiscalReceiptLine{{Description: "X", Quantity: 1, LineSubtotal: 100, IGVRate: 18, IGVAmount: 18, LineTotal: 118}}
	rec := creditNoteTestReceipt(118, lines)
	rec.AffectedNumber = ""
	if _, _, err := BuildEInvoiceDocument(rec, lines, creditNoteTestEmitter()); err == nil {
		t.Error("sin comprobante afectado no puede armarse la nota")
	}
	rec = creditNoteTestReceipt(118, lines)
	rec.NoteReasonCode = "04" // descuento global: aún no se emite
	if _, _, err := BuildEInvoiceDocument(rec, lines, creditNoteTestEmitter()); err == nil {
		t.Error("un motivo no soportado debía rechazarse")
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("no ocurrió a tiempo: %s", what)
}

// waitForLong como waitFor pero con más margen: el sondeo del facturador espera unos segundos entre consultas.
func waitForLong(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("no ocurrió a tiempo: %s", what)
}

func TestCreditNoteAnnulsAnAcceptedBoleta(t *testing.T) {
	f, svc := setupEInvoiceIssueDB(t, "", "tok", true)
	co := seedPPICompany(t, database.DB, "12345678")
	bser := seedElectronicSeries(t, "03", "B901", true)
	f.set(map[string]any{"status": "accepted", "hash": "DIGEST==", "sunat_code": "0", "sunat_message": "aceptada"})

	rec, err := svc.IssuePosSale(0, PosSaleIssueInput{Kind: "boleta", CompanyID: co.ID, SeriesID: bser.ID,
		Lines: []PosSaleLineInput{ppiManualLine(100)}, PaymentMethod: "efectivo"}, false)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "boleta aceptada", func() bool {
		var r models.TukifacFiscalReceipt
		database.DB.First(&r, rec.ID)
		return r.EInvoiceStatus == EInvoiceStatusAccepted
	})

	notes := NewFiscalReceiptCreditNoteService()
	// Sin serie de notas de crédito no se emite, y el mensaje dice qué crear.
	if _, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{}, 1); err == nil || !strings.Contains(err.Error(), "serie de notas de crédito") {
		t.Fatalf("debía pedir la serie de notas: %v", err)
	}
	// Una serie de factura no sirve para la nota de una boleta.
	seedElectronicSeries(t, "07", "FC01", true)
	if _, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{}, 1); err == nil {
		t.Fatal("la serie FC01 no corrige boletas")
	}
	ncSer := seedElectronicSeries(t, "07", "BC01", true)

	// Motivos que aún no se emiten.
	if _, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{ReasonCode: "04"}, 1); err == nil {
		t.Error("el descuento global no está soportado")
	}
	// El error por RUC es solo de facturas.
	if _, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{ReasonCode: "02"}, 1); err == nil {
		t.Error("el motivo 02 no corresponde a una boleta")
	}

	// La nota queda en proceso (SUNAT aún no responde).
	f.set(map[string]any{"status": "queued"})
	nc, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if nc.Number != "BC01-00000001" || nc.DocumentTypeID != "07" || nc.AffectedNumber != rec.Number || nc.NoteReasonCode != "01" {
		t.Fatalf("nota: %+v", nc)
	}
	if n := currentNumber(t, ncSer.ID); n != 1 {
		t.Errorf("correlativo de la serie de notas = %d", n)
	}
	waitFor(t, "nota enviada al facturador", func() bool {
		var r models.TukifacFiscalReceipt
		database.DB.First(&r, nc.ID)
		return r.FacturadorUUID != ""
	})
	sent := f.lastEmit["document"].(map[string]any)
	if sent["tipoDoc"] != "07" || sent["serie"] != "BC01" || sent["codMotivo"] != "01" || sent["tipDocAfectado"] != "03" {
		t.Errorf("lo enviado al facturador: %v", sent)
	}

	// Mientras la nota está en proceso, el comprobante sigue vigente y no admite otra nota encima.
	var still models.TukifacFiscalReceipt
	database.DB.First(&still, rec.ID)
	if still.AnnulledByReceiptID != nil {
		t.Fatal("no debe quedar anulado antes de que SUNAT acepte la nota")
	}
	if _, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{}, 1); err == nil || !strings.Contains(err.Error(), "ya tiene la nota de crédito BC01-00000001") {
		t.Fatalf("una segunda nota debía bloquearse: %v", err)
	}

	// SUNAT acepta la nota: el comprobante queda anulado y el pago queda libre para un comprobante nuevo.
	f.set(map[string]any{"status": "accepted", "hash": "NCDIGEST==", "sunat_code": "0", "sunat_message": "aceptada"})
	if err := NewEInvoiceService().Refresh(context.Background(), nc.ID); err != nil {
		t.Fatal(err)
	}
	var orig models.TukifacFiscalReceipt
	database.DB.First(&orig, rec.ID)
	if orig.AnnulledByReceiptID == nil || *orig.AnnulledByReceiptID != nc.ID || orig.AnnulledByNumber != "BC01-00000001" || orig.AnnulledAt == nil {
		t.Fatalf("el comprobante debía quedar anulado: %+v", orig)
	}
	if orig.LinkedPaymentID != nil {
		var pay models.Payment
		database.DB.First(&pay, *orig.LinkedPaymentID)
		if pay.FiscalStatus != "pending_receipt" {
			t.Errorf("el pago debe quedar sin comprobante vigente: %q", pay.FiscalStatus)
		}
	}
	if _, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{}, 1); err == nil || !strings.Contains(err.Error(), "ya está anulado") {
		t.Fatalf("un comprobante anulado no se anula dos veces: %v", err)
	}
	// Repetir la aceptación no cambia nada.
	if err := applyCreditNoteAcceptance(nc); err != nil {
		t.Fatal(err)
	}
}

func TestCreditNoteOnlyForAcceptedElectronicReceipts(t *testing.T) {
	reason, _ := CreditNoteReasonByCode("01")
	cases := map[string]models.TukifacFiscalReceipt{
		"interno":    {DocumentTypeID: "03", EInvoiceStatus: EInvoiceStatusNone},
		"en proceso": {DocumentTypeID: "03", EInvoiceStatus: EInvoiceStatusSigned},
		"rechazado":  {DocumentTypeID: "03", EInvoiceStatus: EInvoiceStatusRejected},
		"con error":  {DocumentTypeID: "03", EInvoiceStatus: EInvoiceStatusError},
		"nota venta": {DocumentTypeID: "NV", EInvoiceStatus: EInvoiceStatusAccepted},
	}
	for name, rec := range cases {
		rec := rec
		if err := validateAnnullable(&rec, reason); err == nil {
			t.Errorf("%s: no debía permitirse la nota", name)
		}
	}
	for _, st := range []string{EInvoiceStatusAccepted, EInvoiceStatusObserved} {
		rec := models.TukifacFiscalReceipt{DocumentTypeID: "03", EInvoiceStatus: st}
		if err := validateAnnullable(&rec, reason); err != nil {
			t.Errorf("%s: %v", st, err)
		}
	}
}

func TestEInvoiceRecoversTheHashFromTheSignedXMLWhenTheFacturadorSendsNone(t *testing.T) {
	f := newFakeFacturador(t, "tok")
	db, svc := setupEInvoiceDB(t, f.srv.URL, "tok")
	rec := seedElectronicReceipt(t, db, EInvoiceStatusPending)
	ctx := context.Background()
	if err := svc.Submit(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	// SUNAT aceptó con observaciones, pero el facturador no devolvió el valor resumen.
	f.files["signed_xml"] = `<?xml version="1.0"?><Invoice><ds:Signature><ds:SignedInfo><ds:Reference><ds:DigestValue>RESUMEN-DEL-XML=</ds:DigestValue></ds:Reference></ds:SignedInfo></ds:Signature></Invoice>`
	f.files["cdr"] = "PK-cdr"
	f.set(map[string]any{"status": "observed", "hash": "", "sunat_code": "0", "sunat_message": "aceptada con observaciones"})
	if err := svc.Refresh(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	got := reload(t, db, rec.ID)
	if got.SunatHash != "RESUMEN-DEL-XML=" || !strings.HasSuffix(got.QRData, "|RESUMEN-DEL-XML=") {
		t.Fatalf("el hash debía salir del XML firmado: hash=%q qr=%q", got.SunatHash, got.QRData)
	}
	// Una vez fijado no se vuelve a tocar.
	f.files["signed_xml"] = `<Invoice><ds:DigestValue>OTRO=</ds:DigestValue></Invoice>`
	if err := svc.Refresh(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	if again := reload(t, db, rec.ID); again.SunatHash != "RESUMEN-DEL-XML=" {
		t.Errorf("el hash congelado cambió: %q", again.SunatHash)
	}
}

// Caso real de pruebas: la serie BC02 chocó con un número que otro sistema ya usó en SUNAT (1033). Esa nota quedó en
// error CON código, y no debe impedir emitir otra con el siguiente número.
func TestCreditNoteInErrorWithSunatCodeDoesNotBlockANewOne(t *testing.T) {
	// Las pruebas anteriores pueden dejar sondeos en curso con los mismos números de comprobante (cada una tiene su
	// propia base): se limpian para que este envío no se tome por «ya en proceso».
	einvoiceInFlight.Range(func(k, _ any) bool { einvoiceInFlight.Delete(k); return true })
	f, svc := setupEInvoiceIssueDB(t, "", "tok", true)
	co := seedPPICompany(t, database.DB, "12345678")
	bser := seedElectronicSeries(t, "03", "B901", true)
	f.set(map[string]any{"status": "accepted", "hash": "DIGEST==", "sunat_code": "0", "sunat_message": "aceptada"})
	rec, err := svc.IssuePosSale(0, PosSaleIssueInput{Kind: "boleta", CompanyID: co.ID, SeriesID: bser.ID,
		Lines: []PosSaleLineInput{ppiManualLine(1)}, PaymentMethod: "efectivo"}, false)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "boleta aceptada", func() bool {
		var r models.TukifacFiscalReceipt
		database.DB.First(&r, rec.ID)
		return r.EInvoiceStatus == EInvoiceStatusAccepted
	})
	seedElectronicSeries(t, "07", "BC02", true)
	notes := NewFiscalReceiptCreditNoteService()

	f.set(map[string]any{"status": "error", "sunat_code": "1033", "sunat_message": "El comprobante fue registrado previamente con otros datos"})
	first, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	waitForLong(t, "primera nota en error", func() bool {
		var r models.TukifacFiscalReceipt
		database.DB.First(&r, first.ID)
		return r.EInvoiceStatus == EInvoiceStatusError && r.SunatCode == "1033"
	})

	f.set(map[string]any{"status": "accepted", "hash": "DIGEST2==", "sunat_code": "0", "sunat_message": "aceptada"})
	second, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{}, 1)
	if err != nil {
		t.Fatalf("la nota con error definitivo no debía bloquear: %v", err)
	}
	if second.Number != "BC02-00000002" {
		t.Errorf("número de la segunda nota = %s", second.Number)
	}
	waitForLong(t, "boleta anulada", func() bool {
		var r models.TukifacFiscalReceipt
		database.DB.First(&r, rec.ID)
		return r.AnnulledByReceiptID != nil
	})

	// Una nota en error SIN código (el facturador no llegó a SUNAT) sí sigue bloqueando hasta reintentarla.
	var other models.TukifacFiscalReceipt
	database.DB.Model(&other).Where("id = ?", first.ID).Update("sunat_code", "")
	database.DB.Model(&models.TukifacFiscalReceipt{}).Where("id = ?", second.ID).Update("e_invoice_status", EInvoiceStatusRejected)
	database.DB.Model(&models.TukifacFiscalReceipt{}).Where("id = ?", rec.ID).Updates(map[string]any{"annulled_by_receipt_id": nil, "annulled_by_number": ""})
	if _, err := notes.IssueCreditNote(rec.ID, CreditNoteInput{}, 1); err == nil {
		t.Error("una nota en error sin veredicto debía bloquear")
	}
}

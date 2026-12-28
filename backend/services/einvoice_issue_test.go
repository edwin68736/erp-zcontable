package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"miappfiber/database"
	"miappfiber/models"
)

func setupEInvoiceIssueDB(t *testing.T, facturadorURL, token string, enabled bool) (*fakeFacturador, *PosSaleService) {
	t.Helper()
	db := setupPosPaymentIntegrationTestDB(t)
	if err := db.AutoMigrate(&models.FirmConfig{}, &models.EInvoiceSettings{}); err != nil {
		t.Fatal(err)
	}
	f := newFakeFacturador(t, token)
	sealed, _ := sealSecret(token)
	db.Create(&models.FirmConfig{Name: "Z CONTABLE & ASOCIADOS S.A.C.", RUC: "20610043098", Address: "Calle 1"})
	syncedAt := time.Now()
	db.Create(&models.EInvoiceSettings{
		Enabled: enabled, FacturadorURL: f.srv.URL, TokenSealed: sealed, Environment: "pruebas", LastSyncAt: &syncedAt,
		SendMode: "pse", Provider: "validapse", AutomaticSend: true, Ubigeo: "040101",
	})
	return f, NewPosSaleService()
}

func seedElectronicSeries(t *testing.T, code, series string, sends bool) models.FiscalDocumentSeries {
	t.Helper()
	s := models.FiscalDocumentSeries{Name: "Serie " + series, SunatCode: code, Series: series, Active: true, Area: "administracion", SendsToSunat: sends}
	if err := database.DB.Create(&s).Error; err != nil {
		t.Fatal(err)
	}
	return s
}

func currentNumber(t *testing.T, id uint) int {
	t.Helper()
	var s models.FiscalDocumentSeries
	if err := database.DB.First(&s, id).Error; err != nil {
		t.Fatal(err)
	}
	return s.CurrentNumber
}

func TestElectronicIssueValidatesBeforeConsumingTheCorrelative(t *testing.T) {
	_, svc := setupEInvoiceIssueDB(t, "", "tok", false)
	co := seedPPICompany(t, database.DB, "12345678") // DNI
	ser := seedElectronicSeries(t, "01", "F001", true)

	// Facturación deshabilitada en Ajustes.
	_, err := svc.IssuePosSale(0, PosSaleIssueInput{Kind: "factura", CompanyID: co.ID, SeriesID: ser.ID,
		Lines: []PosSaleLineInput{ppiManualLine(100)}, PaymentMethod: "efectivo"}, false)
	if err == nil || !strings.Contains(err.Error(), "no está habilitada") {
		t.Fatalf("debía exigir la habilitación: %v", err)
	}
	database.DB.Model(&models.EInvoiceSettings{}).Where("1 = 1").Update("enabled", true)

	// Factura a un cliente con DNI (sin RUC).
	_, err = svc.IssuePosSale(0, PosSaleIssueInput{Kind: "factura", CompanyID: co.ID, SeriesID: ser.ID,
		Lines: []PosSaleLineInput{ppiManualLine(100)}, PaymentMethod: "efectivo"}, false)
	if err == nil || !strings.Contains(err.Error(), "RUC") {
		t.Fatalf("la factura sin RUC debía rechazarse: %v", err)
	}
	if n := currentNumber(t, ser.ID); n != 0 {
		t.Fatalf("un rechazo previo no debe gastar correlativo (quedó en %d)", n)
	}

	// Boleta de S/ 700 a un cliente sin documento.
	anon := seedPPICompany(t, database.DB, "SIN-DOC-1")
	bser := seedElectronicSeries(t, "03", "B001", true)
	_, err = svc.IssuePosSale(0, PosSaleIssueInput{Kind: "boleta", CompanyID: anon.ID, SeriesID: bser.ID,
		Lines: []PosSaleLineInput{ppiManualLine(700)}, PaymentMethod: "efectivo"}, false)
	if err == nil || !strings.Contains(err.Error(), "DNI") {
		t.Fatalf("la boleta de S/700 sin DNI debía rechazarse: %v", err)
	}
	if n := currentNumber(t, bser.ID); n != 0 {
		t.Fatalf("correlativo gastado en un rechazo: %d", n)
	}
}

func TestElectronicIssueEndToEndWithFakeFacturador(t *testing.T) {
	f, svc := setupEInvoiceIssueDB(t, "", "tok", true)
	co := seedPPICompany(t, database.DB, "12345678")
	ser := seedElectronicSeries(t, "03", "B001", true)
	// El facturador ya firmó: devuelve el hash apenas se consulta.
	f.set(map[string]any{"status": "sent", "hash": "DIGEST=="})

	rec, err := svc.IssuePosSale(0, PosSaleIssueInput{Kind: "boleta", CompanyID: co.ID, SeriesID: ser.ID,
		Lines: []PosSaleLineInput{ppiManualLine(100)}, PaymentMethod: "efectivo"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if rec.EInvoiceStatus != EInvoiceStatusPending || !strings.HasPrefix(rec.Number, "B001-") {
		t.Fatalf("nace pendiente de firma: %+v", rec)
	}
	if n := currentNumber(t, ser.ID); n != 1 {
		t.Fatalf("correlativo = %d", n)
	}

	// El envío corre en segundo plano: se espera a que quede firmado (hash + QR congelados).
	deadline := time.Now().Add(10 * time.Second)
	var got models.TukifacFiscalReceipt
	for time.Now().Before(deadline) {
		database.DB.First(&got, rec.ID)
		if got.SunatHash != "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got.SunatHash != "DIGEST==" || got.EInvoiceStatus != EInvoiceStatusSigned {
		t.Fatalf("debía quedar firmado: hash=%q status=%q err=%q", got.SunatHash, got.EInvoiceStatus, got.EInvoiceLastError)
	}
	if !strings.HasPrefix(got.QRData, "20610043098|03|B001|1|") || !strings.HasSuffix(got.QRData, "|DIGEST==") {
		t.Fatalf("QR: %s", got.QRData)
	}
	sent := f.lastEmit["document"].(map[string]any)
	if sent["serie"] != "B001" || sent["correlativo"] != "1" {
		t.Errorf("lo enviado al facturador: %v", sent)
	}
	// Idempotencia ante un segundo disparo (p. ej. el worker): no vuelve a emitir.
	_ = NewEInvoiceService().Submit(context.Background(), rec.ID)
	if f.emitCalls != 1 {
		t.Errorf("emit repetido: %d", f.emitCalls)
	}
}

func TestInternalSeriesStillWorkWithoutEInvoice(t *testing.T) {
	_, svc := setupEInvoiceIssueDB(t, "", "tok", false)
	co := seedPPICompany(t, database.DB, "SIN-DOC-2")
	ser := seedElectronicSeries(t, "03", "BX01", false) // serie interna: no envía a SUNAT
	rec, err := svc.IssuePosSale(0, PosSaleIssueInput{Kind: "boleta", CompanyID: co.ID, SeriesID: ser.ID,
		Lines: []PosSaleLineInput{ppiManualLine(1000)}, PaymentMethod: "efectivo"}, false)
	if err != nil {
		t.Fatalf("una serie interna no exige nada de SUNAT: %v", err)
	}
	if rec.EInvoiceStatus != EInvoiceStatusNone {
		t.Errorf("no debe quedar pendiente de envío: %q", rec.EInvoiceStatus)
	}
}

func TestSeriesGuardrails(t *testing.T) {
	setupPosPaymentIntegrationTestDB(t)
	svc := NewFiscalDocumentSeriesService()
	yes := true

	// Formato exigido para series que se envían.
	if _, err := svc.Create(&FiscalDocumentSeriesInput{Name: "Factura", SunatCode: "01", Series: "B001", SendsToSunat: &yes}); err == nil {
		t.Error("factura con serie B debía rechazarse")
	}
	if _, err := svc.Create(&FiscalDocumentSeriesInput{Name: "NV", SunatCode: "00", Series: "NV01", SendsToSunat: &yes}); err == nil {
		t.Error("la nota de venta no se envía")
	}
	f1, err := svc.Create(&FiscalDocumentSeriesInput{Name: "Factura Cont.", SunatCode: "01", Series: "F001", SendsToSunat: &yes})
	if err != nil {
		t.Fatal(err)
	}
	if f1.Area != "contabilidad" || !f1.IsDefault {
		t.Errorf("la primera serie del área/tipo queda por defecto: %+v", f1)
	}
	f2, err := svc.Create(&FiscalDocumentSeriesInput{Name: "Factura Cont. 2", SunatCode: "01", Series: "F002", SendsToSunat: &yes, IsDefault: &yes})
	if err != nil {
		t.Fatal(err)
	}
	var again models.FiscalDocumentSeries
	database.DB.First(&again, f1.ID)
	if again.IsDefault || !f2.IsDefault {
		t.Errorf("una sola por defecto: f1=%v f2=%v", again.IsDefault, f2.IsDefault)
	}
	// Otra área: su propio por defecto.
	adm, err := svc.Create(&FiscalDocumentSeriesInput{Name: "Factura Adm.", SunatCode: "01", Series: "F003", Area: "administracion", SendsToSunat: &yes})
	if err != nil || !adm.IsDefault || adm.Area != "administracion" {
		t.Fatalf("por área: %+v %v", adm, err)
	}
	if d, err := svc.DefaultFor("administracion", "01"); err != nil || d.ID != adm.ID {
		t.Errorf("DefaultFor: %+v %v", d, err)
	}

	// Correlativo: subir es libre, bajar solo hasta lo emitido.
	ten := 10
	if _, err := svc.Update(f2.ID, &FiscalDocumentSeriesInput{CurrentNumber: &ten}); err != nil {
		t.Fatalf("subir correlativo: %v", err)
	}
	for _, n := range []int{8, 9, 10} {
		database.DB.Create(&models.TukifacFiscalReceipt{
			ExternalID: "x" + string(rune('a'+n)), CompanyID: 1, DocumentTypeID: "01",
			Number: FormatFiscalCorrelative("F002", n), FiscalSeriesID: &f2.ID,
		})
	}
	five := 5
	if _, err := svc.Update(f2.ID, &FiscalDocumentSeriesInput{CurrentNumber: &five}); err == nil || !strings.Contains(err.Error(), "10") {
		t.Errorf("no se puede bajar bajo lo emitido: %v", err)
	}
	ten2 := 10
	if _, err := svc.Update(f2.ID, &FiscalDocumentSeriesInput{CurrentNumber: &ten2}); err != nil {
		t.Errorf("dejarlo en lo emitido es válido: %v", err)
	}
	// Con comprobantes emitidos no se cambia el código ni se vuelve interna.
	if _, err := svc.Update(f2.ID, &FiscalDocumentSeriesInput{Series: "F009"}); err == nil {
		t.Error("renombrar una serie con comprobantes debía rechazarse")
	}
	no := false
	if _, err := svc.Update(f2.ID, &FiscalDocumentSeriesInput{SendsToSunat: &no}); err == nil {
		t.Error("una serie con comprobantes enviados no vuelve a interna")
	}
	// Una serie interna con historial no pasa a SUNAT (esos números nunca se enviaron).
	internal := models.FiscalDocumentSeries{Name: "B interna", SunatCode: "03", Series: "BI01", Active: true, CurrentNumber: 3}
	database.DB.Create(&internal)
	database.DB.Create(&models.TukifacFiscalReceipt{ExternalID: "yy", CompanyID: 1, DocumentTypeID: "03", Number: "BI01-00000003", FiscalSeriesID: &internal.ID})
	if _, err := svc.Update(internal.ID, &FiscalDocumentSeriesInput{SendsToSunat: &yes}); err == nil {
		t.Error("una serie interna con historial no debía pasar a SUNAT")
	}
}

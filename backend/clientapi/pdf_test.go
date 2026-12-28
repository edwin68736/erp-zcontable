package clientapi_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"miappfiber/clientapi/settlements"
	"miappfiber/clientapi/store"
	"miappfiber/models"
)

// dump guarda el PDF en CLIENTAPI_DUMP_PDF (carpeta) para revisarlo a ojo; no hace nada si la variable no está.
func dump(t *testing.T, name string, data []byte) {
	if dir := os.Getenv("CLIENTAPI_DUMP_PDF"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, name), data, 0o644)
	}
}

func containsAll(t *testing.T, body []byte, what string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !bytes.Contains(body, []byte(w)) {
			t.Errorf("%s: falta %q", what, w)
		}
	}
}

// pdfWorld agrega al mundo común los datos del estudio, las cuentas de pago y un QR.
func pdfWorld(t *testing.T) *world {
	w := newWorld(t)
	e := w.e
	e.writeStorage("firm/logo.png", pngBytes(t, 200, 60))
	e.writeStorage("firm/qr.png", pngBytes(t, 120, 120))
	e.db.Create(&models.FirmConfig{Name: "Estudio ZContable", RUC: "20123456789", Address: "Av. Siempre Viva 123, Arequipa", Phone: "054-123456",
		Email: "info@estudio.pe", LogoURL: "/storage/firm/logo.png", TukifacAPIToken: "TOKEN-SECRETO-TUKIFAC",
		StatementPaymentObservations: "Enviar constancia por WhatsApp", StatementPaymentQrURL: "/storage/firm/qr.png", StatementPaymentQrCaption: "Paga con Yape",
		StatementWhatsappNotice: "Avise su pago por WhatsApp."})
	e.db.Create(&store.ClientPaymentAccount{DocumentType: "rh", Bank: "BCP", Holder: "Estudio ZContable SAC", AccountType: "Cuenta corriente soles",
		AccountNumber: "215-1234567-0-12", CCI: "00221500123456701234", Active: true, SortOrder: 1})
	e.db.Create(&store.ClientPaymentAccount{DocumentType: "factura", Bank: "BBVA", Holder: "Estudio ZContable SAC", AccountNumber: "0011-0123-0100", Active: true})
	e.db.Model(&store.ClientAppSettings{}).Where("1 = 1").Update("whatsapp_number", "+51 999 000 111")
	return w
}

func TestPDFLiquidacion_contenidoYCabeceras(t *testing.T) {
	w := pdfWorld(t)
	e := w.e
	url := base + fmt.Sprintf("/settlements/%d/pdf", w.setl.ID)
	code, hdr, body := e.get(url, w.tokA, cid(w.a))
	if code != 200 {
		t.Fatalf("pdf: %d %s", code, body)
	}
	dump(t, "liquidacion.pdf", body)
	if ct := hdr.Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type: %q", ct)
	}
	if cd := hdr.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, ".pdf") {
		t.Errorf("Content-Disposition: %q", cd)
	}
	if cc := hdr.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control: %q", cc)
	}
	if !bytes.HasPrefix(body, []byte("%PDF-")) || !bytes.Contains(body, []byte("%%EOF")) {
		t.Fatalf("no es un PDF válido: %q", body[:min(20, len(body))])
	}
	containsAll(t, body, "liquidación", "Detalle de impuestos", "Honorarios y cargos del estudio",
		"Estos impuestos se pagan en SUNAT, no al estudio", "Total honorarios a pagar", "S/ 590.00", "Asesor", "Tr", "LIQ-202612",
		"Empresa A SAC", "20601234567", "Datos de pago", "BCP", "215-1234567-0-12", "00221500123456701234", "Enviar constancia por WhatsApp",
		"Recomendaciones tributarias", "Estudio ZContable")
	// Los impuestos son informativos: aparecen por separado y NUNCA sumados a los honorarios (590 + 706 = 1,296).
	containsAll(t, body, "impuestos", "S/ 706.00", "S/ 94.00", "S/ 612.00")
	for _, bad := range []string{"1,296.00", "1296.00", "IMPUESTO COBRABLE", "NOTA INTERNA", "TOKEN-SECRETO", "BBVA" /* juego de factura */} {
		if bytes.Contains(body, []byte(bad)) {
			t.Errorf("el PDF no debe contener %q", bad)
		}
	}
	// Tiene imágenes (logo y QR) incrustadas.
	if n := bytes.Count(body, []byte("/Subtype /Image")); n < 2 {
		t.Errorf("faltan imágenes (logo y QR): %d", n)
	}
}

func TestPDFLiquidacion_juegoFacturaYSinImpuestos(t *testing.T) {
	w := pdfWorld(t)
	e := w.e
	e.db.Model(&models.TaxSettlement{}).Where("id = ?", w.setl.ID).Updates(map[string]any{"payment_document_type": "factura", "pdt621_json": ""})
	code, _, body := e.get(base+fmt.Sprintf("/settlements/%d/pdf", w.setl.ID), w.tokA, cid(w.a))
	if code != 200 {
		t.Fatalf("pdf: %d", code)
	}
	containsAll(t, body, "factura", "BBVA", "0011-0123-0100", "Honorarios y cargos del estudio")
	if bytes.Contains(body, []byte("BCP")) || bytes.Contains(body, []byte("Detalle de impuestos")) {
		t.Errorf("con factura y sin impuestos no debe salir el juego RH ni el bloque de impuestos")
	}
}

func TestPDFLiquidacion_aislamientoYGuardado(t *testing.T) {
	w := pdfWorld(t)
	e := w.e
	// Se pide con la empresa ajena en la cabecera, o la liquidación ajena con la empresa propia: 404 en ambos casos, aunque el
	// PDF de B ya esté guardado en disco.
	settlements.OnIssued(e.deps, w.b.ID, w.settleB.ID)
	if _, err := e.deps.Files.Read(settlements.PDFPath(w.b.ID, w.settleB.ID)); err != nil {
		t.Fatalf("el PDF de B debía guardarse al emitir: %v", err)
	}
	for _, c := range []struct {
		id      uint
		company string
	}{{w.settleB.ID, cid(w.a)}, {w.setl.ID, cid(w.b)}} {
		if code, _, _ := e.get(base+fmt.Sprintf("/settlements/%d/pdf", c.id), w.tokA, c.company); code != 404 {
			t.Errorf("liquidación %d con empresa %s: %d", c.id, c.company, code)
		}
	}
	// Sin sesión: 401. Otro usuario con la liquidación de A: 404.
	if code, _, _ := e.get(base+fmt.Sprintf("/settlements/%d/pdf", w.setl.ID), "", cid(w.a)); code != 401 {
		t.Errorf("sin sesión: %d", code)
	}
	if code, _, _ := e.get(base+fmt.Sprintf("/settlements/%d/pdf", w.setl.ID), w.tokB, cid(w.b)); code != 404 {
		t.Errorf("liquidación de A pedida por B: %d", code)
	}
	// El primer pedido (sin PDF guardado) lo genera y lo guarda; el segundo entrega el guardado.
	if _, err := e.deps.Files.Read(settlements.PDFPath(w.a.ID, w.setl.ID)); err == nil {
		t.Fatal("aún no debería haber PDF de A")
	}
	_, _, first := e.get(base+fmt.Sprintf("/settlements/%d/pdf", w.setl.ID), w.tokA, cid(w.a))
	stored, err := e.deps.Files.Read(settlements.PDFPath(w.a.ID, w.setl.ID))
	if err != nil || !bytes.Equal(stored, first) {
		t.Fatalf("el PDF generado a pedido debe quedar guardado: %v", err)
	}
	// Una liquidación que vuelve a borrador deja de entregarse aunque el archivo siga en disco.
	e.db.Model(&models.TaxSettlement{}).Where("id = ?", w.setl.ID).Update("status", "borrador")
	if code, _, _ := e.get(base+fmt.Sprintf("/settlements/%d/pdf", w.setl.ID), w.tokA, cid(w.a)); code != 404 {
		t.Errorf("borrador con PDF viejo en disco: %d", code)
	}
	// La descarga queda en la bitácora.
	var n int64
	e.db.Model(&store.ClientAccessLog{}).Where("action = ?", "settlement.pdf").Count(&n)
	if n != 1 {
		t.Errorf("bitácora de descargas: %d", n)
	}
}

func TestGanchoLiquidacionEmitida_noRompeSiElPDFFalla(t *testing.T) {
	w := pdfWorld(t)
	e := w.e
	// 1) Carpeta privada imposible (es un archivo, no una carpeta): el PDF no se guarda, el aviso sí.
	bad := filepath.Join(t.TempDir(), "archivo")
	os.WriteFile(bad, []byte("x"), 0o644)
	prev := e.deps.Files
	e.deps.Files = newStore(bad)
	settlements.OnIssued(e.deps, w.a.ID, w.setl.ID)
	e.deps.Files = prev
	var notes []store.ClientNotification
	e.db.Where("company_id = ?", w.a.ID).Find(&notes)
	if len(notes) != 1 || notes[0].Kind != "liquidacion" || notes[0].Title != "Nueva liquidación disponible" {
		t.Fatalf("aviso tras fallo de guardado: %+v", notes)
	}
	// 2) El generador falla (falta una tabla del ERP): tampoco hay pánico y el aviso no se duplica.
	if err := e.db.Migrator().DropTable("firm_config"); err != nil {
		t.Fatal(err)
	}
	settlements.OnIssued(e.deps, w.a.ID, w.setl.ID)
	if _, err := e.deps.Files.Read(settlements.PDFPath(w.a.ID, w.setl.ID)); err == nil {
		t.Errorf("no debía guardarse un PDF si falló la generación")
	}
	e.db.Where("company_id = ?", w.a.ID).Find(&notes)
	if len(notes) != 1 {
		t.Errorf("el aviso no debe repetirse (idempotente): %d", len(notes))
	}
	// 3) Una liquidación inexistente o en borrador no hace nada ni falla.
	settlements.OnIssued(e.deps, w.a.ID, 99999)
	settlements.OnIssued(e.deps, w.a.ID, w.draft.ID)
	var total int64
	e.db.Model(&store.ClientNotification{}).Count(&total)
	if total != 1 {
		t.Errorf("avisos totales: %d", total)
	}
}

func TestGanchoLiquidacionEmitida_guardaPDFYAvisa(t *testing.T) {
	w := pdfWorld(t)
	e := w.e
	settlements.OnIssued(e.deps, w.a.ID, w.setl.ID)
	settlements.OnIssued(e.deps, w.a.ID, w.setl.ID) // emitir dos veces
	pdf, err := e.deps.Files.Read(settlements.PDFPath(w.a.ID, w.setl.ID))
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("PDF guardado: %v", err)
	}
	_, out := e.do("GET", base+"/notifications", nil, w.tokA, cid(w.a))
	items, _ := out["data"].([]any)
	if len(items) != 1 {
		t.Fatalf("un solo aviso: %v", out)
	}
	n := items[0].(map[string]any)
	if n["kind"] != "liquidacion" || n["ref_type"] != "settlement" || n["ref_id"] != fmt.Sprint(w.setl.ID) ||
		!strings.Contains(str(n, "body"), "Diciembre 2026") {
		t.Errorf("aviso: %v", n)
	}
	for _, f := range []string{"title", "body"} {
		if strings.ContainsAny(str(n, f), "0123456789") && f == "title" {
			t.Errorf("el título no debe llevar importes: %v", n[f])
		}
	}
	// El otro cliente no lo ve.
	_, outB := e.do("GET", base+"/notifications", nil, w.tokB, cid(w.b))
	if len(outB["data"].([]any)) != 0 {
		t.Errorf("aviso filtrado a otra empresa: %v", outB)
	}
}

func TestPDFEstadoDeCuenta(t *testing.T) {
	w := pdfWorld(t)
	e := w.e
	// Más de 50 movimientos: el PDF trae todos (sin paginar) y ocupa varias páginas.
	for i := 1; i <= 70; i++ {
		e.charge(w.a, fmt.Sprintf("EST-%03d", i), "pendiente", 10, 10, nil, ymd(2026, 12, 5))
	}
	e.payment(w.a, w.d1, 100, ymd(2026, 12, 10))
	code, hdr, body := e.get(base+"/statement/pdf?period=2026-12", w.tokA, cid(w.a))
	if code != 200 {
		t.Fatalf("pdf: %d %s", code, body)
	}
	dump(t, "estado-cuenta.pdf", body)
	if hdr.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(hdr.Get("Content-Disposition"), "attachment;") || hdr.Get("Cache-Control") != "no-store" {
		t.Errorf("cabeceras: %v", hdr)
	}
	containsAll(t, body, "estado de cuenta", "CUENTA CLIENTES", "DICIEMBRE 2026", "Empresa A SAC", "20601234567", "RESUMEN DEL MES",
		"EST-001", "EST-070", "DEU-LI-202612", "Datos de pago", "BCP", "SUNAT")
	if n := bytes.Count(body, []byte("/Type /Page\n")); n < 2 {
		t.Errorf("debía ocupar varias páginas: %d", n)
	}
	for _, bad := range []string{"S/ 706.00", "NOTA DE PAGO INTERNA", "MOTIVO INTERNO", "TOKEN-SECRETO"} {
		if bytes.Contains(body, []byte(bad)) {
			t.Errorf("el estado de cuenta no debe contener %q", bad)
		}
	}
	// Rango de fechas, y aislamiento: la empresa ajena en la cabecera es 404; datos de A no salen en el PDF de B.
	if code, _, _ := e.get(base+"/statement/pdf?date_from=2026-12-01&date_to=2026-12-31", w.tokA, cid(w.a)); code != 200 {
		t.Errorf("rango: %d", code)
	}
	if code, _, _ := e.get(base+"/statement/pdf", w.tokA, cid(w.b)); code != 404 {
		t.Errorf("empresa ajena: %d", code)
	}
	if code, _, _ := e.get(base+"/statement/pdf", "", cid(w.a)); code != 401 {
		t.Errorf("sin sesión: %d", code)
	}
	_, _, bodyB := e.get(base+"/statement/pdf?period=2026-12", w.tokB, cid(w.b))
	if bytes.Contains(bodyB, []byte("EST-001")) || bytes.Contains(bodyB, []byte("Empresa A SAC")) || !bytes.Contains(bodyB, []byte("DEU-B")) {
		t.Errorf("el PDF de B mezcla datos de A")
	}
	var n int64
	e.db.Model(&store.ClientAccessLog{}).Where("action = ?", "statement.pdf").Count(&n)
	if n < 3 {
		t.Errorf("bitácora: %d", n)
	}
}

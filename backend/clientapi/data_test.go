package clientapi_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"miappfiber/clientapi/store"
	"miappfiber/models"
)

// world escenario común: empresa A (RUC termina en 7) con una cuenta, empresa B ajena con otra cuenta.
type world struct {
	e       *env
	a, b    models.Company
	tokA    string // maria → solo A
	tokB    string // luis → solo B
	setl    models.TaxSettlement
	d1      models.Document
	settleB models.TaxSettlement
	draft   models.TaxSettlement
	voided  models.TaxSettlement
}

func newWorld(t *testing.T) *world {
	e := newEnv(t)
	w := &world{e: e}
	w.a = e.company("20601234567", "Empresa A SAC")
	w.b = e.company("20609999998", "Empresa B SAC")
	e.account("maria", "Clave-segura-123", w.a)
	e.account("luis", "Clave-segura-123", w.b)

	// Liquidación emitida de A (dic. 2026) con impuestos informativos y dos cargos de honorarios enlazados.
	w.setl = e.settlement(w.a, "LIQ-202612", "emitida", "2026-12", 590, pdt621Sample)
	w.d1 = e.charge(w.a, "DEU-LI-202612", "pendiente", 590, 590, &w.setl.ID, ymd(2026, 12, 1))
	e.line(w.setl, "document_ref", "Asesoría contable", "2026-12", 530, &w.d1.ID, 0)
	e.line(w.setl, "adjustment", "Trámite vigencia de poder", "2026-12", 60, nil, 0)
	e.line(w.setl, "tax_manual", "IMPUESTO COBRABLE QUE NO DEBE VERSE", "2026-12", 706, nil, 0)
	w.draft = e.settlement(w.a, "LIQ-BORRADOR", "borrador", "2027-01", 999, pdt621Sample)
	w.voided = e.settlement(w.a, "LIQ-ANULADA", "anulada", "2026-10", 888, "")
	w.settleB = e.settlement(w.b, "LIQ-B", "emitida", "2026-12", 321, pdt621Sample)
	e.charge(w.b, "DEU-B", "pendiente", 321, 321, &w.settleB.ID, ymd(2026, 12, 2))

	w.tokA, _ = e.login("maria", "Clave-segura-123")
	w.tokB, _ = e.login("luis", "Clave-segura-123")
	return w
}

func TestAislamiento_ceroAccesoACualquierEmpresaAjena(t *testing.T) {
	w := newWorld(t)
	e := w.e
	// X-Company-Id ajeno → 404 en TODOS los endpoints de datos.
	for _, p := range []string{"/home", "/statement", "/settlements", fmt.Sprintf("/settlements/%d", w.settleB.ID), "/payment-info",
		"/due-dates", "/compliance", "/notifications", "/team", "/settings"} {
		if code, out := e.do("GET", base+p, nil, w.tokA, cid(w.b)); code != 404 {
			t.Errorf("%s con empresa ajena: %d %v", p, code, out)
		}
	}
	if code, _ := e.do("POST", base+"/notifications/read", map[string]any{"all": true}, w.tokA, cid(w.b)); code != 404 {
		t.Errorf("marcar leídas de empresa ajena: %d", code)
	}
	// Sin cabecera de empresa → 400; empresa inexistente o no numérica → 404.
	if code, _ := e.do("GET", base+"/home", nil, w.tokA, ""); code != 400 {
		t.Errorf("sin X-Company-Id: %d", code)
	}
	for _, bad := range []string{"99999", "abc", "0", "-1"} {
		if code, _ := e.do("GET", base+"/home", nil, w.tokA, bad); code != 404 {
			t.Errorf("X-Company-Id %q: %d", bad, code)
		}
	}
	// IDOR: la liquidación de B con la empresa propia en la cabecera.
	if code, _ := e.do("GET", base+fmt.Sprintf("/settlements/%d", w.settleB.ID), nil, w.tokA, cid(w.a)); code != 404 {
		t.Errorf("IDOR liquidación de otra empresa: %d", code)
	}
	if code, _ := e.do("GET", base+fmt.Sprintf("/settlements/%d/pdf", w.settleB.ID), nil, w.tokA, cid(w.a)); code != 404 {
		t.Errorf("IDOR pdf: %d", code)
	}
	if code, _ := e.do("GET", base+fmt.Sprintf("/payment-info?settlement_id=%d", w.settleB.ID), nil, w.tokA, cid(w.a)); code != 404 {
		t.Errorf("IDOR payment-info: %d", code)
	}
	// La lista de A no contiene nada de B.
	_, out := e.do("GET", base+"/settlements", nil, w.tokA, cid(w.a))
	if strings.Contains(str(out), "LIQ-B") {
		t.Errorf("la lista de A filtra la liquidación de B: %v", out)
	}
	// Y B no ve lo de A.
	_, out = e.do("GET", base+"/statement", nil, w.tokB, cid(w.b))
	if strings.Contains(str(out), "202612") && strings.Contains(str(out), "Empresa A") {
		t.Errorf("el estado de B filtra datos de A: %v", out)
	}
}

func TestLiquidaciones_borradorYAnuladaNoSeVenAunqueSeAdivineElId(t *testing.T) {
	w := newWorld(t)
	e := w.e
	for _, s := range []models.TaxSettlement{w.draft, w.voided} {
		for _, p := range []string{"", "/pdf"} {
			if code, _ := e.do("GET", base+fmt.Sprintf("/settlements/%d%s", s.ID, p), nil, w.tokA, cid(w.a)); code != 404 {
				t.Errorf("liquidación %s%s debe dar 404: %d", s.Status, p, code)
			}
		}
		if code, _ := e.do("GET", base+fmt.Sprintf("/payment-info?settlement_id=%d", s.ID), nil, w.tokA, cid(w.a)); code != 404 {
			t.Errorf("payment-info de %s: %d", s.Status, code)
		}
	}
	_, out := e.do("GET", base+"/settlements", nil, w.tokA, cid(w.a))
	items, _ := out["data"].([]any)
	if len(items) != 1 || strings.Contains(str(out), "BORRADOR") || strings.Contains(str(out), "ANULADA") {
		t.Errorf("solo debe verse la emitida: %v", out)
	}
	// Cerrada sí se ve.
	closed := e.settlement(w.a, "LIQ-CERRADA", "cerrada", "2026-11", 400, "")
	if code, _ := e.do("GET", base+fmt.Sprintf("/settlements/%d", closed.ID), nil, w.tokA, cid(w.a)); code != 200 {
		t.Errorf("cerrada: %d", code)
	}
}

func TestLiquidacion_detalleHonorariosEImpuestosInformativos(t *testing.T) {
	w := newWorld(t)
	e := w.e
	code, out := e.do("GET", base+fmt.Sprintf("/settlements/%d", w.setl.ID), nil, w.tokA, cid(w.a))
	if code != 200 {
		t.Fatalf("detalle: %d %v", code, out)
	}
	if str(out, "data", "number") != "LIQ-202612" || str(out, "data", "status") != "emitida" || str(out, "data", "period", "label") != "Diciembre 2026" {
		t.Errorf("cabecera: %v", out)
	}
	if str(out, "data", "payment", "state") != "pendiente" || str(out, "data", "payment", "balance") != "590.00" || str(out, "data", "payment", "total") != "590.00" {
		t.Errorf("pago: %v", out["data"])
	}
	lines, _ := out["data"].(map[string]any)["fees"].(map[string]any)["lines"].([]any)
	if len(lines) != 2 || str(out, "data", "fees", "total") != "590.00" {
		t.Errorf("solo honorarios (document_ref y adjustment): %v", out["data"])
	}
	if strings.Contains(str(out), "COBRABLE") {
		t.Errorf("una línea tax_manual no debe llegar al cliente")
	}
	// Impuestos informativos, marcados «se pagan en SUNAT».
	if str(out, "data", "taxes", "informational") != "true" || str(out, "data", "taxes", "paid_to") != "SUNAT" ||
		str(out, "data", "taxes", "total") != "706.00" || str(out, "data", "taxes", "igv") != "612.00" || str(out, "data", "taxes", "income_tax") != "94.00" ||
		str(out, "data", "taxes", "sales_base") != "9400.00" || str(out, "data", "taxes", "purchases_base") != "6000.00" {
		t.Errorf("impuestos: %v", out["data"])
	}
	// Sin pdt621_json el bloque se omite.
	plain := e.settlement(w.a, "LIQ-SIN-IMP", "emitida", "2026-09", 100, "")
	_, out = e.do("GET", base+fmt.Sprintf("/settlements/%d", plain.ID), nil, w.tokA, cid(w.a))
	if _, has := out["data"].(map[string]any)["taxes"]; has {
		t.Errorf("sin impuestos cargados el bloque debe omitirse: %v", out["data"])
	}
	// El PDF aún no se guarda al emitir: 404 con mensaje claro.
	code, out = e.do("GET", base+fmt.Sprintf("/settlements/%d/pdf", w.setl.ID), nil, w.tokA, cid(w.a))
	if code != 404 || str(out, "code") != "pdf_not_available" {
		t.Errorf("pdf: %d %v", code, out)
	}
}

func TestLiquidacion_estadoDePagoParcialYPagada(t *testing.T) {
	w := newWorld(t)
	e := w.e
	// Parcial: segundo cargo con saldo 50 de 200 y un pago aplicado.
	d2 := e.charge(w.a, "DEU-LI-202612-B", "parcial", 200, 50, &w.setl.ID, ymd(2026, 12, 3))
	e.payment(w.a, d2, 150, ymd(2026, 12, 10))
	_, out := e.do("GET", base+fmt.Sprintf("/settlements/%d", w.setl.ID), nil, w.tokA, cid(w.a))
	if str(out, "data", "payment", "state") != "parcial" || str(out, "data", "payment", "balance") != "640.00" || str(out, "data", "payment", "paid") != "150.00" {
		t.Errorf("parcial: %v", out["data"].(map[string]any)["payment"])
	}
	// Pagada: todo el saldo en cero.
	e.db.Model(&models.Document{}).Where("tax_settlement_id = ?", w.setl.ID).Updates(map[string]any{"balance_amount": 0, "status": "pagado"})
	e.payment(w.a, w.d1, 590, ymd(2026, 12, 12))
	_, out = e.do("GET", base+fmt.Sprintf("/settlements/%d", w.setl.ID), nil, w.tokA, cid(w.a))
	if str(out, "data", "payment", "state") != "pagada" || str(out, "data", "payment", "balance") != "0.00" || str(out, "data", "payment", "paid_at") != "2026-12-12" {
		t.Errorf("pagada: %v", out["data"].(map[string]any)["payment"])
	}
	// Cerrada con saldo congelado: el saldo pasó a la siguiente liquidación.
	closed := e.settlement(w.a, "LIQ-C", "cerrada", "2026-08", 300, "")
	e.line(closed, "document_ref", "Asesoría", "2026-08", 300, &w.d1.ID, 200)
	_, out = e.do("GET", base+fmt.Sprintf("/settlements/%d", closed.ID), nil, w.tokA, cid(w.a))
	if str(out, "data", "payment", "moved_to_next") != "true" || str(out, "data", "payment", "balance") != "200.00" {
		t.Errorf("cerrada con saldo: %v", out["data"].(map[string]any)["payment"])
	}
}

// Los impuestos de la liquidación NUNCA suman al saldo: una liquidación con pdt621_json y sin cargos deja saldo 0.
func TestImpuestosNuncaSumanAlSaldo(t *testing.T) {
	e := newEnv(t)
	co := e.company("20601234567", "A")
	e.account("maria", "Clave-segura-123", co)
	e.settlement(co, "LIQ-SOLO-IMPUESTOS", "emitida", "2026-12", 0, pdt621Sample)
	tok, _ := e.login("maria", "Clave-segura-123")
	_, home := e.do("GET", base+"/home", nil, tok, cid(co))
	if str(home, "data", "fees", "pending") != "0.00" {
		t.Errorf("home: los impuestos no son deuda: %v", home["data"])
	}
	if str(home, "data", "taxes", "total") != "706.00" || str(home, "data", "taxes", "informational") != "true" {
		t.Errorf("los impuestos sí se informan: %v", home["data"])
	}
	_, st := e.do("GET", base+"/statement", nil, tok, cid(co))
	if str(st, "data", "summary", "closing_balance") != "0.00" || str(st, "data", "summary", "charges") != "0.00" {
		t.Errorf("statement: %v", st["data"])
	}
	// Un cargo que algún día nazca de una línea tax_manual tampoco entra al saldo.
	d := e.charge(co, "DEU-IMP", "pendiente", 706, 706, nil, ymd(2026, 12, 5))
	s2 := e.settlement(co, "LIQ-X", "emitida", "2026-11", 706, "")
	e.line(s2, "tax_manual", "Impuesto", "2026-11", 706, &d.ID, 0)
	_, home = e.do("GET", base+"/home", nil, tok, cid(co))
	if str(home, "data", "fees", "pending") != "0.00" {
		t.Errorf("un cargo tax_manual no debe sumar: %v", home["data"])
	}
	_, st = e.do("GET", base+"/statement", nil, tok, cid(co))
	if str(st, "data", "summary", "closing_balance") != "0.00" {
		t.Errorf("statement con tax_manual: %v", st["data"])
	}
}

// Contrato: saldo del estado de cuenta = «honorarios pendientes» del Inicio = Σ balance_amount de cargos pendientes/parciales
// (la definición de SaldoDocumentado del ERP), también con pagos parciales y cargos condonados.
func TestContrato_saldoDelEstadoDeCuentaIgualAlDelInicio(t *testing.T) {
	w := newWorld(t)
	e := w.e
	// Noviembre: cargo de 300 pagado el 12/11.
	dNov := e.charge(w.a, "DEU-NOV", "pagado", 300, 0, nil, ymd(2026, 11, 2))
	e.payment(w.a, dNov, 300, ymd(2026, 11, 12))
	// Diciembre: parcial (200, saldo 50, pago de 150) y un condonado de 100.
	d2 := e.charge(w.a, "DEU-DIC-2", "parcial", 200, 50, nil, ymd(2026, 12, 3))
	e.payment(w.a, d2, 150, ymd(2026, 12, 10))
	e.charge(w.a, "DEU-COND", "exonerado", 100, 0, nil, ymd(2026, 12, 5))
	// Cargos que NO cuentan: anulado, eliminado y clon histórico.
	e.charge(w.a, "DEU-ANU", "anulado", 77, 77, nil, ymd(2026, 12, 6))
	e.charge(w.a, "DEU-CLON", "pendiente", 55, 55, nil, ymd(2026, 12, 6))
	e.db.Model(&models.Document{}).Where("number = ?", "DEU-CLON").Update("legacy_status", "legacy_merged")

	var official float64
	e.db.Model(&models.Document{}).Where("company_id = ? AND status IN ? AND (legacy_status IS NULL OR legacy_status NOT IN ?)",
		w.a.ID, []string{"pendiente", "parcial"}, []string{"legacy_merged", "archived"}).Select("COALESCE(SUM(balance_amount),0)").Scan(&official)
	if official != 640 { // 590 + 50
		t.Fatalf("saldo oficial de la prueba = %v, esperado 640", official)
	}

	_, home := e.do("GET", base+"/home", nil, w.tokA, cid(w.a))
	_, st := e.do("GET", base+"/statement?period=2026-12", nil, w.tokA, cid(w.a))
	if str(home, "data", "fees", "pending") != "640.00" {
		t.Errorf("home: %v", home["data"])
	}
	if str(st, "data", "summary", "closing_balance") != "640.00" || str(st, "data", "summary", "opening_balance") != "0.00" {
		t.Errorf("statement: %v", st["data"].(map[string]any)["summary"])
	}
	// Cargos de dic.: 590 + 200 + 100 = 890; abonos: 150 + condonación 100 = 250; saldo 640.
	if str(st, "data", "summary", "charges") != "890.00" || str(st, "data", "summary", "payments") != "250.00" {
		t.Errorf("resumen: %v", st["data"].(map[string]any)["summary"])
	}
	// Condonación: cargo + abono «Condonación» por el mismo importe, sin motivo.
	moves, _ := st["data"].(map[string]any)["movements"].([]any)
	var cond, charge100 bool
	for _, m := range moves {
		mm := m.(map[string]any)
		if mm["detail"] == "Condonación" && mm["kind"] == "abono" && mm["payment"] == "100.00" {
			cond = true
		}
		if mm["number"] == "DEU-COND" && mm["charge"] == "100.00" {
			charge100 = true
		}
	}
	if !cond || !charge100 {
		t.Errorf("el condonado debe verse como cargo + abono Condonación: %v", moves)
	}
	if strings.Contains(str(st), "DEU-ANU") || strings.Contains(str(st), "DEU-CLON") {
		t.Errorf("anulados y clones históricos no deben verse")
	}
	// El saldo corrido de la última fila es el saldo final.
	last := moves[len(moves)-1].(map[string]any)
	if last["balance"] != "640.00" {
		t.Errorf("saldo corrido final: %v", last)
	}
	// Noviembre: el saldo inicial de diciembre ya lo trae 0 (pagado) y el periodo de noviembre cuadra a 0.
	_, nov := e.do("GET", base+"/statement?period=2026-11", nil, w.tokA, cid(w.a))
	if str(nov, "data", "summary", "closing_balance") != "0.00" || str(nov, "data", "summary", "charges") != "300.00" || str(nov, "data", "summary", "payments") != "300.00" {
		t.Errorf("noviembre: %v", nov["data"].(map[string]any)["summary"])
	}
}

func TestEstadoDeCuenta_paginacionYPeriodoInvalido(t *testing.T) {
	w := newWorld(t)
	e := w.e
	for i := 0; i < 5; i++ {
		e.charge(w.a, fmt.Sprintf("DEU-P%d", i), "pendiente", 10, 10, nil, ymd(2026, 12, 4+i))
	}
	_, out := e.do("GET", base+"/statement?per_page=2&page=2", nil, w.tokA, cid(w.a))
	mv, _ := out["data"].(map[string]any)["movements"].([]any)
	if len(mv) != 2 || str(out, "data", "pagination", "total") != "6" || str(out, "data", "pagination", "total_pages") != "3" {
		t.Errorf("paginación: %v", out["data"].(map[string]any)["pagination"])
	}
	if code, _ := e.do("GET", base+"/statement?period=hola", nil, w.tokA, cid(w.a)); code != 400 {
		t.Errorf("periodo inválido: %d", code)
	}
	if code, _ := e.do("GET", base+"/statement?date_from=2026-12-10&date_to=2026-12-01", nil, w.tokA, cid(w.a)); code != 400 {
		t.Errorf("rango invertido: %d", code)
	}
	if code, _ := e.do("GET", base+"/statement/pdf", nil, w.tokA, cid(w.a)); code != 404 {
		t.Errorf("pdf del estado aún no disponible: %d", code)
	}
}

// Ninguna respuesta del cliente puede llevar campos o valores internos.
func TestDTOsSinCamposInternos(t *testing.T) {
	w := newWorld(t)
	e := w.e
	d2 := e.charge(w.a, "DEU-X", "exonerado", 100, 0, nil, ymd(2026, 12, 5))
	e.payment(w.a, w.d1, 10, ymd(2026, 12, 6))
	_ = d2
	e.db.Create(&models.FirmConfig{Name: "Estudio ZContable", RUC: "20123456789", Address: "Av. Siempre Viva 1", Phone: "054-123456",
		Email: "info@estudio.pe", TukifacAPIToken: "TOKEN-SECRETO-TUKIFAC", ApiPeruToken: "TOKEN-APIPERU-SECRETO", OperationsKeyHash: "HASH-CLAVE-OPERACIONES",
		ClavesSolDigColorsJSON: `{"1":"CLAVES-SOL"}`, StatementBankInfo: "BCP 123", StatementPaymentQrURL: "/storage/firm/qr.png"})
	e.db.Create(&models.User{Name: "Contadora Interna", Username: "contadora", DNI: "DNI-0000-INTERNO", Address: "DIRECCION-INTERNA", Active: true})
	var u models.User
	e.db.Where("username = ?", "contadora").First(&u)
	e.db.Model(&w.a).Update("accountant_user_id", u.ID)
	e.db.Create(&store.ClientTeamProfile{UserID: u.ID, DisplayName: "CPC Ana Pérez", RoleLabel: "Contadora asignada", WorkPhone: "999000111", Visible: true})
	e.db.Model(&store.ClientAppSettings{}).Where("1 = 1").Update("whatsapp_number", "+51 999 000 111")
	e.db.Create(&store.ClientNotification{CompanyID: w.a.ID, Kind: "liquidacion", Title: "Nueva liquidación", CreatedAt: e.clock()})

	endpoints := []string{"/home", "/statement", "/settlements", fmt.Sprintf("/settlements/%d", w.setl.ID), "/payment-info", "/due-dates",
		"/compliance", "/notifications", "/team", "/settings", "/me"}
	banned := []string{"NOTA INTERNA", "MOTIVO INTERNO", "EXT-", "NOTA DE PAGO INTERNA", "TOKEN-SECRETO", "TOKEN-APIPERU", "HASH-CLAVE", "CLAVES-SOL",
		"DNI-0000", "DIRECCION-INTERNA", "COBRABLE", "tukifac", "apiperu", "operations_key", "password", "supervisor", "risk"}
	keys := []string{`"notes"`, `"void_`, `"writeoff_`, `"external_id"`, `"payment_id"`, `"document_id"`, `"dni"`, `"pdt621_json"`, `"payment_document_type"`,
		`"tukifac_`, `"claves_sol`, `"deleted_at"`}
	for _, p := range endpoints {
		code, body := e.raw("GET", base+p, w.tokA, cid(w.a))
		if code != 200 {
			t.Errorf("%s: %d %s", p, code, body)
			continue
		}
		for _, b := range banned {
			if strings.Contains(strings.ToLower(body), strings.ToLower(b)) && !(b == "password" && p == "/me") {
				t.Errorf("%s filtra %q: %s", p, b, body)
			}
		}
		for _, k := range keys {
			if strings.Contains(body, k) {
				t.Errorf("%s incluye el campo interno %s", p, k)
			}
		}
	}
	// /me lleva must_change_password (dato propio) pero nunca el hash.
	_, body := e.raw("GET", base+"/me", w.tokA, "")
	if strings.Contains(body, "$2a$") || strings.Contains(body, "password_hash") {
		t.Errorf("/me filtra el hash: %s", body)
	}
}

func TestInicio_avisosSinLeerYAuditoria(t *testing.T) {
	w := newWorld(t)
	e := w.e
	n1 := store.ClientNotification{CompanyID: w.a.ID, Kind: "liquidacion", Title: "Nueva liquidación", CreatedAt: e.clock()}
	n2 := store.ClientNotification{CompanyID: w.a.ID, Kind: "pago", Title: "Pago registrado", CreatedAt: e.clock().Add(time.Minute)}
	nb := store.ClientNotification{CompanyID: w.b.ID, Kind: "comunicado", Title: "Solo para B", CreatedAt: e.clock()}
	e.db.Create(&n1)
	e.db.Create(&n2)
	e.db.Create(&nb)
	_, home := e.do("GET", base+"/home", nil, w.tokA, cid(w.a))
	if str(home, "data", "unread_notifications") != "2" {
		t.Errorf("no leídas: %v", home["data"])
	}
	// Lista: solo las de A, la más reciente primero.
	_, list := e.do("GET", base+"/notifications", nil, w.tokA, cid(w.a))
	items, _ := list["data"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["title"] != "Pago registrado" || strings.Contains(str(list), "Solo para B") {
		t.Errorf("lista: %v", list)
	}
	// Marcar leídas: un id propio y uno de B (se ignora).
	code, out := e.do("POST", base+"/notifications/read", map[string]any{"ids": []uint{n1.ID, nb.ID}}, w.tokA, cid(w.a))
	if code != 200 || str(out, "data", "marked") != "1" || str(out, "data", "unread") != "1" {
		t.Errorf("marcar: %d %v", code, out)
	}
	var stillUnread int64
	e.db.Model(&store.ClientNotificationRead{}).Where("notification_id = ?", nb.ID).Count(&stillUnread)
	if stillUnread != 0 {
		t.Errorf("el aviso de otra empresa no debe marcarse")
	}
	_, unread := e.do("GET", base+"/notifications?filter=unread", nil, w.tokA, cid(w.a))
	if its, _ := unread["data"].([]any); len(its) != 1 {
		t.Errorf("filtro unread: %v", unread)
	}
	if code, _ := e.do("POST", base+"/notifications/read", map[string]any{}, w.tokA, cid(w.a)); code != 400 {
		t.Errorf("cuerpo vacío: %d", code)
	}
	code, out = e.do("POST", base+"/notifications/read", map[string]any{"all": true}, w.tokA, cid(w.a))
	if str(out, "data", "unread") != "0" {
		t.Errorf("marcar todas: %v", out)
	}

	// Auditoría de lecturas sensibles, sin datos personales.
	e.do("GET", base+"/statement", nil, w.tokA, cid(w.a))
	e.do("GET", base+fmt.Sprintf("/settlements/%d", w.setl.ID), nil, w.tokA, cid(w.a))
	var logs []store.ClientAccessLog
	e.db.Order("id ASC").Find(&logs)
	if len(logs) != 2 || logs[0].Action != "statement.view" || logs[1].Action != "settlement.view" || logs[1].ResourceID != fmt.Sprint(w.setl.ID) ||
		logs[0].CompanyID == nil || *logs[0].CompanyID != w.a.ID {
		t.Errorf("bitácora: %+v", logs)
	}
}

func TestVencimientos_cronogramaPorDigitoYHonorariosAFinDeMes(t *testing.T) {
	w := newWorld(t)
	e := w.e
	// Sin cronograma cargado: la lista de SUNAT queda vacía (nunca se inventan fechas); los honorarios sí aparecen.
	_, out := e.do("GET", base+"/due-dates", nil, w.tokA, cid(w.a))
	items, _ := out["data"].(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["kind"] != "honorarios" {
		t.Fatalf("sin cronograma: %v", out["data"])
	}
	h := items[0].(map[string]any)
	if h["date"] != "2026-12-31" || h["label"] != "en 4 días" || h["status"] != "en_plazo" || h["amount"] != "590.00" {
		t.Errorf("honorarios: %v", h)
	}
	if str(out, "data", "ruc_last_digit") != "7" {
		t.Errorf("dígito del RUC: %v", out["data"])
	}
	// Con cronograma: diciembre vence en enero (dígito 7 → 14/01/2027).
	e.db.Create(&models.SunatOfficialDueDateRow{Month: 12, DatesJSON: `["2027-01-08","2027-01-11","2027-01-12","2027-01-12","2027-01-13","2027-01-13","2027-01-14","2027-01-14","2027-01-15","2027-01-15"]`})
	_, out = e.do("GET", base+"/due-dates", nil, w.tokA, cid(w.a))
	items, _ = out["data"].(map[string]any)["items"].([]any)
	if len(items) != 2 || items[1].(map[string]any)["kind"] != "sunat" || items[1].(map[string]any)["date"] != "2027-01-14" {
		t.Errorf("con cronograma: %v", items)
	}
	// Cargo de una liquidación anterior sin pagar: vencido.
	sOld := e.settlement(w.a, "LIQ-OLD", "emitida", "2026-11", 100, "")
	e.charge(w.a, "DEU-OLD", "pendiente", 100, 100, &sOld.ID, ymd(2026, 11, 2))
	_, out = e.do("GET", base+"/due-dates", nil, w.tokA, cid(w.a))
	items, _ = out["data"].(map[string]any)["items"].([]any)
	first := items[0].(map[string]any)
	if first["status"] != "vencido" || first["date"] != "2026-11-30" || first["label"] != "Vencido" {
		t.Errorf("vencido: %v", first)
	}
	if code, _ := e.do("GET", base+"/due-dates?from=hola", nil, w.tokA, cid(w.a)); code != 400 {
		t.Errorf("rango inválido: %d", code)
	}
}

func TestDeclaraciones_soloPresentadoEnProcesoSuspendidoYNoCorresponde(t *testing.T) {
	w := newWorld(t)
	e := w.e
	// Sin filas: todo «En proceso», nunca un error.
	code, out := e.do("GET", base+"/compliance?period=2026-12", nil, w.tokA, cid(w.a))
	if code != 200 {
		t.Fatalf("sin filas: %d %v", code, out)
	}
	for _, it := range out["data"].(map[string]any)["items"].([]any) {
		if it.(map[string]any)["state"] != "en_proceso" {
			t.Errorf("sin filas debe ser en_proceso: %v", it)
		}
	}
	ctrl := models.SupervisorMonthlyControl{CompanyID: w.a.ID, PeriodYM: "2026-12", GeneralStatus: "pendiente", RiskLevel: "alto", Observations: "OBSERVACION INTERNA DEL SUPERVISOR"}
	e.db.Create(&ctrl)
	e.db.Create(&models.SupervisorDeclaration{MonthlyControlID: ctrl.ID, DeclarationType: "pdt_621", Status: "entregado", Notes: "NOTA INTERNA DECL"})
	e.db.Create(&models.SupervisorDeclaration{MonthlyControlID: ctrl.ID, DeclarationType: "pdt_601", Status: "observado"})
	decl := ymd(2026, 12, 14)
	e.db.Create(&models.SupervisorPdt621Record{MonthlyControlID: ctrl.ID, FechaDeclaracion: &decl})
	e.db.Create(&models.SupervisorPdt601Planilla{MonthlyControlID: ctrl.ID, SinPlanilla: true})
	_, out = e.do("GET", base+"/compliance?period=2026-12", nil, w.tokA, cid(w.a))
	got := map[string]string{}
	for _, it := range out["data"].(map[string]any)["items"].([]any) {
		m := it.(map[string]any)
		got[m["code"].(string)] = m["state"].(string)
	}
	if got["pdt_621"] != "presentado" || got["pdt_601"] != "no_corresponde" || got["sire"] != "en_proceso" {
		t.Errorf("estados: %v", got)
	}
	if str(out, "data", "summary", "done") != "1" || str(out, "data", "summary", "total") != "2" {
		t.Errorf("resumen: %v", out["data"].(map[string]any)["summary"])
	}
	body := strings.ToLower(str(out))
	for _, b := range []string{"observacion interna", "nota interna", "falta informaci", "risk", "supervisor", "alto"} {
		if strings.Contains(body, b) {
			t.Errorf("filtra %q: %s", b, body)
		}
	}
	// Servicio suspendido manda sobre todo.
	e.db.Model(&ctrl).Update("suspendida", true)
	_, out = e.do("GET", base+"/compliance?period=2026-12", nil, w.tokA, cid(w.a))
	for _, it := range out["data"].(map[string]any)["items"].([]any) {
		if m := it.(map[string]any); m["state"] != "suspendido" || m["state_label"] != "Servicio suspendido" {
			t.Errorf("suspendida: %v", m)
		}
	}
	if code, _ := e.do("GET", base+"/compliance?period=diciembre", nil, w.tokA, cid(w.a)); code != 400 {
		t.Errorf("periodo inválido: %d", code)
	}
	// Otra empresa no ve los controles de A.
	_, outB := e.do("GET", base+"/compliance?period=2026-12", nil, w.tokB, cid(w.b))
	for _, it := range outB["data"].(map[string]any)["items"].([]any) {
		if it.(map[string]any)["state"] != "en_proceso" {
			t.Errorf("B no debe ver el control de A: %v", it)
		}
	}
}

func TestDatosDePago_estructuradosDesdeElBackendSinTokens(t *testing.T) {
	w := newWorld(t)
	e := w.e
	e.db.Create(&models.FirmConfig{Name: "Estudio", RUC: "20123456789", Address: "x", TukifacAPIToken: "TOKEN-SECRETO", ApiPeruToken: "TOKEN-APIPERU",
		StatementBankInfo: "TEXTO LIBRE RH", StatementPaymentQrURL: "/storage/firm/qr-rh.png", StatementPaymentQrCaption: "Yape RH",
		StatementBankInfoFactura: "TEXTO LIBRE FACTURA", StatementPaymentQrURLFactura: "/storage/firm/qr-fac.png", StatementPaymentObservations: "Enviar constancia"})
	e.db.Model(&store.ClientAppSettings{}).Where("1 = 1").Update("whatsapp_number", "+51 999 000 111")
	// Sin cuentas estructuradas: cae al texto libre.
	_, out := e.do("GET", base+"/payment-info", nil, w.tokA, cid(w.a))
	if str(out, "data", "document_type") != "rh" || str(out, "data", "legacy_text") != "TEXTO LIBRE RH" || str(out, "data", "qr", "url") != "/storage/firm/qr-rh.png" ||
		str(out, "data", "whatsapp", "link") != "https://wa.me/51999000111" || str(out, "data", "observations") != "Enviar constancia" {
		t.Errorf("rh sin estructurar: %v", out["data"])
	}
	e.db.Create(&store.ClientPaymentAccount{DocumentType: "rh", Bank: "BCP", AccountNumber: "191-1234567-0-12", CCI: "00219100123456701234", Active: true})
	e.db.Create(&store.ClientPaymentAccount{DocumentType: "factura", Bank: "BBVA", AccountNumber: "0011-0222", CCI: "01111", Active: true})
	e.db.Create(&store.ClientPaymentAccount{DocumentType: "rh", Bank: "INACTIVA", Active: false})
	e.db.Model(&store.ClientPaymentAccount{}).Where("bank = ?", "INACTIVA").Update("active", false)
	_, out = e.do("GET", base+"/payment-info", nil, w.tokA, cid(w.a))
	accs, _ := out["data"].(map[string]any)["accounts"].([]any)
	if len(accs) != 1 || accs[0].(map[string]any)["bank"] != "BCP" || accs[0].(map[string]any)["cci"] != "00219100123456701234" {
		t.Errorf("cuentas rh: %v", out["data"])
	}
	if _, has := out["data"].(map[string]any)["legacy_text"]; has {
		t.Errorf("con cuentas estructuradas no se envía el texto libre")
	}
	// Juego «Factura» cuando la liquidación se cobra con factura.
	e.db.Model(&models.TaxSettlement{}).Where("id = ?", w.setl.ID).Update("payment_document_type", "factura")
	_, out = e.do("GET", base+fmt.Sprintf("/payment-info?settlement_id=%d", w.setl.ID), nil, w.tokA, cid(w.a))
	accs, _ = out["data"].(map[string]any)["accounts"].([]any)
	if str(out, "data", "document_type") != "factura" || len(accs) != 1 || accs[0].(map[string]any)["bank"] != "BBVA" || str(out, "data", "qr", "url") != "/storage/firm/qr-fac.png" {
		t.Errorf("juego factura: %v", out["data"])
	}
	_, body := e.raw("GET", base+"/payment-info", w.tokA, cid(w.a))
	if strings.Contains(body, "TOKEN") {
		t.Errorf("filtra tokens: %s", body)
	}
}

func TestEquipoYAjustes(t *testing.T) {
	w := newWorld(t)
	e := w.e
	e.db.Create(&models.FirmConfig{Name: "Estudio ZContable", RUC: "20123456789", Address: "Av. Siempre Viva 1", Phone: "054-123456", Email: "info@estudio.pe", TukifacAPIToken: "TOKEN-SECRETO"})
	e.db.Model(&models.Company{}).Where("id = ?", w.a.ID).Updates(map[string]any{"tax_regime": "mype", "igv_rate": "18"})
	e.db.Create(&models.ExchangeRate{Currency: "USD", Date: "2026-12-26", Buy: 3.74, Sell: 3.77})
	e.db.Create(&models.ExchangeRate{Currency: "USD", Date: "2027-01-05", Buy: 9, Sell: 9}) // futuro: no se usa

	acc := models.User{Name: "Ana", Username: "ana", Active: true}
	asi := models.User{Name: "Luis", Username: "luis-asistente", Active: true}
	sup := models.User{Name: "Jefe", Username: "jefe", Active: true}
	e.db.Create(&acc)
	e.db.Create(&asi)
	e.db.Create(&sup)
	e.db.Model(&models.Company{}).Where("id = ?", w.a.ID).Updates(map[string]any{"accountant_user_id": acc.ID, "assistant_user_id": asi.ID, "supervisor_user_id": sup.ID})
	e.db.Create(&store.ClientTeamProfile{UserID: acc.ID, DisplayName: "CPC Ana Pérez", WorkPhone: "999", Visible: true, PhotoPath: "x.jpg"})
	e.db.Create(&store.ClientTeamProfile{UserID: asi.ID, DisplayName: "Luis Sin Permiso", Visible: false})
	e.db.Create(&store.ClientTeamProfile{UserID: sup.ID, DisplayName: "Jefe Supervisor", Visible: true})
	_, out := e.do("GET", base+"/team", nil, w.tokA, cid(w.a))
	if str(out, "data", "accountant", "display_name") != "CPC Ana Pérez" || str(out, "data", "accountant", "role_label") != "Contadora asignada" ||
		str(out, "data", "accountant", "has_photo") != "true" {
		t.Errorf("contadora: %v", out["data"])
	}
	if out["data"].(map[string]any)["assistant"] != nil {
		t.Errorf("sin consentimiento no se muestra: %v", out["data"])
	}
	if strings.Contains(str(out), "Supervisor") || str(out, "data", "office_hours") != store.DefaultOfficeHours {
		t.Errorf("el supervisor no se muestra y el horario inicial es el acordado: %v", out["data"])
	}

	_, out = e.do("GET", base+"/settings", nil, w.tokA, cid(w.a))
	if str(out, "data", "company", "tax_regime_label") != "MYPE" || str(out, "data", "company", "igv_rate") != "18" ||
		str(out, "data", "exchange_rate", "buy") != "3.7400" || str(out, "data", "exchange_rate", "date") != "2026-12-26" ||
		str(out, "data", "studio", "name") != "Estudio ZContable" || str(out, "data", "studio", "office_hours") != store.DefaultOfficeHours {
		t.Errorf("ajustes: %v", out["data"])
	}
	if strings.Contains(str(out), "TOKEN") {
		t.Errorf("filtra el token de firm_config")
	}
}

func TestMeSesionesYDispositivos(t *testing.T) {
	w := newWorld(t)
	e := w.e
	_, me := e.do("GET", base+"/me", nil, w.tokA, "")
	cos, _ := me["data"].(map[string]any)["companies"].([]any)
	if len(cos) != 1 || cos[0].(map[string]any)["ruc"] != "20601234567" || strings.Contains(str(me), "Empresa B") {
		t.Errorf("solo sus empresas: %v", me["data"])
	}
	if code, _ := e.do("POST", base+"/devices", map[string]any{"uid": "pixel-9", "platform": "android", "app_version": "1.2.0", "os_version": "14", "label": "Pixel 9"}, w.tokA, ""); code != 200 {
		t.Errorf("devices: %d", code)
	}
	if code, _ := e.do("POST", base+"/devices", map[string]any{"platform": "android"}, w.tokA, ""); code != 400 {
		t.Errorf("devices sin uid: %d", code)
	}
	_, ses := e.do("GET", base+"/me/sessions", nil, w.tokA, "")
	list, _ := ses["data"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["device"] != "Pixel 9" || list[0].(map[string]any)["current"] != true {
		t.Errorf("sesiones: %v", ses)
	}
	// No se puede cerrar la sesión de otra cuenta (404), sí la propia.
	var luis store.ClientAccount
	e.db.Where("username = ?", "luis").First(&luis)
	var other store.ClientSession
	e.db.Where("client_account_id = ?", luis.ID).First(&other)
	if other.ID == "" {
		t.Fatal("la sesión de luis debe existir")
	}
	if code, _ := e.do("DELETE", base+"/me/sessions/"+other.ID, nil, w.tokA, ""); code != 404 {
		t.Errorf("sesión ajena: %d", code)
	}
	if code, _ := e.do("DELETE", base+"/me/sessions/"+str(list[0].(map[string]any), "id"), nil, w.tokA, ""); code != 200 {
		t.Errorf("sesión propia: %d", code)
	}
	if code, _ := e.do("GET", base+"/me", nil, w.tokA, ""); code != 401 {
		t.Errorf("tras cerrar su propia sesión: %d", code)
	}
	var stillOpen store.ClientSession
	e.db.Where("id = ?", other.ID).First(&stillOpen)
	if stillOpen.RevokedAt != nil {
		t.Errorf("la sesión de luis no debía tocarse")
	}
}

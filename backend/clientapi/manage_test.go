package clientapi_test

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"miappfiber/clientapi"
	"miappfiber/clientapi/manage"
	"miappfiber/clientapi/store"
	"miappfiber/config"
	"miappfiber/models"

	"github.com/gofiber/fiber/v3"
)

const staffBase = "/api/client-access"

// manageWorld el mundo común con las rutas de administración del personal montadas (el permiso real lo aplica routes.go; aquí
// un middleware equivalente exige la cabecera X-Test-Staff y deja user_id).
func manageWorld(t *testing.T) *world {
	w := newWorld(t)
	g := w.e.app.Group(staffBase, func(c fiber.Ctx) error {
		if c.Get("X-Test-Staff") != "1" {
			return c.SendStatus(fiber.StatusForbidden)
		}
		c.Locals("user_id", uint(7))
		return c.Next()
	})
	manage.Register(g, w.e.deps)
	return w
}

func TestPersonal_rutasNuevasExigenSesionDelPersonal(t *testing.T) {
	w := manageWorld(t)
	e := w.e
	routes := [][2]string{{"GET", "/settings"}, {"PUT", "/settings"}, {"GET", "/team-profiles"}, {"PUT", "/team-profiles/1"},
		{"DELETE", "/team-profiles/1"}, {"GET", "/team-profiles/1/photo"}, {"PUT", "/team-profiles/1/photo"}, {"DELETE", "/team-profiles/1/photo"},
		{"GET", "/payment-accounts"}, {"POST", "/payment-accounts"}, {"PUT", "/payment-accounts/1"}, {"DELETE", "/payment-accounts/1"},
		{"PUT", "/payment-accounts/1/qr"}, {"DELETE", "/payment-accounts/1/qr"}, {"POST", "/announcements"}}
	for _, r := range routes {
		if code, _ := e.do(r[0], staffBase+r[1], map[string]any{}, "", ""); code != 403 {
			t.Errorf("%s %s sin personal: %d", r[0], r[1], code)
		}
		// Un token de CLIENTE tampoco sirve como personal.
		if code, _ := e.do(r[0], staffBase+r[1], map[string]any{}, w.tokA, cid(w.a)); code != 403 {
			t.Errorf("%s %s con token de cliente: %d", r[0], r[1], code)
		}
	}
}

// RegisterStaffRoutes monta las rutas nuevas, y routes.go las cuelga del grupo protegido por estudio.client_access.manage.
func TestPersonal_registerStaffRoutesYPermisoEnRoutesGo(t *testing.T) {
	e := newEnv(t)
	cfg := &config.Config{ClientJWTSecret: testSecret, JWTSecret: "otro-secreto-del-personal-distinto", StoragePath: t.TempDir()}
	g := e.app.Group("/api/client-access/real", func(c fiber.Ctx) error {
		if c.Get("X-Test-Staff") != "1" {
			return c.SendStatus(fiber.StatusForbidden)
		}
		return c.Next()
	})
	if !clientapi.RegisterStaffRoutes(g, e.db, cfg) {
		t.Fatal("RegisterStaffRoutes no montó nada")
	}
	if code, _ := e.do("GET", staffBase+"/real/settings", nil, "", ""); code != 403 {
		t.Errorf("sin personal: %d", code)
	}
	if code, out := e.staff("GET", staffBase+"/real/settings", nil); code != 200 || str(out, "data", "office_hours_text") != store.DefaultOfficeHours {
		t.Errorf("settings: %d %v", code, out)
	}
	if code, _ := e.staff("GET", staffBase+"/real/payment-accounts", nil); code != 200 {
		t.Errorf("payment-accounts: %d", code)
	}
	// Sin secreto de cliente configurado no se monta nada.
	if clientapi.RegisterStaffRoutes(e.app.Group("/x"), e.db, &config.Config{}) {
		t.Errorf("sin CLIENT_JWT_SECRET no debe montar")
	}
	// routes.go: todo /client-access cuelga de RequirePermission(rbac.ClientAccessManage).
	src, err := os.ReadFile("../routes/routes.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `clientapi.RegisterStaffRoutes(api.Group("/client-access", middleware.RequirePermission(rbac.ClientAccessManage))`) {
		t.Errorf("routes.go debe proteger /client-access con estudio.client_access.manage")
	}
}

func TestPersonal_ajustesDeLaApp(t *testing.T) {
	w := manageWorld(t)
	e := w.e
	for name, body := range map[string]map[string]any{
		"vacío":               {},
		"whatsapp con letras": {"whatsapp_number": "999abc999"},
		"whatsapp corto":      {"whatsapp_number": "12345"},
		"horario largo":       {"office_hours_text": strings.Repeat("x", 300)},
		"horario con control": {"office_hours_text": "Lun\x00vie"},
	} {
		if code, out := e.staff("PUT", staffBase+"/settings", body); code != 400 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	code, out := e.staff("PUT", staffBase+"/settings", map[string]any{"office_hours_text": "Lun–vie 9:00–18:00", "whatsapp_number": "+51 999 000 111",
		"assistant_enabled": true})
	if code != 200 || str(out, "data", "whatsapp_number") != "+51 999 000 111" || str(out, "data", "assistant_enabled") != "true" || str(out, "data", "indicators_enabled") != "false" {
		t.Fatalf("guardar: %d %v", code, out)
	}
	// Cambiar solo un campo conserva el resto.
	e.staff("PUT", staffBase+"/settings", map[string]any{"indicators_enabled": true})
	_, out = e.staff("GET", staffBase+"/settings", nil)
	if str(out, "data", "office_hours_text") != "Lun–vie 9:00–18:00" || str(out, "data", "indicators_enabled") != "true" {
		t.Errorf("parcial: %v", out)
	}
	// La app lo ve (equipo y ajustes) y queda en la bitácora con el autor.
	_, team := e.do("GET", base+"/team", nil, w.tokA, cid(w.a))
	if str(team, "data", "office_hours") != "Lun–vie 9:00–18:00" || str(team, "data", "whatsapp_number") != "+51 999 000 111" {
		t.Errorf("/team: %v", team["data"])
	}
	var logs []store.ClientAccessLog
	e.db.Where("action = ?", "staff.settings_updated").Find(&logs)
	if len(logs) != 2 || logs[0].ActorUserID == nil || *logs[0].ActorUserID != 7 {
		t.Errorf("bitácora: %+v", logs)
	}
}

func TestPersonal_perfilesYFotoDelEquipo(t *testing.T) {
	w := manageWorld(t)
	e := w.e
	acc := models.User{Name: "Ana (interno)", Username: "ana", Active: true, DNI: "DNI-INTERNO"}
	asi := models.User{Name: "Luis", Username: "luis-asi", Active: true}
	e.db.Create(&acc)
	e.db.Create(&asi)
	e.db.Model(&models.Company{}).Where("id = ?", w.a.ID).Updates(map[string]any{"accountant_user_id": acc.ID, "assistant_user_id": asi.ID})
	pu := func(id uint) string { return fmt.Sprintf("%s/team-profiles/%d", staffBase, id) }

	// Validaciones y usuario inexistente.
	for name, body := range map[string]map[string]any{
		"sin nombre":      {"display_name": " ", "visible": true},
		"nombre largo":    {"display_name": strings.Repeat("a", 151)},
		"correo inválido": {"display_name": "Ana", "work_email": "no-es-correo"},
		"cargo largo":     {"display_name": "Ana", "role_label": strings.Repeat("x", 101)},
	} {
		if code, out := e.staff("PUT", pu(acc.ID), body); code != 400 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if code, _ := e.staff("PUT", pu(9999), map[string]any{"display_name": "Fantasma"}); code != 404 {
		t.Errorf("usuario inexistente: %d", code)
	}
	// La foto exige perfil previo.
	if code, out := e.upload("PUT", pu(acc.ID)+"/photo", "a.png", pngBytes(t, 120, 120)); code != 409 {
		t.Errorf("foto sin perfil: %d %v", code, out)
	}
	// Crear perfiles: la contadora con permiso; el asistente todavía no (no visible).
	if code, out := e.staff("PUT", pu(acc.ID), map[string]any{"display_name": "CPC Ana Pérez", "role_label": "Contadora asignada", "work_phone": "999 111 222",
		"work_email": "ana@estudio.pe", "visible": true}); code != 200 || str(out, "data", "has_photo") != "false" {
		t.Fatalf("perfil: %d %v", code, out)
	}
	e.staff("PUT", pu(asi.ID), map[string]any{"display_name": "Luis Torres", "visible": false})
	_, list := e.staff("GET", staffBase+"/team-profiles", nil)
	if n := len(list["data"].([]any)); n != 2 || strings.Contains(str(list), "DNI-INTERNO") {
		t.Errorf("listado: %v", list)
	}

	// Subida de foto: tipo real, tamaño, dimensiones y archivo ausente.
	cases := []struct {
		name, file string
		data       []byte
		code       string
	}{
		{"gif disfrazado de png", "foto.png", gifBytes(t), "invalid_image_type"},
		{"texto disfrazado de jpg", "foto.jpg", []byte("<?php echo 'hola'; ?> esto no es una imagen"), "invalid_image_type"},
		{"html", "foto.png", []byte("<html><script>alert(1)</script></html>"), "invalid_image_type"},
		{"png truncado", "foto.png", pngBytes(t, 100, 100)[:60], "invalid_image"},
		{"diminuta", "foto.png", pngBytes(t, 10, 10), "invalid_image"},
		{"enorme en píxeles", "foto.png", pngBytes(t, 4100, 40), "invalid_image"},
		{"más de 2 MB", "foto.png", append(pngBytes(t, 100, 100), make([]byte, 2<<20)...), "file_too_large"},
		{"vacía", "foto.png", []byte{}, "invalid_image"},
	}
	for _, c := range cases {
		code, out := e.upload("PUT", pu(acc.ID)+"/photo", c.file, c.data)
		if code != 400 || str(out, "code") != c.code {
			t.Errorf("%s: %d %v (se esperaba %s)", c.name, code, out, c.code)
		}
	}
	if code, out := e.upload("PUT", pu(acc.ID)+"/photo", "", nil); code != 400 || str(out, "code") != "file_required" {
		t.Errorf("sin archivo: %d %v", code, out)
	}
	// Ninguna foto rechazada dejó archivos ni ruta en el perfil.
	var prof store.ClientTeamProfile
	e.db.Where("user_id = ?", acc.ID).First(&prof)
	if prof.PhotoPath != "" {
		t.Fatalf("no debía guardarse nada: %q", prof.PhotoPath)
	}

	// Foto válida (el nombre del archivo no importa; manda el contenido).
	if code, out := e.upload("PUT", pu(acc.ID)+"/photo", "../../etc/passwd.exe", jpegBytes(t, 200, 200)); code != 200 {
		t.Fatalf("foto válida: %d %v", code, out)
	}
	e.db.Where("user_id = ?", acc.ID).First(&prof)
	if !strings.HasPrefix(prof.PhotoPath, fmt.Sprintf("team/%d-", acc.ID)) || !strings.HasSuffix(prof.PhotoPath, ".jpg") || strings.Contains(prof.PhotoPath, "..") {
		t.Errorf("ruta guardada: %q", prof.PhotoPath)
	}
	if _, err := e.deps.Files.Read(prof.PhotoPath); err != nil {
		t.Errorf("la foto debe estar en la carpeta privada: %v", err)
	}
	// Reemplazar por PNG borra el archivo anterior.
	oldPath := prof.PhotoPath
	if code, _ := e.upload("PUT", pu(acc.ID)+"/photo", "n.png", pngBytes(t, 160, 160)); code != 200 {
		t.Fatalf("reemplazo: %d", code)
	}
	e.db.Where("user_id = ?", acc.ID).First(&prof)
	if _, err := e.deps.Files.Read(oldPath); err == nil {
		t.Errorf("la foto anterior debía borrarse")
	}
	if !strings.HasSuffix(prof.PhotoPath, ".png") {
		t.Errorf("ruta nueva: %q", prof.PhotoPath)
	}
	// El personal la previsualiza.
	if code, hdr, _ := e.get(pu(acc.ID)+"/photo", "", "", "X-Test-Staff", "1"); code != 200 || hdr.Get("Content-Type") != "image/png" {
		t.Errorf("vista previa: %d %v", code, hdr)
	}

	// El cliente de A ve a la contadora con URL de foto; el asistente (sin permiso) no aparece.
	_, team := e.do("GET", base+"/team", nil, w.tokA, cid(w.a))
	if str(team, "data", "accountant", "photo_url") != "/api/client/v1/team/accountant/photo" || team["data"].(map[string]any)["assistant"] != nil {
		t.Fatalf("/team: %v", team["data"])
	}
	if strings.Contains(str(team), "has_photo") || strings.Contains(str(team), "photos/") || strings.Contains(str(team), "team/") && !strings.Contains(str(team), "/team/accountant/photo") {
		t.Errorf("no debe filtrarse la ruta interna: %v", team)
	}
	code, hdr, body := e.get(base+"/team/accountant/photo", w.tokA, cid(w.a))
	if code != 200 || hdr.Get("Content-Type") != "image/png" || !strings.HasPrefix(hdr.Get("Cache-Control"), "private") || !bytes.HasPrefix(body, []byte("\x89PNG")) {
		t.Errorf("foto del cliente: %d %v", code, hdr)
	}
	// Aislamiento: sin sesión 401; empresa ajena 404; el cliente de B no obtiene la foto del equipo de A; rol inventado 404;
	// el asistente (sin consentimiento) 404 aunque tuviera foto.
	if code, _, _ := e.get(base+"/team/accountant/photo", "", cid(w.a)); code != 401 {
		t.Errorf("sin sesión: %d", code)
	}
	if code, _, _ := e.get(base+"/team/accountant/photo", w.tokA, cid(w.b)); code != 404 {
		t.Errorf("empresa ajena en la cabecera: %d", code)
	}
	if code, _, _ := e.get(base+"/team/accountant/photo", w.tokB, cid(w.b)); code != 404 {
		t.Errorf("B no tiene contadora asignada: %d", code)
	}
	for _, role := range []string{"supervisor", "1", "../accountant", "assistant"} {
		if code, _, _ := e.get(base+"/team/"+role+"/photo", w.tokA, cid(w.a)); code != 404 {
			t.Errorf("rol %q: %d", role, code)
		}
	}
	// Si el personal retira su consentimiento la foto deja de entregarse.
	e.staff("PUT", pu(acc.ID), map[string]any{"display_name": "CPC Ana Pérez", "visible": false})
	if code, _, _ := e.get(base+"/team/accountant/photo", w.tokA, cid(w.a)); code != 404 {
		t.Errorf("sin consentimiento: %d", code)
	}
	// Quitar la foto y eliminar el perfil borran el archivo.
	e.staff("PUT", pu(acc.ID), map[string]any{"display_name": "CPC Ana Pérez", "visible": true})
	e.db.Where("user_id = ?", acc.ID).First(&prof)
	cur := prof.PhotoPath
	if code, _ := e.staff("DELETE", pu(acc.ID)+"/photo", nil); code != 200 {
		t.Errorf("quitar foto: %d", code)
	}
	if _, err := e.deps.Files.Read(cur); err == nil {
		t.Errorf("el archivo debía borrarse")
	}
	if code, _ := e.staff("DELETE", pu(acc.ID), nil); code != 200 {
		t.Errorf("eliminar perfil: %d", code)
	}
	if code, _ := e.staff("DELETE", pu(acc.ID), nil); code != 404 {
		t.Errorf("eliminar de nuevo: %d", code)
	}
	var n int64
	e.db.Model(&store.ClientAccessLog{}).Where("action LIKE ?", "staff.team_%").Count(&n)
	if n < 5 {
		t.Errorf("bitácora del equipo: %d", n)
	}
}

func TestPersonal_cuentasDePagoYQR(t *testing.T) {
	w := manageWorld(t)
	e := w.e
	url := staffBase + "/payment-accounts"
	for name, body := range map[string]map[string]any{
		"tipo":        {"document_type": "boleta", "bank": "BCP", "account_number": "123"},
		"sin banco":   {"document_type": "rh", "account_number": "123"},
		"sin números": {"document_type": "rh", "bank": "BCP"},
		"número raro": {"document_type": "rh", "bank": "BCP", "account_number": "12<script>"},
		"orden":       {"document_type": "rh", "bank": "BCP", "account_number": "123", "sort_order": 5000},
		"banco largo": {"document_type": "rh", "bank": strings.Repeat("B", 101), "account_number": "123"},
	} {
		if code, out := e.staff("POST", url, body); code != 400 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	code, out := e.staff("POST", url, map[string]any{"document_type": "RH", "bank": "BCP", "holder": "Estudio SAC", "account_type": "Cuenta corriente soles",
		"account_number": "215-1234567-0-12", "cci": "002 215 001234567012 34", "sort_order": 1})
	if code != 201 || str(out, "data", "document_type") != "rh" || str(out, "data", "active") != "true" || str(out, "data", "has_qr") != "false" {
		t.Fatalf("crear: %d %v", code, out)
	}
	id := uint(out["data"].(map[string]any)["id"].(float64))
	_, out2 := e.staff("POST", url, map[string]any{"document_type": "factura", "bank": "BBVA", "account_number": "0011-0123", "active": false})
	idF := uint(out2["data"].(map[string]any)["id"].(float64))
	_, list := e.staff("GET", url+"?document_type=rh", nil)
	if n := len(list["data"].([]any)); n != 1 {
		t.Errorf("filtro rh: %v", list)
	}
	if code, _ := e.staff("GET", url+"?document_type=otro", nil); code != 400 {
		t.Errorf("filtro inválido: %d", code)
	}
	if code, out := e.staff("PUT", fmt.Sprintf("%s/%d", url, id), map[string]any{"document_type": "rh", "bank": "BCP", "account_number": "215-1234567-0-99", "sort_order": 2}); code != 200 || str(out, "data", "account_number") != "215-1234567-0-99" {
		t.Errorf("editar: %d %v", code, out)
	}
	if code, _ := e.staff("PUT", fmt.Sprintf("%s/%d", url, 9999), map[string]any{"document_type": "rh", "bank": "X", "account_number": "1"}); code != 404 {
		t.Errorf("editar inexistente: %d", code)
	}

	// QR: validación y entrega al cliente (solo cuentas activas).
	qr := fmt.Sprintf("%s/%d/qr", url, id)
	if code, out := e.upload("PUT", qr, "qr.png", gifBytes(t)); code != 400 || str(out, "code") != "invalid_image_type" {
		t.Errorf("qr gif: %d %v", code, out)
	}
	if code, out := e.upload("PUT", qr, "qr.png", append(pngBytes(t, 64, 64), make([]byte, 2<<20)...)); code != 400 || str(out, "code") != "file_too_large" {
		t.Errorf("qr grande: %d %v", code, out)
	}
	if code, out := e.upload("PUT", qr, "qr.png", pngBytes(t, 150, 150)); code != 200 {
		t.Fatalf("qr: %d %v", code, out)
	}
	_, pi := e.do("GET", base+"/payment-info", nil, w.tokA, cid(w.a))
	accs := pi["data"].(map[string]any)["accounts"].([]any)
	wantURL := fmt.Sprintf("/api/client/v1/payment-info/accounts/%d/qr", id)
	if len(accs) != 1 || str(accs[0].(map[string]any), "qr_url") != wantURL || strings.Contains(str(pi), "payment-accounts/") {
		t.Fatalf("payment-info: %v", pi["data"])
	}
	code, hdr, body := e.get(wantURL, w.tokA, cid(w.a))
	if code != 200 || hdr.Get("Content-Type") != "image/png" || !strings.HasPrefix(hdr.Get("Cache-Control"), "private") || !bytes.HasPrefix(body, []byte("\x89PNG")) {
		t.Errorf("QR del cliente: %d %v", code, hdr)
	}
	if code, _, _ := e.get(wantURL, "", cid(w.a)); code != 401 {
		t.Errorf("QR sin sesión: %d", code)
	}
	if code, _, _ := e.get(wantURL, w.tokA, cid(w.b)); code != 404 {
		t.Errorf("QR con empresa ajena: %d", code)
	}
	// Cuenta inactiva o inexistente: 404.
	e.staff("PUT", fmt.Sprintf("%s/%d", url, idF), map[string]any{"document_type": "factura", "bank": "BBVA", "account_number": "0011-0123", "active": false})
	e.upload("PUT", fmt.Sprintf("%s/%d/qr", url, idF), "q.png", pngBytes(t, 90, 90))
	if code, _, _ := e.get(fmt.Sprintf("%s/payment-info/accounts/%d/qr", base, idF), w.tokA, cid(w.a)); code != 404 {
		t.Errorf("QR de cuenta inactiva: %d", code)
	}
	if code, _, _ := e.get(base+"/payment-info/accounts/99999/qr", w.tokA, cid(w.a)); code != 404 {
		t.Errorf("QR inexistente: %d", code)
	}
	// El PDF de la liquidación usa el QR de la cuenta cuando firm_config no tiene uno.
	e.db.Create(&models.FirmConfig{Name: "Estudio"})
	_, _, pdf := e.get(fmt.Sprintf("%s/settlements/%d/pdf", base, w.setl.ID), w.tokA, cid(w.a))
	if bytes.Count(pdf, []byte("/Subtype /Image")) < 1 || !bytes.Contains(pdf, []byte("215-1234567-0-99")) {
		t.Errorf("el PDF debe llevar la cuenta y su QR")
	}
	// Quitar el QR y borrar la cuenta eliminan el archivo.
	var acc store.ClientPaymentAccount
	e.db.First(&acc, id)
	path := acc.QRPath
	if code, _ := e.staff("DELETE", qr, nil); code != 200 {
		t.Errorf("quitar qr: %d", code)
	}
	if _, err := e.deps.Files.Read(path); err == nil {
		t.Errorf("el QR debía borrarse")
	}
	if code, _ := e.staff("DELETE", fmt.Sprintf("%s/%d", url, id), nil); code != 200 {
		t.Errorf("borrar cuenta: %d", code)
	}
	if code, _ := e.staff("DELETE", fmt.Sprintf("%s/%d", url, id), nil); code != 404 {
		t.Errorf("borrar otra vez: %d", code)
	}
}

func TestPersonal_comunicados(t *testing.T) {
	w := manageWorld(t)
	e := w.e
	ext := models.Company{RUC: "20111111111", BusinessName: "Externo", ClientType: "externo", Status: "activo", InternalCode: "EXT"}
	e.db.Create(&ext)
	url := staffBase + "/announcements"
	for name, body := range map[string]map[string]any{
		"sin título":          {"company_ids": []uint{w.a.ID}, "body": "x"},
		"sin empresas":        {"title": "Aviso", "body": "x"},
		"título largo":        {"company_ids": []uint{w.a.ID}, "title": strings.Repeat("t", 201)},
		"texto largo":         {"company_ids": []uint{w.a.ID}, "title": "Aviso", "body": strings.Repeat("x", 1001)},
		"empresa inexistente": {"company_ids": []uint{w.a.ID, 9999}, "title": "Aviso"},
		"empresa externa":     {"company_ids": []uint{ext.ID}, "title": "Aviso"},
	} {
		if code, out := e.staff("POST", url, body); code != 400 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if n := len(e.notifications(w.a.ID, "")); n != 0 {
		t.Fatalf("las solicitudes inválidas no deben crear avisos: %d", n)
	}
	code, out := e.staff("POST", url, map[string]any{"company_ids": []uint{w.a.ID, w.b.ID, w.a.ID}, "title": "Cierre por feriado", "body": "El estudio no atenderá el 1 de enero."})
	if code != 201 || str(out, "data", "created") != "2" || str(out, "data", "skipped") != "0" {
		t.Fatalf("publicar: %d %v", code, out)
	}
	// Reenviar lo mismo el mismo día no duplica.
	_, out = e.staff("POST", url, map[string]any{"company_ids": []uint{w.a.ID}, "title": "Cierre por feriado", "body": "El estudio no atenderá el 1 de enero."})
	if str(out, "data", "created") != "0" || str(out, "data", "skipped") != "1" {
		t.Errorf("repetido: %v", out)
	}
	_, nA := e.do("GET", base+"/notifications", nil, w.tokA, cid(w.a))
	items := nA["data"].([]any)
	if len(items) != 1 || str(items[0].(map[string]any), "kind") != "comunicado" || str(items[0].(map[string]any), "title") != "Cierre por feriado" {
		t.Errorf("bandeja de A: %v", nA)
	}
	// Solo a una empresa: la otra no lo recibe.
	e.staff("POST", url, map[string]any{"company_ids": []uint{w.b.ID}, "title": "Solo para B"})
	_, nA = e.do("GET", base+"/notifications", nil, w.tokA, cid(w.a))
	if strings.Contains(str(nA), "Solo para B") {
		t.Errorf("el comunicado de B llegó a A")
	}
	var logs []store.ClientAccessLog
	e.db.Where("action = ?", "staff.announcement_published").Find(&logs)
	if len(logs) != 3 || logs[0].ActorUserID == nil {
		t.Errorf("bitácora: %+v", logs)
	}
}

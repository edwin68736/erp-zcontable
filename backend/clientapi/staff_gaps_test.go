package clientapi_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"miappfiber/clientapi/access"
	"miappfiber/clientapi/manage"
	"miappfiber/clientapi/store"
	"miappfiber/models"

	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// gapsWorld el mundo común con LAS DOS familias de rutas del personal montadas (access y manage), como routes.go.
func gapsWorld(t *testing.T) *world {
	w := newWorld(t)
	g := w.e.app.Group(staffBase, func(c fiber.Ctx) error {
		if c.Get("X-Test-Staff") != "1" {
			return c.SendStatus(fiber.StatusForbidden)
		}
		c.Locals("user_id", uint(7))
		return c.Next()
	})
	access.Register(g, w.e.deps)
	manage.Register(g, w.e.deps)
	return w
}

func dataList(out map[string]any) []map[string]any {
	raw, _ := out["data"].([]any)
	res := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		res = append(res, r.(map[string]any))
	}
	return res
}

func TestHuecos_rutasNuevasExigenPersonal(t *testing.T) {
	w := gapsWorld(t)
	for _, r := range [][2]string{{"GET", "/accounts"}, {"GET", "/accounts/1/devices"}, {"POST", "/accounts/1/devices/1/revoke"},
		{"GET", "/payment-accounts/1/qr"}, {"GET", "/announcements"}, {"DELETE", "/announcements/1"}, {"GET", "/eligible-staff"}} {
		if code, _ := w.e.do(r[0], staffBase+r[1], nil, "", ""); code != 403 {
			t.Errorf("%s %s sin personal: %d", r[0], r[1], code)
		}
		// El token de un CLIENTE no abre nada del personal.
		if code, _ := w.e.do(r[0], staffBase+r[1], nil, w.tokA, cid(w.a)); code != 403 {
			t.Errorf("%s %s con token de cliente: %d", r[0], r[1], code)
		}
	}
}

// ---------- 1. buscar cuentas existentes ----------

func TestHuecos_buscarCuentasParaVincular(t *testing.T) {
	w := gapsWorld(t)
	e := w.e
	ext := models.Company{RUC: "20111111111", BusinessName: "Externo SAC", ClientType: "externo", Status: "activo", InternalCode: "EXT"}
	e.db.Create(&ext)
	e.db.Create(&store.ClientAccountCompany{ClientAccountID: 1, CompanyID: ext.ID, Active: true, CreatedAt: e.clock()}) // maria también en una externa
	// 5 cuentas más para paginar y para los filtros.
	for _, u := range []string{"ana.torres", "ana.rojas", "carlos", "ale_x", "100%real"} {
		e.account(u, "Clave-segura-123", w.b)
	}
	url := staffBase + "/accounts"

	code, out := e.staff("GET", url+"?q=MARIA", nil)
	rows := dataList(out)
	if code != 200 || len(rows) != 1 || str(rows[0], "username") != "maria" {
		t.Fatalf("buscar por usuario (sin distinguir mayúsculas): %d %v", code, out)
	}
	// Solo se ven las empresas del estudio: la externa no aparece.
	cos := rows[0]["companies"].([]any)
	if len(cos) != 1 || str(cos[0].(map[string]any), "ruc") != w.a.RUC || str(cos[0].(map[string]any), "business_name") != w.a.BusinessName {
		t.Errorf("empresas de la cuenta: %v", cos)
	}
	if rows[0]["linked_to_company"] != nil {
		t.Errorf("sin company_id no debe venir linked_to_company: %v", rows[0])
	}
	// Por nombre (las cuentas de prueba se llaman «Persona <usuario>»).
	if _, out = e.staff("GET", url+"?q=persona%20ana", nil); len(dataList(out)) != 2 {
		t.Errorf("por nombre: %v", out)
	}
	// Los comodines de LIKE se tratan como texto: «%» y «_» no listan todo.
	if _, out = e.staff("GET", url+"?q=%25", nil); len(dataList(out)) != 1 || str(dataList(out)[0], "username") != "100%real" {
		t.Errorf("comodín %%: %v", out)
	}
	if _, out = e.staff("GET", url+"?q=ale_", nil); len(dataList(out)) != 1 {
		t.Errorf("comodín _: %v", out)
	}
	if _, out = e.staff("GET", url+"?q=zzzz", nil); len(dataList(out)) != 0 || str(out, "pagination", "total") != "0" {
		t.Errorf("sin resultados: %v", out)
	}
	if code, _ = e.staff("GET", url+"?q="+strings.Repeat("a", 101), nil); code != 400 {
		t.Errorf("búsqueda larguísima: %d", code)
	}
	// Paginación en servidor: 7 cuentas, de 3 en 3.
	_, out = e.staff("GET", url+"?per_page=3&page=3", nil)
	if str(out, "pagination", "total") != "7" || str(out, "pagination", "total_pages") != "3" || len(dataList(out)) != 1 {
		t.Errorf("paginación: %v", out)
	}
	_, p1 := e.staff("GET", url+"?per_page=3&page=1", nil)
	_, p2 := e.staff("GET", url+"?per_page=3&page=2", nil)
	if len(dataList(p1)) != 3 || len(dataList(p2)) != 3 || str(dataList(p1)[2], "username") == str(dataList(p2)[0], "username") {
		t.Errorf("páginas repetidas: %v %v", p1, p2)
	}
	if _, out = e.staff("GET", url+"?per_page=9999", nil); str(out, "pagination", "per_page") != "50" {
		t.Errorf("tope de per_page: %v", out["pagination"])
	}

	// Nada interno: ni hashes, ni teléfono, ni sesiones, ni bitácora.
	_, rawOut := e.staff("GET", url+"?q=maria", nil)
	for _, bad := range []string{"$2", "password", "hash", "phone", "locked", "sessions", "last_login", "created_by"} {
		if strings.Contains(strings.ToLower(fmt.Sprint(rawOut)), bad) {
			t.Errorf("la búsqueda no debe exponer %q: %v", bad, rawOut)
		}
	}

	// company_id marca las que ya tienen acceso activo a esa empresa.
	_, out = e.staff("GET", fmt.Sprintf("%s?q=maria&company_id=%d", url, w.a.ID), nil)
	if str(dataList(out)[0], "linked_to_company") != "true" {
		t.Errorf("maria ya está en A: %v", out)
	}
	_, out = e.staff("GET", fmt.Sprintf("%s?q=maria&company_id=%d", url, w.b.ID), nil)
	if str(dataList(out)[0], "linked_to_company") != "false" {
		t.Errorf("maria no está en B: %v", out)
	}
	if code, _ = e.staff("GET", url+"?company_id=abc", nil); code != 400 {
		t.Errorf("company_id inválido: %d", code)
	}

	// Cuenta eliminada: no se encuentra.
	var luis store.ClientAccount
	e.db.Where("username = ?", "luis").First(&luis)
	e.db.Delete(&luis)
	if _, out = e.staff("GET", url+"?q=luis", nil); len(dataList(out)) != 0 {
		t.Errorf("cuenta eliminada: %v", out)
	}

	// Flujo completo: encontrarla desde la empresa B y vincularla con el id de la cuenta (la ruta ya existía); acceso inmediato.
	_, out = e.staff("GET", url+"?q=maria", nil)
	id := uint(dataList(out)[0]["id"].(float64))
	if code, o := e.staff("POST", fmt.Sprintf("%s/%d/companies", url, id), map[string]any{"company_id": w.b.ID}); code != 200 {
		t.Fatalf("vincular: %d %v", code, o)
	}
	if code, _ := e.do("GET", base+"/home", nil, w.tokA, cid(w.b)); code != 200 {
		t.Errorf("tras vincular debe ver B: %d", code)
	}
	_, out = e.staff("GET", fmt.Sprintf("%s?q=maria&company_id=%d", url, w.b.ID), nil)
	if str(dataList(out)[0], "linked_to_company") != "true" || len(dataList(out)[0]["companies"].([]any)) != 2 {
		t.Errorf("tras vincular: %v", out)
	}
}

func TestHuecos_usuarioRepetidoNoRevelaDatosDeLaCuenta(t *testing.T) {
	w := gapsWorld(t)
	code, out := w.e.staff("POST", staffBase+"/accounts", map[string]any{"username": "maria", "name": "Otra", "company_ids": []uint{w.b.ID}})
	if code != 409 || str(out, "code") != "username_taken" {
		t.Fatalf("repetido: %d %v", code, out)
	}
	txt := fmt.Sprint(out)
	for _, leak := range []string{"Persona maria", "Empresa A", "20601234567", "id"} {
		if strings.Contains(txt, leak) && leak != "id" {
			t.Errorf("la respuesta revela %q: %v", leak, out)
		}
	}
	if out["data"] != nil || len(out) != 2 {
		t.Errorf("solo code y message: %v", out)
	}
	if !strings.Contains(str(out, "message"), "Vincular usuario existente") {
		t.Errorf("el mensaje debe orientar al flujo correcto: %q", str(out, "message"))
	}
}

// ---------- 2. dispositivos ----------

func (w *world) loginDevice(username, uid, label string) string {
	w.e.t.Helper()
	code, out := w.e.do("POST", base+"/auth/login", map[string]any{"username": username, "password": "Clave-segura-123",
		"device": map[string]any{"uid": uid, "platform": "android", "app_version": "1.2.0", "os_version": "14", "label": label}}, "", "")
	if code != 200 {
		w.e.t.Fatalf("login %s: %d %v", username, code, out)
	}
	return str(out, "data", "access_token")
}

func TestHuecos_dispositivosListarYRevocar(t *testing.T) {
	w := gapsWorld(t)
	e := w.e
	var maria, luis store.ClientAccount
	e.db.Where("username = ?", "maria").First(&maria)
	e.db.Where("username = ?", "luis").First(&luis)
	tokPixel := w.loginDevice("maria", "uid-secreto-pixel", "Pixel 7")
	tokSamsung := w.loginDevice("maria", "uid-secreto-samsung", "Samsung A54")
	w.loginDevice("luis", "uid-de-luis", "Moto de Luis")
	list := fmt.Sprintf("%s/accounts/%d/devices", staffBase, maria.ID)

	code, out := e.staff("GET", list, nil)
	rows := dataList(out)
	if code != 200 || len(rows) != 3 {
		t.Fatalf("listar: %d %v", code, out)
	}
	byLabel := map[string]map[string]any{}
	for _, r := range rows {
		byLabel[str(r, "label")] = r
	}
	px := byLabel["Pixel 7"]
	if px == nil || str(px, "platform") != "android" || str(px, "app_version") != "1.2.0" || str(px, "os_version") != "14" ||
		str(px, "revoked") != "false" || str(px, "active_sessions") != "1" || str(px, "first_seen_at") == "" || str(px, "last_seen_at") == "" {
		t.Errorf("campos del dispositivo: %v", px)
	}
	// Ni el identificador interno del dispositivo ni nada de otras cuentas.
	if txt := fmt.Sprint(out); strings.Contains(txt, "uid-secreto") || strings.Contains(txt, "Moto de Luis") || strings.Contains(txt, "device_uid") {
		t.Errorf("no debe filtrarse el uid ni dispositivos ajenos: %v", out)
	}
	if code, _ := e.staff("GET", staffBase+"/accounts/99999/devices", nil); code != 404 {
		t.Errorf("cuenta inexistente: %d", code)
	}

	pixelID := uint(px["id"].(float64))
	var luisDev store.ClientDevice
	e.db.Where("client_account_id = ?", luis.ID).First(&luisDev)
	rev := func(acc, dev uint) (int, map[string]any) {
		return e.staff("POST", fmt.Sprintf("%s/accounts/%d/devices/%d/revoke", staffBase, acc, dev), nil)
	}
	// IDOR: un dispositivo de OTRA cuenta no se revoca por la ruta de esta; y sigue vivo.
	if code, _ := rev(maria.ID, luisDev.ID); code != 404 {
		t.Errorf("dispositivo ajeno: %d", code)
	}
	if code, _ := rev(maria.ID, 99999); code != 404 {
		t.Errorf("dispositivo inexistente: %d", code)
	}
	if code, _ := e.staff("POST", fmt.Sprintf("%s/accounts/%d/devices/abc/revoke", staffBase, maria.ID), nil); code != 404 {
		t.Errorf("id no numérico: %d", code)
	}
	var check store.ClientDevice
	e.db.First(&check, luisDev.ID)
	if check.RevokedAt != nil {
		t.Fatalf("el dispositivo de Luis no debía revocarse")
	}

	// Revocar el Pixel: su sesión cae, la del Samsung sigue.
	if code, o := rev(maria.ID, pixelID); code != 200 {
		t.Fatalf("revocar: %d %v", code, o)
	}
	if code, o := e.do("GET", base+"/me", nil, tokPixel, ""); code != 401 || str(o, "code") != "session_revoked" {
		t.Errorf("la sesión del dispositivo revocado debe caer: %d %v", code, o)
	}
	if code, _ := e.do("GET", base+"/me", nil, tokSamsung, ""); code != 200 {
		t.Errorf("la sesión del otro teléfono sigue: %d", code)
	}
	var sess store.ClientSession
	e.db.Where("device_id = ?", pixelID).First(&sess)
	if sess.RevokedAt == nil || sess.RevokedReason != "device_revoked" {
		t.Errorf("motivo de la sesión: %+v", sess)
	}
	_, out = e.staff("GET", list, nil)
	for _, r := range dataList(out) {
		switch str(r, "label") {
		case "Pixel 7":
			if str(r, "revoked") != "true" || str(r, "revoked_at") == "" || str(r, "active_sessions") != "0" {
				t.Errorf("Pixel tras revocar: %v", r)
			}
		case "Samsung A54":
			if str(r, "revoked") != "false" || str(r, "active_sessions") != "1" {
				t.Errorf("Samsung no debía cambiar: %v", r)
			}
		}
	}
	// Idempotente: revocar otra vez responde 200, no cambia la fecha y la bitácora deja cada intento con su autor.
	var first store.ClientDevice
	e.db.First(&first, pixelID)
	e.setNow(e.clock().Add(time.Hour))
	if code, _ := rev(maria.ID, pixelID); code != 200 {
		t.Errorf("repetir: %d", code)
	}
	var again store.ClientDevice
	e.db.First(&again, pixelID)
	if first.RevokedAt == nil || again.RevokedAt == nil || !first.RevokedAt.Equal(*again.RevokedAt) {
		t.Errorf("la fecha de revocación no debe moverse: %v %v", first.RevokedAt, again.RevokedAt)
	}
	var logs []store.ClientAccessLog
	e.db.Where("action = ?", "staff.device_revoked").Find(&logs)
	if len(logs) != 2 || logs[0].ActorUserID == nil || *logs[0].ActorUserID != 7 || logs[0].ClientAccountID != maria.ID ||
		logs[0].Resource != "device" || logs[0].ResourceID != fmt.Sprint(pixelID) {
		t.Errorf("bitácora: %+v", logs)
	}
	// Revocar cierra sesiones, no bloquea: un inicio de sesión válido desde ese teléfono lo habilita de nuevo.
	w.loginDevice("maria", "uid-secreto-pixel", "Pixel 7")
	_, out = e.staff("GET", list, nil)
	for _, r := range dataList(out) {
		if str(r, "label") == "Pixel 7" && (str(r, "revoked") != "false" || str(r, "active_sessions") != "1") {
			t.Errorf("tras volver a ingresar: %v", r)
		}
	}
}

// ---------- 3. QR para el personal ----------

func TestHuecos_verQRDeUnaCuentaDePago(t *testing.T) {
	w := gapsWorld(t)
	e := w.e
	_, out := e.staff("POST", staffBase+"/payment-accounts", map[string]any{"document_type": "rh", "bank": "BCP", "account_number": "215-1"})
	id := uint(out["data"].(map[string]any)["id"].(float64))
	url := fmt.Sprintf("%s/payment-accounts/%d/qr", staffBase, id)
	if code, _, _ := e.get(url, "", "", "X-Test-Staff", "1"); code != 404 {
		t.Errorf("sin QR: %d", code)
	}
	if code, o := e.upload("PUT", url, "qr.png", pngBytes(t, 120, 120)); code != 200 {
		t.Fatalf("subir: %d %v", code, o)
	}
	code, hdr, body := e.get(url, "", "", "X-Test-Staff", "1")
	if code != 200 || hdr.Get("Content-Type") != "image/png" || !strings.Contains(hdr.Get("Cache-Control"), "private") || hdr.Get("X-Content-Type-Options") != "nosniff" ||
		len(body) < 8 || string(body[1:4]) != "PNG" {
		t.Errorf("QR: %d %v", code, hdr)
	}
	if code, _, _ := e.get(url, "", ""); code != 403 {
		t.Errorf("sin personal: %d", code)
	}
	if code, _, _ := e.get(url, w.tokA, cid(w.a)); code != 403 {
		t.Errorf("token de cliente: %d", code)
	}
	if code, _, _ := e.get(staffBase+"/payment-accounts/99999/qr", "", "", "X-Test-Staff", "1"); code != 404 {
		t.Errorf("cuenta inexistente: %d", code)
	}
	// Se reemplaza por un JPG y el GET sirve el nuevo; al quitarlo vuelve a 404.
	e.upload("PUT", url, "q.jpg", jpegBytes(t, 90, 90))
	if _, hdr, _ := e.get(url, "", "", "X-Test-Staff", "1"); hdr.Get("Content-Type") != "image/jpeg" {
		t.Errorf("tras reemplazar: %v", hdr)
	}
	e.staff("DELETE", url, nil)
	if code, _, _ := e.get(url, "", "", "X-Test-Staff", "1"); code != 404 {
		t.Errorf("tras quitar: %d", code)
	}
}

// ---------- 4. comunicados ----------

func TestHuecos_comunicadosListarYRetirar(t *testing.T) {
	w := gapsWorld(t)
	e := w.e
	e.db.Create(&models.User{ID: 7, Name: "Lucía Supervisora", Username: "lucia", Active: true})
	url := staffBase + "/announcements"
	pub := func(title string, ids ...uint) map[string]any {
		code, out := e.staff("POST", url, map[string]any{"company_ids": ids, "title": title, "body": "Texto de " + title})
		if code != 201 {
			t.Fatalf("publicar %s: %d %v", title, code, out)
		}
		return out
	}
	o1 := pub("Feriado", w.a.ID, w.b.ID)
	id1 := uint(o1["data"].(map[string]any)["announcement_id"].(float64))
	pub("Solo A", w.a.ID)

	// Cada aviso lleva el id del comunicado.
	var ns []store.ClientNotification
	e.db.Where("announcement_id = ?", id1).Find(&ns)
	if len(ns) != 2 {
		t.Fatalf("avisos del comunicado: %d", len(ns))
	}
	_, out := e.staff("GET", url, nil)
	rows := dataList(out)
	if len(rows) != 2 || str(rows[0], "title") != "Solo A" || str(rows[0], "company_count") != "1" || str(rows[1], "title") != "Feriado" ||
		str(rows[1], "company_count") != "2" || str(rows[1], "published_by") != "Lucía Supervisora" || str(rows[1], "body") != "Texto de Feriado" {
		t.Fatalf("historial: %v", out)
	}
	// Nada interno en el listado: ni ids de empresas ni dedupe_key.
	if txt := fmt.Sprint(out); strings.Contains(txt, "dedupe") || strings.Contains(txt, "com:") || strings.Contains(txt, "company_id") {
		t.Errorf("no debe exponer claves internas: %v", out)
	}
	// Reenviar el mismo texto el mismo día no duplica ni deja un comunicado vacío.
	code, o2 := e.staff("POST", url, map[string]any{"company_ids": []uint{w.a.ID}, "title": "Feriado", "body": "Texto de Feriado"})
	if code != 201 || str(o2, "data", "created") != "0" || o2["data"].(map[string]any)["announcement_id"] != nil {
		t.Errorf("repetido: %d %v", code, o2)
	}
	if _, out = e.staff("GET", url, nil); len(dataList(out)) != 2 {
		t.Errorf("no debe aparecer un comunicado vacío: %v", out)
	}
	// Publicación parcial: A ya lo tenía (se omite) y la empresa C es nueva (se crea 1).
	c3 := e.company("20607777777", "Empresa C SAC")
	_, o3 := e.staff("POST", url, map[string]any{"company_ids": []uint{w.a.ID, c3.ID}, "title": "Feriado", "body": "Texto de Feriado"})
	if str(o3, "data", "created") != "1" || str(o3, "data", "skipped") != "1" || o3["data"].(map[string]any)["announcement_id"] == nil {
		t.Errorf("parcial: %v", o3)
	}
	idPartial := uint(o3["data"].(map[string]any)["announcement_id"].(float64))
	// Paginación en servidor.
	_, p1 := e.staff("GET", url+"?per_page=2&page=1", nil)
	_, p2 := e.staff("GET", url+"?per_page=2&page=2", nil)
	if str(p1, "pagination", "total") != "3" || len(dataList(p1)) != 2 || len(dataList(p2)) != 1 || str(p1, "pagination", "total_pages") != "2" {
		t.Errorf("paginación: %v %v", p1["pagination"], p2["pagination"])
	}

	// El cliente de A y el de B lo ven; marcan «Feriado» como leído.
	_, nA := e.do("GET", base+"/notifications", nil, w.tokA, cid(w.a))
	_, nB := e.do("GET", base+"/notifications", nil, w.tokB, cid(w.b))
	if !strings.Contains(fmt.Sprint(nA), "Feriado") || !strings.Contains(fmt.Sprint(nB), "Feriado") {
		t.Fatalf("bandejas antes de retirar: %v %v", nA, nB)
	}
	e.do("POST", base+"/notifications/read", map[string]any{"all": true}, w.tokB, cid(w.b))
	var reads int64
	e.db.Model(&store.ClientNotificationRead{}).Count(&reads)
	if reads == 0 {
		t.Fatalf("debía haber marcas de lectura")
	}

	// Retirar: id inválido/inexistente → 404; el retiro borra SOLO los avisos de ese comunicado.
	for _, bad := range []string{"abc", "0", "99999"} {
		if code, _ := e.staff("DELETE", url+"/"+bad, nil); code != 404 {
			t.Errorf("retirar %s: %d", bad, code)
		}
	}
	code, out = e.staff("DELETE", fmt.Sprintf("%s/%d", url, id1), nil)
	if code != 200 || str(out, "data", "removed") != "2" {
		t.Fatalf("retirar: %d %v", code, out)
	}
	_, nA = e.do("GET", base+"/notifications", nil, w.tokA, cid(w.a))
	_, nB = e.do("GET", base+"/notifications", nil, w.tokB, cid(w.b))
	if strings.Contains(fmt.Sprint(nB), "Feriado") {
		t.Errorf("B ya no debe verlo: %v", nB)
	}
	// A conserva «Solo A» y el «Feriado» reenviado por la publicación parcial NO existe para A (se omitió): A ya no lo tiene.
	if !strings.Contains(fmt.Sprint(nA), "Solo A") || strings.Contains(fmt.Sprint(nA), "Feriado") {
		t.Errorf("bandeja de A tras retirar: %v", nA)
	}
	var left int64
	e.db.Model(&store.ClientNotificationRead{}).Count(&left)
	if left != 0 {
		t.Errorf("las marcas de lectura del comunicado retirado deben borrarse: %d", left)
	}
	if n := len(e.notifications(c3.ID, "comunicado")); n != 1 {
		t.Errorf("el comunicado parcial de C no se toca: %d", n)
	}
	// Ya retirado: no aparece y retirarlo de nuevo es 404; la fila queda como constancia.
	if code, _ = e.staff("DELETE", fmt.Sprintf("%s/%d", url, id1), nil); code != 404 {
		t.Errorf("retirar de nuevo: %d", code)
	}
	if _, out = e.staff("GET", url, nil); len(dataList(out)) != 2 {
		t.Errorf("historial tras retirar: %v", out)
	}
	var ann store.ClientAnnouncement
	e.db.First(&ann, id1)
	if ann.RetiredAt == nil || ann.RetiredByUserID == nil || *ann.RetiredByUserID != 7 {
		t.Errorf("constancia del retiro: %+v", ann)
	}
	// Bitácora con el autor.
	var logs []store.ClientAccessLog
	e.db.Where("action = ?", "staff.announcement_retired").Find(&logs)
	if len(logs) != 1 || logs[0].ResourceID != fmt.Sprint(id1) || logs[0].ActorUserID == nil || *logs[0].ActorUserID != 7 {
		t.Errorf("bitácora del retiro: %+v", logs)
	}
	// Tras retirar, la clave de no duplicados queda libre: se puede volver a publicar el mismo texto el mismo día.
	_, o4 := e.staff("POST", url, map[string]any{"company_ids": []uint{w.a.ID, w.b.ID}, "title": "Feriado", "body": "Texto de Feriado"})
	if str(o4, "data", "created") != "2" || str(o4, "data", "skipped") != "0" {
		t.Errorf("republicar tras retirar: %v", o4)
	}
	// Retirar el comunicado parcial no toca el recién publicado.
	if code, _ = e.staff("DELETE", fmt.Sprintf("%s/%d", url, idPartial), nil); code != 200 {
		t.Fatalf("retirar parcial: %d", code)
	}
	if n := len(e.notifications(w.b.ID, "comunicado")); n != 1 {
		t.Errorf("el comunicado republicado debe seguir en B: %d", n)
	}
}

// Los comunicados anteriores a la columna announcement_id: se migra sobre una base «vieja» con datos y se agrupan una sola vez.
func TestHuecos_migracionDeComunicadosPrevios(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	// Esquema anterior: client_notifications SIN announcement_id (y sin client_announcements).
	if err := db.Exec(`CREATE TABLE client_notifications (id INTEGER PRIMARY KEY AUTOINCREMENT, company_id INTEGER NOT NULL, kind TEXT NOT NULL,
		title TEXT NOT NULL, body TEXT, ref_type TEXT, ref_id TEXT, dedupe_key TEXT, created_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX ux_client_notif_dedupe ON client_notifications(dedupe_key)`).Error; err != nil {
		t.Fatal(err)
	}
	// Hora de Lima: dos avisos del mismo comunicado un día, uno igual otro día, otro título, y uno automático.
	day1 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ins := func(company int, kind, title, body, key string, at time.Time) {
		var k any
		if key != "" {
			k = key
		}
		if err := db.Exec(`INSERT INTO client_notifications (company_id, kind, title, body, dedupe_key, created_at) VALUES (?,?,?,?,?,?)`,
			company, kind, title, body, k, at).Error; err != nil {
			t.Fatal(err)
		}
	}
	ins(1, "comunicado", "Feriado", "Cerrado", "com:aa:1:2026-12-20", day1)
	ins(2, "comunicado", "Feriado", "Cerrado", "com:aa:2:2026-12-20", day1.Add(time.Second))
	ins(1, "comunicado", "Feriado", "Cerrado", "com:aa:1:2026-12-21", day2)
	ins(1, "comunicado", "Otro aviso", "", "com:bb:1:2026-12-20", day1)
	ins(1, "liquidacion", "Liquidación emitida", "", "liq:5", day1)

	if err := db.AutoMigrate(store.Models()...); err != nil {
		t.Fatalf("migrar sobre datos previos: %v", err)
	}
	var total int64
	db.Model(&store.ClientNotification{}).Count(&total)
	if total != 5 {
		t.Fatalf("la migración no debe perder filas: %d", total)
	}
	n, err := store.BackfillAnnouncements(db)
	if err != nil || n != 3 {
		t.Fatalf("agrupar: n=%d err=%v (se esperaban 3 comunicados)", n, err)
	}
	var anns []store.ClientAnnouncement
	db.Order("id ASC").Find(&anns)
	if len(anns) != 3 || anns[0].CreatedByUserID != nil || anns[0].RetiredAt != nil {
		t.Fatalf("comunicados: %+v", anns)
	}
	var feriado20 []store.ClientNotification
	db.Where("title = ? AND created_at < ?", "Feriado", day2).Find(&feriado20)
	if len(feriado20) != 2 || feriado20[0].AnnouncementID == nil || feriado20[1].AnnouncementID == nil || *feriado20[0].AnnouncementID != *feriado20[1].AnnouncementID {
		t.Errorf("los dos avisos del mismo día deben compartir comunicado: %+v", feriado20)
	}
	var auto store.ClientNotification
	db.Where("kind = ?", "liquidacion").First(&auto)
	if auto.AnnouncementID != nil {
		t.Errorf("los avisos automáticos no son comunicados")
	}
	// Idempotente: una segunda pasada no crea nada ni cambia lo agrupado.
	if n, err = store.BackfillAnnouncements(db); err != nil || n != 0 {
		t.Errorf("segunda pasada: n=%d err=%v", n, err)
	}
	var count int64
	db.Model(&store.ClientAnnouncement{}).Count(&count)
	if count != 3 {
		t.Errorf("no debe duplicar comunicados: %d", count)
	}
	// La clave de no duplicados sigue vigente sobre los datos migrados.
	k := "com:aa:1:2026-12-20"
	created, err := store.Notify(db, &store.ClientNotification{CompanyID: 1, Kind: "comunicado", Title: "Feriado", DedupeKey: &k})
	if err != nil || created {
		t.Errorf("la clave de no duplicados debe seguir funcionando: created=%v err=%v", created, err)
	}
}

// ---------- 5. personal elegible ----------

func TestHuecos_personalElegibleSinDatosSensibles(t *testing.T) {
	w := gapsWorld(t)
	e := w.e
	if err := e.db.AutoMigrate(&models.Module{}, &models.Permission{}, &models.Role{}, &models.RolePermission{}, &models.UserRole{}); err != nil {
		t.Fatal(err)
	}
	mod := models.Module{Code: "m", Name: "M"}
	e.db.Create(&mod)
	perm := func(code string) models.Permission {
		p := models.Permission{ModuleID: mod.ID, Code: code, Action: "x", Name: code}
		e.db.Create(&p)
		return p
	}
	pAcc, pAsi, pStudio, pOther := perm("companies.assign_accountant"), perm("companies.assign_assistant"), perm("access.studio"), perm("users.view")
	role := func(name string, ps ...models.Permission) models.Role {
		r := models.Role{Code: strings.ToLower(name), Name: name}
		e.db.Create(&r)
		for _, p := range ps {
			e.db.Create(&models.RolePermission{RoleID: r.ID, PermissionID: p.ID})
		}
		return r
	}
	rCont, rAsi, rAdmin, rOtro := role("Contador", pAcc), role("Asistente", pAsi), role("Administrador", pStudio, pOther), role("Solo lectura", pOther)
	mail := "ana@estudio.pe"
	user := func(name, username string, active bool, roles ...models.Role) models.User {
		u := models.User{Name: name, Username: username, Email: &mail, DNI: "12345678", Phone: "999888777", Address: "Calle Secreta 1", Password: "$2a$10$hashdelpersonal", Active: true}
		if username != "ana" {
			u.Email = nil
		}
		e.db.Create(&u)
		if !active {
			e.db.Model(&u).Update("active", false)
		}
		for _, r := range roles {
			e.db.Create(&models.UserRole{UserID: u.ID, RoleID: r.ID})
		}
		return u
	}
	ana := user("Ana Contadora", "ana", true, rCont)
	luis := user("Luis Asistente", "luis-a", true, rAsi)
	root := user("Beto Admin", "beto", true, rAdmin, rCont)
	user("Cora Lectora", "cora", true, rOtro)       // sin permisos de equipo
	user("Inés Inactiva", "ines", false, rCont)     // inactiva
	user("Sin Rol", "sinrol", true)                 // sin roles
	del := user("Dani Eliminado", "dani", true, rCont)
	e.db.Delete(&del)

	code, out := e.staff("GET", staffBase+"/eligible-staff", nil)
	rows := dataList(out)
	if code != 200 || len(rows) != 3 {
		t.Fatalf("elegibles: %d %v", code, out)
	}
	want := []struct {
		id   uint
		name string
		role string
	}{{ana.ID, "Ana Contadora", "Contador"}, {root.ID, "Beto Admin", "Administrador, Contador"}, {luis.ID, "Luis Asistente", "Asistente"}}
	for i, w := range want {
		if str(rows[i], "id") != fmt.Sprint(w.id) || str(rows[i], "name") != w.name || str(rows[i], "role") != w.role {
			t.Errorf("fila %d: %v (se esperaba %+v)", i, rows[i], w)
		}
		if len(rows[i]) != 3 {
			t.Errorf("solo id, name y role: %v", rows[i])
		}
	}
	txt := fmt.Sprint(out)
	for _, leak := range []string{"ana@estudio.pe", "12345678", "999888777", "Calle Secreta", "$2a$", "ines", "dani", "Cora", "email", "phone", "password", "username"} {
		if strings.Contains(txt, leak) {
			t.Errorf("no debe filtrarse %q: %v", leak, out)
		}
	}
	// Una lista vacía es [] y no null.
	e.db.Exec("DELETE FROM user_roles")
	if _, out = e.staff("GET", staffBase+"/eligible-staff", nil); out["data"] == nil || len(dataList(out)) != 0 {
		t.Errorf("sin elegibles: %v", out)
	}
}

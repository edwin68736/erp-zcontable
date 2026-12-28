package clientapi_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"miappfiber/clientapi/access"
	"miappfiber/clientapi/store"
	"miappfiber/models"

	"github.com/gofiber/fiber/v3"
)

// staffEnv monta las rutas del personal bajo /api/client-access simulando lo que hacen JWTProtected y RequirePermission
// (el permiso real lo aplica routes.go; aquí se prueba la lógica de gestión).
func staffEnv(t *testing.T) *env {
	e := newEnv(t)
	g := e.app.Group("/api/client-access", func(c fiber.Ctx) error {
		if c.Get("X-Test-Staff") != "1" {
			return c.SendStatus(fiber.StatusForbidden)
		}
		c.Locals("user_id", uint(7))
		return c.Next()
	})
	access.Register(g, e.deps)
	return e
}

func (e *env) staff(method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	return e.doWith(method, path, body, map[string]string{"X-Test-Staff": "1"})
}

func TestPersonal_crearAccesoYClaveTemporalUnaSolaVez(t *testing.T) {
	e := staffEnv(t)
	co := e.company("20601234567", "Empresa A")
	co2 := e.company("20609999998", "Empresa B")
	ext := models.Company{RUC: "20111111111", BusinessName: "Externo", ClientType: "externo", Status: "activo", InternalCode: "EXT"}
	e.db.Create(&ext)

	// Sin sesión del personal no se entra.
	if code, _ := e.do("POST", "/api/client-access/accounts", map[string]any{"username": "m.quispe"}, "", ""); code != 403 {
		t.Fatalf("sin personal: %d", code)
	}
	// Validaciones.
	for name, body := range map[string]map[string]any{
		"usuario inválido":    {"username": "Ma", "name": "X", "company_ids": []uint{co.ID}},
		"sin nombre":          {"username": "m.quispe", "company_ids": []uint{co.ID}},
		"sin empresa":         {"username": "m.quispe", "name": "María Quispe"},
		"empresa inexistente": {"username": "m.quispe", "name": "María", "company_ids": []uint{9999}},
		"empresa externa":     {"username": "m.quispe", "name": "María", "company_ids": []uint{ext.ID}},
	} {
		if code, o := e.staff("POST", "/api/client-access/accounts", body); code != 400 {
			t.Errorf("%s: %d %v", name, code, o)
		}
	}

	code, out := e.staff("POST", "/api/client-access/accounts", map[string]any{"username": " M.Quispe ", "name": "María Quispe", "phone": "999111222",
		"company_ids": []uint{co.ID, co2.ID, co.ID}})
	if code != 201 {
		t.Fatalf("crear: %d %v", code, out)
	}
	temp := str(out, "data", "temporary_password")
	if len(temp) != 12 || str(out, "data", "account", "username") != "m.quispe" || str(out, "data", "account", "must_change_password") != "true" {
		t.Fatalf("respuesta: %v", out)
	}
	if !strings.ContainsAny(temp, "0123456789") || strings.Trim(temp, "0123456789") == "" {
		t.Errorf("la clave temporal debe mezclar letras y números: %q", temp)
	}
	exp, _ := time.Parse(time.RFC3339, str(out, "data", "temp_password_expires_at"))
	if d := exp.Sub(e.clock()); d < 71*time.Hour || d > 73*time.Hour {
		t.Errorf("la clave vence en 72 h: %v", d)
	}
	cos, _ := out["data"].(map[string]any)["account"].(map[string]any)["companies"].([]any)
	if len(cos) != 2 {
		t.Errorf("vinculada a 2 empresas: %v", cos)
	}
	// Solo queda el hash; la clave no está en la base ni en la bitácora.
	var acc store.ClientAccount
	e.db.Where("username = ?", "m.quispe").First(&acc)
	if acc.PasswordHash == temp || !strings.HasPrefix(acc.PasswordHash, "$2") {
		t.Errorf("debe guardarse bcrypt: %q", acc.PasswordHash)
	}
	var logs []store.ClientAccessLog
	e.db.Find(&logs)
	if len(logs) != 1 || logs[0].Action != "staff.account_created" || logs[0].ActorUserID == nil || *logs[0].ActorUserID != 7 {
		t.Errorf("bitácora: %+v", logs)
	}
	if strings.Contains(fmt.Sprint(logs), temp) {
		t.Errorf("la clave no debe aparecer en la bitácora")
	}
	// Usuario repetido.
	if code, o := e.staff("POST", "/api/client-access/accounts", map[string]any{"username": "m.quispe", "name": "Otra", "company_ids": []uint{co.ID}}); code != 409 {
		t.Errorf("usuario repetido: %d %v", code, o)
	}
	// El cliente entra con la temporal, debe cambiarla y ve las dos empresas.
	tok, _ := e.login("m.quispe", temp)
	_, me := e.do("GET", base+"/me", nil, tok, "")
	if str(me, "data", "account", "must_change_password") != "true" {
		t.Errorf("debe cambiar la clave: %v", me)
	}
	if code, _ := e.do("POST", base+"/auth/change-password", map[string]any{"current_password": temp, "new_password": "MiClavePropia2027"}, tok, ""); code != 200 {
		t.Fatalf("cambio: %d", code)
	}
	_, me = e.do("GET", base+"/me", nil, tok, "")
	if cs, _ := me["data"].(map[string]any)["companies"].([]any); len(cs) != 2 {
		t.Errorf("empresas: %v", me["data"])
	}
	// El listado de la empresa no incluye hash ni clave.
	code, list := e.staff("GET", fmt.Sprintf("/api/client-access/companies/%d/accounts", co.ID), nil)
	if code != 200 || len(list["data"].([]any)) != 1 || strings.Contains(str(list), "$2") || strings.Contains(str(list), "password_hash") {
		t.Errorf("listado: %d %v", code, list)
	}
	if str(list, "data") == "" || list["data"].([]any)[0].(map[string]any)["active_sessions"] != float64(1) {
		t.Errorf("sesiones activas: %v", list["data"])
	}
}

func TestPersonal_restablecerDesbloquearVincularYRevocar(t *testing.T) {
	e := staffEnv(t)
	co := e.company("20601234567", "Empresa A")
	co2 := e.company("20609999998", "Empresa B")
	acc := e.account("maria", "Clave-segura-123", co)
	tok, _ := e.login("maria", "Clave-segura-123")
	path := func(s string) string { return fmt.Sprintf("/api/client-access/accounts/%d%s", acc.ID, s) }

	// Vincular y quitar empresa.
	if code, _ := e.staff("POST", path("/companies"), map[string]any{"company_id": co2.ID}); code != 200 {
		t.Fatalf("vincular: %d", code)
	}
	if code, _ := e.do("GET", base+"/home", nil, tok, cid(co2)); code != 200 {
		t.Errorf("tras vincular debe ver la empresa: %d", code)
	}
	if code, _ := e.staff("DELETE", path(fmt.Sprintf("/companies/%d", co2.ID)), nil); code != 200 {
		t.Fatalf("quitar: %d", code)
	}
	if code, _ := e.do("GET", base+"/home", nil, tok, cid(co2)); code != 404 {
		t.Errorf("tras quitar: %d", code)
	}
	if code, _ := e.staff("DELETE", path("/companies/9999"), nil); code != 404 {
		t.Errorf("quitar vínculo inexistente: %d", code)
	}
	if code, _ := e.staff("POST", path("/companies"), map[string]any{"company_id": 9999}); code != 400 {
		t.Errorf("vincular empresa inexistente: %d", code)
	}

	// Bloqueo y desbloqueo.
	e.db.Model(&acc).Updates(map[string]any{"failed_attempts": 4, "locked_until": e.clock().Add(time.Hour)})
	if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123"}, "", ""); code != 401 {
		t.Fatalf("bloqueada: %d", code)
	}
	if code, _ := e.staff("POST", path("/unlock"), nil); code != 200 {
		t.Fatalf("desbloquear: %d", code)
	}
	if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123"}, "", ""); code != 200 {
		t.Fatalf("tras desbloquear: %d", code)
	}

	// Revocar sesiones.
	if code, _ := e.staff("POST", path("/revoke-sessions"), nil); code != 200 {
		t.Fatalf("revocar: %d", code)
	}
	if code, o := e.do("GET", base+"/me", nil, tok, ""); code != 401 || str(o, "code") != "session_revoked" {
		t.Errorf("sesión revocada: %d %v", code, o)
	}

	// Restablecer: nueva temporal, la vieja ya no sirve y obliga a cambiarla.
	tok2, _ := e.login("maria", "Clave-segura-123")
	code, out := e.staff("POST", path("/reset-password"), nil)
	if code != 200 || len(str(out, "data", "temporary_password")) != 12 {
		t.Fatalf("restablecer: %d %v", code, out)
	}
	temp := str(out, "data", "temporary_password")
	if code, _ := e.do("GET", base+"/me", nil, tok2, ""); code != 401 {
		t.Errorf("restablecer cierra las sesiones: %d", code)
	}
	if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123"}, "", ""); code != 401 {
		t.Errorf("la clave anterior no debe servir: %d", code)
	}
	tok3, _ := e.login("maria", temp)
	if code, o := e.do("GET", base+"/home", nil, tok3, cid(co)); code != 403 || str(o, "code") != "password_change_required" {
		t.Errorf("debe cambiar la clave: %d %v", code, o)
	}

	// Desactivar la cuenta.
	if code, _ := e.staff("POST", path("/active"), map[string]any{"active": false}); code != 200 {
		t.Fatalf("desactivar: %d", code)
	}
	if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": temp}, "", ""); code != 401 {
		t.Errorf("cuenta desactivada: %d", code)
	}
	if code, _ := e.staff("POST", "/api/client-access/accounts/9999/unlock", nil); code != 404 {
		t.Errorf("cuenta inexistente: %d", code)
	}
}

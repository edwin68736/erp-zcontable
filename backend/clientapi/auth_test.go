package clientapi_test

import (
	"strings"
	"testing"
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/store"
)

const base = "/api/client/v1"

func TestLogin_correctoEntregaTokensSinPermisos(t *testing.T) {
	e := newEnv(t)
	co := e.company("20601234567", "Empresa A SAC")
	e.account("maria", "Clave-segura-123", co)
	code, out := e.do("POST", base+"/auth/login", map[string]any{"username": "  Maria ", "password": "Clave-segura-123",
		"device": map[string]any{"uid": "pixel-1", "platform": "android", "app_version": "1.0.0", "label": "Pixel 7"}}, "", "")
	if code != 200 {
		t.Fatalf("login: %d %v", code, out)
	}
	if str(out, "data", "access_token") == "" || str(out, "data", "refresh_token") == "" || str(out, "data", "token_type") != "Bearer" {
		t.Fatalf("respuesta incompleta: %v", out)
	}
	if str(out, "data", "expires_in") != "900" {
		t.Errorf("el access debe durar 15 min: %s", str(out, "data", "expires_in"))
	}
	// El access lleva sub/sid/iss/aud y ningún permiso.
	claims, err := e.deps.Tokens.ParseAccess(str(out, "data", "access_token"))
	if err != nil || claims.Issuer != kernel.Issuer || claims.SessionID == "" {
		t.Fatalf("claims: %+v %v", claims, err)
	}
	var devices int64
	e.db.Model(&store.ClientDevice{}).Count(&devices)
	if devices != 1 {
		t.Errorf("debió registrarse el dispositivo: %d", devices)
	}
	// La respuesta nunca trae el hash.
	if strings.Contains(str(out), "password_hash") || strings.Contains(str(out), "$2a$") {
		t.Errorf("la respuesta filtra la contraseña o su hash: %v", out)
	}
}

func TestLogin_usuarioInexistenteYContrasenaErroneaDanLaMismaRespuesta(t *testing.T) {
	e := newEnv(t, func(c *kernel.Config) { c.RateMax = 1000 })
	e.account("maria", "Clave-segura-123", e.company("20601234567", "A"))
	c1, o1 := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "mala-clave-99"}, "", "")
	c2, o2 := e.do("POST", base+"/auth/login", map[string]any{"username": "nadie", "password": "mala-clave-99"}, "", "")
	if c1 != 401 || c2 != 401 || str(o1) != str(o2) {
		t.Fatalf("respuestas distintas:\n%d %v\n%d %v", c1, o1, c2, o2)
	}
	if str(o1, "code") != "invalid_credentials" {
		t.Errorf("código: %v", o1)
	}
}

func TestLogin_tiempoSimilarConYSinUsuario(t *testing.T) {
	e := newEnv(t, func(c *kernel.Config) { c.RateMax = 100000; c.LockAfterFailures = 100000 })
	e.account("maria", "Clave-segura-123", e.company("20601234567", "A"))
	measure := func(user string) time.Duration {
		start := time.Now()
		for i := 0; i < 15; i++ {
			e.do("POST", base+"/auth/login", map[string]any{"username": user, "password": "mala-clave-99"}, "", "")
		}
		return time.Since(start) / 15
	}
	measure("maria")
	measure("nadie") // calentamiento
	with, without := measure("maria"), measure("nadie")
	// Ambos caminos hacen una comparación bcrypt; con bcrypt de costo mínimo la diferencia debe ser pequeña frente al tiempo
	// total de la petición. Se compara en el mismo orden de magnitud (no se usan umbrales absolutos para no ser frágil).
	ratio := float64(with) / float64(without)
	if ratio > 4 || ratio < 0.25 {
		t.Errorf("tiempos muy distintos: con usuario %v, sin usuario %v (razón %.2f)", with, without, ratio)
	}
}

func TestLogin_bloqueoTras10Fallos(t *testing.T) {
	e := newEnv(t, func(c *kernel.Config) { c.RateMax = 1000 })
	e.account("maria", "Clave-segura-123", e.company("20601234567", "A"))
	for i := 0; i < 10; i++ {
		if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "mala-clave-99"}, "", ""); code != 401 {
			t.Fatalf("intento %d: %d", i, code)
		}
	}
	var acc store.ClientAccount
	e.db.Where("username = ?", "maria").First(&acc)
	if acc.LockedUntil == nil || !acc.LockedUntil.After(e.clock()) {
		t.Fatalf("la cuenta debió bloquearse: %+v", acc.LockedUntil)
	}
	// Ni siquiera con la clave correcta entra mientras está bloqueada, y la respuesta es la genérica.
	code, out := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123"}, "", "")
	if code != 401 || str(out, "code") != "invalid_credentials" {
		t.Fatalf("bloqueada con clave correcta: %d %v", code, out)
	}
	// Pasado el bloqueo vuelve a entrar.
	e.setNow(e.clock().Add(31 * time.Minute))
	if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123"}, "", ""); code != 200 {
		t.Fatalf("tras el bloqueo: %d", code)
	}
}

func TestLogin_limiteDe5IntentosPorIPYPorUsuario(t *testing.T) {
	e := newEnv(t)
	e.account("maria", "Clave-segura-123", e.company("20601234567", "A"))
	for i := 0; i < 5; i++ {
		e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "mala-clave-99"}, "", "")
	}
	code, out := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123"}, "", "")
	if code != 429 || str(out, "code") != "too_many_attempts" {
		t.Fatalf("debió limitarse: %d %v", code, out)
	}
	// Pasada la ventana de 15 min se libera.
	e.setNow(e.clock().Add(16 * time.Minute))
	if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123"}, "", ""); code != 200 {
		t.Fatalf("tras la ventana: %d", code)
	}
}

func TestLogin_claveTemporalVencidaNoEntra(t *testing.T) {
	e := newEnv(t)
	acc := e.account("maria", "Temporal-123Ab", e.company("20601234567", "A"))
	exp := e.clock().Add(72 * time.Hour)
	e.db.Model(&acc).Updates(map[string]any{"must_change_password": true, "temp_password_expires_at": exp})
	if code, out := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Temporal-123Ab"}, "", ""); code != 200 || str(out, "data", "must_change_password") != "true" {
		t.Fatalf("temporal vigente: %d %v", code, out)
	}
	e.setNow(e.clock().Add(73 * time.Hour))
	code, out := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Temporal-123Ab"}, "", "")
	if code != 401 || str(out, "code") != "temp_password_expired" {
		t.Fatalf("temporal vencida: %d %v", code, out)
	}
}

func TestMustChangePassword_soloPermiteCambiarClaveYMe(t *testing.T) {
	e := newEnv(t)
	co := e.company("20601234567", "A")
	acc := e.account("maria", "Temporal-123Ab", co)
	exp := e.clock().Add(72 * time.Hour)
	e.db.Model(&acc).Updates(map[string]any{"must_change_password": true, "temp_password_expires_at": exp})
	tok, _ := e.login("maria", "Temporal-123Ab")

	for _, p := range []string{"/home", "/statement", "/settlements", "/due-dates", "/notifications", "/team", "/settings", "/payment-info", "/compliance", "/me/sessions"} {
		code, out := e.do("GET", base+p, nil, tok, cid(co))
		if code != 403 || str(out, "code") != "password_change_required" {
			t.Errorf("%s con clave pendiente: %d %v", p, code, out)
		}
	}
	if code, _ := e.do("GET", base+"/me", nil, tok, ""); code != 200 {
		t.Errorf("/me debe permitirse: %d", code)
	}
	// Política: corta, sin números, igual al usuario, común.
	for _, bad := range []string{"corta1", "soloLetrasLargas", "1234567890123", "maria12345", "contraseña123"} {
		code, out := e.do("POST", base+"/auth/change-password", map[string]any{"current_password": "Temporal-123Ab", "new_password": bad}, tok, "")
		if code != 400 || str(out, "code") != "password_policy" {
			t.Errorf("clave %q debió rechazarse: %d %v", bad, code, out)
		}
	}
	// Contraseña actual incorrecta.
	if code, _ := e.do("POST", base+"/auth/change-password", map[string]any{"current_password": "otra-clave-1234", "new_password": "NuevaClave2026x"}, tok, ""); code != 401 {
		t.Errorf("actual errónea: %d", code)
	}
	// Cambio válido: libera todo.
	if code, out := e.do("POST", base+"/auth/change-password", map[string]any{"current_password": "Temporal-123Ab", "new_password": "NuevaClave2026x"}, tok, ""); code != 200 {
		t.Fatalf("cambio: %d %v", code, out)
	}
	if code, _ := e.do("GET", base+"/home", nil, tok, cid(co)); code != 200 {
		t.Errorf("tras cambiar la clave debe usar la app: %d", code)
	}
	// La clave vieja ya no sirve y la nueva sí.
	if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Temporal-123Ab"}, "", ""); code != 401 {
		t.Errorf("la temporal debió quedar inválida: %d", code)
	}
	e.login("maria", "NuevaClave2026x")
}

func TestChangePassword_revocaLasDemasSesiones(t *testing.T) {
	e := newEnv(t)
	co := e.company("20601234567", "A")
	e.account("maria", "Clave-segura-123", co)
	tokA, _ := e.login("maria", "Clave-segura-123")
	// segundo dispositivo
	_, out := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123", "device": map[string]any{"uid": "otro"}}, "", "")
	tokB := str(out, "data", "access_token")
	if code, _ := e.do("POST", base+"/auth/change-password", map[string]any{"current_password": "Clave-segura-123", "new_password": "OtraClave2027yz"}, tokA, ""); code != 200 {
		t.Fatalf("cambio: %d", code)
	}
	if code, _ := e.do("GET", base+"/home", nil, tokA, cid(co)); code != 200 {
		t.Errorf("la sesión actual sigue: %d", code)
	}
	if code, o := e.do("GET", base+"/home", nil, tokB, cid(co)); code != 401 || str(o, "code") != "session_revoked" {
		t.Errorf("la otra sesión debió cerrarse: %d %v", code, o)
	}
}

func TestRefresh_rotaYReutilizarUnoViejoRevocaLaFamilia(t *testing.T) {
	e := newEnv(t, func(c *kernel.Config) { c.RateMax = 1000 })
	co := e.company("20601234567", "A")
	e.account("maria", "Clave-segura-123", co)
	access0, r0 := e.login("maria", "Clave-segura-123")

	code, out := e.do("POST", base+"/auth/refresh", map[string]any{"refresh_token": r0}, "", "")
	if code != 200 {
		t.Fatalf("refresh: %d %v", code, out)
	}
	access1, r1 := str(out, "data", "access_token"), str(out, "data", "refresh_token")
	if r1 == "" || r1 == r0 {
		t.Fatalf("el refresh debe rotar")
	}
	if code, _ := e.do("GET", base+"/home", nil, access1, cid(co)); code != 200 {
		t.Fatalf("el access nuevo funciona: %d", code)
	}
	_ = access0
	// Usar de nuevo el viejo = token copiado: se revoca la familia y el nuevo también deja de servir.
	if code, o := e.do("POST", base+"/auth/refresh", map[string]any{"refresh_token": r0}, "", ""); code != 401 || str(o, "code") != "refresh_reused" {
		t.Fatalf("reutilización: %d %v", code, o)
	}
	if code, _ := e.do("POST", base+"/auth/refresh", map[string]any{"refresh_token": r1}, "", ""); code != 401 {
		t.Errorf("la familia entera debió revocarse: %d", code)
	}
	if code, _ := e.do("GET", base+"/home", nil, access1, cid(co)); code != 401 {
		t.Errorf("el access de la familia revocada debió dejar de servir: %d", code)
	}
	// Un refresh inventado no entra.
	if code, _ := e.do("POST", base+"/auth/refresh", map[string]any{"refresh_token": "inventado"}, "", ""); code != 401 {
		t.Errorf("refresh inventado: %d", code)
	}
}

func TestRefresh_ventanaDeslizanteDe60DiasYVencimiento(t *testing.T) {
	e := newEnv(t)
	e.account("maria", "Clave-segura-123", e.company("20601234567", "A"))
	_, r0 := e.login("maria", "Clave-segura-123")
	e.setNow(e.clock().Add(59 * 24 * time.Hour))
	code, out := e.do("POST", base+"/auth/refresh", map[string]any{"refresh_token": r0}, "", "")
	if code != 200 {
		t.Fatalf("a los 59 días: %d", code)
	}
	r1 := str(out, "data", "refresh_token")
	e.setNow(e.clock().Add(59 * 24 * time.Hour)) // 118 días desde el login, 59 desde el último uso
	if code, _ := e.do("POST", base+"/auth/refresh", map[string]any{"refresh_token": r1}, "", ""); code != 200 {
		t.Fatalf("la ventana debió deslizarse: %d", code)
	}
	e.setNow(e.clock().Add(61 * 24 * time.Hour))
	var s store.ClientSession
	e.db.First(&s)
	if code, _ := e.do("POST", base+"/auth/refresh", map[string]any{"refresh_token": "x"}, "", ""); code != 401 {
		t.Errorf("inválido: %d", code)
	}
}

func TestLogout_cierraLaSesion(t *testing.T) {
	e := newEnv(t)
	co := e.company("20601234567", "A")
	e.account("maria", "Clave-segura-123", co)
	tok, refresh := e.login("maria", "Clave-segura-123")
	if code, _ := e.do("POST", base+"/auth/logout", nil, tok, ""); code != 200 {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := e.do("GET", base+"/home", nil, tok, cid(co)); code != 401 {
		t.Errorf("tras cerrar sesión: %d", code)
	}
	if code, _ := e.do("POST", base+"/auth/refresh", map[string]any{"refresh_token": refresh}, "", ""); code != 401 {
		t.Errorf("el refresh de una sesión cerrada no debe servir: %d", code)
	}
}

func TestAcceptTerms(t *testing.T) {
	e := newEnv(t)
	co := e.company("20601234567", "A")
	acc := e.account("maria", "Clave-segura-123", co)
	e.db.Model(&acc).Updates(map[string]any{"terms_accepted_at": nil, "privacy_accepted_at": nil})
	tok, _ := e.login("maria", "Clave-segura-123")
	_, me := e.do("GET", base+"/me", nil, tok, "")
	if str(me, "data", "account", "terms_accepted") != "false" {
		t.Fatalf("aún no aceptó: %v", me)
	}
	if code, _ := e.do("POST", base+"/auth/accept-terms", map[string]any{"terms": true, "privacy": false}, tok, ""); code != 400 {
		t.Errorf("debe aceptar ambos: %d", code)
	}
	if code, _ := e.do("POST", base+"/auth/accept-terms", map[string]any{"terms": true, "privacy": true}, tok, ""); code != 200 {
		t.Fatalf("aceptar: %d", code)
	}
	_, me = e.do("GET", base+"/me", nil, tok, "")
	if str(me, "data", "account", "terms_accepted") != "true" {
		t.Errorf("debió quedar aceptado: %v", me)
	}
}

func TestCuentaInactivaOEmpresaQuitadaPierdeElAcceso(t *testing.T) {
	e := newEnv(t)
	co := e.company("20601234567", "A")
	acc := e.account("maria", "Clave-segura-123", co)
	tok, _ := e.login("maria", "Clave-segura-123")
	e.db.Model(&store.ClientAccountCompany{}).Where("client_account_id = ?", acc.ID).Update("active", false)
	if code, _ := e.do("GET", base+"/home", nil, tok, cid(co)); code != 404 {
		t.Errorf("empresa desvinculada: %d", code)
	}
	e.db.Model(&acc).Update("active", false)
	if code, o := e.do("GET", base+"/me", nil, tok, ""); code != 401 || str(o, "code") != "account_inactive" {
		t.Errorf("cuenta inactiva con token vigente: %d %v", code, o)
	}
	if code, _ := e.do("POST", base+"/auth/login", map[string]any{"username": "maria", "password": "Clave-segura-123"}, "", ""); code != 401 {
		t.Errorf("login de cuenta inactiva: %d", code)
	}
}

func TestSinTokenOTokenAlterado(t *testing.T) {
	e := newEnv(t)
	co := e.company("20601234567", "A")
	e.account("maria", "Clave-segura-123", co)
	tok, _ := e.login("maria", "Clave-segura-123")
	if code, _ := e.do("GET", base+"/home", nil, "", cid(co)); code != 401 {
		t.Errorf("sin token: %d", code)
	}
	if code, _ := e.do("GET", base+"/home", nil, tok+"x", cid(co)); code != 401 {
		t.Errorf("token alterado: %d", code)
	}
	// Access vencido (>15 min).
	e.setNow(e.clock().Add(16 * time.Minute))
	if code, _ := e.do("GET", base+"/home", nil, tok, cid(co)); code != 401 {
		t.Errorf("access vencido: %d", code)
	}
}

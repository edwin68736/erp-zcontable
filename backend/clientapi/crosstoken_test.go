package clientapi_test

// Tokens cruzados: el token del personal no sirve en /api/client/v1/* y el del cliente no sirve en /api/*. Esta prueba SÍ
// importa el middleware del personal (los _test.go pueden; el código de producción del módulo no).

import (
	"testing"
	"time"

	"miappfiber/authclaims"
	"miappfiber/clientapi"
	"miappfiber/config"
	"miappfiber/database"
	"miappfiber/middleware"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

const staffSecret = "secreto-del-personal-distinto-al-del-cliente-0123456789"

func staffToken(t *testing.T, secret string) string {
	t.Helper()
	claims := authclaims.Claims{UserID: 1, Username: "admin", SessionID: "s1", RegisteredClaims: jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)), IssuedAt: jwt.NewNumericDate(time.Now())}}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTokensCruzados(t *testing.T) {
	config.AppConfig = &config.Config{JWTSecret: staffSecret}
	e := newEnv(t)
	// El middleware del personal consulta la sesión en database.DB: se apunta a la base en memoria de la prueba.
	prevDB := database.DB
	database.DB = e.db
	t.Cleanup(func() { database.DB = prevDB })
	// El grupo /api del personal se registra DESPUÉS del módulo (igual que main.go: Wire antes de routes.Setup).
	api := e.app.Group("/api", middleware.JWTProtected())
	api.Get("/ping", func(c fiber.Ctx) error { return c.SendString("pong") })

	co := e.company("20601234567", "A")
	e.account("maria", "Clave-segura-123", co)
	clientTok, _ := e.login("maria", "Clave-segura-123")

	// El login del cliente funciona aunque el JWT del personal cuelgue de todo /api.
	if code, _ := e.do("GET", base+"/home", nil, clientTok, cid(co)); code != 200 {
		t.Fatalf("el token del cliente debe servir en su API: %d", code)
	}
	// Token del cliente en /api/*: rechazado por el middleware del personal.
	if code, _ := e.do("GET", "/api/ping", nil, clientTok, ""); code != 401 {
		t.Errorf("token del cliente en /api/ping: %d", code)
	}
	// Token del personal (JWT_SECRET, sin iss/aud del cliente) en la API del cliente: rechazado.
	st := staffToken(t, staffSecret)
	if code, o := e.do("GET", base+"/home", nil, st, cid(co)); code != 401 || str(o, "code") != "token_invalid" {
		t.Errorf("token del personal en el cliente: %d %v", code, o)
	}
	// Aunque alguien lo firmara con el secreto del cliente, sin iss/aud del cliente no vale.
	forged := staffToken(t, testSecret)
	if code, _ := e.do("GET", base+"/home", nil, forged, cid(co)); code != 401 {
		t.Errorf("token con claims del personal firmado con el secreto del cliente: %d", code)
	}
	// Una ruta que no existe bajo /api/client/v1 responde 404 del módulo, no el 401 del personal.
	if code, o := e.do("GET", base+"/no-existe", nil, "", ""); code != 404 || str(o, "code") != "not_found" {
		t.Errorf("ruta inexistente: %d %v", code, o)
	}
	// Y las rutas del personal siguen exigiendo su token.
	if code, _ := e.do("GET", "/api/ping", nil, st, ""); code == 200 {
		// el token de prueba no tiene sesión registrada en el servicio del personal, así que no puede pasar
		t.Errorf("el middleware del personal debe seguir validando sesiones")
	}
}

func TestWire_sinSecretoNoMontaNada(t *testing.T) {
	app := fiber.New()
	for name, cfg := range map[string]*config.Config{
		"vacío":                 {JWTSecret: staffSecret, ClientJWTSecret: ""},
		"corto":                 {JWTSecret: staffSecret, ClientJWTSecret: "corto"},
		"ejemplo":               {JWTSecret: staffSecret, ClientJWTSecret: config.DefaultJWTSecret},
		"igual al del personal": {JWTSecret: staffSecret, ClientJWTSecret: staffSecret},
		"nil":                   nil,
	} {
		if clientapi.Wire(app, nil, cfg) {
			t.Errorf("%s: no debió montarse", name)
		}
		if clientapi.RegisterStaffRoutes(app, nil, cfg) {
			t.Errorf("%s: las rutas del personal tampoco", name)
		}
	}
	if !config.WeakClientJWTSecret("", staffSecret) || config.WeakClientJWTSecret(testSecret, staffSecret) {
		t.Error("validación de fortaleza de CLIENT_JWT_SECRET")
	}
}

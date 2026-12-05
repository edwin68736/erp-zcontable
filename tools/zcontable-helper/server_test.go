package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeAuto struct {
	mu         sync.Mutex
	got        []Creds
	err        error
	block      chan struct{}
	called     chan struct{}
	logins     []LoginJob
	loginBlock chan struct{}
	loginRes   LoginResult
}

func (f *fakeAuto) PlameInfo() (bool, string)     { return true, `C:\PLAME\PDT_PLAME.exe` }
func (f *fakeAuto) BrowserInfo() (string, string) { return "Chrome", `C:\chrome.exe` }
func (f *fakeAuto) OpenLogin(ctx context.Context, j LoginJob) (LoginResult, error) {
	f.mu.Lock()
	f.logins = append(f.logins, j)
	f.mu.Unlock()
	if f.loginBlock != nil {
		<-f.loginBlock
	}
	return f.loginRes, f.err
}
func (f *fakeAuto) OpenPlame(ctx context.Context, c Creds) error {
	f.mu.Lock()
	f.got = append(f.got, c)
	f.mu.Unlock()
	if f.called != nil {
		f.called <- struct{}{}
	}
	if f.block != nil {
		<-f.block
	}
	return f.err
}

const okOrigin = "https://zcontables.net"

func do(h http.Handler, method, path, origin, ctype, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const goodBody = `{"ruc":"20100070970","usuario":"abc12345","clave":"Secreta123"}`

func TestNormalizaComoSUNAT(t *testing.T) {
	u, p := NormalizeSol("  abcdefghij ", " 1234567890123456 ")
	if u != "ABCDEFGH" || p != "123456789012" {
		t.Fatalf("usuario/clave mal normalizados: %q %q", u, p)
	}
	u, p = NormalizeSol("ñandú01", "Clave€1")
	if u != "ÑANDÚ01" || p != "Clave€1" {
		t.Fatalf("debe respetar caracteres no ASCII: %q %q", u, p)
	}
}

func TestValidacion(t *testing.T) {
	cases := []struct{ ruc, u, p, why string }{
		{"123", "U", "P", "ruc corto"},
		{"2012345678a", "U", "P", "ruc con letra"},
		{"20100070970", "", "P", "sin usuario"},
		{"20100070970", "U", "  ", "sin clave"},
		{"20100070970", "U\n", "P", "usuario con salto de línea"},
		{"20100070970", "U", "P\x00", "clave con carácter de control"},
	}
	for _, c := range cases {
		if _, e := ValidateCreds(c.ruc, c.u, c.p); e == nil || e.Status != 400 {
			t.Errorf("%s: debía rechazarse con 400, dio %v", c.why, e)
		}
	}
	got, e := ValidateCreds(" 20100070970 ", "abc12345x", "Secreta123")
	if e != nil || got.RUC != "20100070970" || got.User != "ABC12345" || got.Pass != "Secreta123" {
		t.Fatalf("válido mal procesado: %+v %v", got, e)
	}
}

func TestSoloOrigenesDelERP(t *testing.T) {
	f := &fakeAuto{}
	h := NewServer(f, DefaultOrigins)

	// Otra web cualquiera: ni ejecuta ni lee.
	if w := do(h, "POST", "/v1/plame/open", "https://sitio-malo.example", "application/json", goodBody); w.Code != 403 {
		t.Fatalf("origen ajeno debe dar 403, dio %d", w.Code)
	}
	if w := do(h, "GET", "/v1/health", "https://sitio-malo.example", "", ""); w.Code != 403 {
		t.Fatalf("health desde origen ajeno debe dar 403, dio %d", w.Code)
	}
	// Sin origen (curl, otro programa): las órdenes no se aceptan.
	if w := do(h, "POST", "/v1/plame/open", "", "application/json", goodBody); w.Code != 403 {
		t.Fatalf("POST sin origen debe dar 403, dio %d", w.Code)
	}
	if len(f.got) != 0 {
		t.Fatal("no debió llegar ninguna orden al automatizador")
	}
	// Origen del ERP (también con barra final y otra capitalización).
	for _, o := range []string{okOrigin, "https://ZContables.net/", "http://localhost:5174"} {
		if w := do(h, "GET", "/v1/health", o, "", ""); w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != o {
			t.Fatalf("health desde %q: %d %q", o, w.Code, w.Header().Get("Access-Control-Allow-Origin"))
		}
	}
	// Preflight: incluye el permiso de red privada que pide Chrome para llamar a 127.0.0.1 desde una web pública.
	w := do(h, "OPTIONS", "/v1/plame/open", okOrigin, "", "")
	if w.Code != 204 || w.Header().Get("Access-Control-Allow-Private-Network") != "true" || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Content-Type") {
		t.Fatalf("preflight incorrecto: %d %v", w.Code, w.Header())
	}
}

func TestAbrirPlame(t *testing.T) {
	f := &fakeAuto{}
	h := NewServer(f, DefaultOrigins)

	if w := do(h, "POST", "/v1/plame/open", okOrigin, "text/plain", goodBody); w.Code != 415 {
		t.Fatalf("sin application/json debe dar 415, dio %d", w.Code)
	}
	if w := do(h, "POST", "/v1/plame/open", okOrigin, "application/json", `{"ruc":"x"}`); w.Code != 400 {
		t.Fatalf("datos inválidos deben dar 400, dio %d", w.Code)
	}
	if w := do(h, "POST", "/v1/plame/open", okOrigin, "application/json", `no es json`); w.Code != 400 {
		t.Fatalf("cuerpo roto debe dar 400, dio %d", w.Code)
	}
	if w := do(h, "GET", "/v1/plame/open", okOrigin, "", ""); w.Code != 405 {
		t.Fatalf("GET debe dar 405, dio %d", w.Code)
	}
	if len(f.got) != 0 {
		t.Fatal("las peticiones inválidas no deben llegar al automatizador")
	}

	w := do(h, "POST", "/v1/plame/open", okOrigin, "application/json; charset=utf-8", goodBody)
	if w.Code != 200 || len(f.got) != 1 {
		t.Fatalf("debió abrir: %d %s", w.Code, w.Body.String())
	}
	if f.got[0] != (Creds{RUC: "20100070970", User: "ABC12345", Pass: "Secreta123"}) {
		t.Fatalf("credenciales recibidas: %+v", f.got[0])
	}

	// El error del automatizador llega al usuario con su código.
	f.err = herr(409, "screen_unknown", "PLAME ya está abierto pero no en la pantalla de acceso")
	w = do(h, "POST", "/v1/plame/open", okOrigin, "application/json", goodBody)
	if w.Code != 409 || !strings.Contains(w.Body.String(), `"screen_unknown"`) {
		t.Fatalf("debe propagar el error: %d %s", w.Code, w.Body.String())
	}
	// Un error inesperado no revela nada interno más allá del mensaje.
	f.err = context.DeadlineExceeded
	if w = do(h, "POST", "/v1/plame/open", okOrigin, "application/json", goodBody); w.Code != 500 {
		t.Fatalf("error genérico debe dar 500, dio %d", w.Code)
	}
}

func TestNoSeRespondeConLaClave(t *testing.T) {
	f := &fakeAuto{}
	h := NewServer(f, DefaultOrigins)
	w := do(h, "POST", "/v1/plame/open", okOrigin, "application/json", goodBody)
	if strings.Contains(w.Body.String(), "Secreta") {
		t.Fatal("la respuesta no debe repetir la clave")
	}
}

func TestUnaAperturaALaVez(t *testing.T) {
	f := &fakeAuto{block: make(chan struct{}), called: make(chan struct{}, 1)}
	h := NewServer(f, DefaultOrigins)
	done := make(chan int, 1)
	go func() { done <- do(h, "POST", "/v1/plame/open", okOrigin, "application/json", goodBody).Code }()
	select {
	case <-f.called:
	case <-time.After(2 * time.Second):
		t.Fatal("la primera apertura no empezó")
	}
	if w := do(h, "POST", "/v1/plame/open", okOrigin, "application/json", goodBody); w.Code != 409 || !strings.Contains(w.Body.String(), `"busy"`) {
		t.Fatalf("la segunda debe dar 409 busy, dio %d %s", w.Code, w.Body.String())
	}
	close(f.block)
	if code := <-done; code != 200 {
		t.Fatalf("la primera debía terminar bien, dio %d", code)
	}
}

const loginBody = `{"url":"https://demo.tukifac.com/login","usuario":"ana@empresa.pe","clave":"Cl@ve 1&2","documento":"20123456786"}`

func TestAbrirLogin(t *testing.T) {
	f := &fakeAuto{loginRes: LoginResult{Submitted: true}}
	h := NewServer(f, DefaultOrigins)

	if w := do(h, "POST", "/v1/login/open", "https://sitio-malo.example", "application/json", loginBody); w.Code != 403 {
		t.Fatalf("origen ajeno debe dar 403, dio %d", w.Code)
	}
	if w := do(h, "POST", "/v1/login/open", "", "application/json", loginBody); w.Code != 403 {
		t.Fatalf("sin origen debe dar 403, dio %d", w.Code)
	}
	if w := do(h, "POST", "/v1/login/open", okOrigin, "text/plain", loginBody); w.Code != 415 {
		t.Fatalf("sin application/json debe dar 415, dio %d", w.Code)
	}
	for name, body := range map[string]string{
		"javascript":  `{"url":"javascript:alert(1)","usuario":"a","clave":"b"}`,
		"file":        `{"url":"file:///c:/x","usuario":"a","clave":"b"}`,
		"sin sitio":   `{"url":"https://","usuario":"a","clave":"b"}`,
		"sin usuario": `{"url":"https://a.pe","usuario":" ","clave":"b"}`,
		"sin clave":   `{"url":"https://a.pe","usuario":"a","clave":""}`,
		"control":     `{"url":"https://a.pe","usuario":"a\nb","clave":"b"}`,
		"roto":        `esto no es json`,
	} {
		if w := do(h, "POST", "/v1/login/open", okOrigin, "application/json", body); w.Code != 400 {
			t.Errorf("%s: debía dar 400, dio %d", name, w.Code)
		}
	}
	if len(f.logins) != 0 {
		t.Fatal("los pedidos inválidos no deben llegar al automatizador")
	}

	w := do(h, "POST", "/v1/login/open", okOrigin, "application/json", loginBody)
	if w.Code != 200 || len(f.logins) != 1 || !strings.Contains(w.Body.String(), `"submitted":true`) {
		t.Fatalf("debió abrir: %d %s", w.Code, w.Body.String())
	}
	if f.logins[0] != (LoginJob{URL: "https://demo.tukifac.com/login", User: "ana@empresa.pe", Pass: "Cl@ve 1&2", Documento: "20123456786"}) {
		t.Fatalf("datos recibidos (no se normalizan como la clave SOL): %+v", f.logins[0])
	}
	if strings.Contains(w.Body.String(), "Cl@ve") {
		t.Fatal("la respuesta no debe repetir la clave")
	}

	f.err = herr(409, "other_site", "El sitio redirigió a otro dominio")
	if w = do(h, "POST", "/v1/login/open", okOrigin, "application/json", loginBody); w.Code != 409 || !strings.Contains(w.Body.String(), `"other_site"`) {
		t.Fatalf("debe propagar el error: %d %s", w.Code, w.Body.String())
	}
}

func TestSaludoAnunciaElLogin(t *testing.T) {
	w := do(NewServer(&fakeAuto{}, DefaultOrigins), "GET", "/v1/health", okOrigin, "", "")
	if !strings.Contains(w.Body.String(), `"login":{"browser":"Chrome","supported":true}`) {
		t.Fatalf("health debe anunciar el login y el navegador: %s", w.Body.String())
	}
}

func TestSitioLentoNoDejaAlERPCargando(t *testing.T) {
	old := loginReplyAfter
	loginReplyAfter = 80 * time.Millisecond
	defer func() { loginReplyAfter = old }()

	f := &fakeAuto{loginBlock: make(chan struct{}), loginRes: LoginResult{Submitted: true}}
	h := NewServer(f, DefaultOrigins)
	start := time.Now()
	w := do(h, "POST", "/v1/login/open", okOrigin, "application/json", loginBody)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"reason":"pending"`) || time.Since(start) > 2*time.Second {
		t.Fatalf("debía responder «pending» sin esperar al sitio: %d %s (%v)", w.Code, w.Body.String(), time.Since(start))
	}
	// Mientras la ventana sigue trabajando, otra apertura espera su turno (no se pisan).
	done := make(chan int, 1)
	go func() { done <- do(h, "POST", "/v1/login/open", okOrigin, "application/json", loginBody).Code }()
	time.Sleep(30 * time.Millisecond)
	close(f.loginBlock)
	if code := <-done; code != 200 {
		t.Fatalf("la segunda debía completarse al liberarse la primera, dio %d", code)
	}
}

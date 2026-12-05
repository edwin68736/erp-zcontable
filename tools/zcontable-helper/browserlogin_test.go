package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fill.js de aquí debe ser idéntico al de la extensión (build.ps1 lo copia): el reconocedor de formularios es uno solo.
func TestFillJSIgualAlDeLaExtension(t *testing.T) {
	ext, err := os.ReadFile(filepath.Join("..", "zcontable-extension", "fill.js"))
	if err != nil {
		t.Skip("no está la carpeta de la extensión")
	}
	if string(ext) != fillJS {
		t.Fatal("fill.js del auxiliar difiere del de la extensión: corra build.ps1 (lo copia) y vuelva a probar")
	}
}

func TestValidarLogin(t *testing.T) {
	if _, e := ValidateLogin("javascript:alert(1)", "a", "b", ""); e == nil {
		t.Fatal("javascript: no es una dirección válida")
	}
	if _, e := ValidateLogin("ftp://x.pe", "a", "b", ""); e == nil {
		t.Fatal("solo http(s)")
	}
	j, e := ValidateLogin(" https://demo.pe/login ", " ana ", " con espacios ", " 2012 ")
	if e != nil || j.User != "ana" || j.Pass != " con espacios " || j.Documento != "2012" {
		t.Fatalf("válido mal procesado: %+v %v", j, e)
	}
}

// ---- prueba con un navegador real (Chrome o Edge, sin ventana) y un «facturador» simulado ----

type postRec struct{ path, body string }

func fixture(t *testing.T, name string) string {
	b, err := os.ReadFile(filepath.Join("..", "zcontable-extension", "test", "fixtures", name))
	if err != nil {
		t.Skip("falta el fixture " + name)
	}
	return string(b)
}

const simpleLogin = `<!doctype html><meta charset="utf-8"><title>Login</title>
<form method="POST" action="/tuki"><input type="email" name="email" id="email"><input type="password" name="password">
<button type="submit">Iniciar sesión</button></form>`

func TestEntrarEnUnNavegadorReal(t *testing.T) {
	if os.Getenv("ZCONTABLE_SKIP_BROWSER_TESTS") == "1" {
		t.Skip("pruebas con navegador desactivadas")
	}
	_, exe := findBrowser()
	if exe == "" {
		t.Skip("no hay Chrome ni Edge")
	}

	var mu sync.Mutex
	var posts []postRec
	var srv *httptest.Server
	mux := http.NewServeMux()
	html := func(s string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				r.ParseForm()
				mu.Lock()
				posts = append(posts, postRec{r.URL.Path, r.PostForm.Encode()})
				mu.Unlock()
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(s))
		}
	}
	mux.HandleFunc("/tuki", html(simpleLogin))
	mux.HandleFunc("/afp", html(fixture(t, "afpnet-login.html")))
	mux.HandleFunc("/tuki-real", html(fixture(t, "tukifac-login-form.html"))) // HTML real del facturador Tukifac
	mux.HandleFunc("/captcha", html(strings.Replace(simpleLogin, "<button", `<div class="g-recaptcha" data-sitekey="x"></div><button`, 1)))
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) { // sitio lento: tarda en contestar
		time.Sleep(4 * time.Second)
		html(simpleLogin)(w, r)
	})
	mux.HandleFunc("/leaves", func(w http.ResponseWriter, r *http.Request) { // al enviar, la página se va a OTRO sitio (cambia de proceso)
		u, _ := url.Parse(srv.URL)
		html(strings.Replace(simpleLogin, `action="/tuki"`, `action="http://localhost:`+u.Port()+`/tuki"`, 1))(w, r)
	})
	mux.HandleFunc("/logged", html(`<!doctype html><title>Panel</title><h1>Bienvenido</h1><input type="text" name="buscar">`))
	mux.HandleFunc("/redir", func(w http.ResponseWriter, r *http.Request) {
		u, _ := url.Parse(srv.URL)
		http.Redirect(w, r, "http://localhost:"+u.Port()+"/tuki", http.StatusFound) // mismo servidor, OTRO nombre de sitio
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	cfg := browserCfg{exe: exe, profile: filepath.Join(t.TempDir(), "profile"), headless: true, formTimeout: 6 * time.Second}
	defer closeBrowser(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	open := func(path, doc string) (LoginResult, error) {
		return openLoginInBrowser(ctx, cfg, LoginJob{URL: srv.URL + path, User: "ana@empresa.pe", Pass: "P@ss w&rd=1", Documento: doc})
	}
	postsFor := func(p string) []postRec {
		mu.Lock()
		defer mu.Unlock()
		var out []postRec
		for _, r := range posts {
			if r.path == p {
				out = append(out, r)
			}
		}
		return out
	}

	// 1) formulario normal: se rellena y se envía (y es el navegador que se abre desde cero)
	res, err := open("/tuki", "")
	if err != nil || !res.Submitted {
		t.Fatalf("debió enviar el formulario: %+v %v", res, err)
	}
	waitFor(t, func() bool { return len(postsFor("/tuki")) == 1 })
	form, _ := url.ParseQuery(postsFor("/tuki")[0].body)
	if form.Get("email") != "ana@empresa.pe" || form.Get("password") != "P@ss w&rd=1" {
		t.Fatalf("se envió algo distinto: %v", form)
	}

	// 1b) el HTML real de Tukifac: debe terminar sin colgarse
	t0 := time.Now()
	res, err = open("/tuki-real", "")
	if err != nil || !res.Submitted {
		t.Fatalf("Tukifac real: debió enviar el formulario: %+v %v", res, err)
	}
	if d := time.Since(t0); d > 10*time.Second {
		t.Fatalf("Tukifac real tardó %v", d)
	}
	waitFor(t, func() bool { return len(postsFor("/tuki-real")) == 1 })

	// 2) con captcha: se rellena pero NO se envía
	res, err = open("/captcha", "")
	if err != nil || res.Submitted || res.Reason != "captcha" {
		t.Fatalf("con captcha no debe enviar: %+v %v", res, err)
	}
	if v := pageValue(t, cfg, "/captcha", "document.querySelector('input[type=password]').value"); v != "P@ss w&rd=1" {
		t.Fatalf("debió dejar la clave escrita, hay %q", v)
	}

	// 3) AFP Net: RUC + usuario + clave + captcha de imagen: se rellena todo, no se envía y el cursor queda en el captcha
	res, err = open("/afp", "20123456786")
	if err != nil || res.Submitted || (res.Reason != "captcha" && res.Reason != "extra_fields") {
		t.Fatalf("AFP no debe enviar: %+v %v", res, err)
	}
	if v := pageValue(t, cfg, "/afp", "[...document.querySelectorAll('input')].map(i=>i.value).join('|')"); !strings.Contains(v, "20123456786") || !strings.Contains(v, "ana@empresa.pe") || !strings.Contains(v, "P@ss w&rd=1") {
		t.Fatalf("AFP: RUC, usuario y clave debían quedar escritos; campos: %q", v)
	}

	// 4) el sitio redirige a OTRO dominio: no se le entrega la contraseña
	before := len(postsFor("/tuki"))
	_, err = open("/redir", "")
	if he, ok := err.(*HelperError); !ok || he.Code != "other_site" {
		t.Fatalf("debía rechazar el cambio de sitio: %v", err)
	}
	if v := pageValue(t, cfg, "//localhost:", "document.querySelector('input[type=password]').value"); v != "" {
		t.Fatalf("no se debía escribir la clave en otro sitio, hay %q", v)
	}
	if len(postsFor("/tuki")) != before {
		t.Fatal("no se debía enviar nada")
	}

	// 4b) sitio lento y formulario que al enviarse deja la página: no se cuelga esperando una respuesta que no llega
	for _, p := range []string{"/slow", "/leaves"} {
		t0 = time.Now()
		res, err = open(p, "")
		if err != nil || !res.Submitted {
			t.Fatalf("%s: debió enviar el formulario: %+v %v", p, res, err)
		}
		if d := time.Since(t0); d > 14*time.Second {
			t.Fatalf("%s: tardó %v (se quedó esperando)", p, d)
		}
	}

	// 5) sin formulario (p. ej. ya hay sesión): no se escribe nada y se avisa
	if _, err = open("/logged", ""); err == nil || err.(*HelperError).Code != "no_form" {
		t.Fatalf("sin formulario debía dar no_form: %v", err)
	}
	if v := pageValue(t, cfg, "/logged", "document.querySelector('input').value"); v != "" {
		t.Fatalf("no se debía escribir en una página sin acceso, hay %q", v)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 50; i++ {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("no ocurrió a tiempo")
}

// pageValue evalúa una expresión en la última pestaña abierta del navegador de la prueba.
func pageValue(t *testing.T, cfg browserCfg, urlPart, expr string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, _, err := ensureBrowser(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := wsDial(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := &cdp{ws: conn}
	raw, err := c.call(ctx, "", "Target.getTargets", nil)
	if err != nil {
		t.Fatal(err)
	}
	var ts struct {
		TargetInfos []struct{ TargetID, Type, URL string } `json:"targetInfos"`
	}
	_ = json.Unmarshal(raw, &ts)
	last := ""
	for _, ti := range ts.TargetInfos {
		if ti.Type == "page" && strings.Contains(ti.URL, urlPart) {
			last = ti.TargetID
		}
	}
	raw, err = c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": last, "flatten": true})
	if err != nil {
		t.Fatal(err)
	}
	var att struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.Unmarshal(raw, &att)
	var out string
	if err := c.evalValue(ctx, att.SessionID, expr, false, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func closeBrowser(cfg browserCfg) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if p, ok := readPortFile(cfg.profile); ok {
		if ws, err := devtoolsWS(p); err == nil {
			if conn, err := wsDial(ctx, ws); err == nil {
				_, _ = (&cdp{ws: conn}).call(ctx, "", "Browser.close", nil)
				conn.Close()
			}
		}
	}
	time.Sleep(800 * time.Millisecond)
}

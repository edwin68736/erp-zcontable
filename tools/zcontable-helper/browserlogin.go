package main

// Entrar a un sitio web (facturador, AFP Net…) SIN extensión: el auxiliar abre un Chrome o Edge con un perfil propio de ZContable
// y rellena el formulario de acceso desde dentro, por el protocolo de depuración del navegador (CDP). Es la alternativa a la
// extensión «ZContable Accesos»; usa el mismo reconocedor de formularios (fill.js, copia del de la extensión).
//
// Por qué un perfil aparte: Chrome 136+ no permite el control remoto sobre el perfil normal de la persona, y así tampoco se
// toca su navegador. El perfil queda guardado en %LOCALAPPDATA%\ZContableHelper\browser-profile (sus sesiones se conservan).

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed fill.js
var fillJS string

// LoginJob es el pedido del ERP: abrir `URL` y entrar con usuario y clave (y, si el sitio lo pide aparte, el documento/RUC).
type LoginJob struct {
	URL       string
	User      string
	Pass      string
	Documento string
}

// LoginResult cuenta qué pasó en la página: si se envió el formulario o por qué quedó a medias (captcha, otros campos).
type LoginResult struct {
	Submitted bool   `json:"submitted"`
	Reason    string `json:"reason,omitempty"`
}

// ValidateLogin valida lo recibido. A diferencia de la clave SOL, aquí no se normaliza nada: cada sitio tiene sus reglas.
func ValidateLogin(rawURL, user, pass, doc string) (LoginJob, *HelperError) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(rawURL) > 2000 {
		return LoginJob{}, herr(http.StatusBadRequest, "invalid_data", "La dirección del sitio no es válida.")
	}
	if hasControl(rawURL) || hasControl(user) || hasControl(pass) || hasControl(doc) {
		return LoginJob{}, herr(http.StatusBadRequest, "invalid_data", "Los datos tienen caracteres no válidos.")
	}
	user = strings.TrimSpace(user)
	if user == "" {
		return LoginJob{}, herr(http.StatusBadRequest, "invalid_data", "Falta el usuario.")
	}
	if pass == "" {
		return LoginJob{}, herr(http.StatusBadRequest, "invalid_data", "Falta la contraseña.")
	}
	if len(user) > 200 || len(pass) > 200 || len(doc) > 30 {
		return LoginJob{}, herr(http.StatusBadRequest, "invalid_data", "Los datos son demasiado largos.")
	}
	return LoginJob{URL: u.String(), User: user, Pass: pass, Documento: strings.TrimSpace(doc)}, nil
}

// browserCfg: qué navegador usar y dónde guardar su perfil.
type browserCfg struct {
	exe          string
	profile      string
	headless     bool          // solo pruebas
	formTimeout  time.Duration // cuánto esperar el formulario (0 = 30 s)
	startTimeout time.Duration // cuánto esperar a que el navegador abra (0 = 20 s)
}

// ---------- cliente WebSocket mínimo (RFC 6455) ----------
// Solo lo que hace falta para hablar con el navegador en 127.0.0.1: mensajes de texto, ping/pong y cierre.

type wsConn struct {
	c  net.Conn
	br *bufio.Reader
}

func wsDial(ctx context.Context, rawURL string) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	keyRaw := make([]byte, 16)
	_, _ = rand.Read(keyRaw)
	key := base64.StdEncoding.EncodeToString(keyRaw)
	req := "GET " + u.RequestURI() + " HTTP/1.1\r\nHost: " + u.Host + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: " + key + "\r\nSec-WebSocket-Version: 13\r\n\r\n"
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	}
	if _, err := io.WriteString(c, req); err != nil {
		c.Close()
		return nil, err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		c.Close()
		return nil, err
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		c.Close()
		return nil, fmt.Errorf("el navegador rechazó la conexión (%d)", resp.StatusCode)
	}
	return &wsConn{c: c, br: br}, nil
}

func (w *wsConn) Close() error { return w.c.Close() }

func (w *wsConn) writeFrame(opcode byte, payload []byte) error {
	hdr := []byte{0x80 | opcode}
	switch n := len(payload); {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n < 1<<16:
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 0x80|127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	mask := make([]byte, 4)
	_, _ = rand.Read(mask)
	hdr = append(hdr, mask...)
	body := make([]byte, len(payload))
	for i, b := range payload {
		body[i] = b ^ mask[i%4]
	}
	_, err := w.c.Write(append(hdr, body...))
	return err
}

// readMessage devuelve el siguiente mensaje de texto completo (atiende ping y cierre por el camino).
func (w *wsConn) readMessage() ([]byte, error) {
	var msg []byte
	for {
		var h [2]byte
		if _, err := io.ReadFull(w.br, h[:]); err != nil {
			return nil, err
		}
		fin, opcode := h[0]&0x80 != 0, h[0]&0x0f
		n := uint64(h[1] & 0x7f)
		switch n {
		case 126:
			var b [2]byte
			if _, err := io.ReadFull(w.br, b[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(b[:]))
		case 127:
			var b [8]byte
			if _, err := io.ReadFull(w.br, b[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(b[:])
		}
		if n > 32<<20 {
			return nil, errors.New("mensaje demasiado grande")
		}
		var mask [4]byte
		masked := h[1]&0x80 != 0
		if masked {
			if _, err := io.ReadFull(w.br, mask[:]); err != nil {
				return nil, err
			}
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(w.br, payload); err != nil {
			return nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= mask[i%4]
			}
		}
		switch opcode {
		case 0x8:
			return nil, io.EOF
		case 0x9:
			_ = w.writeFrame(0xA, payload)
			continue
		case 0xA:
			continue
		}
		msg = append(msg, payload...)
		if fin {
			return msg, nil
		}
	}
}

// ---------- protocolo de depuración (CDP) ----------

type cdp struct {
	ws *wsConn
	id int
	// perCall acota cada comando (0 = 15 s): una página que no responde no debe agotar todo el tiempo del trabajo.
	perCall time.Duration
}

type cdpError struct{ Message string }

func (e *cdpError) Error() string { return e.Message }

// call manda un comando y espera su respuesta (los eventos que lleguen mientras tanto se descartan).
func (c *cdp) call(ctx context.Context, session, method string, params any) (json.RawMessage, error) {
	c.id++
	req := map[string]any{"id": c.id, "method": method}
	if params != nil {
		req["params"] = params
	}
	if session != "" {
		req["sessionId"] = session
	}
	raw, _ := json.Marshal(req)
	limit := c.perCall
	if limit == 0 {
		limit = 15 * time.Second
	}
	dl := time.Now().Add(limit)
	if d, ok := ctx.Deadline(); ok && d.Before(dl) {
		dl = d
	}
	_ = c.ws.c.SetDeadline(dl)
	if err := c.ws.writeFrame(0x1, raw); err != nil {
		return nil, err
	}
	for {
		msg, err := c.ws.readMessage()
		if err != nil {
			return nil, err
		}
		var r struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *cdpError       `json:"error"`
		}
		if json.Unmarshal(msg, &r) != nil || r.ID != c.id {
			continue
		}
		if r.Error != nil {
			return nil, r.Error
		}
		return r.Result, nil
	}
}

// ---------- el navegador ----------

func devtoolsWS(port int) (string, error) {
	cl := http.Client{Timeout: 2 * time.Second}
	resp, err := cl.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/json/version")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var v struct {
		WS string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil || v.WS == "" {
		return "", errors.New("el navegador no respondió")
	}
	return v.WS, nil
}

func readPortFile(profile string) (int, bool) {
	b, err := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
	if err != nil {
		return 0, false
	}
	p, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0]))
	return p, err == nil && p > 0
}

// ensureBrowser devuelve la dirección de control del navegador de ZContable: la del que ya está abierto con este perfil o,
// si no hay, abre uno. `fresh` indica que se acaba de abrir (queda una pestaña en blanco que se aprovecha).
func ensureBrowser(ctx context.Context, cfg browserCfg) (ws string, fresh bool, err error) {
	if p, ok := readPortFile(cfg.profile); ok {
		if ws, err := devtoolsWS(p); err == nil {
			return ws, false, nil
		}
	}
	if err := os.MkdirAll(cfg.profile, 0o755); err != nil {
		return "", false, err
	}
	_ = os.Remove(filepath.Join(cfg.profile, "DevToolsActivePort")) // de una sesión anterior
	args := []string{"--user-data-dir=" + cfg.profile, "--remote-debugging-port=0", "--no-first-run", "--no-default-browser-check", "--disable-sync"}
	if cfg.headless {
		args = append(args, "--headless=new")
	}
	args = append(args, "about:blank")
	cmd := exec.Command(cfg.exe, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return "", false, err
	}
	_ = cmd.Process.Release()

	wait := cfg.startTimeout
	if wait == 0 {
		wait = 20 * time.Second
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		if p, ok := readPortFile(cfg.profile); ok {
			if ws, err := devtoolsWS(p); err == nil {
				return ws, true, nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return "", false, herr(http.StatusBadGateway, "browser_failed",
		"No se pudo controlar el navegador de ZContable. Si hay una ventana suya abierta, ciérrela e intente de nuevo.")
}

// ---------- el trabajo en la página ----------

func jsString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// probeExpr mira la página sin darle nada: de qué sitio es y si ya tiene un formulario de acceso.
func probeExpr() string {
	return "(()=>{ if(!globalThis.ZCFill){\n" + fillJS + "\n}\n" +
		"const f=ZCFill.findLoginForm(document); return {host:location.hostname,form:!!f}; })()"
}

// noticeExpr muestra un aviso pequeño en una esquina de la página (se quita solo).
func noticeExpr(text, bg string) string {
	return `(()=>{try{const host=document.createElement('div');host.style.cssText='all:initial;position:fixed;z-index:2147483647;top:12px;right:12px;';const root=host.attachShadow({mode:'closed'});const box=document.createElement('div');box.textContent=` + jsString(text) + `;box.style.cssText='font:13px/1.4 system-ui,sans-serif;background:` + bg + `;color:#fff;padding:9px 14px;border-radius:8px;box-shadow:0 4px 14px rgba(0,0,0,.25);max-width:320px;';root.appendChild(box);document.documentElement.appendChild(host);setTimeout(()=>host.remove(),9000);}catch(e){} return true;})()`
}

// fillExpr rellena (y envía, si es seguro) el formulario. Solo se manda cuando la página ya es del sitio esperado.
func fillExpr(j LoginJob) string {
	creds := jsString(map[string]string{"usuario": j.User, "clave": j.Pass, "documento": j.Documento})
	return `(async()=>{
 const f=ZCFill.findLoginForm(document);
 if(!f) return {submitted:false,reason:'no_form'};
 const res=await ZCFill.fillLogin(f,` + creds + `,null);
 try{
  const text=res.reason==='captcha'?'ZContable llenó el usuario y la contraseña. Resuelva el captcha y pulse Ingresar.'
   :res.reason==='extra_fields'?'ZContable llenó el usuario y la contraseña. Complete los demás campos y pulse Ingresar.'
   :res.submitted?'ZContable llenó el usuario y la contraseña y envió el formulario.'
   :'ZContable llenó el usuario y la contraseña. Pulse Ingresar.';
  const host=document.createElement('div');
  host.style.cssText='all:initial;position:fixed;z-index:2147483647;top:12px;right:12px;';
  const root=host.attachShadow({mode:'closed'});
  const box=document.createElement('div');
  box.textContent=text;
  box.style.cssText='font:13px/1.4 system-ui,sans-serif;background:#0f766e;color:#fff;padding:9px 14px;border-radius:8px;box-shadow:0 4px 14px rgba(0,0,0,.25);max-width:320px;';
  root.appendChild(box); document.documentElement.appendChild(host); setTimeout(()=>host.remove(),4500);
 }catch(e){}
 return {submitted:!!res.submitted,reason:res.reason||''};
})()`
}

func sameSite(a, b string) bool {
	norm := func(h string) string { return strings.TrimPrefix(strings.ToLower(h), "www.") }
	return norm(a) == norm(b)
}

// evalValue ejecuta una expresión en la página y devuelve su valor.
func (c *cdp) evalValue(ctx context.Context, session, expr string, await bool, out any) error {
	raw, err := c.call(ctx, session, "Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true, "awaitPromise": await})
	if err != nil {
		return err
	}
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return err
	}
	if r.Exception != nil {
		return errors.New("la página falló: " + r.Exception.Text)
	}
	return json.Unmarshal(r.Result.Value, out)
}

// openLoginInBrowser abre el sitio en el navegador de ZContable y rellena el formulario de acceso.
func openLoginInBrowser(ctx context.Context, cfg browserCfg, job LoginJob) (LoginResult, error) {
	wsURL, fresh, err := ensureBrowser(ctx, cfg)
	if err != nil {
		return LoginResult{}, err
	}
	ws, err := wsDial(ctx, wsURL)
	if err != nil {
		return LoginResult{}, herr(http.StatusBadGateway, "browser_failed", "No se pudo controlar el navegador de ZContable: "+err.Error())
	}
	defer ws.Close()
	c := &cdp{ws: ws}

	// La pestaña: la en blanco con la que se abrió el navegador, o una nueva si ya estaba abierto.
	var targetID string
	if fresh {
		raw, err := c.call(ctx, "", "Target.getTargets", nil)
		if err == nil {
			var t struct {
				TargetInfos []struct{ TargetID, Type string } `json:"targetInfos"`
			}
			if json.Unmarshal(raw, &t) == nil {
				for _, ti := range t.TargetInfos {
					if ti.Type == "page" {
						targetID = ti.TargetID
						break
					}
				}
			}
		}
	}
	if targetID == "" {
		raw, err := c.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"})
		if err != nil {
			return LoginResult{}, err
		}
		var t struct {
			TargetID string `json:"targetId"`
		}
		if err := json.Unmarshal(raw, &t); err != nil || t.TargetID == "" {
			return LoginResult{}, errors.New("el navegador no abrió la pestaña")
		}
		targetID = t.TargetID
	}
	raw, err := c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": targetID, "flatten": true})
	if err != nil {
		return LoginResult{}, err
	}
	var att struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(raw, &att); err != nil || att.SessionID == "" {
		return LoginResult{}, errors.New("no se pudo conectar con la pestaña")
	}
	sess := att.SessionID
	_, _ = c.call(ctx, "", "Target.activateTarget", map[string]any{"targetId": targetID})
	log.Printf("login: navegador listo (nuevo=%v), abriendo %s", fresh, siteHost(job.URL))
	// Un sitio lento tarda en contestar y Page.navigate espera a que empiece a cargar: no es un fallo, se sigue con la espera.
	if _, err := c.call(ctx, sess, "Page.navigate", map[string]any{"url": job.URL}); err != nil && !isTimeout(err) {
		return LoginResult{}, err
	}
	_, _ = c.call(ctx, sess, "Page.bringToFront", nil)

	// Si no se logra entrar, la persona lo ve en la propia ventana (el ERP puede haber dejado de esperar).
	warn := func(text string) {
		wctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		var ok bool
		_ = c.evalValue(wctx, sess, noticeExpr(text, "#b45309"), false, &ok)
	}

	expected := siteHost(job.URL)
	wait := cfg.formTimeout
	if wait == 0 {
		wait = 30 * time.Second
	}
	deadline := time.Now().Add(wait)
	lastHost, lastForm := "", false
	for time.Now().Before(deadline) && ctx.Err() == nil {
		var p struct {
			Host string `json:"host"`
			Form bool   `json:"form"`
		}
		// Mientras la página navega el contexto cambia, o la página tarda en responder: esto falla y se reintenta.
		if err := c.evalValue(ctx, sess, probeExpr(), false, &p); err == nil {
			if p.Host != lastHost || p.Form != lastForm {
				log.Printf("login: la página es de %q, formulario=%v", p.Host, p.Form)
				lastHost, lastForm = p.Host, p.Form
			}
			if p.Form {
				if !sameSite(p.Host, expected) {
					warn("ZContable no escribió la contraseña: el sitio cambió de dominio (" + p.Host + "). Entre a mano.")
					return LoginResult{}, herr(http.StatusConflict, "other_site",
						"El sitio redirigió a otro dominio ("+p.Host+"). Por seguridad no se escribió la contraseña: entre a mano.")
				}
				// Al enviar el formulario la página se va y su respuesta puede no llegar nunca: se espera poco y no es un fallo.
				c.perCall = 6 * time.Second
				var res LoginResult
				err := c.evalValue(ctx, sess, fillExpr(job), true, &res)
				c.perCall = 0
				if err != nil {
					if isTimeout(err) || strings.Contains(err.Error(), "context") || strings.Contains(err.Error(), "navigat") {
						log.Printf("login: formulario enviado (la página cambió)")
						return LoginResult{Submitted: true, Reason: "navigated"}, nil
					}
					return LoginResult{}, err
				}
				if res.Reason == "no_form" {
					time.Sleep(400 * time.Millisecond)
					continue
				}
				log.Printf("login: listo (enviado=%v, motivo=%q)", res.Submitted, res.Reason)
				return res, nil
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
	if ctx.Err() != nil {
		return LoginResult{}, ctx.Err()
	}
	msg := "No se encontró el formulario de acceso en la página"
	if lastHost != "" {
		msg += " (" + lastHost + ")"
	}
	log.Printf("login: %s", msg)
	warn("ZContable no encontró el formulario de acceso. Si ya hay una sesión abierta no hace falta; si no, entre a mano.")
	return LoginResult{}, herr(http.StatusUnprocessableEntity, "no_form", msg+". Si ya había una sesión abierta, no hace falta entrar.")
}

// siteHost es el nombre del sitio de una dirección (para compararlo y para el registro; nunca se registran datos de acceso).
func siteHost(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Hostname()
	}
	return ""
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Version del auxiliar; el ERP la muestra al diagnosticar.
const Version = "1.1.0"

// Largos que admite el formulario de SUNAT (igual que browserSolInput del backend): usuario 8, clave 12.
const (
	solUserMaxLen = 8
	solPassMaxLen = 12
)

// Creds son los datos que el ERP manda para abrir PLAME con la clave SOL de una empresa.
type Creds struct {
	RUC  string
	User string
	Pass string
}

// HelperError es un fallo que se le explica al usuario del ERP (código estable + mensaje en español).
type HelperError struct {
	Code    string
	Message string
	Status  int
}

func (e *HelperError) Error() string { return e.Message }

func herr(status int, code, msg string) *HelperError {
	return &HelperError{Code: code, Message: msg, Status: status}
}

// Automator es lo que hace el trabajo real en la PC (en Windows: abrir PLAME y escribir en su ventana).
type Automator interface {
	PlameInfo() (installed bool, path string)
	OpenPlame(ctx context.Context, c Creds) error
	// BrowserInfo: el navegador (Chrome o Edge) con el que se abren los sitios web ("" si no hay ninguno).
	BrowserInfo() (name, path string)
	// OpenLogin abre un sitio web en el navegador de ZContable y rellena su formulario de acceso.
	OpenLogin(ctx context.Context, j LoginJob) (LoginResult, error)
}

// DefaultOrigins son las páginas del ERP que pueden hablar con el auxiliar (producción, pruebas y desarrollo local).
var DefaultOrigins = []string{
	"https://zcontables.net",
	"https://zcontables.gestionweb.cloud",
	"http://localhost:5174",
	"http://127.0.0.1:5174",
	"http://localhost:5173",
	"http://127.0.0.1:5173",
}

// openTimeout acota todo el proceso (abrir PLAME en frío tarda ~10 s).
const openTimeout = 75 * time.Second

// loginTimeout acota abrir el navegador, cargar el sitio y rellenar el formulario.
const loginTimeout = 70 * time.Second

var reRUC = regexp.MustCompile(`^\d{11}$`)

// NormalizeSol deja el usuario y la clave como los acepta SUNAT: usuario en MAYÚSCULAS y recortado a 8; clave recortada a 12.
func NormalizeSol(user, pass string) (string, string) {
	u := []rune(strings.ToUpper(strings.TrimSpace(user)))
	if len(u) > solUserMaxLen {
		u = u[:solUserMaxLen]
	}
	p := []rune(strings.TrimSpace(pass))
	if len(p) > solPassMaxLen {
		p = p[:solPassMaxLen]
	}
	return string(u), string(p)
}

// rucCheckDigitOK aplica el módulo 11 de SUNAT (pesos 5,4,3,2,7,6,5,4,3,2 sobre los 10 primeros dígitos).
func rucCheckDigitOK(ruc string) bool {
	if len(ruc) != 11 {
		return false
	}
	weights := [10]int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i, w := range weights {
		sum += int(ruc[i]-'0') * w
	}
	check := 11 - sum%11
	if check == 10 {
		check = 0
	} else if check == 11 {
		check = 1
	}
	return int(ruc[10]-'0') == check
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// ValidateCreds normaliza y valida lo recibido; el error ya viene redactado para el usuario.
func ValidateCreds(ruc, user, pass string) (Creds, *HelperError) {
	ruc = strings.TrimSpace(ruc)
	if !reRUC.MatchString(ruc) {
		return Creds{}, herr(http.StatusBadRequest, "invalid_data", "El RUC debe tener 11 dígitos.")
	}
	// PLAME valida el dígito verificador al salir del campo y, si no cuadra, abre un aviso que deja la pantalla bloqueada.
	if !rucCheckDigitOK(ruc) {
		return Creds{}, herr(http.StatusBadRequest, "invalid_ruc", "El RUC de la empresa no es válido (el dígito verificador no cuadra): corríjalo con \"Editar\".")
	}
	if hasControl(user) || hasControl(pass) {
		return Creds{}, herr(http.StatusBadRequest, "invalid_data", "El usuario o la clave SOL tienen caracteres no válidos.")
	}
	u, p := NormalizeSol(user, pass)
	if u == "" {
		return Creds{}, herr(http.StatusBadRequest, "invalid_data", "Falta el usuario SOL.")
	}
	if p == "" {
		return Creds{}, herr(http.StatusBadRequest, "invalid_data", "Falta la clave SOL.")
	}
	return Creds{RUC: ruc, User: u, Pass: p}, nil
}

type server struct {
	auto    Automator
	origins map[string]bool
	busy    sync.Mutex
	// loginSlot: de a una por vez (dos aperturas a la vez pelearían por abrir el mismo navegador), pero las demás esperan su turno.
	loginSlot chan struct{}
}

// NewServer arma el servicio local. `origins` son los sitios web autorizados (se compara el origen exacto).
func NewServer(a Automator, origins []string) http.Handler {
	s := &server{auto: a, origins: map[string]bool{}, loginSlot: make(chan struct{}, 1)}
	for _, o := range origins {
		if o = strings.ToLower(strings.TrimRight(strings.TrimSpace(o), "/")); o != "" {
			s.origins[o] = true
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.health)
	mux.HandleFunc("/v1/plame/open", s.openPlame)
	mux.HandleFunc("/v1/login/open", s.openLogin)
	return s.cors(mux)
}

func (s *server) originAllowed(o string) bool {
	return s.origins[strings.ToLower(strings.TrimRight(strings.TrimSpace(o), "/"))]
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, e *HelperError) {
	writeJSON(w, e.Status, map[string]any{"ok": false, "code": e.Code, "message": e.Message})
}

// cors deja pasar solo a las páginas del ERP: cualquier otra web abierta en el navegador no puede mandarle órdenes al auxiliar
// (ni leer sus respuestas). Las órdenes (POST) exigen además un origen conocido, así una petición sin origen no las ejecuta.
func (s *server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if !s.originAllowed(origin) {
				writeErr(w, herr(http.StatusForbidden, "origin_not_allowed", "Este sitio no está autorizado para usar el auxiliar de ZContable."))
				return
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Vary", "Origin")
			h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			h.Set("Access-Control-Allow-Private-Network", "true")
			h.Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost && origin == "" {
			writeErr(w, herr(http.StatusForbidden, "origin_required", "Petición sin origen."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, herr(http.StatusMethodNotAllowed, "method_not_allowed", "Método no permitido."))
		return
	}
	installed, path := s.auto.PlameInfo()
	browser, _ := s.auto.BrowserInfo()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"name":    "ZContable Helper",
		"version": Version,
		"plame":   map[string]any{"installed": installed, "path": path},
		// login: este auxiliar sabe abrir sitios web (facturador, AFP) y entrar solo; un auxiliar viejo no trae esta clave.
		"login": map[string]any{"supported": true, "browser": browser},
	})
}

func (s *server) openLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, herr(http.StatusMethodNotAllowed, "method_not_allowed", "Método no permitido."))
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		writeErr(w, herr(http.StatusUnsupportedMediaType, "invalid_data", "Se esperaba application/json."))
		return
	}
	var body struct {
		URL       string `json:"url"`
		Usuario   string `json:"usuario"`
		Clave     string `json:"clave"`
		Documento string `json:"documento"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, herr(http.StatusBadRequest, "invalid_data", "No se entendió la petición."))
		return
	}
	job, he := ValidateLogin(body.URL, body.Usuario, body.Clave, body.Documento)
	if he != nil {
		writeErr(w, he)
		return
	}
	waitCtx, cancelWait := context.WithTimeout(r.Context(), loginReplyAfter+loginSlotWait)
	defer cancelWait()
	select {
	case s.loginSlot <- struct{}{}:
	case <-waitCtx.Done():
		writeErr(w, herr(http.StatusConflict, "busy", "Hay otra apertura en curso; intente de nuevo."))
		return
	}
	// El trabajo sigue aunque el ERP deje de esperar: un sitio lento no debe dejar la pantalla del ERP «cargando». Si pasa
	// loginReplyAfter sin terminar, se responde «pending» y la ventana sigue rellenándose sola (y avisa allí si no puede).
	type outcome struct {
		res LoginResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() { <-s.loginSlot }()
		ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
		defer cancel()
		res, err := s.auto.OpenLogin(ctx, job)
		done <- outcome{res, err}
	}()
	select {
	case o := <-done:
		if o.err != nil {
			if he, ok := o.err.(*HelperError); ok {
				writeErr(w, he)
				return
			}
			writeErr(w, herr(http.StatusInternalServerError, "internal", "No se pudo abrir el sitio: "+o.err.Error()))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "submitted": o.res.Submitted, "reason": o.res.Reason})
	case <-time.After(loginReplyAfter):
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "submitted": false, "reason": "pending"})
	case <-r.Context().Done():
	}
}

func (s *server) openPlame(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, herr(http.StatusMethodNotAllowed, "method_not_allowed", "Método no permitido."))
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		writeErr(w, herr(http.StatusUnsupportedMediaType, "invalid_data", "Se esperaba application/json."))
		return
	}
	var body struct {
		RUC     string `json:"ruc"`
		Usuario string `json:"usuario"`
		Clave   string `json:"clave"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, herr(http.StatusBadRequest, "invalid_data", "No se entendió la petición."))
		return
	}
	c, he := ValidateCreds(body.RUC, body.Usuario, body.Clave)
	if he != nil {
		writeErr(w, he)
		return
	}
	// Una sola apertura a la vez: dos clics seguidos pelearían por el mouse y el teclado.
	if !s.busy.TryLock() {
		writeErr(w, herr(http.StatusConflict, "busy", "Ya se está abriendo PLAME; espere a que termine."))
		return
	}
	defer s.busy.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), openTimeout)
	defer cancel()
	if err := s.auto.OpenPlame(ctx, c); err != nil {
		if he, ok := err.(*HelperError); ok {
			writeErr(w, he)
			return
		}
		writeErr(w, herr(http.StatusInternalServerError, "internal", "No se pudo abrir PLAME: "+err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// loginSlotWait: cuánto espera una apertura a que termine la anterior antes de rendirse con «busy».
const loginSlotWait = 20 * time.Second

// loginReplyAfter: pasado este tiempo sin terminar, el ERP recibe «pending» y la ventana sigue sola (variable para las pruebas).
var loginReplyAfter = 12 * time.Second

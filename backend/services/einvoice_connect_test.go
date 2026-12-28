package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"miappfiber/database"
	"miappfiber/models"
)

// fakeConnectFacturador imita el canje del código de enlace y el alta de la empresa (con su 409 de traspaso).
type fakeConnectFacturador struct {
	mu            sync.Mutex
	srv           *httptest.Server
	code          string // código vigente (un solo uso)
	issuedToken   string
	ownedByOther  bool // el RUC ya está con otro sistema
	transferAsked bool
	syncBodies    []map[string]any
}

func newFakeConnectFacturador(t *testing.T) *fakeConnectFacturador {
	f := &fakeConnectFacturador{code: "ABCD-EFGH-JKMN-PQRS", issuedToken: "fct_token-nuevo-del-erp"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/connect/redeem":
			var body struct {
				Code string `json:"code"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if f.code == "" || body.Code != f.code {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"El código no es válido o ya venció. Pida uno nuevo en el panel del facturador."}`))
				return
			}
			f.code = "" // un solo uso
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "slug": "zcontable", "name": "ERP", "token": f.issuedToken})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/fiscal/company-sync":
			if r.URL.Query().Get("token") != f.issuedToken {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":"This action needs a valid token!"}`))
				return
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.syncBodies = append(f.syncBodies, body)
			if f.ownedByOther {
				if v, _ := body["request_transfer"].(bool); v {
					f.transferAsked = true
				}
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": "El RUC ya está registrado con el sistema «tukifac».", "code": "ruc_assigned",
					"ruc": "20610043098", "current_consumer": "tukifac", "transfer_requested": f.transferAsked,
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/fiscal/test-connection":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": "connected", "message": "ok"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func TestEInvoiceConnectWithCodeStoresSealedTokenAndWorks(t *testing.T) {
	f := newFakeConnectFacturador(t)
	// Antes de conectar: sin dirección ni token.
	db, svc := setupEInvoiceDB(t, "", "viejo")
	db.Model(&models.EInvoiceSettings{}).Where("1 = 1").Updates(map[string]any{"facturador_url": "", "token_sealed": ""})
	ss := NewEInvoiceSettingsService()

	// Un código equivocado no cambia nada.
	if _, _, err := ss.Connect(context.Background(), f.srv.URL, "XXXX-XXXX-XXXX-XXXX"); err == nil || !strings.Contains(err.Error(), "no es válido") {
		t.Fatalf("un código falso debía rechazarse con un mensaje claro: %v", err)
	}
	if row, _ := ss.Get(); row.TokenSealed != "" {
		t.Fatal("un canje fallido no debe guardar token")
	}

	row, conn, err := ss.Connect(context.Background(), f.srv.URL+"/", f.code)
	if err != nil {
		t.Fatal(err)
	}
	if conn.Slug != "zcontable" || !row.TokenConfigured || row.FacturadorURL != f.srv.URL {
		t.Fatalf("conexión: %+v %+v", row, conn)
	}
	if row.TokenSealed == f.issuedToken || row.TokenSealed == "" {
		t.Error("el token debe guardarse cifrado")
	}
	raw, _ := json.Marshal(row)
	if strings.Contains(string(raw), f.issuedToken) || strings.Contains(string(raw), row.TokenSealed) {
		t.Fatal("la API no debe exponer el token")
	}
	sec, err := ss.Secrets(row)
	if err != nil || sec.Token != f.issuedToken {
		t.Fatalf("el token guardado debe ser el entregado: %v", err)
	}

	// Con ese token ya puede registrar al emisor (sin copiar nada a mano).
	db.Model(&models.EInvoiceSettings{}).Where("1 = 1").Updates(map[string]any{"send_mode": "pse", "pse_user": "u", "pse_secret_sealed": mustSeal(t, "s")})
	if status, _, err := svc.SyncAndTest(context.Background(), false); err != nil || status != "connected" {
		t.Fatalf("probar conexión tras enlazar: %q %v", status, err)
	}

	// El código ya se usó.
	if _, _, err := ss.Connect(context.Background(), f.srv.URL, "ABCD-EFGH-JKMN-PQRS"); err == nil {
		t.Fatal("un código solo sirve una vez")
	}
}

func TestEInvoiceConnectNeedsURLAndCode(t *testing.T) {
	setupEInvoiceDB(t, "", "viejo")
	ss := NewEInvoiceSettingsService()
	if _, _, err := ss.Connect(context.Background(), "", "ABCD-EFGH-JKMN-PQRS"); err == nil {
		t.Error("sin dirección debía fallar")
	}
	if _, _, err := ss.Connect(context.Background(), "https://f.example.com", "  "); err == nil {
		t.Error("sin código debía fallar")
	}
	if _, _, err := ss.Connect(context.Background(), "http://publico.example.com", "ABCD"); err == nil {
		t.Error("http fuera de localhost debía rechazarse")
	}
}

func TestEInvoiceRucWithAnotherSystemAsksBeforeTransfer(t *testing.T) {
	f := newFakeConnectFacturador(t)
	f.ownedByOther = true
	db, svc := setupEInvoiceDB(t, f.srv.URL, f.issuedToken)
	db.Model(&models.EInvoiceSettings{}).Where("1 = 1").Updates(map[string]any{"send_mode": "pse", "pse_user": "u", "pse_secret_sealed": mustSeal(t, "s")})

	// 1) Primero solo informa: no pide nada por su cuenta.
	status, _, err := svc.SyncAndTest(context.Background(), false)
	var terr *EInvoiceTransferError
	if !errors.As(err, &terr) {
		t.Fatalf("debía devolver el aviso de traspaso: %v", err)
	}
	if terr.CurrentConsumer != "tukifac" || terr.Requested || status != "transfer_required" {
		t.Fatalf("aviso: %+v estado %q", terr, status)
	}
	if f.transferAsked {
		t.Fatal("preguntar no debe pedir el traspaso")
	}
	if _, has := f.syncBodies[0]["request_transfer"]; has {
		t.Fatal("la primera llamada no debe llevar request_transfer")
	}
	var row models.EInvoiceSettings
	db.First(&row)
	if row.LastTestStatus != "transfer_required" {
		t.Errorf("estado guardado: %q", row.LastTestStatus)
	}

	// 2) Si el usuario acepta, se pide el traspaso y queda a la espera del administrador.
	status, msg, err := svc.SyncAndTest(context.Background(), true)
	if !errors.As(err, &terr) || !terr.Requested || status != "transfer_pending" {
		t.Fatalf("pedido: %+v estado %q %v", terr, status, err)
	}
	if !strings.Contains(msg, "administrador del facturador") {
		t.Errorf("el mensaje debe decir quién lo aprueba: %q", msg)
	}
	if v, _ := f.syncBodies[1]["request_transfer"].(bool); !v {
		t.Fatal("la segunda llamada debía llevar request_transfer")
	}

	// 3) Aprobado el traspaso, vuelve a funcionar con solo probar otra vez.
	f.mu.Lock()
	f.ownedByOther = false
	f.mu.Unlock()
	if status, _, err := svc.SyncAndTest(context.Background(), false); err != nil || status != "connected" {
		t.Fatalf("tras la aprobación: %q %v", status, err)
	}
}

func mustSeal(t *testing.T, plain string) string {
	t.Helper()
	s, err := sealSecret(plain)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEInvoiceChangingEnvironmentOrCredentialsRequiresReRegistering(t *testing.T) {
	f := newFakeConnectFacturador(t)
	_, svc := setupEInvoiceDB(t, f.srv.URL, f.issuedToken)
	ss := NewEInvoiceSettingsService()

	if err := svc.EnsureReady(); err != nil {
		t.Fatalf("con el emisor registrado debe poder emitir: %v", err)
	}
	// Pasar a producción sin volver a registrar al emisor dejaría al facturador en beta mientras el ERP dice «producción».
	if _, err := ss.Save(&EInvoiceSettingsInput{Environment: "produccion"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsureReady(); !errors.Is(err, ErrEInvoiceNotSynced) {
		t.Fatalf("tras cambiar de ambiente debía exigir registrar el emisor: %v", err)
	}
	// Registrarlo de nuevo lo habilita.
	db := database.DB
	db.Model(&models.EInvoiceSettings{}).Where("1 = 1").Updates(map[string]any{"send_mode": "pse", "pse_user": "u", "pse_secret_sealed": mustSeal(t, "s")})
	if _, _, err := svc.SyncAndTest(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsureReady(); err != nil {
		t.Fatalf("tras registrar al emisor debe emitir: %v", err)
	}
	// Guardar sin cambiar nada relevante no lo invalida.
	if _, err := ss.Save(&EInvoiceSettingsInput{TradeName: "ZC", PseUser: "u"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsureReady(); err != nil {
		t.Fatalf("un cambio irrelevante no debe pedir registrar de nuevo: %v", err)
	}
	// Cambiar la clave SOL o el certificado sí.
	if _, err := ss.Save(&EInvoiceSettingsInput{SolPass: "otra-clave"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsureReady(); !errors.Is(err, ErrEInvoiceNotSynced) {
		t.Fatalf("una credencial nueva debe exigir registrar de nuevo: %v", err)
	}
}

func TestEInvoiceChangingTheURLDropsTheTokenAndConnectResetsTheSync(t *testing.T) {
	f := newFakeConnectFacturador(t)
	_, _ = setupEInvoiceDB(t, f.srv.URL, f.issuedToken)
	ss := NewEInvoiceSettingsService()

	row, err := ss.Save(&EInvoiceSettingsInput{FacturadorURL: "https://otro.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if row.TokenConfigured {
		t.Error("el token del facturador anterior no debe quedar para la dirección nueva")
	}
	// Una dirección con usuario y clave no se acepta.
	if _, err := ss.Save(&EInvoiceSettingsInput{FacturadorURL: "https://u:p@otro.example.com"}); err == nil {
		t.Error("la dirección con usuario/clave debía rechazarse")
	}
	// Conectar de nuevo limpia el registro del emisor del facturador anterior.
	if _, _, err := ss.Connect(context.Background(), f.srv.URL, f.code); err != nil {
		t.Fatal(err)
	}
	if r, _ := ss.Get(); r.LastSyncAt != nil {
		t.Error("tras conectar a otro facturador hay que registrar al emisor de nuevo")
	}
}

func TestFacturadorClientDoesNotFollowRedirects(t *testing.T) {
	var hits int
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer other.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	c := NewFacturadorClient(redirector.URL, "tok")
	err := c.CompanySync(context.Background(), FacturadorCompanySync{"ruc": "20610043098", "sol_password": "secreta"})
	if err == nil || !strings.Contains(err.Error(), "redirigió") {
		t.Fatalf("debía rechazar la redirección con un mensaje claro: %v", err)
	}
	if _, err := RedeemFacturadorCode(context.Background(), redirector.URL, "ABCD-EFGH-JKMN-PQRS", nil); err == nil {
		t.Fatal("el canje tampoco debe seguir redirecciones")
	}
	if hits != 0 {
		t.Fatalf("el cuerpo con claves llegó a otro servidor (%d veces)", hits)
	}
}

package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"miappfiber/config"
	"miappfiber/database"
	"miappfiber/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// fakeFacturador imita la API fiscal del facturador.
type fakeFacturador struct {
	mu        sync.Mutex
	srv       *httptest.Server
	token     string
	emitCalls int
	lastEmit  map[string]any
	emitCode  int // 0 = 202
	doc       map[string]any
	files     map[string]string
}

func newFakeFacturador(t *testing.T, token string) *fakeFacturador {
	f := &fakeFacturador{token: token, doc: map[string]any{"status": "queued"}, files: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Query().Get("token") != f.token {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"This action needs a valid token!"}`))
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/fiscal/emit":
			f.emitCalls++
			_ = json.NewDecoder(r.Body).Decode(&f.lastEmit)
			if f.emitCode != 0 && f.emitCode != 202 {
				w.WriteHeader(f.emitCode)
				_, _ = w.Write([]byte(`{"error":"falla simulada"}`))
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"document_uuid":"uuid-1","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/fiscal/documents/uuid-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"document": f.doc})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/fiscal/documents/uuid-1/download/"):
			kind := filepath.Base(r.URL.Path)
			if body, ok := f.files[kind]; ok {
				_, _ = w.Write([]byte(body))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeFacturador) set(doc map[string]any) {
	f.mu.Lock()
	f.doc = doc
	f.mu.Unlock()
}

func setupEInvoiceDB(t *testing.T, facturadorURL, token string) (*gorm.DB, *EInvoiceService) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.FirmConfig{}, &models.EInvoiceSettings{}, &models.TukifacFiscalReceipt{},
		&models.FiscalReceiptLine{}, &models.Company{}, &models.FiscalDocumentSeries{}); err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	database.DB = db
	config.AppConfig = &config.Config{StoragePath: t.TempDir(), JWTSecret: "test-secret"}

	sealed, err := sealSecret(token)
	if err != nil {
		t.Fatal(err)
	}
	db.Create(&models.FirmConfig{Name: "Z CONTABLE & ASOCIADOS S.A.C.", RUC: "20610043098", Address: "Calle 1"})
	syncedAt := time.Now()
	db.Create(&models.EInvoiceSettings{
		Enabled: true, FacturadorURL: facturadorURL, TokenSealed: sealed, Environment: "pruebas", LastSyncAt: &syncedAt,
		SendMode: "pse", Provider: "validapse", AutomaticSend: true, Ubigeo: "040101",
	})
	return db, NewEInvoiceService()
}

var seedSeq int

func seedElectronicReceipt(t *testing.T, db *gorm.DB, status string) models.TukifacFiscalReceipt {
	t.Helper()
	rec := testReceipt("03", "B001-00000007", "12345678", 118)
	seedSeq++
	rec.ExternalID = fmt.Sprintf("ext-%d", seedSeq)
	rec.CompanyID = 1
	rec.EInvoiceStatus = status
	if err := db.Create(rec).Error; err != nil {
		t.Fatal(err)
	}
	ln := lineFor(118)
	ln.FiscalReceiptID = rec.ID
	db.Create(&ln)
	return *rec
}

func reload(t *testing.T, db *gorm.DB, id uint) models.TukifacFiscalReceipt {
	t.Helper()
	var r models.TukifacFiscalReceipt
	if err := db.First(&r, id).Error; err != nil {
		t.Fatal(err)
	}
	return r
}

func TestEInvoiceHashFreezesAtSigningAndPDFNeverWaitsForSunat(t *testing.T) {
	f := newFakeFacturador(t, "tok-123")
	db, svc := setupEInvoiceDB(t, f.srv.URL, "tok-123")
	rec := seedElectronicReceipt(t, db, EInvoiceStatusPending)
	ctx := context.Background()

	if err := svc.Submit(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	if f.emitCalls != 1 {
		t.Fatalf("emit calls = %d", f.emitCalls)
	}
	if f.lastEmit["idempotency_key"] != "erp-receipt-1" || f.lastEmit["ruc"] != "20610043098" {
		t.Errorf("emit: %v", f.lastEmit)
	}
	doc := f.lastEmit["document"].(map[string]any)
	if doc["serie"] != "B001" || doc["correlativo"] != "7" {
		t.Errorf("documento enviado: %v %v", doc["serie"], doc["correlativo"])
	}
	// Reenviar no duplica.
	if err := svc.Submit(ctx, rec.ID); err != nil || f.emitCalls != 1 {
		t.Fatalf("submit repetido: %v calls=%d", err, f.emitCalls)
	}

	// 1) El facturador aún no firmó: sin hash, no hay PDF todavía.
	f.set(map[string]any{"status": "sending", "hash": nil})
	if err := svc.Refresh(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	got := reload(t, db, rec.ID)
	if got.SunatHash != "" || got.QRData != "" || got.EInvoiceStatus != EInvoiceStatusPending {
		t.Fatalf("aún sin firma: %+v", got)
	}

	// 2) SUNAT CAÍDO: el facturador firmó (hash) pero no pudo enviar. El PDF ya debe poder imprimirse.
	f.set(map[string]any{"status": "retrying", "hash": "HASH-FIRMA=", "sunat_message": "SUNAT no responde"})
	if err := svc.Refresh(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	got = reload(t, db, rec.ID)
	wantQR := "20610043098|03|B001|7|18.00|118.00|2026-12-22|1|12345678|HASH-FIRMA="
	if got.SunatHash != "HASH-FIRMA=" || got.QRData != wantQR || got.EInvoiceStatus != EInvoiceStatusSigned {
		t.Fatalf("firmado con SUNAT caído: hash=%q qr=%q status=%q", got.SunatHash, got.QRData, got.EInvoiceStatus)
	}
	if got.EInvoiceNextAttemptAt == nil || got.EInvoiceNextAttemptAt.Before(time.Now().Add(30*time.Second)) {
		t.Errorf("con SUNAT sin veredicto no debe consultarse a cada rato: %v", got.EInvoiceNextAttemptAt)
	}

	// 3) SUNAT responde: acepta. El hash y el QR NO cambian aunque el facturador devolviera otra cosa.
	f.files["signed_xml"] = "<xml/>"
	f.files["cdr"] = "PK-cdr"
	f.set(map[string]any{"status": "accepted", "hash": "OTRO-HASH=", "sunat_code": "0", "sunat_message": "La Boleta numero B001-7, ha sido aceptada", "has_cdr": true})
	if err := svc.Refresh(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	got = reload(t, db, rec.ID)
	if got.EInvoiceStatus != EInvoiceStatusAccepted || got.SunatHash != "HASH-FIRMA=" || got.QRData != wantQR {
		t.Fatalf("aceptado: %+v", got)
	}
	if got.SunatAcceptedAt == nil || got.SunatCode != "0" {
		t.Errorf("faltan datos de aceptación: %+v", got)
	}
	for _, rel := range []string{got.XmlSignedPath, got.CdrPath} {
		if rel == "" {
			t.Fatal("no se guardó XML/CDR")
		}
		if _, err := os.Stat(filepath.Join(config.AppConfig.StoragePath, rel)); err != nil {
			t.Errorf("archivo %s: %v", rel, err)
		}
	}
}

func TestEInvoiceRejectedByKeepsHashAndIsFinal(t *testing.T) {
	f := newFakeFacturador(t, "tok")
	db, svc := setupEInvoiceDB(t, f.srv.URL, "tok")
	rec := seedElectronicReceipt(t, db, EInvoiceStatusPending)
	ctx := context.Background()
	_ = svc.Submit(ctx, rec.ID)
	f.set(map[string]any{"status": "rejected", "hash": "H=", "sunat_code": "2800", "sunat_message": "Rechazado"})
	if err := svc.Refresh(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	got := reload(t, db, rec.ID)
	if got.EInvoiceStatus != EInvoiceStatusRejected || got.SunatCode != "2800" || got.SunatHash != "H=" || got.EInvoiceNextAttemptAt != nil {
		t.Fatalf("rechazado: %+v", got)
	}
}

func TestEInvoiceSubmitFailures(t *testing.T) {
	f := newFakeFacturador(t, "tok")
	db, svc := setupEInvoiceDB(t, f.srv.URL, "tok")
	ctx := context.Background()

	// Falla del servicio (5xx): se reintenta con espera.
	rec := seedElectronicReceipt(t, db, EInvoiceStatusPending)
	f.emitCode = 503
	if err := svc.Submit(ctx, rec.ID); err == nil {
		t.Fatal("debía devolver el error")
	}
	got := reload(t, db, rec.ID)
	if got.EInvoiceStatus != EInvoiceStatusPending || got.EInvoiceAttempts != 1 || got.EInvoiceNextAttemptAt == nil || got.FacturadorUUID != "" {
		t.Fatalf("5xx debe quedar para reintento: %+v", got)
	}

	// Datos rechazados (4xx): no se reintenta solo; queda en error con el motivo.
	f.emitCode = 400
	got.EInvoiceNextAttemptAt = nil
	db.Save(&got)
	_ = svc.Submit(ctx, rec.ID)
	got = reload(t, db, rec.ID)
	if got.EInvoiceStatus != EInvoiceStatusError || !strings.Contains(got.EInvoiceLastError, "falla simulada") {
		t.Fatalf("4xx debe quedar en error: %+v", got)
	}

	// Un comprobante interno (nota de venta) nunca se envía.
	nv := seedElectronicReceipt(t, db, EInvoiceStatusNone)
	calls := f.emitCalls
	if err := svc.Submit(ctx, nv.ID); err != nil || f.emitCalls != calls {
		t.Fatalf("la nota de venta no se envía: err=%v", err)
	}
}

func TestEInvoiceErrorsNeverLeakTheToken(t *testing.T) {
	const secret = "token-super-secreto-123"
	f := newFakeFacturador(t, secret)
	db, svc := setupEInvoiceDB(t, f.srv.URL, secret)
	rec := seedElectronicReceipt(t, db, EInvoiceStatusPending)

	// Servidor caído: el error de red incluye la URL con el token si no se limpia.
	f.srv.Close()
	err := svc.Submit(context.Background(), rec.ID)
	if err == nil {
		t.Fatal("debía fallar")
	}
	got := reload(t, db, rec.ID)
	if strings.Contains(err.Error(), secret) || strings.Contains(got.EInvoiceLastError, secret) {
		t.Fatalf("el token se filtró: %v / %s", err, got.EInvoiceLastError)
	}
}

func TestEInvoiceWrongTokenGivesClearMessage(t *testing.T) {
	f := newFakeFacturador(t, "correcto")
	db, svc := setupEInvoiceDB(t, f.srv.URL, "incorrecto")
	rec := seedElectronicReceipt(t, db, EInvoiceStatusPending)
	err := svc.Submit(context.Background(), rec.ID)
	if err == nil || !strings.Contains(err.Error(), "token") || strings.Contains(err.Error(), "incorrecto") {
		t.Fatalf("mensaje de token: %v", err)
	}
	if got := reload(t, db, rec.ID); got.EInvoiceStatus != EInvoiceStatusError {
		t.Errorf("un token inválido no se arregla reintentando: %s", got.EInvoiceStatus)
	}
}

func TestEInvoiceSettingsSecretsAreSealedAndNeverReturned(t *testing.T) {
	_, _ = setupEInvoiceDB(t, "https://f.example.com", "tok")
	ss := NewEInvoiceSettingsService()
	yes := true
	row, err := ss.Save(&EInvoiceSettingsInput{
		FacturadorURL: "https://facturador.example.com/", Token: "nuevo-token", Provider: "validapse", PseUser: "u1",
		PseSecret: "clave-pse", Ubigeo: "040101", Enabled: &yes,
	})
	if err != nil {
		t.Fatal(err)
	}
	if row.FacturadorURL != "https://facturador.example.com" || !row.TokenConfigured || !row.PseSecretConfigured {
		t.Errorf("guardado: %+v", row)
	}
	raw, _ := json.Marshal(row)
	for _, leak := range []string{"nuevo-token", "clave-pse", row.TokenSealed} {
		if leak != "" && strings.Contains(string(raw), leak) {
			t.Fatalf("la API expone un secreto: %s", leak)
		}
	}
	if row.TokenSealed == "nuevo-token" || row.TokenSealed == "" {
		t.Error("el token debe guardarse cifrado")
	}
	sec, err := ss.Secrets(row)
	if err != nil || sec.Token != "nuevo-token" || sec.PseSecret != "clave-pse" {
		t.Fatalf("descifrado: %+v %v", sec, err)
	}
	// Vacío = conservar.
	row, err = ss.Save(&EInvoiceSettingsInput{TradeName: "ZC"})
	if err != nil || !row.TokenConfigured {
		t.Fatalf("conservar secretos: %v %+v", err, row)
	}
	// Validaciones.
	if _, err := ss.Save(&EInvoiceSettingsInput{FacturadorURL: "http://publico.example.com"}); err == nil {
		t.Error("http fuera de localhost debía rechazarse")
	}
	if _, err := ss.Save(&EInvoiceSettingsInput{Ubigeo: "12"}); err == nil {
		t.Error("ubigeo inválido debía rechazarse")
	}
}

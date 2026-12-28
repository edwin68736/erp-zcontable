package clientapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"miappfiber/clientapi"
	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"
	"miappfiber/clientapi/store"
	"miappfiber/models"

	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v3"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const testSecret = "secreto-del-cliente-de-prueba-con-mas-de-32-caracteres"

// env entorno de prueba: base SQLite en memoria con las tablas del ERP que el cliente lee y las client_*, la app Fiber con
// el módulo montado y un reloj que la prueba puede mover.
type env struct {
	t    *testing.T
	db   *gorm.DB
	app  *fiber.App
	deps *kernel.Deps
	now  atomic.Value // time.Time
}

func (e *env) clock() time.Time   { return e.now.Load().(time.Time) }
func (e *env) setNow(t time.Time) { e.now.Store(t) }

func newEnv(t *testing.T, mutate ...func(*kernel.Config)) *env {
	t.Helper()
	kernel.BcryptCost = bcrypt.MinCost
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(
		&models.Company{}, &models.User{}, &models.Document{}, &models.DocumentItem{}, &models.Payment{}, &models.PaymentAllocation{},
		&models.FirmConfig{}, &models.TaxSettlement{}, &models.TaxSettlementLine{}, &models.SupervisorMonthlyControl{},
		&models.SupervisorDeclaration{}, &models.SupervisorPdt621Record{}, &models.SupervisorPdt601Planilla{},
		&models.SunatOfficialDueDateRow{}, &models.ExchangeRate{},
	); err != nil {
		t.Fatalf("migrate erp: %v", err)
	}
	if err := db.AutoMigrate(store.Models()...); err != nil {
		t.Fatalf("migrate store: %v", err)
	}
	if err := store.EnsureDefaults(db); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, db: db}
	e.setNow(time.Date(2026, 12, 27, 10, 0, 0, 0, rules.LimaLocation()))
	cfg := kernel.DefaultConfig(testSecret)
	cfg.PrivatePath = t.TempDir() // archivos privados (PDF guardados, fotos, QR)
	cfg.StoragePath = t.TempDir() // carpeta pública del ERP: de aquí salen el logo y los QR de firm_config
	for _, m := range mutate {
		m(&cfg)
	}
	e.deps = kernel.NewDeps(db, cfg, e.clock)
	e.app = fiber.New()
	clientapi.Mount(e.app, e.deps)
	return e
}

func (e *env) do(method, path string, body any, token, company string) (int, map[string]any) {
	e.t.Helper()
	hdr := map[string]string{}
	if token != "" {
		hdr["Authorization"] = "Bearer " + token
	}
	if company != "" {
		hdr["X-Company-Id"] = company
	}
	return e.doWith(method, path, body, hdr)
}

func (e *env) doWith(method, path string, body any, headers map[string]string) (int, map[string]any) {
	e.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.app.Test(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{"_raw": string(raw)}
	}
	return resp.StatusCode, out
}

// raw devuelve el cuerpo textual (para comprobar que no se filtran campos internos).
func (e *env) raw(method, path, token, company string) (int, string) {
	e.t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if company != "" {
		req.Header.Set("X-Company-Id", company)
	}
	resp, err := e.app.Test(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func str(m map[string]any, keys ...string) string {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = mm[k]
	}
	if cur == nil {
		return ""
	}
	return fmt.Sprint(cur)
}

// ---------- datos ----------

func (e *env) company(ruc, name string) models.Company {
	e.t.Helper()
	c := models.Company{RUC: ruc, BusinessName: name, ClientType: "estudio", Status: "activo", InternalCode: ruc[len(ruc)-4:]}
	if err := e.db.Create(&c).Error; err != nil {
		e.t.Fatal(err)
	}
	return c
}

// account crea una cuenta lista para usar (sin cambio de clave pendiente) y la vincula a las empresas.
func (e *env) account(username, password string, companies ...models.Company) store.ClientAccount {
	e.t.Helper()
	h, _ := kernel.HashPassword(password)
	now := e.clock()
	a := store.ClientAccount{Username: username, Name: "Persona " + username, PasswordHash: h, Active: true,
		TermsAcceptedAt: &now, PrivacyAcceptedAt: &now}
	if err := e.db.Create(&a).Error; err != nil {
		e.t.Fatal(err)
	}
	for _, c := range companies {
		if err := e.db.Create(&store.ClientAccountCompany{ClientAccountID: a.ID, CompanyID: c.ID, Active: true, CreatedAt: now}).Error; err != nil {
			e.t.Fatal(err)
		}
	}
	return a
}

// login inicia sesión y devuelve (access, refresh).
func (e *env) login(username, password string) (string, string) {
	e.t.Helper()
	code, out := e.do("POST", "/api/client/v1/auth/login", map[string]any{"username": username, "password": password,
		"device": map[string]any{"uid": "dev-" + username, "platform": "android", "label": "Pixel de prueba"}}, "", "")
	if code != 200 {
		e.t.Fatalf("login %s: %d %v", username, code, out)
	}
	return str(out, "data", "access_token"), str(out, "data", "refresh_token")
}

func ymd(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 12, 0, 0, 0, rules.LimaLocation())
}

func (e *env) charge(c models.Company, number, status string, total, balance float64, settlementID *uint, issue time.Time) models.Document {
	e.t.Helper()
	d := models.Document{CompanyID: c.ID, TaxSettlementID: settlementID, Type: "LI", Number: number, IssueDate: issue, TotalAmount: total,
		BalanceAmount: balance, Status: status, Source: "liquidacion", Description: "Asesoría contable " + number,
		ExternalID: "EXT-" + number, WriteoffReason: "MOTIVO INTERNO"}
	if err := e.db.Create(&d).Error; err != nil {
		e.t.Fatal(err)
	}
	return d
}

func (e *env) payment(c models.Company, doc models.Document, amount float64, date time.Time) models.Payment {
	e.t.Helper()
	p := models.Payment{CompanyID: c.ID, Type: "applied", Date: date, Amount: amount, Method: "yape", Reference: "004512",
		Notes: "NOTA DE PAGO INTERNA", VoidReason: ""}
	if err := e.db.Create(&p).Error; err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.Create(&models.PaymentAllocation{PaymentID: p.ID, DocumentID: doc.ID, Amount: amount}).Error; err != nil {
		e.t.Fatal(err)
	}
	return p
}

const pdt621Sample = `{"version":1,"pdt621":{"enabled":true,"ventas_netas":{"base":9400,"impuesto":1692,"total":11092},
"compras_18":{"base":6000},"impuesto_a_pagar":612,"renta_impuesto_a_pagar":94},"grand_total_impuesto_a_pagar":706}`

func (e *env) settlement(c models.Company, number, status string, period string, honorarios float64, pdt string) models.TaxSettlement {
	e.t.Helper()
	s := models.TaxSettlement{CompanyID: c.ID, Number: number, IssueDate: ymd(2026, 12, 26), LiquidationPeriod: period,
		PeriodLabel: period, Status: status, PaymentDocumentType: "rh", TotalHonorarios: honorarios, Pdt621JSON: pdt,
		Notes: "NOTA INTERNA DE LIQUIDACION"}
	if err := e.db.Create(&s).Error; err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) line(s models.TaxSettlement, lineType, concept, period string, amount float64, docID *uint, snapshot float64) {
	e.t.Helper()
	l := models.TaxSettlementLine{TaxSettlementID: s.ID, LineType: lineType, Concept: concept, PeriodYM: period, Amount: amount,
		DocumentID: docID, DocumentBalanceSnapshot: snapshot}
	if err := e.db.Create(&l).Error; err != nil {
		e.t.Fatal(err)
	}
}

func cid(c models.Company) string { return fmt.Sprint(c.ID) }

var _ = http.MethodGet

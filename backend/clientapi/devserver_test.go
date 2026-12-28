//go:build devserver

package clientapi_test

// Servidor de DESARROLLO de la API de la app de clientes, solo para las pruebas de integración de la app Android
// (D:\goprojects\app-zcontable\scripts\prueba-integral.ps1). NO forma parte del binario de producción: es un archivo de
// prueba con la etiqueta «devserver», así que ni `go build ./...` ni `go test ./...` lo incluyen.
//
// Levanta el módulo clientapi REAL (rutas, guardias, JWT, límite de intentos, archivos privados) con Fiber escuchando en
// 127.0.0.1:<puerto libre>, SQLite en memoria y datos 100 % ficticios. No lee .env, no toca MySQL ni ningún servidor.
//
//	go test -tags devserver -c -o clientapi-dev.exe ./clientapi
//	ZC_DEV_OUT=<archivo.json> ZC_DEV_STOP=<centinela> clientapi-dev.exe -test.run '^TestDevServer$' -test.timeout 60m
//
// Escribe en ZC_DEV_OUT (JSON, de forma atómica) el puerto, las credenciales de prueba y los ids sembrados, y queda corriendo
// hasta que exista el archivo ZC_DEV_STOP. Sin ZC_DEV_OUT la prueba se salta.
//
// Para poder probar vencimiento de tokens, límite de intentos y bloqueo sin esperar, el servidor ofrece (solo aquí) unas rutas
// /__dev/* en loopback: mover el reloj, reiniciar los contadores de intentos y crear cuentas de prueba al vuelo.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"miappfiber/clientapi/rules"
	"miappfiber/clientapi/store"
	"miappfiber/models"

	"github.com/gofiber/fiber/v3"
)

// Contraseñas de prueba (ficticias, solo de este servidor de desarrollo).
const (
	devPassMaria    = "Prueba-Maria-2026x"
	devPassTemp     = "Temporal-ZC-48a7q9"
	devPassOtra     = "Prueba-Otra-2026y"
	devPassPaginado = "Prueba-Pagina-2026z"
)

type devAccount struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type devCompany struct {
	ID   uint   `json:"id"`
	RUC  string `json:"ruc"`
	Name string `json:"name"`
}

func TestDevServer(t *testing.T) {
	out := os.Getenv("ZC_DEV_OUT")
	if out == "" {
		t.Skip("ZC_DEV_OUT no definido: servidor de desarrollo desactivado")
	}
	stop := os.Getenv("ZC_DEV_STOP")

	e := newEnv(t)
	// El reloj del servidor = reloj real + un desplazamiento que las pruebas de la app pueden mover (/__dev/clock).
	var offsetNanos atomic.Int64
	tick := func() { e.setNow(time.Now().In(rules.LimaLocation()).Add(time.Duration(offsetNanos.Load()))) }
	tick()
	quit := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tk := time.NewTicker(100 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-tk.C:
				tick()
			case <-quit:
				return
			}
		}
	}()

	info := seedDevWorld(t, e)

	// Rutas /__dev/* (solo de este servidor).
	g := e.app.Group("/__dev")
	g.Post("/clock", func(c fiber.Ctx) error {
		var b struct {
			AdvanceSeconds int64 `json:"advance_seconds"`
		}
		_ = json.Unmarshal(c.Body(), &b)
		offsetNanos.Add(b.AdvanceSeconds * int64(time.Second))
		tick()
		return c.JSON(fiber.Map{"now": e.clock().Format(time.RFC3339), "offset_seconds": offsetNanos.Load() / int64(time.Second)})
	})
	g.Post("/reset-limits", func(c fiber.Ctx) error {
		var b struct {
			Usernames []string `json:"usernames"`
		}
		_ = json.Unmarshal(c.Body(), &b)
		e.deps.Guards.Limiter.Reset("ip:127.0.0.1")
		for _, u := range b.Usernames {
			e.deps.Guards.Limiter.Reset("user:" + u)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
	g.Post("/accounts", func(c fiber.Ctx) error {
		var b struct {
			Username           string   `json:"username"`
			Password           string   `json:"password"`
			MustChangePassword bool     `json:"must_change_password"`
			TermsAccepted      *bool    `json:"terms_accepted"`
			Companies          []string `json:"companies"`
		}
		if err := json.Unmarshal(c.Body(), &b); err != nil || b.Username == "" || b.Password == "" {
			return c.Status(400).JSON(fiber.Map{"error": "username y password son obligatorios"})
		}
		var cos []models.Company
		for _, k := range b.Companies {
			cos = append(cos, models.Company{ID: info.Companies[k].ID})
		}
		acc := e.account(b.Username, b.Password, cos...)
		upd := map[string]any{}
		if b.MustChangePassword {
			exp := e.clock().Add(72 * time.Hour)
			upd["must_change_password"] = true
			upd["temp_password_expires_at"] = exp
		}
		if b.TermsAccepted != nil && !*b.TermsAccepted {
			upd["terms_accepted_at"] = nil
			upd["privacy_accepted_at"] = nil
		}
		if len(upd) > 0 {
			e.db.Model(&store.ClientAccount{}).Where("id = ?", acc.ID).Updates(upd)
		}
		return c.JSON(fiber.Map{"id": acc.ID})
	})
	g.Get("/account/:username", func(c fiber.Ctx) error {
		var acc store.ClientAccount
		if res := e.db.Where("username = ?", c.Params("username")).Limit(1).Find(&acc); res.RowsAffected == 0 {
			return c.Status(404).JSON(fiber.Map{"error": "no existe"})
		}
		var open, total int64
		e.db.Model(&store.ClientSession{}).Where("client_account_id = ?", acc.ID).Count(&total)
		e.db.Model(&store.ClientSession{}).Where("client_account_id = ? AND revoked_at IS NULL", acc.ID).Count(&open)
		var devices int64
		e.db.Model(&store.ClientDevice{}).Where("client_account_id = ?", acc.ID).Count(&devices)
		return c.JSON(fiber.Map{"failed_attempts": acc.FailedAttempts, "locked": acc.LockedUntil != nil && acc.LockedUntil.After(e.clock()),
			"must_change_password": acc.MustChangePassword, "terms_accepted": acc.TermsAcceptedAt != nil,
			"open_sessions": open, "total_sessions": total, "devices": devices})
	})

	// Fiber real en 127.0.0.1:<puerto libre>.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("no pude abrir un puerto: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	info.Port = port
	info.PID = os.Getpid()
	info.BaseURL = fmt.Sprintf("http://127.0.0.1:%d/", port)
	served := make(chan error, 1)
	go func() { served <- e.app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()

	// Información para las pruebas de la app (escritura atómica: el script espera a que el archivo exista).
	raw, _ := json.MarshalIndent(info, "", "  ")
	tmp := out + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		t.Fatalf("no pude escribir %s: %v", tmp, err)
	}
	if err := os.Rename(tmp, out); err != nil {
		t.Fatalf("no pude publicar %s: %v", out, err)
	}
	t.Logf("servidor de desarrollo en %s (pid %d); para detenerlo cree %q", info.BaseURL, info.PID, stop)

	// Queda corriendo hasta que aparezca el archivo centinela (o el listener falle).
	for {
		select {
		case err := <-served:
			t.Logf("el servidor terminó: %v", err)
			close(quit)
			wg.Wait()
			return
		case <-time.After(250 * time.Millisecond):
			if stop != "" {
				if _, err := os.Stat(stop); err == nil {
					_ = e.app.Shutdown()
					close(quit)
					wg.Wait()
					_ = os.Remove(out)
					return
				}
			}
		}
	}
}

type devInfo struct {
	BaseURL        string                `json:"base_url"`
	Port           int                   `json:"port"`
	PID            int                   `json:"pid"`
	Companies      map[string]devCompany `json:"companies"`
	Accounts       map[string]devAccount `json:"accounts"`
	Settlements    map[string]uint       `json:"settlements"`
	PaymentAccount map[string]uint       `json:"payment_accounts"`
	Notifications  map[string][]uint     `json:"notifications"`
	Month          string                `json:"month"`
	PrevMonth      string                `json:"prev_month"`
}

// seedDevWorld siembra el escenario ficticio descrito en el encargo de integración.
func seedDevWorld(t *testing.T, e *env) *devInfo {
	t.Helper()
	now := e.clock()
	y, m := now.Year(), now.Month()
	cur := time.Date(y, m, 1, 12, 0, 0, 0, rules.LimaLocation())
	prev := cur.AddDate(0, -1, 0)
	curYM, prevYM := cur.Format("2006-01"), prev.Format("2006-01")
	day := func(d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, rules.LimaLocation()) }
	prevDay := func(d int) time.Time { return time.Date(prev.Year(), prev.Month(), d, 12, 0, 0, 0, rules.LimaLocation()) }

	info := &devInfo{Companies: map[string]devCompany{}, Accounts: map[string]devAccount{}, Settlements: map[string]uint{},
		PaymentAccount: map[string]uint{}, Notifications: map[string][]uint{}, Month: curYM, PrevMonth: prevYM}
	reg := func(key string, c models.Company) { info.Companies[key] = devCompany{ID: c.ID, RUC: c.RUC, Name: c.BusinessName} }

	// Empresas (todas ficticias). Dígito final del RUC de A = 7 (cronograma SUNAT).
	a := e.company("20555000017", "Inversiones Ficticias Andinas SAC")
	b := e.company("20555000028", "Comercial Ficticia del Sur EIRL")
	cc := e.company("20555000039", "Servicios Ficticios Paginados SAC")
	other := e.company("20555000040", "Otra Empresa Ficticia SA")
	reg("A", a)
	reg("B", b)
	reg("C", cc)
	reg("OTHER", other)

	// Cuentas de cliente. Maria: A y B, clave normal. Temporal: A, clave temporal, sin aceptar términos.
	e.account("maria.prueba", devPassMaria, a, b)
	info.Accounts["maria"] = devAccount{"maria.prueba", devPassMaria}
	tmp := e.account("temporal.prueba", devPassTemp, a)
	exp := now.Add(72 * time.Hour)
	e.db.Model(&store.ClientAccount{}).Where("id = ?", tmp.ID).Updates(map[string]any{"must_change_password": true,
		"temp_password_expires_at": exp, "terms_accepted_at": nil, "privacy_accepted_at": nil})
	info.Accounts["temporal"] = devAccount{"temporal.prueba", devPassTemp}
	e.account("otra.prueba", devPassOtra, other)
	info.Accounts["otra"] = devAccount{"otra.prueba", devPassOtra}
	e.account("paginado.prueba", devPassPaginado, cc)
	info.Accounts["paginado"] = devAccount{"paginado.prueba", devPassPaginado}

	// ---- Empresa A: liquidación emitida con cargos y pagos parciales; cerrada (pagada); borrador y anulada ocultos ----
	setl := e.settlement(a, "LIQ-A-"+curYM, "emitida", curYM, 790, pdt621Sample)
	d1 := e.charge(a, "DEU-A-1", "pendiente", 590, 590, &setl.ID, day(1))
	d2 := e.charge(a, "DEU-A-2", "parcial", 200, 50, &setl.ID, day(2))
	e.payment(a, d2, 150, day(3))
	e.line(setl, "document_ref", "Asesoría contable", curYM, 530, &d1.ID, 0)
	e.line(setl, "adjustment", "Trámite vigencia de poder", curYM, 60, nil, 0)
	e.line(setl, "document_ref", "Asesoría tributaria", curYM, 200, &d2.ID, 0)
	e.line(setl, "tax_manual", "IMPUESTO COBRABLE QUE NO DEBE VERSE", curYM, 706, nil, 0)
	closed := e.settlement(a, "LIQ-A-"+prevYM, "cerrada", prevYM, 300, "")
	dPrev := e.charge(a, "DEU-A-0", "pagado", 300, 0, &closed.ID, prevDay(2))
	e.payment(a, dPrev, 300, prevDay(12))
	e.line(closed, "document_ref", "Asesoría contable", prevYM, 300, &dPrev.ID, 0)
	draft := e.settlement(a, "LIQ-A-BORRADOR", "borrador", curYM, 999, pdt621Sample)
	voided := e.settlement(a, "LIQ-A-ANULADA", "anulada", prevYM, 888, "")
	info.Settlements["A_emitida"], info.Settlements["A_cerrada"] = setl.ID, closed.ID
	info.Settlements["A_borrador"], info.Settlements["A_anulada"] = draft.ID, voided.ID

	// ---- Empresa B: liquidación emitida cobrada con factura ----
	setB := e.settlement(b, "LIQ-B-"+curYM, "emitida", curYM, 321, "")
	e.db.Model(&models.TaxSettlement{}).Where("id = ?", setB.ID).Update("payment_document_type", "factura")
	dB := e.charge(b, "DEU-B-1", "pendiente", 321, 321, &setB.ID, day(2))
	e.line(setB, "document_ref", "Asesoría contable", curYM, 321, &dB.ID, 0)
	info.Settlements["B_emitida"] = setB.ID

	// ---- Empresa OTRA (aislamiento): su liquidación no debe verse desde A ni B ----
	setO := e.settlement(other, "LIQ-OTRA-"+curYM, "emitida", curYM, 111, pdt621Sample)
	dO := e.charge(other, "DEU-OTRA-1", "pendiente", 111, 111, &setO.ID, day(2))
	e.line(setO, "document_ref", "Asesoría contable", curYM, 111, &dO.ID, 0)
	info.Settlements["OTHER_emitida"] = setO.ID

	// ---- Empresa C: muchos movimientos y avisos (paginación de 50 en 50) ----
	for i := 0; i < 55; i++ {
		e.charge(cc, fmt.Sprintf("DEU-C-%03d", i), "pendiente", 10, 10, nil, day(1+i%25))
	}
	base := now.Add(-2 * time.Hour)
	for i := 0; i < 55; i++ {
		n := store.ClientNotification{CompanyID: cc.ID, Kind: store.NotifComunicado, Title: fmt.Sprintf("Comunicado %03d", i),
			CreatedAt: base.Add(time.Duration(i) * time.Minute)}
		e.db.Create(&n)
		info.Notifications["C"] = append(info.Notifications["C"], n.ID)
	}

	// ---- Estudio, ajustes, tipo de cambio, cuentas de pago (RH y Factura) con QR ----
	e.db.Create(&models.FirmConfig{Name: "Estudio Contable Ficticio", RUC: "20123456780", Address: "Av. Ficticia 123, Arequipa", Phone: "054-000000",
		Email: "contacto@estudio-ficticio.pe", TukifacAPIToken: "TOKEN-SECRETO-FICTICIO", ApiPeruToken: "TOKEN-APIPERU-FICTICIO",
		StatementBankInfo: "Texto libre RH (no debe verse si hay cuentas)", StatementPaymentObservations: "Envíe la constancia de pago por WhatsApp.",
		StatementPaymentQrCaption: "Yape / Plin RH"})
	e.db.Model(&store.ClientAppSettings{}).Where("1 = 1").Updates(map[string]any{"whatsapp_number": "+51 900 111 222",
		"office_hours_text": "Lun–vie 9:00–18:00 · Sáb 9:00–13:00"})
	e.db.Model(&models.Company{}).Where("id = ?", a.ID).Updates(map[string]any{"tax_regime": "mype", "igv_rate": "18"})
	e.db.Create(&models.ExchangeRate{Currency: "USD", Date: now.AddDate(0, 0, -1).Format("2006-01-02"), Buy: 3.74, Sell: 3.77})

	rh := store.ClientPaymentAccount{DocumentType: "rh", Bank: "BCP", Holder: "Estudio Contable Ficticio", AccountType: "Cuenta corriente soles",
		AccountNumber: "191-0000000-0-00", CCI: "00219100000000000000", Active: true, SortOrder: 1}
	e.db.Create(&rh)
	qrPath := fmt.Sprintf("payment-accounts/%d-dev.png", rh.ID)
	if err := e.deps.Files.Save(qrPath, pngBytes(t, 160, 160)); err != nil {
		t.Fatal(err)
	}
	e.db.Model(&rh).Update("qr_path", qrPath)
	fac := store.ClientPaymentAccount{DocumentType: "factura", Bank: "BBVA", Holder: "Estudio Contable Ficticio", AccountType: "Cuenta corriente soles",
		AccountNumber: "0011-0000-00-0000000000", CCI: "01100000000000000000", Active: true, SortOrder: 1}
	e.db.Create(&fac)
	info.PaymentAccount["rh"], info.PaymentAccount["factura"] = rh.ID, fac.ID

	// ---- Equipo: contadora (foto JPG) y asistente (foto PNG) de A ----
	acc := models.User{Name: "Ana Contadora", Username: "ana.dev", Active: true}
	asi := models.User{Name: "Luis Asistente", Username: "luis.dev", Active: true}
	e.db.Create(&acc)
	e.db.Create(&asi)
	e.db.Model(&models.Company{}).Where("id IN ?", []uint{a.ID, b.ID}).Updates(map[string]any{"accountant_user_id": acc.ID, "assistant_user_id": asi.ID})
	jpgPath, pngPath := fmt.Sprintf("team/%d-dev.jpg", acc.ID), fmt.Sprintf("team/%d-dev.png", asi.ID)
	if err := e.deps.Files.Save(jpgPath, jpegBytes(t, 200, 200)); err != nil {
		t.Fatal(err)
	}
	if err := e.deps.Files.Save(pngPath, pngBytes(t, 180, 180)); err != nil {
		t.Fatal(err)
	}
	e.db.Create(&store.ClientTeamProfile{UserID: acc.ID, DisplayName: "CPC Ana Ficticia", RoleLabel: "Contadora asignada", WorkPhone: "999000111",
		WorkEmail: "ana@estudio-ficticio.pe", PhotoPath: jpgPath, Visible: true})
	e.db.Create(&store.ClientTeamProfile{UserID: asi.ID, DisplayName: "Luis Asistente", RoleLabel: "Asistente asignado", WorkPhone: "999000222",
		PhotoPath: pngPath, Visible: true})

	// ---- Avisos de A (una leída por María no hace falta: todas sin leer) ----
	for i, n := range []store.ClientNotification{
		{CompanyID: a.ID, Kind: store.NotifLiquidacion, Title: "Nueva liquidación disponible", RefType: "settlement", RefID: fmt.Sprint(setl.ID), CreatedAt: now.Add(-3 * time.Hour)},
		{CompanyID: a.ID, Kind: store.NotifPago, Title: "Pago registrado", CreatedAt: now.Add(-2 * time.Hour)},
		{CompanyID: a.ID, Kind: store.NotifComunicado, Title: "Horario por feriado", Body: "El estudio no atenderá el lunes.", CreatedAt: now.Add(-time.Hour)},
		{CompanyID: other.ID, Kind: store.NotifComunicado, Title: "SOLO PARA OTRA EMPRESA", CreatedAt: now.Add(-time.Hour)},
	} {
		n := n
		e.db.Create(&n)
		if i < 3 {
			info.Notifications["A"] = append(info.Notifications["A"], n.ID)
		}
	}

	// ---- Cronograma SUNAT (todos los meses, vencen el mes siguiente) y cumplimiento de A ----
	for mm := 1; mm <= 12; mm++ {
		ny, nm := y, mm+1
		if nm == 13 {
			ny, nm = y+1, 1
		}
		dates := make([]string, 10)
		for d := range dates {
			dates[d] = fmt.Sprintf("%04d-%02d-%02d", ny, nm, 10+d)
		}
		raw, _ := json.Marshal(dates)
		e.db.Create(&models.SunatOfficialDueDateRow{Month: mm, DatesJSON: string(raw)})
	}
	ctrl := models.SupervisorMonthlyControl{CompanyID: a.ID, PeriodYM: curYM, GeneralStatus: "pendiente", RiskLevel: "alto", Observations: "OBSERVACION INTERNA DEL SUPERVISOR"}
	e.db.Create(&ctrl)
	e.db.Create(&models.SupervisorDeclaration{MonthlyControlID: ctrl.ID, DeclarationType: "pdt_621", Status: "entregado", Notes: "NOTA INTERNA DECL"})
	e.db.Create(&models.SupervisorDeclaration{MonthlyControlID: ctrl.ID, DeclarationType: "pdt_601", Status: "observado"})
	decl := day(14)
	e.db.Create(&models.SupervisorPdt621Record{MonthlyControlID: ctrl.ID, FechaDeclaracion: &decl})
	e.db.Create(&models.SupervisorPdt601Planilla{MonthlyControlID: ctrl.ID, SinPlanilla: true})

	if err := os.MkdirAll(filepath.Dir(os.Getenv("ZC_DEV_OUT")), 0o755); err != nil {
		t.Fatal(err)
	}
	return info
}

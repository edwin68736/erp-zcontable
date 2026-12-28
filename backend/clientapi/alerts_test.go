package clientapi_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"miappfiber/clientapi"
	"miappfiber/clientapi/alerts"
	"miappfiber/clientapi/store"
	"miappfiber/models"
)

func (e *env) notifications(companyID uint, kind string) []store.ClientNotification {
	var rows []store.ClientNotification
	q := e.db.Where("company_id = ?", companyID)
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	q.Order("id ASC").Find(&rows)
	return rows
}

func TestAvisoDePagoRegistrado_idempotenteYSinImportes(t *testing.T) {
	w := newWorld(t)
	e := w.e
	p := e.payment(w.a, w.d1, 250, ymd(2026, 12, 20))
	alerts.PaymentRegistered(e.deps, w.a.ID, p.ID)
	alerts.PaymentRegistered(e.deps, w.a.ID, p.ID) // el gancho se dispara dos veces
	got := e.notifications(w.a.ID, "pago")
	if len(got) != 1 || got[0].Title != "Pago registrado" || got[0].RefType != "payment" {
		t.Fatalf("avisos de pago: %+v", got)
	}
	if strings.ContainsAny(got[0].Title+got[0].Body, "0123456789") {
		t.Errorf("ni el título ni el texto llevan importes: %+v", got[0])
	}
	// Otra empresa no recibe nada; un pago de otra empresa no genera aviso en la propia.
	alerts.PaymentRegistered(e.deps, w.b.ID, p.ID) // el pago es de A: no coincide con B
	if len(e.notifications(w.b.ID, "")) != 0 {
		t.Errorf("la empresa B no debe recibir avisos de un pago de A")
	}
	// Pago de servicio (POS) y pago anulado: sin aviso. Empresa sin acceso a la app: sin aviso.
	svc := "servicio"
	ps := models.Payment{CompanyID: w.a.ID, Type: "applied", Date: ymd(2026, 12, 21), Amount: 50, Purpose: &svc}
	e.db.Create(&ps)
	alerts.PaymentRegistered(e.deps, w.a.ID, ps.ID)
	v := ymd(2026, 12, 22)
	pv := models.Payment{CompanyID: w.a.ID, Type: "applied", Date: ymd(2026, 12, 22), Amount: 60, VoidedAt: &v}
	e.db.Create(&pv)
	alerts.PaymentRegistered(e.deps, w.a.ID, pv.ID)
	c := e.company("20601111119", "Sin App SAC")
	pc := models.Payment{CompanyID: c.ID, Type: "applied", Date: ymd(2026, 12, 22), Amount: 70}
	e.db.Create(&pc)
	alerts.PaymentRegistered(e.deps, c.ID, pc.ID)
	if n := len(e.notifications(w.a.ID, "pago")); n != 1 {
		t.Errorf("avisos de A: %d", n)
	}
	if n := len(e.notifications(c.ID, "")); n != 0 {
		t.Errorf("sin cuentas de la app no hay avisos: %d", n)
	}
	// Los ve el cliente de A en su bandeja.
	_, out := e.do("GET", base+"/notifications", nil, w.tokA, cid(w.a))
	if len(out["data"].([]any)) != 1 {
		t.Errorf("bandeja: %v", out)
	}
}

func TestRutinaDiaria_vencimientoProximoIdempotente(t *testing.T) {
	w := newWorld(t) // hay un cargo pendiente de la liquidación 2026-12: vence el 31/12/2026
	e := w.e
	run := func() alerts.Result {
		t.Helper()
		res, err := alerts.RunDaily(e.deps)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	// 27/12: faltan 4 días, todavía no.
	if res := run(); res.DueNotices != 0 {
		t.Fatalf("faltan 4 días: %+v", res)
	}
	// 28/12: faltan 3 días → un aviso por empresa (A y B); repetir la rutina (u otra instancia) no los duplica.
	e.setNow(time.Date(2026, 12, 28, 6, 30, 0, 0, e.clock().Location()))
	if res := run(); res.DueNotices != 2 {
		t.Fatalf("faltan 3 días: %+v", res)
	}
	if res := run(); res.DueNotices != 0 {
		t.Fatalf("segunda pasada: %+v", res)
	}
	got := e.notifications(w.a.ID, "vencimiento")
	if len(got) != 1 || got[0].Title != "Vencimiento próximo" || !strings.Contains(got[0].Body, "31/12/2026") || strings.ContainsAny(got[0].Title, "0123456789") {
		t.Fatalf("aviso: %+v", got)
	}
	// B también tiene un cargo pendiente: recibe el suyo, no el de A.
	if n := len(e.notifications(w.b.ID, "vencimiento")); n != 1 {
		t.Errorf("B: %d", n)
	}
	// Al día siguiente (otro día, misma fecha de vencimiento) no se repite.
	e.setNow(time.Date(2026, 12, 29, 6, 30, 0, 0, e.clock().Location()))
	if res := run(); res.DueNotices != 0 {
		t.Errorf("mismo vencimiento: %+v", res)
	}
	// Un cargo ya pagado no avisa; un cargo vencido tampoco («próximo» = aún no vence).
	e.db.Model(&models.Document{}).Where("company_id = ?", w.a.ID).Updates(map[string]any{"status": "pagado", "balance_amount": 0})
	e.db.Where("company_id = ?", w.a.ID).Delete(&store.ClientNotification{})
	if res := run(); res.DueNotices != 0 || len(e.notifications(w.a.ID, "vencimiento")) != 0 {
		t.Errorf("sin saldo no hay aviso")
	}
	// Una empresa sin acceso a la app no recibe nada.
	c := e.company("20601111119", "Sin App SAC")
	sc := e.settlement(c, "LIQ-C", "emitida", "2026-12", 100, "")
	e.charge(c, "DEU-C", "pendiente", 100, 100, &sc.ID, ymd(2026, 12, 2))
	run()
	if n := len(e.notifications(c.ID, "")); n != 0 {
		t.Errorf("sin acceso a la app: %d", n)
	}
}

func TestRutinaDiaria_depuracion(t *testing.T) {
	w := newWorld(t)
	e := w.e
	now := e.clock()
	var acc store.ClientAccount
	e.db.Where("username = ?", "maria").First(&acc)
	old := now.Add(-100 * 24 * time.Hour)
	recent := now.Add(-30 * 24 * time.Hour)
	mk := func(id string, expires time.Time, revoked *time.Time) {
		e.db.Create(&store.ClientSession{ID: id, ClientAccountID: acc.ID, RefreshHash: id, RefreshFamily: id, ExpiresAt: expires, LastUsedAt: now, RevokedAt: revoked})
	}
	mk("exp-viejo", old, nil)                          // vencida hace 100 días: se depura
	mk("rev-viejo", now.Add(24*time.Hour), &old)       // revocada hace 100 días: se depura
	mk("rev-reciente", now.Add(24*time.Hour), &recent) // revocada hace 30 días: se conserva
	mk("exp-reciente", recent, nil)                    // vencida hace 30 días: se conserva
	e.db.Create(&store.ClientDevice{ClientAccountID: acc.ID, DeviceUID: "d-viejo", RevokedAt: &old, FirstSeenAt: old, LastSeenAt: old})
	e.db.Create(&store.ClientDevice{ClientAccountID: acc.ID, DeviceUID: "d-activo", FirstSeenAt: old, LastSeenAt: now})
	e.db.Create(&store.ClientAccessLog{ClientAccountID: acc.ID, Action: "x.viejo", CreatedAt: now.AddDate(-1, 0, -5)})
	e.db.Create(&store.ClientAccessLog{ClientAccountID: acc.ID, Action: "x.reciente", CreatedAt: now.AddDate(0, -11, 0)})
	nOld := store.ClientNotification{CompanyID: w.a.ID, Kind: "comunicado", Title: "viejo", CreatedAt: now.AddDate(-1, 0, -5)}
	nNew := store.ClientNotification{CompanyID: w.a.ID, Kind: "comunicado", Title: "nuevo", CreatedAt: now.AddDate(0, -2, 0)}
	e.db.Create(&nOld)
	e.db.Create(&nNew)
	e.db.Create(&store.ClientNotificationRead{NotificationID: nOld.ID, ClientAccountID: acc.ID, ReadAt: now})

	res, err := alerts.RunDaily(e.deps)
	if err != nil {
		t.Fatal(err)
	}
	if res.SessionsPurged != 2 || res.DevicesPurged != 1 || res.NotificationsPurged != 1 || res.LogsPurged < 1 {
		t.Errorf("resultado: %+v", res)
	}
	var ids []string
	e.db.Model(&store.ClientSession{}).Where("id LIKE ? OR id LIKE ?", "exp-%", "rev-%").Order("id").Pluck("id", &ids)
	if strings.Join(ids, ",") != "exp-reciente,rev-reciente" {
		t.Errorf("sesiones que quedan: %v", ids)
	}
	var actions []string
	e.db.Model(&store.ClientAccessLog{}).Where("action LIKE ?", "x.%").Pluck("action", &actions)
	if len(actions) != 1 || actions[0] != "x.reciente" {
		t.Errorf("bitácora que queda: %v", actions)
	}
	var titles []string
	e.db.Model(&store.ClientNotification{}).Where("kind = ?", "comunicado").Pluck("title", &titles)
	if len(titles) != 1 || titles[0] != "nuevo" {
		t.Errorf("avisos que quedan: %v", titles)
	}
	var reads int64
	e.db.Model(&store.ClientNotificationRead{}).Count(&reads)
	if reads != 0 {
		t.Errorf("las marcas de lectura de avisos borrados también se van: %d", reads)
	}
	var devs int64
	e.db.Model(&store.ClientDevice{}).Where("device_uid LIKE ?", "d-%").Count(&devs)
	if devs != 1 {
		t.Errorf("dispositivos: %d", devs)
	}
	// Idempotente: la segunda pasada no borra más ni falla. La sesión activa de María sigue sirviendo.
	if res2, err := alerts.RunDaily(e.deps); err != nil || res2.SessionsPurged != 0 || res2.LogsPurged != 0 {
		t.Errorf("segunda pasada: %+v %v", res2, err)
	}
	if code, _ := e.do("GET", base+"/me", nil, w.tokA, ""); code != 200 {
		t.Errorf("la sesión vigente no debe tocarse: %d", code)
	}
}

func TestRutinaDiaria_sePuedeDesactivar(t *testing.T) {
	e := newEnv(t)
	for _, v := range []string{"false", "0", "OFF", "no"} {
		t.Setenv("CLIENT_JOBS", v)
		if stop := alerts.StartDaily(e.deps); stop != nil {
			stop()
			t.Errorf("CLIENT_JOBS=%s debía desactivar la rutina", v)
		}
	}
	t.Setenv("CLIENT_JOBS", "")
	stop := alerts.StartDaily(e.deps)
	if stop == nil {
		t.Fatal("por defecto la rutina está activa")
	}
	stop()
}

func TestWire_secretoDebilNoMontaNiDevuelveGanchos(t *testing.T) {
	if hooks := clientapi.Setup(nil, nil, nil); hooks != nil {
		t.Errorf("sin configuración no hay ganchos: %v", fmt.Sprint(hooks))
	}
}

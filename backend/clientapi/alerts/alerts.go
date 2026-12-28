// Package alerts: avisos automáticos de la bandeja de Notificaciones (sin push, D-5) y la rutina diaria de mantenimiento.
//
//   - PaymentRegistered: gancho que el ERP dispara al registrar un pago (escribe «Pago registrado»).
//   - RunDaily: aviso de «Vencimiento próximo» de honorarios y depuración de datos viejos según el borrador de privacidad
//     (sesiones y dispositivos revocados o vencidos hace más de 90 días; bitácora y avisos de más de 12 meses).
//   - StartDaily: programa RunDaily todos los días. Se apaga con CLIENT_JOBS=false.
//
// Todo es idempotente: los avisos llevan una clave única (store.Notify) y las depuraciones son borrados por fecha, así que varias
// instancias del servidor, o repetir la rutina, no duplican nada. Los textos son genéricos: nunca llevan importes en el título.
package alerts

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"
	"miappfiber/clientapi/store"
)

const (
	// dueSoonDays «vencimiento próximo»: faltan 0 a 3 días.
	dueSoonDays = 3
	// sessionRetention cuánto se conservan sesiones y dispositivos tras vencer o revocarse.
	sessionRetention = 90 * 24 * time.Hour
)

// hasActiveAccess true si la empresa es cliente del estudio y tiene al menos una cuenta de la app vinculada y activa: solo
// así vale la pena dejarle avisos.
func hasActiveAccess(d *kernel.Deps, companyID uint) (bool, error) {
	var n int64
	err := d.DB.Table("client_account_companies AS acc").
		Joins("JOIN client_accounts AS ca ON ca.id = acc.client_account_id AND ca.deleted_at IS NULL AND ca.active = ?", true).
		Joins("JOIN companies AS co ON co.id = acc.company_id").
		Where("acc.company_id = ? AND acc.active = ?", companyID, true).
		Where("co.deleted_at IS NULL AND co.client_type = ? AND co.status <> ?", "estudio", "inactivo").
		Count(&n).Error
	return n > 0, err
}

// PaymentRegistered deja «Pago registrado» en la bandeja de la empresa. No lleva importe. Nunca propaga errores ni pánicos:
// si algo falla se registra y el pago del ERP sigue intacto. Un mismo pago no se avisa dos veces.
func PaymentRegistered(d *kernel.Deps, companyID, paymentID uint) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("clientapi: aviso de pago %d: error inesperado: %v", paymentID, rec)
		}
	}()
	var p struct {
		Purpose *string
	}
	res := d.DB.Table("payments").Select("purpose").
		Where("id = ? AND company_id = ? AND deleted_at IS NULL AND voided_at IS NULL", paymentID, companyID).Limit(1).Scan(&p)
	if res.Error != nil {
		log.Printf("clientapi: aviso de pago %d: %v", paymentID, res.Error)
		return
	}
	if res.RowsAffected == 0 {
		return
	}
	if p.Purpose != nil && *p.Purpose == "servicio" { // ingreso independiente (POS), no es un pago de honorarios
		return
	}
	ok, err := hasActiveAccess(d, companyID)
	if err != nil {
		log.Printf("clientapi: aviso de pago %d: %v", paymentID, err)
		return
	}
	if !ok {
		return
	}
	key := fmt.Sprintf("pago:%d", paymentID)
	n := store.ClientNotification{CompanyID: companyID, Kind: store.NotifPago, Title: "Pago registrado",
		Body:    "Registramos un pago en su cuenta. Revise su estado de cuenta en la app.",
		RefType: "payment", RefID: fmt.Sprint(paymentID), DedupeKey: &key, CreatedAt: d.Now()}
	if _, err := store.Notify(d.DB, &n); err != nil {
		log.Printf("clientapi: aviso de pago %d: %v", paymentID, err)
	}
}

// Result lo que hizo una pasada de RunDaily.
type Result struct {
	DueNotices          int
	SessionsPurged      int64
	DevicesPurged       int64
	LogsPurged          int64
	NotificationsPurged int64
}

type dueRow struct {
	CompanyID         uint
	DueDate           *time.Time
	LiquidationPeriod string
	ServiceMonth      string
	IssueDate         time.Time
	BalanceAmount     float64
}

// chargePeriod periodo del que cuelga el vencimiento de un cargo (igual que la pantalla de Vencimientos): el de su
// liquidación; si no tiene, el mes de servicio; si tampoco, el mes de emisión.
func chargePeriod(r dueRow) string {
	if _, err := time.Parse("2006-01", r.LiquidationPeriod); err == nil {
		return r.LiquidationPeriod
	}
	if _, err := time.Parse("2006-01", r.ServiceMonth); err == nil {
		return r.ServiceMonth
	}
	return r.IssueDate.In(rules.LimaLocation()).Format("2006-01")
}

// RunDaily una pasada de la rutina diaria. Sigue aunque una parte falle y devuelve el primer error.
func RunDaily(d *kernel.Deps) (Result, error) {
	var res Result
	var firstErr error
	keep := func(err error) {
		if err != nil {
			log.Printf("clientapi: rutina diaria: %v", err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	n, err := notifyDueSoon(d)
	res.DueNotices = n
	keep(err)
	now := d.Now()
	cutoff := now.Add(-sessionRetention)

	r1 := d.DB.Where("expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)", cutoff, cutoff).Delete(&store.ClientSession{})
	res.SessionsPurged = r1.RowsAffected
	keep(r1.Error)
	r2 := d.DB.Where("revoked_at IS NOT NULL AND revoked_at < ?", cutoff).Delete(&store.ClientDevice{})
	res.DevicesPurged = r2.RowsAffected
	keep(r2.Error)
	yearAgo := now.AddDate(-1, 0, 0)
	r3 := d.DB.Where("created_at < ?", yearAgo).Delete(&store.ClientAccessLog{})
	res.LogsPurged = r3.RowsAffected
	keep(r3.Error)
	// Avisos de más de 12 meses y sus marcas de lectura.
	keep(d.DB.Exec("DELETE FROM client_notification_reads WHERE notification_id IN (SELECT id FROM client_notifications WHERE created_at < ?)", yearAgo).Error)
	r4 := d.DB.Where("created_at < ?", yearAgo).Delete(&store.ClientNotification{})
	res.NotificationsPurged = r4.RowsAffected
	keep(r4.Error)
	return res, firstErr
}

// notifyDueSoon deja un aviso por empresa y fecha de vencimiento cuando faltan 0 a 3 días y quedan honorarios con saldo. El
// vencimiento es el último día del mes de la liquidación (D-27), o el due_date del cargo si algún flujo lo fijó.
func notifyDueSoon(d *kernel.Deps) (int, error) {
	var rows []dueRow
	err := d.DB.Table("documents AS d").
		Select("d.company_id AS company_id, d.due_date AS due_date, ts.liquidation_period AS liquidation_period, "+
			"d.service_month AS service_month, d.issue_date AS issue_date, d.balance_amount AS balance_amount").
		Joins("LEFT JOIN tax_settlements AS ts ON ts.id = d.tax_settlement_id").
		Joins("JOIN companies AS co ON co.id = d.company_id AND co.deleted_at IS NULL AND co.client_type = 'estudio' AND co.status <> 'inactivo'").
		Where("d.deleted_at IS NULL AND d.status IN ?", []string{rules.StatusPendiente, rules.StatusParcial}).
		Where("(d.legacy_status IS NULL OR d.legacy_status NOT IN ?)", []string{"legacy_merged", "archived"}).
		Where("NOT EXISTS (SELECT 1 FROM tax_settlement_lines l WHERE l.document_id = d.id AND l.line_type = 'tax_manual')").
		Where("EXISTS (SELECT 1 FROM client_account_companies acc JOIN client_accounts ca ON ca.id = acc.client_account_id AND ca.deleted_at IS NULL AND ca.active = ? "+
			"WHERE acc.company_id = d.company_id AND acc.active = ?)", true, true).
		Scan(&rows).Error
	if err != nil {
		return 0, err
	}
	today := rules.Today(d.Now())
	type k struct {
		company uint
		due     string
	}
	seen := map[k]bool{}
	created := 0
	var firstErr error
	for _, r := range rows {
		var due time.Time
		if r.DueDate != nil {
			due = rules.Today(*r.DueDate)
		} else if dd, ok := rules.FeeDueDate(chargePeriod(r)); ok {
			due = dd
		} else {
			continue
		}
		info := rules.FeeDueInfo(due, today, r.BalanceAmount)
		if info.State != rules.DueToday && !(info.State == rules.DueOnTime && info.Days <= dueSoonDays) {
			continue
		}
		key := k{r.CompanyID, due.Format("2006-01-02")}
		if seen[key] {
			continue
		}
		seen[key] = true
		dk := fmt.Sprintf("venc:%d:%s", r.CompanyID, key.due)
		n := store.ClientNotification{CompanyID: r.CompanyID, Kind: store.NotifVencimiento, Title: "Vencimiento próximo",
			Body:    "Tiene honorarios con vencimiento el " + due.Format("02/01/2006") + ". Revise su estado de cuenta en la app.",
			RefType: "due_date", RefID: key.due, DedupeKey: &dk, CreatedAt: d.Now()}
		ok, e := store.Notify(d.DB, &n)
		if e != nil && firstErr == nil {
			firstErr = e
		}
		if ok {
			created++
		}
	}
	return created, firstErr
}

// jobsEnabled CLIENT_JOBS=false/0/off/no apaga la rutina diaria.
func jobsEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CLIENT_JOBS"))) {
	case "false", "0", "off", "no":
		return false
	}
	return true
}

// nextRun próxima ejecución diaria (06:30 hora de Lima) posterior a now.
func nextRun(now time.Time) time.Time {
	loc := rules.LimaLocation()
	n := now.In(loc)
	t := time.Date(n.Year(), n.Month(), n.Day(), 6, 30, 0, 0, loc)
	if !t.After(n) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// StartDaily programa la rutina: una pasada al minuto de arrancar (cubre reinicios) y luego todos los días a las 06:30 de Lima.
// Devuelve una función que la detiene, o nil si está apagada (CLIENT_JOBS=false).
func StartDaily(d *kernel.Deps) (stop func()) {
	if !jobsEnabled() {
		log.Print("clientapi: rutina diaria desactivada (CLIENT_JOBS)")
		return nil
	}
	done := make(chan struct{})
	go func() {
		wait := time.Minute
		for {
			select {
			case <-done:
				return
			case <-time.After(wait):
			}
			res, err := RunDaily(d)
			log.Printf("clientapi: rutina diaria — avisos de vencimiento %d, sesiones depuradas %d, dispositivos %d, bitácora %d, avisos viejos %d (error: %v)",
				res.DueNotices, res.SessionsPurged, res.DevicesPurged, res.LogsPurged, res.NotificationsPurged, err)
			wait = time.Until(nextRun(time.Now()))
		}
	}()
	return func() { close(done) }
}

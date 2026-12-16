package services

import (
	"testing"
	"time"

	"miappfiber/models"
)

func TestBuzonDia(t *testing.T) {
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.Local) }
	at := func(d, h, m int) *time.Time { x := day(d, h, m); return &x }
	// Miércoles 9: el día se cierra a las 18:00 y la sincronización de la madrugada del jueves aún lo cierra.
	wed := day(9, 0, 0)
	unread := func(d, h int) buzonNotif { return buzonNotif{published: day(d, h, 0)} }
	read := func(d, h int, when *time.Time) buzonNotif {
		return buzonNotif{published: day(d, h, 0), read: true, readAt: when}
	}

	for _, c := range []struct {
		name   string
		now    time.Time
		notifs []buzonNotif
		synced bool
		last   *time.Time
		want   string
	}{
		{"empresa que no se puede sincronizar", day(9, 12, 0), nil, false, nil, BuzonCorteSinSync},
		{"día por venir sin nada", day(8, 9, 0), nil, true, at(8, 8, 0), BuzonCorteProgramado},
		{"nada que atender", day(9, 12, 0), nil, true, at(9, 8, 0), BuzonCorteSinNovedades},
		{"nada, pero sin sincronizar desde que empezó el día", day(9, 12, 0), nil, true, at(8, 17, 0), BuzonCorteSinVerificar},
		{"hoy hay sin leer y el día sigue abierto", day(9, 12, 0), []buzonNotif{unread(9, 10)}, true, at(9, 11, 0), BuzonCortePendiente},
		{"leída el mismo día", day(9, 12, 0), []buzonNotif{read(9, 10, at(9, 11, 0))}, true, at(9, 11, 0), BuzonCorteCumplido},
		{"leída, sin saber cuándo", day(9, 12, 0), []buzonNotif{read(9, 10, nil)}, true, at(9, 11, 0), BuzonCorteCumplido},
		{"leída de noche: la sincronización de la madrugada la detecta", day(10, 9, 0), []buzonNotif{read(9, 10, at(10, 1, 0))}, true, at(10, 8, 0), BuzonCorteCumplido},
		{"leída al día siguiente NO vale", day(10, 12, 0), []buzonNotif{read(9, 10, at(10, 8, 30))}, true, at(10, 8, 30), BuzonCorteVencido},
		{"sin leer al cerrar el día", day(9, 19, 0), []buzonNotif{unread(9, 10)}, true, at(9, 18, 30), BuzonCorteVencido},
		{"cerró, pero no hubo sincronización después", day(9, 19, 0), []buzonNotif{unread(9, 10)}, true, at(9, 17, 0), BuzonCorteSinVerificar},
		{"publicada después de las 18:00 es del día siguiente", day(9, 12, 0), []buzonNotif{unread(8, 19)}, true, at(9, 11, 0), BuzonCortePendiente},
		{"lo de otro día no cuenta", day(9, 12, 0), []buzonNotif{unread(7, 10), unread(10, 9)}, true, at(9, 11, 0), BuzonCorteSinNovedades},
		{"una sin leer y otra leída: no cumple", day(9, 19, 0), []buzonNotif{unread(9, 9), read(9, 10, at(9, 11, 0))}, true, at(9, 18, 30), BuzonCorteVencido},
	} {
		if got := evaluateBuzonDay(c.now, wed, c.notifs, c.synced, c.last); got != c.want {
			t.Errorf("%s: %q, se esperaba %q", c.name, got, c.want)
		}
	}
}

// Lo publicado el domingo o después de las 18:00 se atiende el siguiente día de trabajo.
func TestBuzonDiaDeLecturaYEstadoDeLaSemana(t *testing.T) {
	day := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.Local) }
	for _, c := range []struct{ pub, want time.Time }{
		{day(9, 10), day(9, 0)},  // miércoles de día
		{day(9, 18), day(10, 0)}, // a las 18:00 en punto ya es del jueves
		{day(12, 19), day(14, 0)}, // sábado de noche → domingo → lunes
		{day(13, 11), day(14, 0)}, // domingo → lunes
	} {
		if got := buzonDueDay(c.pub); !got.Equal(c.want) {
			t.Errorf("publicada %v: le toca %v, se esperaba %v", c.pub, got, c.want)
		}
	}

	week := day(7, 0)
	days := [buzonWeekDays]string{BuzonCorteVencido, BuzonCorteCumplido, BuzonCortePendiente, BuzonCorteProgramado, BuzonCorteProgramado, BuzonCorteProgramado}
	for _, c := range []struct {
		name string
		now  time.Time
		want string
	}{
		{"semana en curso: el estado de hoy", day(9, 11), BuzonCortePendiente},
		{"semana en curso: el lunes", day(7, 9), BuzonCorteVencido},
		{"domingo: sigue el sábado", day(13, 10), BuzonCorteProgramado},
		{"semana pasada: resumen", day(15, 9), BuzonCorteVencido},
		{"semana futura", day(4, 9), BuzonCorteProgramado},
	} {
		if got := buzonWeekEstado(days, week, c.now); got != c.want {
			t.Errorf("%s: %q, se esperaba %q", c.name, got, c.want)
		}
	}
	if got := buzonWeekEstado([buzonWeekDays]string{BuzonCorteCumplido, BuzonCorteSinNovedades}, week, day(16, 9)); got != BuzonCorteCumplido {
		t.Errorf("semana cumplida: %q", got)
	}
}

func TestBuzonLecturaDetectada(t *testing.T) {
	f := newFakeSol(t)
	f.notis = [][]string{{solRow(1, 2, "A", 0, 0, "10"), solRow(2, 2, "Ya leída al empezar", 1, 0, "10")}}
	svc, db := buzonTestService(t, f)
	id := buzonCompany(t, db, "20111111111", "USER", "clave")
	detected := func(cod int) *time.Time {
		var m struct{ LeidoDetectadoAt *time.Time }
		if err := db.Table("sunat_buzon_messages").Select("leido_detectado_at").Where("company_id = ? AND cod_mensaje = ?", id, cod).Scan(&m).Error; err != nil {
			t.Fatal(err)
		}
		return m.LeidoDetectadoAt
	}
	sync := func() {
		if _, err := svc.SyncCompany(id, nil, BuzonSourceManual, 1, false); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	if detected(1) != nil || detected(2) != nil {
		t.Fatal("en la primera sincronización no se sabe cuándo se leyó")
	}
	f.notis = [][]string{{solRow(1, 2, "A", 1, 0, "10"), solRow(2, 2, "Ya leída al empezar", 1, 0, "10"), solRow(3, 2, "Nueva ya leída", 1, 0, "10")}}
	sync()
	first := detected(1)
	if first == nil || detected(3) == nil || detected(2) != nil {
		t.Fatalf("detección: %v %v %v", detected(1), detected(2), detected(3))
	}
	sync()
	if again := detected(1); again == nil || !again.Equal(*first) {
		t.Fatalf("la hora de detección no debe cambiar: %v -> %v", first, again)
	}
}

// El día que cierra se guarda como foto: ya no cambia aunque SUNAT quite el mensaje del buzón.
func TestBuzonDiaCerradoSeGuardaComoFoto(t *testing.T) {
	db := setupSunatInboxSummaryTestDB(t)
	if err := db.AutoMigrate(&models.SunatBuzonMessage{}, &models.SunatBuzonSync{}, &models.SunatBuzonDayLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Setenv("BUZON_CONTROL_DESDE", "2026-12-07")
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.Local) }
	co := seedEstudioCompany(t, db, "F001")
	lastSync := at(10, 8, 0)
	if err := db.Create(&models.SunatBuzonSync{CompanyID: co.ID, Status: "ok", LastSuccessAt: &lastSync}).Error; err != nil {
		t.Fatal(err)
	}
	pub := at(9, 10, 0) // miércoles, sin leer
	msg := models.SunatBuzonMessage{CompanyID: co.ID, CodMensaje: 1, Tipo: 2, Asunto: "Orden de pago", FecPublica: &pub, EnBuzon: true}
	if err := db.Create(&msg).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewSunatBuzonService()
	now := at(10, 9, 0) // jueves, ya pasó la gracia de la madrugada
	week := func() BuzonWeekRow {
		t.Helper()
		res, err := svc.WeekNotifications(BuzonWeekParams{WeekStart: "2026-12-07", CompanyIDs: []uint{co.ID}}, now)
		if err != nil || len(res.Data) != 1 {
			t.Fatalf("semana: %v %v", err, res)
		}
		return res.Data[0]
	}
	wed := func(r BuzonWeekRow) BuzonWeekDay { return r.Days[2] }
	if d := wed(week()); d.Estado != BuzonCorteVencido || d.NoLeidas != 1 || len(d.Items) != 1 {
		t.Fatalf("miércoles: %+v", d)
	}
	var logs int64
	db.Model(&models.SunatBuzonDayLog{}).Where("company_id = ?", co.ID).Count(&logs)
	if logs != 3 { // lunes, martes (sin novedades) y miércoles; el jueves sigue abierto
		t.Fatalf("fotos guardadas: %d", logs)
	}
	// SUNAT deja de listarlo: sin la foto el miércoles pasaría a «sin novedades».
	db.Model(&msg).Update("en_buzon", false)
	if d := wed(week()); d.Estado != BuzonCorteVencido || d.NoLeidas != 1 || len(d.Items) != 1 || d.Items[0].Asunto != "Orden de pago" {
		t.Fatalf("el historial cambió: %+v", d)
	}
}

func TestBuzonResultadoDeUnaNotificacion(t *testing.T) {
	t.Setenv("BUZON_CONTROL_DESDE", "2026-12-07")
	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.Local) }
	ptr := func(t time.Time) *time.Time { return &t }
	for _, c := range []struct {
		name string
		m    models.SunatBuzonMessage
		now  time.Time
		dia  string
		res  string
	}{
		{"sin leer, el día sigue abierto", models.SunatBuzonMessage{Tipo: 2, FecPublica: ptr(at(9, 10))}, at(9, 12), "2026-12-09", BuzonResDelDia},
		{"sin leer, el día cerró", models.SunatBuzonMessage{Tipo: 2, FecPublica: ptr(at(9, 10))}, at(9, 19), "2026-12-09", BuzonResSinLeer},
		{"leída en su día", models.SunatBuzonMessage{Tipo: 2, FecPublica: ptr(at(9, 10)), Leido: true, LeidoDetectadoAt: ptr(at(9, 11))}, at(10, 9), "2026-12-09", BuzonResLeidaEnDia},
		{"leída al día siguiente", models.SunatBuzonMessage{Tipo: 2, FecPublica: ptr(at(9, 10)), Leido: true, LeidoDetectadoAt: ptr(at(10, 9))}, at(10, 12), "2026-12-09", BuzonResLeidaTarde},
		{"publicada de noche: es del día siguiente", models.SunatBuzonMessage{Tipo: 2, FecPublica: ptr(at(9, 19))}, at(10, 9), "2026-12-10", BuzonResDelDia},
		{"un mensaje no cuenta", models.SunatBuzonMessage{Tipo: 1, FecPublica: ptr(at(9, 10))}, at(10, 9), "", ""},
		{"anterior al control no cuenta", models.SunatBuzonMessage{Tipo: 2, FecPublica: ptr(at(2, 10))}, at(10, 9), "", ""},
	} {
		if dia, res := buzonMessageResult(c.m, c.now); dia != c.dia || res != c.res {
			t.Errorf("%s: %q %q, se esperaba %q %q", c.name, dia, res, c.dia, c.res)
		}
	}
	// Lo que le toca leer el lunes incluye el sábado de noche y todo el domingo; el domingo no se trabaja.
	from, to, ok := buzonDayWindow(at(14, 0))
	if !ok || !from.Equal(at(12, 18)) || !to.Equal(at(14, 18)) {
		t.Errorf("ventana del lunes: %v %v %v", from, to, ok)
	}
	if _, _, ok := buzonDayWindow(at(13, 0)); ok {
		t.Error("el domingo no hay ventana")
	}
}

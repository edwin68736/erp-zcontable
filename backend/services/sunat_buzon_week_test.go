package services

import (
	"testing"
	"time"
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

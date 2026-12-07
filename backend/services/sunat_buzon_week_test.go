package services

import (
	"testing"
	"time"
)

func TestBuzonCorte(t *testing.T) {
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.Local) }
	at := func(d, h, m int) *time.Time { x := day(d, h, m); return &x }
	// Corte del miércoles 9 a las 10:30; el anterior fue el sábado 5.
	cut := buzonCut{date: day(9, 0, 0), deadline: day(9, 10, 30)}
	prev := buzonCut{date: day(5, 0, 0), deadline: day(5, 10, 30)}
	unread := func(d int) buzonNotif { return buzonNotif{published: day(d, 15, 0)} }
	read := func(d int, when *time.Time) buzonNotif {
		return buzonNotif{published: day(d, 15, 0), read: true, readAt: when}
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
		{"nada aún antes del corte", day(8, 9, 0), nil, true, at(8, 8, 0), BuzonCorteProgramado},
		{"nada que atender", day(9, 12, 0), nil, true, at(9, 8, 0), BuzonCorteSinNovedades},
		{"nada, pero sin sincronizar desde el corte", day(9, 12, 0), nil, true, at(7, 8, 0), BuzonCorteSinVerificar},
		{"la del mismo día del corte es del siguiente", day(9, 12, 0), []buzonNotif{unread(9)}, true, at(9, 11, 0), BuzonCorteSinNovedades},
		{"sin leer y aún hay plazo", day(9, 9, 0), []buzonNotif{unread(7)}, true, at(9, 8, 0), BuzonCortePendiente},
		{"leída antes del plazo", day(9, 12, 0), []buzonNotif{read(7, at(9, 10, 0))}, true, at(9, 10, 0), BuzonCorteCumplido},
		{"leída, detectada después del plazo", day(9, 14, 0), []buzonNotif{read(7, at(9, 13, 0))}, true, at(9, 13, 0), BuzonCorteFueraDeHora},
		{"plazo vencido y sigue sin leer", day(9, 14, 0), []buzonNotif{unread(7), read(7, at(8, 9, 0))}, true, at(9, 13, 0), BuzonCorteVencido},
		{"plazo vencido sin sincronización posterior", day(9, 11, 0), []buzonNotif{unread(7)}, true, at(9, 8, 0), BuzonCorteSinVerificar},
		{"lo leído antes del corte anterior no cuenta", day(9, 12, 0), []buzonNotif{read(3, at(4, 9, 0)), read(2, nil)}, true, at(9, 8, 0), BuzonCorteSinNovedades},
		{"nueva ya leída, sin saber cuándo", day(9, 12, 0), []buzonNotif{read(7, nil)}, true, at(9, 8, 0), BuzonCorteCumplido},
		{"publicada el día del corte anterior y leída", day(9, 12, 0), []buzonNotif{read(5, at(5, 9, 0))}, true, at(9, 8, 0), BuzonCorteCumplido},
		{"lo sin leer de semanas pasadas sigue contando", day(9, 14, 0), []buzonNotif{unread(1)}, true, at(9, 13, 0), BuzonCorteVencido},
	} {
		if got := evaluateBuzonCut(c.now, cut, prev, c.notifs, c.synced, c.last); got != c.want {
			t.Errorf("%s: %q, se esperaba %q", c.name, got, c.want)
		}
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

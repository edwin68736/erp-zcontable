package services

import (
	"strings"
	"testing"

	"miappfiber/database"
	"miappfiber/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupBirthdayCardDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.FirmConfig{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	database.DB = db
}

func validBirthdayTemplate() BirthdayCardTemplate {
	return BirthdayCardTemplate{
		Design: "globos", Font: "moderna", AccentColor: "#16a34a", TitleColor: "#14532d", TextColor: "#1f2937",
		Title: "¡Feliz cumpleaños!", Message: "Estimado {gerente}, {empresa} le desea lo mejor.", Signature: "El equipo", ShowLogo: true,
	}
}

func TestBirthdayCardTemplate_Validate(t *testing.T) {
	ok := validBirthdayTemplate()
	if err := ok.Validate(); err != nil {
		t.Fatalf("plantilla válida rechazada: %v", err)
	}
	cases := map[string]func(*BirthdayCardTemplate){
		"diseño":    func(x *BirthdayCardTemplate) { x.Design = "otro" },
		"fuente":    func(x *BirthdayCardTemplate) { x.Font = "comic" },
		"color":     func(x *BirthdayCardTemplate) { x.AccentColor = "verde" },
		"color css": func(x *BirthdayCardTemplate) { x.TextColor = "#12345" },
		"título":    func(x *BirthdayCardTemplate) { x.Title = strings.Repeat("a", 81) },
		"mensaje":   func(x *BirthdayCardTemplate) { x.Message = strings.Repeat("ñ", 401) },
		"firma":     func(x *BirthdayCardTemplate) { x.Signature = strings.Repeat("a", 121) },
	}
	for name, mutate := range cases {
		x := validBirthdayTemplate()
		mutate(&x)
		if err := x.Validate(); err == nil {
			t.Errorf("%s: debía rechazarse", name)
		}
	}
}

func TestBirthdayCardService_GuardaYLee(t *testing.T) {
	setupBirthdayCardDB(t)
	svc := NewBirthdayCardService()

	got, err := svc.Get()
	if err != nil || got.Template != nil {
		t.Fatalf("sin guardar debía devolver plantilla nula: %v %+v", err, got)
	}

	saved, err := svc.Save(validBirthdayTemplate())
	if err != nil || saved.Template == nil || saved.Template.Title != "¡Feliz cumpleaños!" || !saved.Template.ShowLogo {
		t.Fatalf("guardar: %v %+v", err, saved)
	}

	// Un fondo propio exige haber subido la imagen antes.
	custom := validBirthdayTemplate()
	custom.Design = "custom"
	if _, err := svc.Save(custom); err == nil {
		t.Fatal("custom sin imagen subida debía rechazarse")
	}
	if _, err := svc.SetBackground("/storage/firm/birthday_bg_x.png"); err != nil {
		t.Fatal(err)
	}
	after, err := svc.Save(custom)
	if err != nil || after.BackgroundURL != "/storage/firm/birthday_bg_x.png" || after.Template.Design != "custom" {
		t.Fatalf("custom con imagen: %v %+v", err, after)
	}

	// Guardar la plantilla no toca el resto de la configuración del estudio.
	var cfg models.FirmConfig
	database.DB.First(&cfg)
	if cfg.Name != "Estudio Contable" {
		t.Errorf("la configuración del estudio cambió: %q", cfg.Name)
	}
}

package services

import (
	"encoding/json"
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

func validCardDesign() CardDesign {
	return CardDesign{
		Version:    2,
		Background: CardBackground{Kind: "gradient", Color: "#ecfdf5", Color2: "#d1fae5", Angle: 135},
		Elements: []CardElement{
			{ID: "t1", Type: "text", X: 130, Y: 230, W: 820, H: 130, Opacity: 1, Text: "¡Feliz cumpleaños!", Font: "redonda", Size: 100, Bold: true, Align: "center", Color: "#166534", Autofit: true},
			{ID: "n1", Type: "text", X: 130, Y: 370, W: 820, H: 100, Opacity: 1, Text: "{gerente}", Font: "redonda", Size: 76, Align: "center", Color: "#16a34a", Editable: true, Label: "Nombre"},
			{ID: "b1", Type: "balloon", X: 40, Y: 60, W: 110, H: 140, Opacity: 1, Fill: "#22c55e"},
			{ID: "c1", Type: "confetti", X: 0, Y: 0, W: 1080, H: 1080, Opacity: 1, Count: 40, Seed: 11},
			{ID: "l1", Type: "logo", X: 390, Y: 70, W: 300, H: 120, Opacity: 1},
			{ID: "i1", Type: "image", X: 10, Y: 10, W: 100, H: 100, Opacity: 0.5, Src: "/storage/firm/birthday_asset_abc.png", Fit: "cover"},
		},
	}
}

func TestCardDesign_Validate(t *testing.T) {
	ok := validCardDesign()
	if err := ok.Validate(); err != nil {
		t.Fatalf("diseño válido rechazado: %v", err)
	}
	cases := map[string]func(*CardDesign){
		"versión":          func(d *CardDesign) { d.Version = 1 },
		"fondo":            func(d *CardDesign) { d.Background.Kind = "video" },
		"color de fondo":   func(d *CardDesign) { d.Background.Color = "verde" },
		"imagen de fondo":  func(d *CardDesign) { d.Background = CardBackground{Kind: "image", Src: "/storage/firm/otro.png"} },
		"ruta con ..":      func(d *CardDesign) { d.Elements[5].Src = "/storage/firm/birthday_../../etc/passwd" },
		"ruta ajena":       func(d *CardDesign) { d.Elements[5].Src = "https://malo.com/x.png" },
		"tipo":             func(d *CardDesign) { d.Elements[0].Type = "script" },
		"id repetido":      func(d *CardDesign) { d.Elements[1].ID = "t1" },
		"sin id":           func(d *CardDesign) { d.Elements[1].ID = "" },
		"ancho cero":       func(d *CardDesign) { d.Elements[2].W = 0 },
		"opacidad":         func(d *CardDesign) { d.Elements[2].Opacity = 1.5 },
		"letra":            func(d *CardDesign) { d.Elements[0].Font = "comic" },
		"tamaño de letra":  func(d *CardDesign) { d.Elements[0].Size = 2 },
		"texto largo":      func(d *CardDesign) { d.Elements[0].Text = strings.Repeat("ñ", 601) },
		"alineación":       func(d *CardDesign) { d.Elements[0].Align = "justify" },
		"color de texto":   func(d *CardDesign) { d.Elements[0].Color = "#12" },
		"globo sin color":  func(d *CardDesign) { d.Elements[2].Fill = "" },
		"confeti":          func(d *CardDesign) { d.Elements[3].Count = 5000 },
		"ajuste de imagen": func(d *CardDesign) { d.Elements[5].Fit = "stretch" },
	}
	for name, mutate := range cases {
		x := validCardDesign()
		mutate(&x)
		if err := x.Validate(); err == nil {
			t.Errorf("%s: debía rechazarse", name)
		}
	}
	many := validCardDesign()
	for i := 0; i < 130; i++ {
		many.Elements = append(many.Elements, CardElement{ID: "x" + strings.Repeat("a", i%30) + string(rune('A'+i%26)) + string(rune('a'+i/26)), Type: "rect", W: 10, H: 10, Opacity: 1})
	}
	if err := many.Validate(); err == nil {
		t.Error("demasiados elementos debía rechazarse")
	}
}

func TestBirthdayCardService_GuardaYLeeDiseño(t *testing.T) {
	setupBirthdayCardDB(t)
	svc := NewBirthdayCardService()

	got, err := svc.Get()
	if err != nil || got.Design != nil || got.Template != nil {
		t.Fatalf("sin guardar debía devolver todo nulo: %v %+v", err, got)
	}

	saved, err := svc.SaveDesign(validCardDesign())
	if err != nil || saved.Design == nil || len(saved.Design.Elements) != 6 || saved.Template != nil {
		t.Fatalf("guardar: %v %+v", err, saved)
	}
	bad := validCardDesign()
	bad.Elements[0].Font = "comic"
	if _, err := svc.SaveDesign(bad); err == nil {
		t.Fatal("un diseño inválido no debe guardarse")
	}
	if again, _ := svc.Get(); again.Design == nil || again.Design.Elements[0].Font != "redonda" {
		t.Errorf("el diseño guardado no debe cambiar tras un rechazo: %+v", again.Design)
	}

	// Guardar el diseño no toca el resto de la configuración del estudio.
	var cfg models.FirmConfig
	database.DB.First(&cfg)
	if cfg.Name != "Estudio Contable" {
		t.Errorf("la configuración del estudio cambió: %q", cfg.Name)
	}
}

// Un estudio que ya había personalizado la plantilla fija antigua no pierde su diseño: se devuelve como plantilla para convertirla al abrir el editor.
func TestBirthdayCardService_LeePlantillaAntigua(t *testing.T) {
	setupBirthdayCardDB(t)
	svc := NewBirthdayCardService()
	if _, err := svc.Get(); err != nil { // crea el registro de configuración
		t.Fatal(err)
	}
	old := validBirthdayTemplate()
	raw, _ := json.Marshal(old)
	database.DB.Model(&firmConfigRow{}).Where("1 = 1").Update("birthday_card_template_json", string(raw))
	got, err := svc.Get()
	if err != nil || got.Design != nil || got.Template == nil || got.Template.Title != "¡Feliz cumpleaños!" {
		t.Fatalf("plantilla antigua: %v %+v", err, got)
	}
}

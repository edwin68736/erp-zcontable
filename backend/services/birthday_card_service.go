package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"miappfiber/database"
)

// BirthdayCardTemplate es el diseño GLOBAL de la tarjeta de cumpleaños de los gerentes. Se guarda como JSON en
// firm_config; el dibujo de la tarjeta lo hace el navegador. Los valores por defecto viven en el frontend: aquí solo
// se valida lo que llega, para no guardar basura ni textos desmedidos.
type BirthdayCardTemplate struct {
	// Design: diseño de fondo integrado, o "custom" para la imagen subida por el estudio.
	Design      string `json:"design"`
	Font        string `json:"font"`
	AccentColor string `json:"accent_color"`
	TitleColor  string `json:"title_color"`
	TextColor   string `json:"text_color"`
	Title       string `json:"title"`
	// Message admite los campos {gerente} y {empresa}.
	Message   string `json:"message"`
	Signature string `json:"signature"`
	ShowLogo  bool   `json:"show_logo"`
}

// BirthdayCardData es lo que recibe la pantalla: la plantilla guardada (nil si aún no se personalizó) y los datos
// del estudio que la tarjeta necesita.
type BirthdayCardData struct {
	// Design: el diseño libre guardado por el editor (nil si el estudio aún no lo usó).
	Design *CardDesign `json:"design"`
	// Template: el diseño antiguo de plantilla fija; solo se devuelve si no hay Design, para convertirlo al abrir el editor.
	Template      *BirthdayCardTemplate `json:"template"`
	BackgroundURL string                `json:"background_url"`
	LogoURL       string                `json:"logo_url"`
	FirmName      string                `json:"firm_name"`
}

var (
	birthdayCardDesigns = map[string]bool{"globos": true, "confeti": true, "elegante": true, "minimal": true, "verde": true, "custom": true}
	birthdayCardFonts   = map[string]bool{"moderna": true, "clasica": true, "manuscrita": true, "redonda": true}
	hexColorRe          = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

const (
	birthdayCardTitleMax     = 80
	birthdayCardMessageMax   = 400
	birthdayCardSignatureMax = 120
)

// Validate normaliza (recorta espacios) y valida la plantilla.
func (t *BirthdayCardTemplate) Validate() error {
	t.Design = strings.TrimSpace(t.Design)
	t.Font = strings.TrimSpace(t.Font)
	t.Title = strings.TrimSpace(t.Title)
	t.Message = strings.TrimSpace(t.Message)
	t.Signature = strings.TrimSpace(t.Signature)
	if !birthdayCardDesigns[t.Design] {
		return errors.New("diseño de fondo no válido")
	}
	if !birthdayCardFonts[t.Font] {
		return errors.New("tipografía no válida")
	}
	for name, c := range map[string]string{"acento": t.AccentColor, "del título": t.TitleColor, "del texto": t.TextColor} {
		if !hexColorRe.MatchString(c) {
			return fmt.Errorf("el color %s no es válido", name)
		}
	}
	if utf8.RuneCountInString(t.Title) > birthdayCardTitleMax {
		return fmt.Errorf("el título admite hasta %d caracteres", birthdayCardTitleMax)
	}
	if utf8.RuneCountInString(t.Message) > birthdayCardMessageMax {
		return fmt.Errorf("el mensaje admite hasta %d caracteres", birthdayCardMessageMax)
	}
	if utf8.RuneCountInString(t.Signature) > birthdayCardSignatureMax {
		return fmt.Errorf("la firma admite hasta %d caracteres", birthdayCardSignatureMax)
	}
	return nil
}

type BirthdayCardService struct{}

func NewBirthdayCardService() *BirthdayCardService { return &BirthdayCardService{} }

// Get devuelve la plantilla guardada (nil si nunca se guardó o si el JSON guardado ya no sirve) más los datos del estudio.
func (s *BirthdayCardService) Get() (*BirthdayCardData, error) {
	cfg, err := NewConfigService().GetFirmConfig()
	if err != nil {
		return nil, err
	}
	out := &BirthdayCardData{BackgroundURL: cfg.BirthdayCardBgURL, LogoURL: cfg.LogoURL, FirmName: cfg.Name}
	if raw := strings.TrimSpace(cfg.BirthdayCardTemplateJSON); raw != "" {
		var head struct {
			Version int `json:"version"`
		}
		if json.Unmarshal([]byte(raw), &head) == nil && head.Version == cardDesignVersion {
			var d CardDesign
			if json.Unmarshal([]byte(raw), &d) == nil && d.Validate() == nil {
				out.Design = &d
			}
		} else {
			var t BirthdayCardTemplate
			if json.Unmarshal([]byte(raw), &t) == nil && t.Validate() == nil {
				out.Template = &t
			}
		}
	}
	return out, nil
}

// SaveDesign valida y guarda el diseño global de la tarjeta.
func (s *BirthdayCardService) SaveDesign(d CardDesign) (*BirthdayCardData, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	if len(raw) > cardMaxJSONBytes {
		return nil, errors.New("el diseño es demasiado grande")
	}
	if _, err := NewConfigService().GetFirmConfig(); err != nil { // garantiza que exista el registro
		return nil, err
	}
	if err := database.DB.Model(&firmConfigRow{}).Where("1 = 1").Update("birthday_card_template_json", string(raw)).Error; err != nil {
		return nil, err
	}
	return s.Get()
}

// SetBackground guarda la URL de la imagen de fondo propia.
func (s *BirthdayCardService) SetBackground(url string) (*BirthdayCardData, error) {
	if _, err := NewConfigService().GetFirmConfig(); err != nil { // garantiza que exista el registro
		return nil, err
	}
	if err := database.DB.Model(&firmConfigRow{}).Where("1 = 1").Update("birthday_card_bg_url", url).Error; err != nil {
		return nil, err
	}
	return s.Get()
}

// firmConfigRow apunta a la tabla firm_config solo para actualizar columnas sueltas sin tocar el resto del registro.
type firmConfigRow struct{}

func (firmConfigRow) TableName() string { return "firm_config" }

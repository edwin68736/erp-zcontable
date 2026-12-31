package services

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// Diseño libre de la tarjeta de cumpleaños (versión 2): un fondo y una lista de elementos (textos, imágenes, formas)
// que el estudio acomoda en el editor. El dibujo lo hace el navegador; aquí solo se valida lo que llega para no
// guardar basura, textos desmedidos ni rutas de archivo ajenas.

const (
	cardDesignVersion  = 2
	cardMaxElements    = 120
	cardMaxJSONBytes   = 120 * 1024
	cardCanvasSize     = 1080
	cardMaxTextRunes   = 600
	cardMaxLabelRunes  = 40
	cardAssetURLPrefix = "/storage/firm/birthday_"
)

type CardBackground struct {
	// Kind: color | gradient | image.
	Kind   string  `json:"kind"`
	Color  string  `json:"color"`
	Color2 string  `json:"color2,omitempty"`
	Angle  float64 `json:"angle,omitempty"`
	Src    string  `json:"src,omitempty"`
}

type CardElement struct {
	ID string `json:"id"`
	// Type: text | image | logo | rect | ellipse | balloon | star | confetti.
	Type     string  `json:"type"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Rotation float64 `json:"rotation"`
	Opacity  float64 `json:"opacity"`
	Locked   bool    `json:"locked,omitempty"`

	// Texto. Admite los campos {gerente} y {empresa}.
	Text       string  `json:"text,omitempty"`
	Font       string  `json:"font,omitempty"`
	Size       float64 `json:"size,omitempty"`
	Bold       bool    `json:"bold,omitempty"`
	Italic     bool    `json:"italic,omitempty"`
	Align      string  `json:"align,omitempty"`
	Color      string  `json:"color,omitempty"`
	LineHeight float64 `json:"line_height,omitempty"`
	Autofit    bool    `json:"autofit,omitempty"`
	// Editable: se puede ajustar al generar cada tarjeta (no cambia el diseño guardado).
	Editable bool   `json:"editable,omitempty"`
	Label    string `json:"label,omitempty"`

	// Formas.
	Fill        string  `json:"fill,omitempty"`
	Stroke      string  `json:"stroke,omitempty"`
	StrokeWidth float64 `json:"stroke_width,omitempty"`
	Radius      float64 `json:"radius,omitempty"`

	// Imagen.
	Src string `json:"src,omitempty"`
	Fit string `json:"fit,omitempty"`

	// Confeti.
	Count int `json:"count,omitempty"`
	Seed  int `json:"seed,omitempty"`
}

type CardDesign struct {
	Version    int            `json:"version"`
	Background CardBackground `json:"background"`
	Elements   []CardElement  `json:"elements"`
}

var (
	cardElementTypes = map[string]bool{"text": true, "image": true, "logo": true, "rect": true, "ellipse": true, "balloon": true, "star": true, "confetti": true}
	cardDesignFonts  = map[string]bool{"moderna": true, "clasica": true, "manuscrita": true, "redonda": true, "impacto": true, "palatino": true}
	cardAligns       = map[string]bool{"left": true, "center": true, "right": true}
)

func cardNum(name string, v, min, max float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < min || v > max {
		return fmt.Errorf("%s fuera de rango", name)
	}
	return nil
}

func cardColor(name, c string, allowEmpty bool) error {
	if c == "" && allowEmpty {
		return nil
	}
	if !hexColorRe.MatchString(c) {
		return fmt.Errorf("el color %s no es válido", name)
	}
	return nil
}

func cardSrc(src string) error {
	if !strings.HasPrefix(src, cardAssetURLPrefix) || strings.Contains(src, "..") || strings.ContainsAny(src, "\\?#") || len(src) > 200 {
		return errors.New("imagen no válida: súbala desde el editor")
	}
	return nil
}

// Validate normaliza y valida el diseño.
func (d *CardDesign) Validate() error {
	if d.Version != cardDesignVersion {
		return errors.New("versión de diseño no válida")
	}
	b := &d.Background
	switch b.Kind {
	case "color":
		if err := cardColor("de fondo", b.Color, false); err != nil {
			return err
		}
	case "gradient":
		if err := cardColor("de fondo", b.Color, false); err != nil {
			return err
		}
		if err := cardColor("del degradado", b.Color2, false); err != nil {
			return err
		}
		if err := cardNum("ángulo del fondo", b.Angle, -360, 360); err != nil {
			return err
		}
	case "image":
		if err := cardSrc(b.Src); err != nil {
			return err
		}
		if b.Color != "" {
			if err := cardColor("de fondo", b.Color, true); err != nil {
				return err
			}
		}
	default:
		return errors.New("fondo no válido")
	}
	if len(d.Elements) > cardMaxElements {
		return fmt.Errorf("la tarjeta admite hasta %d elementos", cardMaxElements)
	}
	seen := map[string]bool{}
	for i := range d.Elements {
		e := &d.Elements[i]
		if e.ID == "" || len(e.ID) > 40 || seen[e.ID] {
			return errors.New("elemento sin identificador válido")
		}
		seen[e.ID] = true
		if !cardElementTypes[e.Type] {
			return errors.New("tipo de elemento no válido")
		}
		for name, v := range map[string]float64{"posición": e.X, "posición ": e.Y} {
			if err := cardNum(name, v, -3000, 4000); err != nil {
				return err
			}
		}
		if err := cardNum("ancho", e.W, 1, 4000); err != nil {
			return err
		}
		if err := cardNum("alto", e.H, 1, 4000); err != nil {
			return err
		}
		if err := cardNum("rotación", e.Rotation, -720, 720); err != nil {
			return err
		}
		if err := cardNum("opacidad", e.Opacity, 0, 1); err != nil {
			return err
		}
		switch e.Type {
		case "text":
			e.Text = strings.TrimSpace(e.Text)
			e.Label = strings.TrimSpace(e.Label)
			if utf8.RuneCountInString(e.Text) > cardMaxTextRunes {
				return fmt.Errorf("un texto admite hasta %d caracteres", cardMaxTextRunes)
			}
			if utf8.RuneCountInString(e.Label) > cardMaxLabelRunes {
				return fmt.Errorf("el nombre de un texto admite hasta %d caracteres", cardMaxLabelRunes)
			}
			if !cardDesignFonts[e.Font] {
				return errors.New("tipografía no válida")
			}
			if !cardAligns[e.Align] {
				return errors.New("alineación no válida")
			}
			if err := cardNum("tamaño de letra", e.Size, 8, 400); err != nil {
				return err
			}
			if e.LineHeight != 0 {
				if err := cardNum("interlineado", e.LineHeight, 0.8, 3); err != nil {
					return err
				}
			}
			if err := cardColor("del texto", e.Color, false); err != nil {
				return err
			}
		case "image":
			if err := cardSrc(e.Src); err != nil {
				return err
			}
			if e.Fit != "cover" && e.Fit != "contain" {
				return errors.New("ajuste de imagen no válido")
			}
		case "rect", "ellipse", "star", "balloon":
			if err := cardColor("de relleno", e.Fill, e.Type != "balloon" && e.Type != "star"); err != nil {
				return err
			}
			if err := cardColor("del borde", e.Stroke, true); err != nil {
				return err
			}
			if err := cardNum("grosor del borde", e.StrokeWidth, 0, 100); err != nil {
				return err
			}
			if err := cardNum("redondeo", e.Radius, 0, 1000); err != nil {
				return err
			}
		case "confetti":
			if e.Count < 1 || e.Count > 300 {
				return errors.New("cantidad de confeti fuera de rango")
			}
			if e.Seed < 0 || e.Seed > 1_000_000 {
				return errors.New("semilla de confeti fuera de rango")
			}
		}
	}
	return nil
}

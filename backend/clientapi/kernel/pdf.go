package kernel

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // decodificadores que acepta NormalizeImage
	_ "image/jpeg"
	"image/png"
	"math"
	"strings"

	"github.com/go-pdf/fpdf"
)

// PDFCompress comprime los flujos del PDF. Las pruebas lo apagan para poder leer el texto dentro del archivo.
var PDFCompress = true

// RGB color de la paleta del PDF.
type RGB [3]int

// Paleta de la liquidación del estudio (la misma del PDF del ERP, diseño V2).
var (
	PDFNavy      = RGB{11, 46, 99}
	PDFBlue      = RGB{29, 99, 181}
	PDFGreen     = RGB{0, 169, 79}
	PDFGreenSoft = RGB{233, 247, 240}
	PDFGreenDark = RGB{4, 122, 66}
	PDFBlueSoft  = RGB{238, 244, 252}
	PDFBorder    = RGB{221, 229, 239}
	PDFBg        = RGB{245, 248, 252}
	PDFText      = RGB{15, 23, 42}
	PDFMuted     = RGB{100, 116, 139}
	PDFWhite     = RGB{255, 255, 255}
	PDFRed       = RGB{185, 28, 28}
)

// PDFDoc documento A4 vertical con las utilidades que comparten los PDF del módulo (liquidación y estado de cuenta). Los
// textos se escriben en UTF-8 normal: T() los pasa a la codificación de las fuentes estándar de PDF (tildes y ñ incluidas).
type PDFDoc struct {
	*fpdf.Fpdf
	tr    func(string) string
	imgN  int
	W, LM float64 // ancho útil y margen izquierdo (mm)
}

const (
	pdfMargin     = 10.0
	pdfBottomGap  = 16.0
	pdfPageWidth  = 210.0
	pdfPageHeight = 297.0
)

// NewPDFDoc crea el documento. footerLeft va en el pie de cada página, seguido de «Página X de Y».
func NewPDFDoc(title, footerLeft string) *PDFDoc {
	f := fpdf.New("P", "mm", "A4", "")
	f.SetCompression(PDFCompress)
	f.SetMargins(pdfMargin, pdfMargin, pdfMargin)
	f.SetAutoPageBreak(true, pdfBottomGap)
	d := &PDFDoc{Fpdf: f, tr: f.UnicodeTranslatorFromDescriptor(""), W: pdfPageWidth - 2*pdfMargin, LM: pdfMargin}
	f.SetTitle(d.tr(title), false)
	f.SetCreator("ZContable", false)
	f.AliasNbPages("")
	foot := d.tr(footerLeft)
	f.SetFooterFunc(func() {
		f.SetY(-12)
		f.SetFont("Helvetica", "", 7)
		d.Text(PDFMuted)
		f.CellFormat(0, 5, foot+"   |   "+d.tr("Página")+" "+fmt.Sprint(f.PageNo())+" de {nb}", "", 0, "C", false, 0, "")
	})
	f.AddPage()
	return d
}

// T convierte UTF-8 a la codificación de las fuentes estándar.
func (d *PDFDoc) T(s string) string { return d.tr(s) }

// Text, Fill y Draw fijan los colores de texto, relleno y trazo.
func (d *PDFDoc) Text(c RGB) { d.SetTextColor(c[0], c[1], c[2]) }
func (d *PDFDoc) Fill(c RGB) { d.SetFillColor(c[0], c[1], c[2]) }
func (d *PDFDoc) Draw(c RGB) { d.SetDrawColor(c[0], c[1], c[2]) }

// Font fija fuente (Helvetica) con estilo "" o "B".
func (d *PDFDoc) Font(style string, size float64) { d.SetFont("Helvetica", style, size) }

// Need pasa a una página nueva si no caben h milímetros más.
func (d *PDFDoc) Need(h float64) {
	if d.GetY()+h > pdfPageHeight-pdfBottomGap {
		d.AddPage()
	}
}

// Cell escribe una celda de una línea (el texto se recorta con «…» si no cabe en w).
func (d *PDFDoc) Cell(w, h float64, s, align string, fill bool) {
	d.CellFormat(w, h, d.Clip(s, w-2), "", 0, align, fill, 0, "")
}

// Clip recorta el texto (ya traducido) para que quepa en w milímetros con la fuente actual.
func (d *PDFDoc) Clip(s string, w float64) string {
	s = d.tr(strings.TrimSpace(s))
	if w <= 0 || d.GetStringWidth(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if d.GetStringWidth(string(r)+"...") <= w {
			return string(r) + "..."
		}
	}
	return string(r)
}

// Wrap parte el texto en líneas que caben en w milímetros con la fuente actual (devuelve texto ya traducido). Respeta los saltos
// de línea del original. (No usa fpdf.SplitText: con fuentes estándar recorre bytes ya traducidos como si fueran UTF-8 y falla
// con las tildes.)
func (d *PDFDoc) Wrap(s string, w float64) []string {
	var out []string
	width := func(t string) float64 { return d.GetStringWidth(d.tr(t)) }
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			continue
		}
		line := ""
		flush := func() {
			if line != "" {
				out = append(out, d.tr(line))
				line = ""
			}
		}
		for _, word := range words {
			cand := word
			if line != "" {
				cand = line + " " + word
			}
			if width(cand) <= w {
				line = cand
				continue
			}
			flush()
			// Palabra más ancha que la línea: se parte por caracteres.
			for width(word) > w && len([]rune(word)) > 1 {
				r := []rune(word)
				n := len(r) - 1
				for n > 1 && width(string(r[:n])) > w {
					n--
				}
				out = append(out, d.tr(string(r[:n])))
				word = string(r[n:])
			}
			line = word
		}
		flush()
	}
	return out
}

// Band banda azul oscuro de sección («Detalle de impuestos», «Honorarios y cargos del estudio»).
func (d *PDFDoc) Band(title string) {
	d.Need(14)
	y := d.GetY()
	d.Fill(PDFNavy)
	d.RoundedRect(d.LM, y, d.W, 7, 1.2, "1234", "F")
	d.SetXY(d.LM+3, y)
	d.Font("B", 9)
	d.Text(PDFWhite)
	d.CellFormat(d.W-6, 7, d.tr(title), "", 0, "L", false, 0, "")
	d.SetY(y + 9)
}

// Image dibuja la imagen (cualquier PNG/JPG/GIF) dentro de la caja maxW×maxH con su esquina en (x, y), sin deformarla.
// Devuelve el tamaño dibujado; (0, 0) si la imagen no sirve (el PDF sale sin ella).
func (d *PDFDoc) Image(data []byte, x, y, maxW, maxH float64) (float64, float64) {
	norm, iw, ih, ok := NormalizeImage(data)
	if !ok {
		return 0, 0
	}
	sc := math.Min(maxW/float64(iw), maxH/float64(ih))
	w, h := float64(iw)*sc, float64(ih)*sc
	d.imgN++
	name := fmt.Sprintf("img%d", d.imgN)
	opt := fpdf.ImageOptions{ImageType: "PNG"}
	d.RegisterImageOptionsReader(name, opt, bytes.NewReader(norm))
	d.ImageOptions(name, x, y, w, h, false, opt, 0, "")
	return w, h
}

// Output entrega los bytes del PDF.
func (d *PDFDoc) Output() ([]byte, error) {
	var buf bytes.Buffer
	if err := d.Fpdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// NormalizeImage decodifica una imagen PNG/JPG/GIF y la vuelve a codificar como PNG opaco (sobre fondo blanco): así el PDF
// nunca falla por un PNG entrelazado, de 16 bits o con transparencia. ok=false si no es una imagen válida.
func NormalizeImage(data []byte) (png8 []byte, w, h int, ok bool) {
	if len(data) == 0 {
		return nil, 0, 0, false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > 40_000_000 {
		return nil, 0, 0, false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, false
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Over)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, 0, 0, false
	}
	return buf.Bytes(), b.Dx(), b.Dy(), true
}

// PDFMoney importe como «S/ 1,234.50».
func PDFMoney(v float64) string {
	v = math.Round(v*100) / 100
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%.2f", v)
	intPart, dec := s[:len(s)-3], s[len(s)-2:]
	var b strings.Builder
	for i, ch := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	out := "S/ " + b.String() + "." + dec
	if neg {
		out = "-" + out
	}
	return out
}

// PDFDate fecha «d/mm/aaaa» a partir de AAAA-MM-DD (o de un instante ya en texto ISO).
func PDFDate(iso string) string {
	if len(iso) >= 10 && iso[4] == '-' && iso[7] == '-' {
		d := strings.TrimLeft(iso[8:10], "0")
		if d == "" {
			d = "0"
		}
		return d + "/" + iso[5:7] + "/" + iso[0:4]
	}
	return iso
}

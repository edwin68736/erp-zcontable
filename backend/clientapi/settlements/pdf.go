package settlements

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"strings"

	"miappfiber/clientapi/kernel"
	"miappfiber/clientapi/rules"
	"miappfiber/clientapi/store"
)

// ErrNotFound la liquidación no existe, es de otra empresa o no es visible para el cliente (borrador o anulada).
var ErrNotFound = errors.New("liquidación no disponible")

// PDFPath ruta interna (dentro de la carpeta privada) del PDF guardado al emitir la liquidación (D-40).
func PDFPath(companyID, id uint) string { return fmt.Sprintf("settlements/%d/%d.pdf", companyID, id) }

// pdfInput todo lo que necesita el dibujo; el armado de los datos y el dibujo van separados para poder probarlos.
type pdfInput struct {
	Firm       kernel.Firm
	Pay        kernel.PayBlock
	Number     string
	Client     string
	ClientRUC  string
	Period     string
	IssuedAt   string // AAAA-MM-DD
	Lines      []lineRow
	Taxes      *rules.Taxes
	Honorarios float64
}

// BuildPDF genera el PDF de una liquidación VISIBLE de la empresa. Contiene dos bloques separados: «Detalle de impuestos»
// (informativo: se pagan en SUNAT y nunca suma a lo que se debe al estudio) y «Honorarios y cargos del estudio» (lo único que
// se paga al estudio, con sus cuentas y QR). No incluye notas internas.
func BuildPDF(d *kernel.Deps, companyID, id uint) ([]byte, error) {
	r := NewReader(d.DB)
	s, err := r.One(companyID, id)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, ErrNotFound
	}
	co, err := r.Company(companyID)
	if err != nil {
		return nil, err
	}
	if co == nil {
		return nil, ErrNotFound
	}
	lines, err := r.Lines(s.ID)
	if err != nil {
		return nil, err
	}
	firm, err := kernel.LoadFirm(d)
	if err != nil {
		return nil, err
	}
	pay, err := kernel.LoadPayBlock(d, s.PaymentDocumentType)
	if err != nil {
		return nil, err
	}
	in := pdfInput{Firm: firm, Pay: pay, Number: strings.TrimSpace(s.Number), Client: co.BusinessName, ClientRUC: co.RUC,
		Period: periodDTO(s.LiquidationPeriod, s.PeriodLabel).Label, IssuedAt: rules.DateOnly(s.IssueDate), Lines: lines,
		Honorarios: s.TotalHonorarios}
	if in.Number == "" {
		in.Number = "LI-" + strings.ReplaceAll(s.LiquidationPeriod, "-", "")
	}
	if tx, ok := rules.ParseTaxes(s.Pdt621JSON); ok {
		in.Taxes = &tx
	}
	return renderPDF(d, in)
}

// EnsurePDF entrega el PDF guardado al emitir; si falta (la liquidación se emitió antes de existir esta función, o el guardado
// falló) lo genera ahora y lo guarda para la próxima vez.
func EnsurePDF(d *kernel.Deps, companyID, id uint) ([]byte, error) {
	rel := PDFPath(companyID, id)
	if d.Files.Enabled() {
		if b, err := d.Files.Read(rel); err == nil && bytes.HasPrefix(b, []byte("%PDF")) {
			// Antes de entregar el guardado se confirma que la liquidación siga visible para esa empresa.
			if s, err := NewReader(d.DB).One(companyID, id); err != nil {
				return nil, err
			} else if s == nil {
				return nil, ErrNotFound
			}
			return b, nil
		}
	}
	b, err := BuildPDF(d, companyID, id)
	if err != nil {
		return nil, err
	}
	if d.Files.Enabled() {
		if e := d.Files.Save(rel, b); e != nil {
			log.Printf("clientapi: no se pudo guardar el PDF de la liquidación %d: %v", id, e)
		}
	}
	return b, nil
}

// OnIssued gancho que el ERP dispara cuando una liquidación pasa a «emitida» (D-40): genera el PDF y lo guarda en la carpeta
// privada, y deja el aviso «Nueva liquidación» en la bandeja de la empresa. NUNCA propaga errores ni pánicos: si algo falla se
// registra y la emisión del ERP sigue intacta (el PDF se generará bajo demanda cuando el cliente lo pida). Es idempotente: emitir
// otra vez (tras revertir) vuelve a guardar el PDF y no repite el aviso.
func OnIssued(d *kernel.Deps, companyID, id uint) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("clientapi: liquidación %d emitida: error inesperado en el gancho: %v", id, rec)
		}
	}()
	s, err := NewReader(d.DB).One(companyID, id)
	if err != nil || s == nil {
		if err != nil {
			log.Printf("clientapi: liquidación %d emitida: %v", id, err)
		}
		return
	}
	if d.Files.Enabled() {
		if b, err := BuildPDF(d, companyID, id); err != nil {
			log.Printf("clientapi: no se pudo generar el PDF de la liquidación %d: %v", id, err)
		} else if err := d.Files.Save(PDFPath(companyID, id), b); err != nil {
			log.Printf("clientapi: no se pudo guardar el PDF de la liquidación %d: %v", id, err)
		}
	}
	key := fmt.Sprintf("liq:%d", id)
	n := store.ClientNotification{CompanyID: companyID, Kind: store.NotifLiquidacion, Title: "Nueva liquidación disponible",
		Body:    "Ya puede revisar su liquidación de " + periodDTO(s.LiquidationPeriod, s.PeriodLabel).Label + " en la app.",
		RefType: "settlement", RefID: fmt.Sprint(id), DedupeKey: &key, CreatedAt: d.Now()}
	if _, err := store.Notify(d.DB, &n); err != nil {
		log.Printf("clientapi: no se pudo crear el aviso de la liquidación %d: %v", id, err)
	}
}

// ---------- dibujo ----------

var recommendations = []string{
	"Hacer entrega de sus documentos como máximo el día 3 de cada mes para la declaración de impuestos y envío de su liquidación de Impuestos.",
	"Solicitar Facturas por todas las compras realizadas",
	"Realizar pagos a través del sistema financiero siempre que las compras superen 500 dólares \"o\" 2000 soles",
	"Cuando compre materiales, materia prima etc. solicitar guía de remisión remitente muy aparte de factura",
	"Boletas superiores a S/ 700 soles llenar datos completos como Apellidos y nombres, DNI y/o RUC, Dirección",
	"Si cuenta con fraccionamiento aprobado pague según el cronograma aprobado caso contrario se pierde",
	"Si compra activos fijos comuníquese con nosotros para su activación y depreciación correspondiente",
	"La recepción de RH más de 2 veces constituye subordinación lo que implica que debe de estar en planilla",
	"Pague sus tributos y sus contribuciones en el plazo establecido evite pagar multas e intereses.",
	"Los Aportes de los trabajadores a la Afp´s se pagan cada 5 días hábiles de cada mes.",
	"Evite enviar documentos, fotos de facturas, boletas etc. a celulares que no pertenezcan al estudio no nos hacemos responsable de ello.",
}

const taxNotice = "Estos impuestos se pagan en SUNAT, no al estudio. Se muestran solo para su información y no forman parte de lo que se debe al estudio."

func renderPDF(_ *kernel.Deps, in pdfInput) ([]byte, error) {
	firmName := in.Firm.Name
	if firmName == "" {
		firmName = "Estudio contable"
	}
	d := kernel.NewPDFDoc("Liquidación "+in.Number, firmName+"   |   Liquidación "+in.Number)
	drawHeader(d, in, firmName)
	drawInfoStrip(d, in)

	// Saludo
	d.Font("", 7.6)
	intro := d.Wrap("Ante todo saludarlo, la presente es para informarle el detalle de compras y ventas del mes, además de los impuestos a pagar.", d.W-10)
	h := float64(len(intro))*4 + 3
	y := d.GetY()
	d.Fill(kernel.PDFBg)
	d.Rect(d.LM, y, d.W, h, "F")
	d.Fill(kernel.PDFBlue)
	d.Rect(d.LM, y, 1, h, "F")
	d.Text(kernel.PDFText)
	for i, l := range intro {
		d.SetXY(d.LM+5, y+1.5+float64(i)*4)
		d.CellFormat(d.W-10, 4, l, "", 0, "L", false, 0, "")
	}
	d.SetY(y + h + 4)

	if in.Taxes != nil {
		drawTaxes(d, *in.Taxes)
	}
	drawFees(d, in)
	kernel.DrawPayBlock(d, in.Pay)
	drawRecommendations(d)
	return d.Output()
}

func drawHeader(d *kernel.PDFDoc, in pdfInput, firmName string) {
	y0 := d.GetY()
	ly := y0
	if len(in.Firm.Logo) > 0 {
		if _, h := d.Image(in.Firm.Logo, d.LM, ly, 48, 13); h > 0 {
			ly += h + 1
		}
	} else {
		d.Font("B", 14)
		d.Text(kernel.PDFGreen)
		d.SetXY(d.LM, ly)
		d.CellFormat(100, 7, d.Clip(firmName, 98), "", 0, "L", false, 0, "")
		ly += 8
	}
	d.Font("", 7.5)
	d.Text(kernel.PDFMuted)
	d.SetXY(d.LM, ly)
	d.CellFormat(100, 4, d.T("Comprometidos con el éxito de tu empresa."), "", 0, "L", false, 0, "")
	ly += 5
	d.Font("", 6.8)
	for _, c := range []string{in.Firm.Address, in.Firm.Phone, in.Firm.Email} {
		if c == "" {
			continue
		}
		d.SetXY(d.LM, ly)
		d.CellFormat(100, 3.6, d.Clip(c, 98), "", 0, "L", false, 0, "")
		ly += 3.6
	}

	rx := d.LM + d.W
	d.Font("B", 15)
	d.Text(kernel.PDFNavy)
	d.SetXY(rx-90, y0)
	d.CellFormat(90, 6.5, d.T("LIQUIDACIÓN"), "", 0, "R", false, 0, "")
	d.SetXY(rx-90, y0+6.5)
	d.CellFormat(90, 6.5, d.T("DE IMPUESTOS"), "", 0, "R", false, 0, "")
	by := y0 + 15
	bw := 84.0
	d.Fill(kernel.PDFBg)
	d.Draw(kernel.PDFBorder)
	d.RoundedRect(rx-bw, by, bw, 11, 1.2, "1234", "FD")
	d.Line(rx-bw/2, by, rx-bw/2, by+11)
	for i, kv := range [][2]string{{"RUC", in.Firm.RUC}, {"LIQUIDACIÓN N°", in.Number}} {
		x := rx - bw + float64(i)*bw/2
		d.Font("B", 5.6)
		d.Text(kernel.PDFMuted)
		d.SetXY(x+2, by+1.2)
		d.CellFormat(bw/2-4, 3, d.T(kv[0]), "", 0, "L", false, 0, "")
		d.Font("B", 8.6)
		d.Text(kernel.PDFNavy)
		v := kv[1]
		if v == "" {
			v = "-"
		}
		d.SetXY(x+2, by+4.8)
		d.CellFormat(bw/2-4, 5, d.Clip(v, bw/2-5), "", 0, "L", false, 0, "")
	}
	end := ly
	if by+11 > end {
		end = by + 11
	}
	d.SetY(end + 4)
}

func drawInfoStrip(d *kernel.PDFDoc, in pdfInput) {
	y := d.GetY()
	h := 17.0
	d.Fill(kernel.PDFBlueSoft)
	d.Draw(kernel.PDFBorder)
	d.RoundedRect(d.LM, y, d.W, h, 1.5, "1234", "FD")
	cols := [2][2][2]string{
		{{"Cliente", in.Client}, {"RUC", in.ClientRUC}},
		{{"Periodo", in.Period}, {"Fecha de emisión", kernel.PDFDate(in.IssuedAt)}},
	}
	for ci, col := range cols {
		x := d.LM + 4 + float64(ci)*d.W/2
		for ri, kv := range col {
			yy := y + 1.6 + float64(ri)*7.6
			d.Font("B", 5.8)
			d.Text(kernel.PDFMuted)
			d.SetXY(x, yy)
			d.CellFormat(d.W/2-8, 3, d.T(strings.ToUpper(kv[0])), "", 0, "L", false, 0, "")
			d.Font("B", 8)
			d.Text(kernel.PDFText)
			v := kv[1]
			if v == "" {
				v = "-"
			}
			d.SetXY(x, yy+3.2)
			d.CellFormat(d.W/2-8, 4, d.Clip(v, d.W/2-9), "", 0, "L", false, 0, "")
		}
	}
	d.SetY(y + h + 3)
}

func tableHead(d *kernel.PDFDoc, widths []float64, labels []string, rightFrom int) {
	y := d.GetY()
	d.Fill(kernel.PDFBg)
	d.Draw(kernel.PDFBorder)
	d.Rect(d.LM, y, d.W, 5.5, "FD")
	d.Font("B", 6)
	d.Text(kernel.PDFMuted)
	x := d.LM
	for i, l := range labels {
		al := "L"
		if i >= rightFrom {
			al = "R"
		}
		d.SetXY(x+1.5, y)
		d.CellFormat(widths[i]-3, 5.5, d.T(strings.ToUpper(l)), "", 0, al, false, 0, "")
		x += widths[i]
	}
	d.SetY(y + 5.5)
}

func drawTaxes(d *kernel.PDFDoc, t rules.Taxes) {
	d.Band("Detalle de impuestos")
	rows := [][2]string{
		{"Ventas netas (base imponible)", kernel.PDFMoney(t.SalesBase)},
		{"Compras (base imponible)", kernel.PDFMoney(t.PurchasesBase)},
		{"IGV del mes", kernel.PDFMoney(t.IGV)},
		{"Impuesto a la renta del mes", kernel.PDFMoney(t.IncomeTax)},
	}
	if t.Others > 0 {
		rows = append(rows, [2]string{"Otros impuestos del mes", kernel.PDFMoney(t.Others)})
	}
	d.Need(float64(len(rows))*5.5 + 30)
	w := []float64{d.W - 50, 50}
	tableHead(d, w, []string{"Concepto", "Monto"}, 1)
	for _, r := range rows {
		y := d.GetY()
		d.Draw(kernel.PDFBorder)
		d.Rect(d.LM, y, d.W, 5.5, "D")
		d.Font("", 7.4)
		d.Text(kernel.PDFText)
		d.SetXY(d.LM+1.5, y)
		d.CellFormat(w[0]-3, 5.5, d.T(r[0]), "", 0, "L", false, 0, "")
		d.CellFormat(w[1]-3, 5.5, r[1], "", 0, "R", false, 0, "")
		d.SetY(y + 5.5)
	}
	y := d.GetY()
	d.Fill(kernel.PDFGreenSoft)
	d.Draw(kernel.PDFBorder)
	d.Rect(d.LM, y, d.W, 6.5, "FD")
	d.Font("B", 7.6)
	d.Text(kernel.PDFGreenDark)
	d.SetXY(d.LM+1.5, y)
	d.CellFormat(w[0]-3, 6.5, d.T("Total de impuestos del mes (se pagan en SUNAT)"), "", 0, "L", false, 0, "")
	d.CellFormat(w[1]-3, 6.5, kernel.PDFMoney(t.Total), "", 0, "R", false, 0, "")
	d.SetY(y + 8)
	d.Font("", 7)
	d.Text(kernel.PDFMuted)
	for _, l := range d.Wrap(taxNotice, d.W) {
		d.SetX(d.LM)
		d.CellFormat(d.W, 3.8, l, "", 1, "L", false, 0, "")
	}
	d.Ln(3)
}

func drawFees(d *kernel.PDFDoc, in pdfInput) {
	d.Need(40)
	d.Band("Honorarios y cargos del estudio")
	w := []float64{d.W - 90, 45, 45}
	tableHead(d, w, []string{"Concepto", "Periodo", "Monto"}, 2)
	n := 0
	for _, ln := range in.Lines {
		if ln.Amount > -rules.Epsilon && ln.Amount < rules.Epsilon {
			continue
		}
		n++
		d.Font("", 7.4)
		concept := d.Wrap(ln.Concept, w[0]-3)
		if len(concept) == 0 {
			concept = []string{"-"}
		}
		if len(concept) > 3 {
			concept = concept[:3]
		}
		rh := float64(len(concept))*3.8 + 1.8
		d.Need(rh + 14)
		y := d.GetY()
		d.Draw(kernel.PDFBorder)
		d.Rect(d.LM, y, d.W, rh, "D")
		d.Text(kernel.PDFText)
		for i, l := range concept {
			d.SetXY(d.LM+1.5, y+0.9+float64(i)*3.8)
			d.CellFormat(w[0]-3, 3.8, l, "", 0, "L", false, 0, "")
		}
		per := strings.TrimSpace(ln.PeriodYM)
		if per == "" {
			per = "-"
		}
		d.SetXY(d.LM+w[0]+1.5, y+0.9)
		d.CellFormat(w[1]-3, 3.8, d.Clip(per, w[1]-4), "", 0, "L", false, 0, "")
		d.CellFormat(w[2]-3, 3.8, kernel.PDFMoney(ln.Amount), "", 0, "R", false, 0, "")
		d.SetY(y + rh)
	}
	if n == 0 {
		y := d.GetY()
		d.Draw(kernel.PDFBorder)
		d.Rect(d.LM, y, d.W, 5.5, "D")
		d.Font("", 7.4)
		d.Text(kernel.PDFText)
		d.SetXY(d.LM+1.5, y)
		d.CellFormat(d.W-3, 5.5, d.T("Sin líneas."), "", 0, "L", false, 0, "")
		d.SetY(y + 5.5)
	}
	d.Need(16)
	y := d.GetY() + 2
	d.Fill(kernel.PDFGreen)
	d.RoundedRect(d.LM, y, d.W, 8, 1.2, "1234", "F")
	d.Font("B", 9)
	d.Text(kernel.PDFWhite)
	d.SetXY(d.LM+3, y)
	d.CellFormat(d.W-70, 8, d.T("Total honorarios a pagar"), "", 0, "L", false, 0, "")
	d.CellFormat(64, 8, kernel.PDFMoney(in.Honorarios), "", 0, "R", false, 0, "")
	d.SetY(y + 11)
}

func drawRecommendations(d *kernel.PDFDoc) {
	d.Need(30)
	d.Font("B", 8)
	d.Text(kernel.PDFNavy)
	d.SetX(d.LM)
	d.CellFormat(d.W, 5, d.T("Recomendaciones tributarias"), "", 1, "L", false, 0, "")
	d.Font("", 6.8)
	d.Text(kernel.PDFText)
	for i, r := range recommendations {
		lines := d.Wrap(fmt.Sprintf("%d. %s", i+1, r), d.W-4)
		d.Need(float64(len(lines))*3.5 + 1)
		for _, l := range lines {
			d.SetX(d.LM + 2)
			d.CellFormat(d.W-4, 3.5, l, "", 1, "L", false, 0, "")
		}
		d.Ln(0.6)
	}
}

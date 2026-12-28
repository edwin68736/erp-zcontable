package statement

import (
	"strconv"
	"strings"
	"time"

	"miappfiber/clientapi/kernel"
)

// buildPDF arma el PDF del estado de cuenta del periodo. found=false si la empresa no existe.
func (h *Handler) buildPDF(companyID uint, period PeriodDTO, from, to time.Time) ([]byte, bool, error) {
	st, found, err := h.compute(companyID, from, to)
	if err != nil || !found {
		return nil, found, err
	}
	firm, err := kernel.LoadFirm(h.d)
	if err != nil {
		return nil, true, err
	}
	pt, err := h.r.DefaultPayType(companyID)
	if err != nil {
		return nil, true, err
	}
	pay, err := kernel.LoadPayBlock(h.d, pt)
	if err != nil {
		return nil, true, err
	}
	b, err := renderStatement(firm, pay, st, period)
	return b, true, err
}

func num(s string) string {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	return strings.TrimPrefix(kernel.PDFMoney(v), "S/ ")
}

func renderStatement(firm kernel.Firm, pay kernel.PayBlock, st computed, period PeriodDTO) ([]byte, error) {
	firmName := firm.Name
	if firmName == "" {
		firmName = "Estudio contable"
	}
	d := kernel.NewPDFDoc("Estado de cuenta "+period.Label, firmName+"   |   Estado de cuenta "+st.Company.BusinessName)

	// Encabezado: logo a la izquierda, título centrado.
	y0 := d.GetY()
	if len(firm.Logo) > 0 {
		d.Image(firm.Logo, d.LM, y0, 40, 12)
	} else {
		d.Font("B", 11)
		d.Text(kernel.PDFGreen)
		d.SetXY(d.LM, y0)
		d.CellFormat(70, 6, d.Clip(firmName, 68), "", 0, "L", false, 0, "")
	}
	d.Font("B", 13)
	p1, p2 := d.T("ESTADO DE "), d.T("CUENTA CLIENTES")
	w1, w2 := d.GetStringWidth(p1), d.GetStringWidth(p2)
	x := d.LM + (d.W-w1-w2)/2
	d.SetXY(x, y0)
	d.Text(kernel.PDFText)
	d.CellFormat(w1, 7, p1, "", 0, "L", false, 0, "")
	d.Text(kernel.PDFGreen)
	d.CellFormat(w2, 7, p2, "", 0, "L", false, 0, "")
	label := "MES"
	if period.Kind == "range" {
		label = "PERÍODO"
	}
	d.Font("B", 9)
	d.Text(kernel.PDFBlue)
	d.SetXY(d.LM, y0+7.5)
	d.CellFormat(d.W, 5, d.T(label+": "+strings.ToUpper(period.Label)), "", 0, "C", false, 0, "")
	d.SetY(y0 + 17)

	// Datos del cliente.
	addr := strings.TrimSpace(st.Company.Address)
	if addr == "" {
		addr = "-"
	}
	for _, kv := range [][2]string{{"RAZON SOCIAL", st.Company.BusinessName}, {"RUC", st.Company.RUC}, {"DIRECCION", addr}} {
		d.Font("B", 7.8)
		d.Text(kernel.PDFText)
		d.SetX(d.LM)
		d.CellFormat(30, 5, kv[0], "", 0, "L", false, 0, "")
		d.Font("", 7.8)
		d.CellFormat(d.W-30, 5, d.Clip(kv[1], d.W-32), "", 1, "L", false, 0, "")
	}
	d.Ln(3)

	drawSummary(d, st.Summary, period)

	// Tabla de movimientos.
	cols := []struct {
		label string
		w     float64
		right bool
	}{{"FECHA", 17, false}, {"TIPO", 13, false}, {"NRO DOCUMENTO", 24, false}, {"DETALLE", 50, false},
		{"MÉTODO", 18, false}, {"COD. OPERACIÓN", 18, false}, {"CARGO", 16, true}, {"ABONO", 16, true}, {"SALDO", 18, true}}
	head := func() {
		y := d.GetY()
		d.Fill(kernel.RGB{102, 112, 128})
		d.Rect(d.LM, y, d.W, 7, "F")
		d.Font("B", 5.6)
		d.Text(kernel.PDFWhite)
		xx := d.LM
		for _, c := range cols {
			al := "C"
			if c.right {
				al = "R"
			}
			d.SetXY(xx+0.8, y)
			d.CellFormat(c.w-1.6, 7, d.T(c.label), "", 0, al, false, 0, "")
			xx += c.w
		}
		d.SetY(y + 7)
	}
	d.Need(30)
	head()
	if len(st.Rows) == 0 {
		d.Font("", 7.5)
		d.Text(kernel.PDFMuted)
		d.SetX(d.LM)
		d.CellFormat(d.W, 8, d.T("No hay movimientos en este periodo."), "B", 1, "C", false, 0, "")
	}
	for i, m := range st.Rows {
		d.Font("", 6.5)
		detail := d.Wrap(m.Detail, cols[3].w-1.6)
		if len(detail) == 0 {
			detail = []string{"-"}
		}
		if len(detail) > 3 {
			detail = detail[:3]
		}
		rh := float64(len(detail))*3.4 + 1.6
		if d.GetY()+rh > 297-16-2 {
			d.AddPage()
			head()
		}
		y := d.GetY()
		if i%2 == 1 {
			d.Fill(kernel.RGB{244, 244, 244})
			d.Rect(d.LM, y, d.W, rh, "F")
		}
		d.Draw(kernel.PDFBorder)
		d.Line(d.LM, y+rh, d.LM+d.W, y+rh)
		d.Text(kernel.PDFText)
		kind := "CARGO"
		if m.Kind == "abono" {
			kind = "ABONO"
		}
		cells := []string{kernel.PDFDate(m.Date), kind, deref(m.Number), "", deref(m.Method), deref(m.Reference),
			derefNum(m.Charge), derefNum(m.Payment), num(m.Balance)}
		xx := d.LM
		for ci, c := range cols {
			if ci == 3 {
				for li, l := range detail {
					d.SetXY(xx+0.8, y+0.8+float64(li)*3.4)
					d.CellFormat(c.w-1.6, 3.4, l, "", 0, "L", false, 0, "")
				}
			} else {
				al := "L"
				if c.right {
					al = "R"
				}
				switch {
				case ci == 6 && cells[ci] != "":
					d.Text(kernel.PDFRed)
				case ci == 7 && cells[ci] != "":
					d.Text(kernel.PDFGreenDark)
				default:
					d.Text(kernel.PDFText)
				}
				d.SetXY(xx+0.8, y+0.8)
				d.CellFormat(c.w-1.6, 3.4, d.Clip(cells[ci], c.w-2), "", 0, al, false, 0, "")
			}
			xx += c.w
		}
		d.SetY(y + rh)
	}
	d.Ln(3)
	d.Font("", 6.8)
	d.Text(kernel.PDFMuted)
	for _, l := range d.Wrap("Este estado de cuenta incluye solo los honorarios y cargos del estudio. Los impuestos se pagan en SUNAT y no forman parte de este saldo.", d.W) {
		d.Need(5)
		d.SetX(d.LM)
		d.CellFormat(d.W, 3.6, l, "", 1, "L", false, 0, "")
	}
	d.Ln(2)
	kernel.DrawPayBlock(d, pay)
	return d.Output()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefNum(s *string) string {
	if s == nil {
		return ""
	}
	return num(*s)
}

func drawSummary(d *kernel.PDFDoc, s SummaryDTO, period PeriodDTO) {
	d.Need(30)
	y := d.GetY()
	d.Fill(kernel.RGB{240, 240, 240})
	d.Draw(kernel.PDFBorder)
	d.Rect(d.LM, y, d.W, 6, "FD")
	title := "RESUMEN DEL MES"
	if period.Kind == "range" {
		title = "RESUMEN DEL PERÍODO"
	}
	d.Font("B", 8.5)
	d.Text(kernel.RGB{51, 51, 51})
	d.SetXY(d.LM, y)
	d.CellFormat(d.W, 6, d.T(title), "", 0, "C", false, 0, "")
	y += 6
	cw := d.W / 4
	boxes := []struct {
		label, sub, val string
		fill            kernel.RGB
		fg              kernel.RGB
	}{
		{"SALDO ANTERIOR", "", s.OpeningBalance, kernel.RGB{240, 240, 240}, kernel.PDFText},
		{"ABONOS", "PAGOS REALIZADOS POR EL CLIENTE", s.Payments, kernel.PDFGreen, kernel.PDFGreenDark},
		{"CARGOS", "DEUDAS AL ESTUDIO", s.Charges, kernel.PDFRed, kernel.PDFRed},
		{"SALDO FINAL", "", s.ClosingBalance, kernel.RGB{240, 240, 240}, kernel.PDFText},
	}
	for i, b := range boxes {
		x := d.LM + float64(i)*cw
		colored := b.sub != ""
		d.Draw(kernel.PDFBorder)
		d.Fill(kernel.PDFWhite)
		d.Rect(x, y, cw, 16, "FD")
		d.Fill(b.fill)
		if colored {
			d.Rect(x, y, cw, 4.5, "F")
			d.Font("B", 6)
			d.Text(kernel.PDFWhite)
		} else {
			d.Rect(x, y, cw, 16, "F")
			d.Font("B", 6)
			d.Text(kernel.PDFText)
		}
		d.SetXY(x, y)
		d.CellFormat(cw, 4.5, d.T(b.label), "", 0, "C", false, 0, "")
		if colored {
			d.Font("", 4.6)
			d.Text(kernel.PDFMuted)
			d.SetXY(x, y+4.8)
			d.CellFormat(cw, 3, d.T(b.sub), "", 0, "C", false, 0, "")
		}
		d.Font("B", 10)
		d.Text(b.fg)
		d.SetXY(x, y+8)
		d.CellFormat(cw, 7, d.T("S/ "+num(b.val)), "", 0, "C", false, 0, "")
	}
	d.SetY(y + 19)
}

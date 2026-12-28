package kernel

import (
	"strings"

	"miappfiber/clientapi/store"
)

// Firm identidad del estudio para el encabezado de los PDF. Solo columnas permitidas de firm_config (nunca tokens ni claves).
type Firm struct {
	Name, RUC, Address, Phone, Email string
	Logo                             []byte
}

// LoadFirm lee la identidad del estudio y su logo (de la carpeta pública del ERP).
func LoadFirm(d *Deps) (Firm, error) {
	var row struct {
		Name    string
		RUC     string `gorm:"column:ruc"`
		Address string
		Phone   string
		Email   string
		LogoURL string `gorm:"column:logo_url"`
	}
	if err := d.DB.Table("firm_config").Select("name, ruc, address, phone, email, logo_url").
		Order("id ASC").Limit(1).Scan(&row).Error; err != nil {
		return Firm{}, err
	}
	return Firm{Name: strings.TrimSpace(row.Name), RUC: strings.TrimSpace(row.RUC), Address: strings.TrimSpace(row.Address),
		Phone: strings.TrimSpace(row.Phone), Email: strings.TrimSpace(row.Email),
		Logo: ReadPublicImage(d.Cfg.StoragePath, row.LogoURL)}, nil
}

// PayAccount una cuenta del estudio ya estructurada.
type PayAccount struct {
	Bank, Holder, AccountType, AccountNumber, CCI string
}

// PayBlock los datos de pago que van al pie de los PDF: el juego RH o Factura de firm_config más las cuentas estructuradas.
type PayBlock struct {
	DocType        string // rh | factura
	Accounts       []PayAccount
	LegacyText     string // texto libre de firm_config; solo si no hay cuentas estructuradas
	Observations   string
	WhatsappNotice string
	WhatsappNumber string
	BankLogo       []byte
	QR             []byte
	QRCaption      string
}

// Empty true si no hay nada que mostrar.
func (p PayBlock) Empty() bool {
	return len(p.Accounts) == 0 && p.LegacyText == "" && p.Observations == "" && p.WhatsappNumber == "" && len(p.QR) == 0 && len(p.BankLogo) == 0
}

// NormPayType deja el tipo de cobro en «rh» o «factura».
func NormPayType(t string) string {
	if strings.EqualFold(strings.TrimSpace(t), "factura") {
		return "factura"
	}
	return "rh"
}

// LoadPayBlock arma los datos de pago del juego docType. El QR es el de firm_config; si no hay, el de la primera cuenta
// activa que tenga uno propio.
func LoadPayBlock(d *Deps, docType string) (PayBlock, error) {
	docType = NormPayType(docType)
	var f struct {
		Notice, Bank, Obs, Logo, QR, Caption string
	}
	cols := "statement_whatsapp_notice AS notice, statement_bank_info AS bank, statement_payment_observations AS obs, " +
		"statement_bank_logo_url AS logo, statement_payment_qr_url AS qr, statement_payment_qr_caption AS caption"
	if docType == "factura" {
		cols = "statement_whatsapp_notice_factura AS notice, statement_bank_info_factura AS bank, statement_payment_observations_factura AS obs, " +
			"statement_bank_logo_url_factura AS logo, statement_payment_qr_url_factura AS qr, statement_payment_qr_caption_factura AS caption"
	}
	if err := d.DB.Table("firm_config").Select(cols).Order("id ASC").Limit(1).Scan(&f).Error; err != nil {
		return PayBlock{}, err
	}
	var accs []store.ClientPaymentAccount
	if err := d.DB.Where("document_type = ? AND active = ?", docType, true).Order("sort_order ASC, id ASC").Find(&accs).Error; err != nil {
		return PayBlock{}, err
	}
	var app store.ClientAppSettings
	if err := d.DB.Order("id ASC").Limit(1).Find(&app).Error; err != nil {
		return PayBlock{}, err
	}
	p := PayBlock{DocType: docType, Observations: strings.TrimSpace(f.Obs), WhatsappNotice: strings.TrimSpace(f.Notice),
		WhatsappNumber: strings.TrimSpace(app.WhatsappNumber), QRCaption: strings.TrimSpace(f.Caption),
		BankLogo: ReadPublicImage(d.Cfg.StoragePath, f.Logo), QR: ReadPublicImage(d.Cfg.StoragePath, f.QR)}
	for _, a := range accs {
		p.Accounts = append(p.Accounts, PayAccount{Bank: a.Bank, Holder: a.Holder, AccountType: a.AccountType,
			AccountNumber: a.AccountNumber, CCI: a.CCI})
		if len(p.QR) == 0 && a.QRPath != "" && d.Files.Enabled() {
			if b, err := d.Files.Read(a.QRPath); err == nil {
				p.QR = b
			}
		}
	}
	if len(p.Accounts) == 0 {
		p.LegacyText = strings.TrimSpace(f.Bank)
	}
	if p.QRCaption == "" {
		p.QRCaption = "Paga aquí con Yape"
	}
	return p, nil
}

// DrawPayBlock dibuja el recuadro «Datos de pago» (cuentas, observaciones, WhatsApp y QR) en la posición actual.
func DrawPayBlock(d *PDFDoc, p PayBlock) {
	if p.Empty() {
		return
	}
	const pad = 3.0
	const qrSize = 30.0
	textW := d.W - 2*pad
	if len(p.QR) > 0 {
		textW -= qrSize + 6
	}
	d.Font("", 7.4)
	var lines []string
	for _, a := range p.Accounts {
		head := a.Bank
		if a.AccountType != "" {
			head += " - " + a.AccountType
		}
		if a.Holder != "" {
			head += " - " + a.Holder
		}
		lines = append(lines, d.Wrap(head, textW)...)
		var nums []string
		if a.AccountNumber != "" {
			nums = append(nums, "N° cuenta: "+a.AccountNumber)
		}
		if a.CCI != "" {
			nums = append(nums, "CCI: "+a.CCI)
		}
		if len(nums) > 0 {
			lines = append(lines, d.Wrap(strings.Join(nums, "   "), textW)...)
		}
	}
	if p.LegacyText != "" {
		lines = append(lines, d.Wrap(p.LegacyText, textW)...)
	}
	var obs []string
	if p.Observations != "" {
		obs = d.Wrap("OBS: "+p.Observations, textW)
	}
	var wa []string
	if p.WhatsappNumber != "" || p.WhatsappNotice != "" {
		msg := strings.TrimSpace(p.WhatsappNotice)
		if p.WhatsappNumber != "" {
			if msg != "" {
				msg += " "
			}
			msg += "WhatsApp: " + p.WhatsappNumber
		}
		wa = d.Wrap(msg, textW)
	}
	const lh = 3.9
	titleH := 6.0
	if len(p.BankLogo) > 0 {
		titleH = 10.0
	}
	textH := titleH + float64(len(lines)+len(obs)+len(wa))*lh + 2*pad
	h := textH
	if len(p.QR) > 0 && h < qrSize+10+2*pad {
		h = qrSize + 10 + 2*pad
	}
	d.Need(h + 4)
	x, y := d.LM, d.GetY()
	d.Draw(PDFBorder)
	d.Fill(PDFBg)
	d.RoundedRect(x, y, d.W, h, 1.5, "1234", "FD")
	cy := y + pad
	d.Font("B", 8)
	d.Text(PDFNavy)
	tx := x + pad
	if len(p.BankLogo) > 0 {
		if w, _ := d.Image(p.BankLogo, tx, cy, 22, 8); w > 0 {
			tx += w + 3
		}
	}
	d.SetXY(tx, cy)
	d.CellFormat(textW, titleH-1, d.T("Datos de pago"), "", 0, "L", false, 0, "")
	cy += titleH
	d.Font("", 7.4)
	d.Text(PDFText)
	for _, l := range lines {
		d.SetXY(x+pad, cy)
		d.CellFormat(textW, lh, l, "", 0, "L", false, 0, "")
		cy += lh
	}
	d.Font("B", 7.4)
	for _, l := range obs {
		d.SetXY(x+pad, cy)
		d.CellFormat(textW, lh, l, "", 0, "L", false, 0, "")
		cy += lh
	}
	d.Font("", 7.4)
	d.Text(PDFGreenDark)
	for _, l := range wa {
		d.SetXY(x+pad, cy)
		d.CellFormat(textW, lh, l, "", 0, "L", false, 0, "")
		cy += lh
	}
	if len(p.QR) > 0 {
		qx := x + d.W - pad - qrSize
		d.Image(p.QR, qx, y+pad, qrSize, qrSize)
		d.Font("B", 7)
		d.Text(PDFWhite)
		d.Fill(PDFGreen)
		d.SetXY(qx-2, y+pad+qrSize+2)
		d.CellFormat(qrSize+4, 5, d.Clip(p.QRCaption, qrSize), "", 0, "C", true, 0, "")
	}
	d.SetY(y + h + 3)
}

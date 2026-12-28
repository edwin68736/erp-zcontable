package payinfo

import (
	"net/http"
	"strconv"
	"strings"

	"miappfiber/clientapi/kernel"

	"github.com/gofiber/fiber/v3"
)

// Handler GET /payment-info.
type Handler struct {
	r Reader
	d *kernel.Deps
}

// Register monta GET /payment-info.
func Register(r fiber.Router, d *kernel.Deps) {
	h := &Handler{r: NewReader(d.DB), d: d}
	r.Get("/payment-info", d.Guards.Session, d.Guards.Company, kernel.Audit(d, "payment_info.view"), h.Get)
	r.Get("/payment-info/accounts/:id/qr", d.Guards.Session, d.Guards.Company, h.QR)
}

// QR imagen QR propia de una cuenta activa del estudio (dato de pago que ya ve todo cliente). Requiere sesión y empresa activa.
func (h *Handler) QR(c fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil || id == 0 || !h.d.Files.Enabled() {
		return kernel.NotFound(c)
	}
	rel, err := h.r.AccountQRPath(uint(id))
	if err != nil {
		return kernel.ServerError(c, err)
	}
	if rel == "" {
		return kernel.NotFound(c)
	}
	data, err := h.d.Files.Read(rel)
	if err != nil {
		return kernel.NotFound(c)
	}
	ct := http.DetectContentType(data)
	if ct != "image/jpeg" && ct != "image/png" {
		return kernel.NotFound(c)
	}
	c.Set(fiber.HeaderContentType, ct)
	c.Set(fiber.HeaderCacheControl, "private, max-age=300")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(data)
}

func normType(t string) string {
	if strings.EqualFold(strings.TrimSpace(t), "factura") {
		return "factura"
	}
	return "rh"
}

func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Get datos de pago. Con ?settlement_id= usa el juego (RH o Factura) de ESA liquidación (debe ser visible y de la empresa
// activa; si no, 404); sin él, el tipo de cobro por defecto de la empresa.
func (h *Handler) Get(c fiber.Ctx) error {
	companyID := kernel.CompanyID(c)
	var docType string
	if raw := strings.TrimSpace(c.Query("settlement_id")); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			return kernel.NotFound(c)
		}
		t, ok, err := h.r.SettlementType(companyID, uint(id))
		if err != nil {
			return kernel.ServerError(c, err)
		}
		if !ok {
			return kernel.NotFound(c)
		}
		docType = normType(t)
	} else {
		t, ok, err := h.r.CompanyDefaultType(companyID)
		if err != nil {
			return kernel.ServerError(c, err)
		}
		if !ok {
			return kernel.NotFound(c)
		}
		docType = normType(t)
	}

	firm, err := h.r.Firm()
	if err != nil {
		return kernel.ServerError(c, err)
	}
	accounts, err := h.r.Accounts(docType)
	if err != nil {
		return kernel.ServerError(c, err)
	}
	number, err := h.r.Whatsapp()
	if err != nil {
		return kernel.ServerError(c, err)
	}

	notice, bankInfo, obs, logo, qr, caption := firm.WhatsappNotice, firm.BankInfo, firm.Observations, firm.BankLogoURL, firm.QrURL, firm.QrCaption
	if docType == "factura" {
		notice, bankInfo, obs, logo, qr, caption = firm.WhatsappNoticeFactura, firm.BankInfoFactura, firm.ObservationsFactura,
			firm.BankLogoURLFactura, firm.QrURLFactura, firm.QrCaptionFactura
	}
	out := PaymentInfoDTO{DocumentType: docType, Accounts: make([]AccountDTO, 0, len(accounts)),
		BankLogoURL: logo, Observations: obs}
	for _, a := range accounts {
		dto := AccountDTO{Bank: a.Bank, Holder: a.Holder, AccountType: a.AccountType, AccountNumber: a.AccountNumber, CCI: a.CCI}
		if a.QRPath != "" {
			dto.QRURL = kernel.APIPrefix + "/payment-info/accounts/" + strconv.FormatUint(uint64(a.ID), 10) + "/qr"
		}
		out.Accounts = append(out.Accounts, dto)
	}
	if len(out.Accounts) == 0 {
		out.LegacyText = bankInfo
	}
	if qr != "" {
		out.QR = &QRDTO{URL: qr, Caption: caption}
	}
	if d := digits(number); d != "" {
		out.Whatsapp = &WhatsappDTO{Number: number, Link: "https://wa.me/" + d, Notice: notice}
	}
	return kernel.OK(c, out)
}

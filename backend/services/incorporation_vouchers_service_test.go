package services

import (
	"strings"
	"testing"
	"time"

	"miappfiber/database"
	"miappfiber/models"
)

func TestIncorporationVouchers_ReporteYEnlaceConElERP(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	if err := database.DB.AutoMigrate(&models.TukifacFiscalReceipt{}); err != nil {
		t.Skip("no se pudo migrar comprobantes: ", err)
	}
	f := newFile(t, s, uid, "70000777")
	s.UpdateFile(f.ID, IncorporationUpdateInput{Version: f.Version, Fields: map[string]interface{}{"base_price": 600.0}}, uid)
	if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 200, Method: "yape"}, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPayment(f.ID, IncorporationPaymentInput{Kind: "saldo", Amount: 100, Method: "efectivo", VoucherType: "boleta", VoucherNumber: "B001-55"}, uid); err != nil {
		t.Fatal(err)
	}
	r, err := s.VouchersReport(IncorporationVoucherParams{Kind: "sin_comprobante"})
	if err != nil || r.Total != 1 || r.Rows[0].Amount != 200 || r.Rows[0].FileCode == "" {
		t.Fatalf("sin comprobante: %v %+v", err, r)
	}
	if r, _ = s.VouchersReport(IncorporationVoucherParams{Kind: "sin_vincular"}); r.Total != 1 || r.Rows[0].Voucher != "Boleta B001-55" {
		t.Fatalf("sin vincular: %+v", r)
	}

	// El ERP emite esa boleta para Administración: al completar el comprobante del otro cobro se enlaza.
	rec := models.TukifacFiscalReceipt{ExternalID: "x1", CompanyID: 1, Number: "B001-56", Total: 200, IssueDate: time.Now(), Origin: models.TukifacReceiptOriginIssuedLocal, Area: "administracion", ReconciliationStatus: models.TukifacReceiptPending}
	if err := database.DB.Create(&rec).Error; err != nil {
		t.Fatal(err)
	}
	m, _ := s.GetMoney(f.ID, false)
	if err := s.SetPaymentVoucher(f.ID, m.Payments[0].ID, IncorporationVoucherInput{VoucherType: "boleta", VoucherNumber: "b001-56"}, uid); err != nil {
		t.Fatal(err)
	}
	m, _ = s.GetMoney(f.ID, false)
	if !m.Payments[0].ReceiptLinked || m.Payments[1].ReceiptLinked {
		t.Errorf("enlace: %+v", m.Payments)
	}
	if r, _ = s.VouchersReport(IncorporationVoucherParams{Kind: "sin_comprobante"}); r.Total != 0 {
		t.Errorf("ya tiene comprobante: %+v", r)
	}
	if err := s.SetPaymentVoucher(f.ID, m.Payments[0].ID, IncorporationVoucherInput{VoucherType: "boleta"}, uid); err == nil {
		t.Error("el número es obligatorio")
	}
	if err := s.SetPaymentVoucher(f.ID, 9999, IncorporationVoucherInput{VoucherType: "ticket", VoucherNumber: "1"}, uid); err == nil || !strings.Contains(err.Error(), "no encontrado") {
		t.Errorf("cobro inexistente: %v", err)
	}
}

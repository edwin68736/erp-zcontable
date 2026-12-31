package services

import (
	"strings"
	"testing"

	"miappfiber/database"
	"miappfiber/models"
)

// D12: un cobro «a cuenta de contabilidad» no recibe dinero: crea una deuda en la empresa del ERP.
func TestIncorporationMoney_CobroACuentaDeContabilidad(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	co := rucTestCompany("20123456789", "C901")
	co.BusinessName = "COMERCIAL ANDINA S.A.C."
	if err := database.DB.Create(co).Error; err != nil {
		t.Fatal(err)
	}
	d, err := s.CreateFile(IncorporationCreateInput{PlanCode: "MF", ResponsibleID: uid, CompanyID: &co.ID, Procedure: "Aumento de capital",
		BasePrice: ptrF(800), Applicant: IncorporationApplicantInput{Name: "Rosa Mamani", Document: "11112222"}}, uid)
	if err != nil {
		t.Fatal(err)
	}
	if !catalogHas(s.MoneyCatalogs("MF").PaymentMethods, "cuenta") || catalogHas(s.MoneyCatalogs("MF").Methods, "cuenta") {
		t.Fatal("«a cuenta» es forma de cobro, no de devolución")
	}
	if err := s.AddPayment(d.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 300, Method: "cuenta", VoucherType: "boleta", VoucherNumber: "B1"}, uid); err != nil {
		t.Fatal(err)
	}
	var docs []models.Document
	database.DB.Where("company_id = ?", co.ID).Find(&docs)
	if len(docs) != 1 || docs[0].TotalAmount != 300 || docs[0].Status != "pendiente" || docs[0].Source != "manual" || !strings.Contains(docs[0].Description, "MF-5068") {
		t.Fatalf("deuda en la empresa: %+v", docs)
	}
	m, _ := s.GetMoney(d.ID, false)
	if m.Paid != 300 || m.OnAccount != 300 || m.OnAccountPending != 300 || m.Payments[0].DocumentID != docs[0].ID || m.Payments[0].VoucherType != "" {
		t.Fatalf("dinero: %+v", m)
	}

	// Anular el cobro da de baja la deuda (si Contabilidad aún no la cobró).
	if err := s.VoidPayment(d.ID, m.Payments[0].ID, "Se cobró por Yape", uid); err != nil {
		t.Fatal(err)
	}
	database.DB.First(&docs[0], docs[0].ID)
	if docs[0].Status != "anulado" {
		t.Errorf("la deuda debía anularse: %s", docs[0].Status)
	}

	// Si Contabilidad ya la cobró, no se puede anular desde aquí.
	if err := s.AddPayment(d.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 200, Method: "cuenta"}, uid); err != nil {
		t.Fatal(err)
	}
	m, _ = s.GetMoney(d.ID, false)
	last := m.Payments[len(m.Payments)-1]
	database.DB.Model(&models.Document{}).Where("id = ?", last.DocumentID).Updates(map[string]interface{}{"status": "pagado", "balance_amount": 0})
	if err := s.VoidPayment(d.ID, last.ID, "Error", uid); err == nil || !strings.Contains(err.Error(), "Contabilidad") {
		t.Errorf("no debía anular una deuda ya cobrada: %v", err)
	}
	m, _ = s.GetMoney(d.ID, false)
	if m.OnAccount != 200 || m.OnAccountPending != 0 {
		t.Errorf("la deuda cobrada ya no está pendiente: %+v", m)
	}

	// Sin empresa enlazada o con empresa externa no se puede.
	za := newFile(t, s, uid, "70000009")
	s.UpdateFile(za.ID, IncorporationUpdateInput{Version: za.Version, Fields: map[string]interface{}{"base_price": 500.0}}, uid)
	if err := s.AddPayment(za.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 100, Method: "cuenta"}, uid); err == nil || !strings.Contains(err.Error(), "enlazada") {
		t.Errorf("sin empresa: %v", err)
	}
	ext := rucTestCompany("20987654321", "C902")
	ext.ClientType = models.CompanyClientTypeExterno
	database.DB.Create(ext)
	if _, err := s.LinkCompany(za.ID, ext.ID, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPayment(za.ID, IncorporationPaymentInput{Kind: "adelanto", Amount: 100, Method: "cuenta"}, uid); err == nil || !strings.Contains(err.Error(), "externo") {
		t.Errorf("empresa externa: %v", err)
	}
}

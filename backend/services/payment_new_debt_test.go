package services

// Deuda nueva dentro del pago: se crea y se cobra en la misma transacción (línea «Nueva deuda» del formulario de pago).

import (
	"strings"
	"testing"
	"time"

	"miappfiber/models"

	"gorm.io/gorm"
)

func seedIssuedSettlement(t *testing.T, db *gorm.DB, companyID uint, total float64) (models.TaxSettlement, models.Document) {
	t.Helper()
	ts := models.TaxSettlement{CompanyID: companyID, Status: models.TaxSettlementStatusIssued, LiquidationPeriod: "2026-11", Number: "202611",
		IssueDate: time.Now(), TotalHonorarios: total, TotalGeneral: total}
	if err := db.Create(&ts).Error; err != nil {
		t.Fatal(err)
	}
	doc := models.Document{CompanyID: companyID, TaxSettlementID: &ts.ID, OriginSettlementID: &ts.ID, Type: models.DocumentTypeLiquidacion, Source: "liquidacion",
		Number: "000001", TotalAmount: total, BalanceAmount: total, Status: "pendiente", Description: "Asesoría Contable - 2026-11"}
	if err := db.Create(&doc).Error; err != nil {
		t.Fatal(err)
	}
	id := doc.ID
	if err := db.Create(&models.TaxSettlementLine{TaxSettlementID: ts.ID, LineType: models.TaxSettlementLineDocRef, DocumentID: &id, Concept: doc.Description, Amount: total, SortOrder: 1}).Error; err != nil {
		t.Fatal(err)
	}
	return ts, doc
}

func newDebtLine(desc string, amount float64, period string) PaymentAllocationInput {
	return PaymentAllocationInput{NewDebt: &NewDebtInput{Description: desc, Amount: amount, AccountingPeriod: period}}
}

func TestNewDebt_EnLiquidacionEmitida(t *testing.T) {
	db := setupOverpaymentTestDB(t)
	co := models.Company{RUC: "20910000011", BusinessName: "Nueva Deuda Co"}
	db.Create(&co)
	ts, existing := seedIssuedSettlement(t, db, co.ID, 100)

	id, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 150, Type: "applied", TaxSettlementID: &ts.ID,
		Allocations: []PaymentAllocationInput{{DocumentID: existing.ID, Amount: 100}, newDebtLine("Reposición de clave SOL", 50, "")},
	})
	if err != nil {
		t.Fatalf("CreateFromParams: %v", err)
	}

	var docs []models.Document
	db.Where("company_id = ? AND id <> ?", co.ID, existing.ID).Find(&docs)
	if len(docs) != 1 {
		t.Fatalf("debía crear 1 deuda nueva, hay %d", len(docs))
	}
	d := docs[0]
	if d.Type != models.DocumentTypeLiquidacion || d.Source != "liquidacion" || d.OriginSettlementID == nil || *d.OriginSettlementID != ts.ID ||
		d.TaxSettlementID == nil || *d.TaxSettlementID != ts.ID {
		t.Fatalf("la deuda debía nacer como parte de la liquidación: %+v", d)
	}
	if d.TotalAmount != 50 || d.BalanceAmount != 0 || d.Status != "pagado" || d.Description != "Reposición de clave SOL" || d.AccountingPeriod != "2026-11" {
		t.Fatalf("deuda nueva: total=%v saldo=%v estado=%s desc=%q periodo=%q", d.TotalAmount, d.BalanceAmount, d.Status, d.Description, d.AccountingPeriod)
	}

	var line models.TaxSettlementLine
	if err := db.Where("tax_settlement_id = ? AND document_id = ?", ts.ID, d.ID).First(&line).Error; err != nil {
		t.Fatalf("debía existir la línea de la liquidación: %v", err)
	}
	if line.LineType != models.TaxSettlementLineAdjust || line.Amount != 50 || line.Concept != "Reposición de clave SOL" {
		t.Fatalf("línea: %+v", line)
	}
	var reload models.TaxSettlement
	db.First(&reload, ts.ID)
	if reload.TotalHonorarios != 150 || reload.TotalGeneral != 150 {
		t.Fatalf("el total de la liquidación debía subir a 150: honorarios=%v general=%v", reload.TotalHonorarios, reload.TotalGeneral)
	}

	var applied float64
	var n int64
	db.Model(&models.PaymentAllocation{}).Where("payment_id = ?", id).Count(&n)
	db.Model(&models.PaymentAllocation{}).Where("payment_id = ?", id).Select("COALESCE(SUM(amount),0)").Scan(&applied)
	if n != 2 || applied != 150 {
		t.Fatalf("imputaciones: %d por %v, quería 2 por 150", n, applied)
	}
	var ex models.Document
	db.First(&ex, existing.ID)
	if ex.Status != "pagado" {
		t.Errorf("la deuda existente debía quedar pagada: %s", ex.Status)
	}
}

func TestNewDebt_FallaTodoONada(t *testing.T) {
	db := setupOverpaymentTestDB(t)
	co := models.Company{RUC: "20910000012", BusinessName: "Atomico Co"}
	db.Create(&co)
	ts, existing := seedIssuedSettlement(t, db, co.ID, 100)

	// La línea existente excede su saldo (500 > 100): el pago falla y no debe quedar la deuda nueva ni su línea.
	_, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 550, Type: "applied", TaxSettlementID: &ts.ID,
		Allocations: []PaymentAllocationInput{{DocumentID: existing.ID, Amount: 500}, newDebtLine("Cargo extra", 50, "")},
	})
	if err == nil {
		t.Fatal("debía fallar")
	}
	var docs, lines, pays int64
	db.Model(&models.Document{}).Where("company_id = ?", co.ID).Count(&docs)
	db.Model(&models.TaxSettlementLine{}).Where("tax_settlement_id = ?", ts.ID).Count(&lines)
	db.Model(&models.Payment{}).Where("company_id = ?", co.ID).Count(&pays)
	if docs != 1 || lines != 1 || pays != 0 {
		t.Fatalf("debía quedar todo como antes: deudas=%d líneas=%d pagos=%d", docs, lines, pays)
	}
	var reload models.TaxSettlement
	db.First(&reload, ts.ID)
	if reload.TotalGeneral != 100 {
		t.Fatalf("el total de la liquidación no debía cambiar: %v", reload.TotalGeneral)
	}
}

func TestNewDebt_SinLiquidacionEsDeudaManual(t *testing.T) {
	db := setupOverpaymentTestDB(t)
	co := models.Company{RUC: "20910000013", BusinessName: "Manual Co"}
	db.Create(&co)

	id, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 80, Type: "applied", Date: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
		Allocations: []PaymentAllocationInput{newDebtLine("Trámite de licencia", 80, "2026-10")},
	})
	if err != nil {
		t.Fatalf("CreateFromParams: %v", err)
	}
	var d models.Document
	if err := db.Where("company_id = ?", co.ID).First(&d).Error; err != nil {
		t.Fatal(err)
	}
	if d.Source != "manual" || d.Type != "nota_venta" || d.TaxSettlementID != nil || d.OriginSettlementID != nil {
		t.Fatalf("debía ser una deuda manual sin liquidación: %+v", d)
	}
	if d.Number == "" || d.AccountingPeriod != "2026-10" || !d.HasPeriod || d.Status != "pagado" || d.BalanceAmount != 0 {
		t.Fatalf("deuda: número=%q periodo=%q estado=%s saldo=%v", d.Number, d.AccountingPeriod, d.Status, d.BalanceAmount)
	}
	var items []models.DocumentItem
	db.Where("document_id = ?", d.ID).Find(&items)
	if len(items) != 1 || items[0].Description != "Trámite de licencia" || items[0].Amount != 80 {
		t.Fatalf("ítems: %+v", items)
	}
	var pay models.Payment
	db.First(&pay, id)
	if pay.Amount != 80 || pay.Type != "applied" {
		t.Fatalf("pago: %+v", pay)
	}
	// Sin periodo, la deuda toma el mes del pago.
	if _, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 20, Type: "applied", Date: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
		Allocations: []PaymentAllocationInput{newDebtLine("Copia legalizada", 20, "")},
	}); err != nil {
		t.Fatal(err)
	}
	var d2 models.Document
	db.Where("company_id = ? AND id <> ?", co.ID, d.ID).First(&d2)
	if d2.AccountingPeriod != "2026-12" {
		t.Errorf("sin periodo debía tomar el del pago: %q", d2.AccountingPeriod)
	}
}

func TestNewDebt_Rechazos(t *testing.T) {
	db := setupOverpaymentTestDB(t)
	co := models.Company{RUC: "20910000014", BusinessName: "Rechazos Co"}
	db.Create(&co)
	svc := NewPaymentService()
	draft := models.TaxSettlement{CompanyID: co.ID, Status: models.TaxSettlementStatusDraft}
	db.Create(&draft)

	cases := []struct {
		name string
		p    PaymentCreateParams
		want string
	}{
		{"a cuenta", PaymentCreateParams{CompanyID: co.ID, Amount: 10, Type: "on_account", Allocations: []PaymentAllocationInput{newDebtLine("x y", 10, "")}}, "pago aplicado"},
		{"sin descripción", PaymentCreateParams{CompanyID: co.ID, Amount: 10, Type: "applied", Allocations: []PaymentAllocationInput{newDebtLine("   ", 10, "")}}, "descripción"},
		{"monto cero", PaymentCreateParams{CompanyID: co.ID, Amount: 10, Type: "applied", Allocations: []PaymentAllocationInput{newDebtLine("Cargo", 0, "")}}, "monto"},
		{"periodo inválido", PaymentCreateParams{CompanyID: co.ID, Amount: 10, Type: "applied", Allocations: []PaymentAllocationInput{newDebtLine("Cargo", 10, "10/2026")}}, "AAAA-MM"},
		{"liquidación en borrador", PaymentCreateParams{CompanyID: co.ID, Amount: 10, Type: "applied", TaxSettlementID: &draft.ID, Allocations: []PaymentAllocationInput{newDebtLine("Cargo", 10, "")}}, "emitida"},
		{"suma distinta del monto", PaymentCreateParams{CompanyID: co.ID, Amount: 5, Type: "applied", Allocations: []PaymentAllocationInput{newDebtLine("Cargo", 10, "")}}, "exceder"},
	}
	for _, c := range cases {
		p := c.p
		if _, err := svc.CreateFromParams(&p); err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.want)) {
			t.Errorf("%s: error %v, quería algo con %q", c.name, err, c.want)
		}
	}
	many := make([]PaymentAllocationInput, 0, 11)
	for i := 0; i < 11; i++ {
		many = append(many, newDebtLine("Cargo", 1, ""))
	}
	if _, err := svc.CreateFromParams(&PaymentCreateParams{CompanyID: co.ID, Amount: 11, Type: "applied", Allocations: many}); err == nil || !strings.Contains(err.Error(), "10") {
		t.Errorf("más de 10 deudas nuevas debía rechazarse: %v", err)
	}
	var docs, pays int64
	db.Model(&models.Document{}).Where("company_id = ?", co.ID).Count(&docs)
	db.Model(&models.Payment{}).Where("company_id = ?", co.ID).Count(&pays)
	if docs != 0 || pays != 0 {
		t.Fatalf("ningún rechazo debía dejar deudas ni pagos: %d deudas, %d pagos", docs, pays)
	}
}

// Si el pago se anula, la deuda nueva sigue existiendo y vuelve a quedar pendiente de cobro (como cualquier otra deuda).
func TestNewDebt_AnularElPagoDejaLaDeudaPendiente(t *testing.T) {
	db := setupPaymentVoidingTestDB(t)
	co := models.Company{RUC: "20910000015", BusinessName: "Anula Co"}
	db.Create(&co)
	ts, _ := seedIssuedSettlement(t, db, co.ID, 100)

	id, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 50, Type: "applied", TaxSettlementID: &ts.ID,
		Allocations: []PaymentAllocationInput{newDebtLine("Cargo extra", 50, "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := NewPaymentService().Delete(id, "pago equivocado", 1); err != nil {
		t.Fatalf("anular: %v", err)
	}
	var d models.Document
	if err := db.Where("company_id = ? AND description = ?", co.ID, "Cargo extra").First(&d).Error; err != nil {
		t.Fatalf("la deuda debía seguir existiendo: %v", err)
	}
	if d.Status != "pendiente" || d.BalanceAmount != 50 {
		t.Fatalf("debía volver a pendiente: estado=%s saldo=%v", d.Status, d.BalanceAmount)
	}
	var lines int64
	db.Model(&models.TaxSettlementLine{}).Where("tax_settlement_id = ? AND document_id = ?", ts.ID, d.ID).Count(&lines)
	if lines != 1 {
		t.Errorf("la línea de la liquidación debía conservarse: %d", lines)
	}
}

// El descuento sigue funcionando: la deuda nueva queda cubierta completa (monto pagado + descuento = su valor).
func TestNewDebt_ConDescuento(t *testing.T) {
	db := setupOverpaymentTestDB(t)
	co := models.Company{RUC: "20910000016", BusinessName: "Descuento Co"}
	db.Create(&co)
	_, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 90, DiscountAmount: 10, Type: "applied",
		Allocations: []PaymentAllocationInput{newDebtLine("Servicio con descuento", 100, "")},
	})
	if err != nil {
		t.Fatalf("con descuento: %v", err)
	}
	var d models.Document
	db.Where("company_id = ?", co.ID).First(&d)
	if d.Status != "pagado" || d.BalanceAmount != 0 || d.TotalAmount != 100 {
		t.Fatalf("deuda: %+v", d)
	}
}

// Pagar desde una liquidación una deuda independiente la agrega a la liquidación y ahora también actualiza su total.
func TestNewDebt_DeudaIndependienteSumaAlTotalDeLaLiquidacion(t *testing.T) {
	db := setupOverpaymentTestDB(t)
	co := models.Company{RUC: "20910000017", BusinessName: "Independiente Co"}
	db.Create(&co)
	ts, _ := seedIssuedSettlement(t, db, co.ID, 100)
	indep := seedOverpaymentDebt(t, db, co.ID, "I1", 70)

	if _, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 70, Type: "applied", TaxSettlementID: &ts.ID,
		Allocations: []PaymentAllocationInput{{DocumentID: indep.ID, Amount: 70}},
	}); err != nil {
		t.Fatal(err)
	}
	var reload models.TaxSettlement
	db.First(&reload, ts.ID)
	if reload.TotalGeneral != 170 || reload.TotalHonorarios != 170 {
		t.Fatalf("el total debía incluir la deuda vinculada: %v", reload.TotalGeneral)
	}
}

// Línea de catálogo: la deuda nueva queda con su ítem enlazado al producto, la cantidad y el precio unitario (monto ÷ cantidad).
func TestNewDebt_ConProductoDelCatalogo(t *testing.T) {
	db := setupOverpaymentTestDB(t)
	if err := db.AutoMigrate(&models.Product{}); err != nil {
		t.Skipf("no se pudo migrar el catálogo en SQLite: %v", err)
	}
	co := models.Company{RUC: "20910000012", BusinessName: "Catálogo Co"}
	db.Create(&co)
	nombre := "Certificado adicional"
	prod := models.Product{Name: &nombre}
	if err := db.Create(&prod).Error; err != nil {
		t.Skipf("no se pudo crear el producto en SQLite: %v", err)
	}
	ts, existing := seedIssuedSettlement(t, db, co.ID, 100)

	line := PaymentAllocationInput{NewDebt: &NewDebtInput{Description: "Certificado adicional", Amount: 150, ProductID: &prod.ID, Quantity: 3}}
	if _, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 250, Type: "applied", TaxSettlementID: &ts.ID,
		Allocations: []PaymentAllocationInput{{DocumentID: existing.ID, Amount: 100}, line},
	}); err != nil {
		t.Fatalf("CreateFromParams: %v", err)
	}
	var item models.DocumentItem
	if err := db.Where("product_id = ?", prod.ID).First(&item).Error; err != nil {
		t.Fatalf("debía existir el ítem enlazado al producto: %v", err)
	}
	if item.Quantity != 3 || item.UnitPrice != 50 || item.Amount != 150 {
		t.Fatalf("ítem: cantidad=%v precio=%v monto=%v (esperado 3 × 50 = 150)", item.Quantity, item.UnitPrice, item.Amount)
	}
	var doc models.Document
	db.First(&doc, item.DocumentID)
	if doc.TotalAmount != 150 || doc.Status != "pagado" {
		t.Fatalf("deuda: total=%v estado=%s", doc.TotalAmount, doc.Status)
	}

	// Sin liquidación: deuda manual con su único ítem enlazado.
	if _, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 40, Type: "applied",
		Allocations: []PaymentAllocationInput{{NewDebt: &NewDebtInput{Description: "Otro", Amount: 40, ProductID: &prod.ID}}},
	}); err != nil {
		t.Fatalf("CreateFromParams manual: %v", err)
	}
	var n int64
	db.Model(&models.DocumentItem{}).Where("product_id = ? AND quantity = 1 AND unit_price = 40", prod.ID).Count(&n)
	if n != 1 {
		t.Fatalf("la deuda manual debía quedar con 1 ítem del producto (cant. 1 × 40), hay %d", n)
	}

	// Producto inexistente: el pago completo se deshace.
	bad := uint(99999)
	before := countPayments(db, co.ID)
	if _, err := NewPaymentService().CreateFromParams(&PaymentCreateParams{
		CompanyID: co.ID, Amount: 10, Type: "applied",
		Allocations: []PaymentAllocationInput{{NewDebt: &NewDebtInput{Description: "X", Amount: 10, ProductID: &bad}}},
	}); err == nil || !strings.Contains(err.Error(), "producto") {
		t.Fatalf("debía rechazar el producto inexistente, err=%v", err)
	}
	if countPayments(db, co.ID) != before {
		t.Fatal("el pago no debía guardarse si el producto no existe")
	}
}

func countPayments(db *gorm.DB, companyID uint) int64 {
	var n int64
	db.Model(&models.Payment{}).Where("company_id = ?", companyID).Count(&n)
	return n
}

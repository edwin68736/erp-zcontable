package services

import (
	"strings"
	"testing"
	"time"

	"miappfiber/database"
	"miappfiber/models"
)

// Cada área emite solo con sus series: Administración (ventas) no usa las de Contabilidad ni al revés.
func TestPaymentWithComprobanteRequiresSeriesOfTheSameArea(t *testing.T) {
	db := setupPaymentComprobanteTestDB(t)
	co := seedPWCCompany(t, db, "20990000021")
	contSer := seedPWCSeries(t, db, "03", "B001")
	admSer := models.FiscalDocumentSeries{Name: "B admin", SunatCode: "03", Series: "B901", Active: true, Area: models.ProductAreaAdministracion}
	if err := db.Create(&admSer).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewFiscalReceiptIssueService()
	in := func(serID uint, area string) PaymentWithComprobanteInput {
		return PaymentWithComprobanteInput{
			CompanyID: co.ID, Area: area, Kind: "boleta", SeriesID: serID, Origin: models.TukifacReceiptOriginPOS,
			Purpose: models.PaymentPurposeService, Amount: 50, Method: "efectivo",
			Lines: []PaymentWithComprobanteLine{basicServiceLine(50)},
		}
	}

	if _, err := svc.CreatePaymentWithComprobante(in(contSer.ID, models.ProductAreaAdministracion)); err == nil || !strings.Contains(err.Error(), "Contabilidad") {
		t.Fatalf("Administración no debe usar B001 de Contabilidad: %v", err)
	}
	if _, err := svc.CreatePaymentWithComprobante(in(admSer.ID, "")); err == nil || !strings.Contains(err.Error(), "Administración") {
		t.Fatalf("Contabilidad (área por defecto) no debe usar B901 de Administración: %v", err)
	}

	rec, err := svc.CreatePaymentWithComprobante(in(admSer.ID, models.ProductAreaAdministracion))
	if err != nil {
		t.Fatal(err)
	}
	var pay models.Payment
	database.DB.First(&pay, *rec.LinkedPaymentID)
	if rec.Area != models.ProductAreaAdministracion || pay.Area != models.ProductAreaAdministracion {
		t.Errorf("área del comprobante=%q y del pago=%q", rec.Area, pay.Area)
	}
	rec2, err := svc.CreatePaymentWithComprobante(in(contSer.ID, ""))
	if err != nil {
		t.Fatal(err)
	}
	if rec2.Area != models.ProductAreaContabilidad {
		t.Errorf("área del comprobante de Contabilidad = %q", rec2.Area)
	}

	// Los listados de cada área solo muestran lo suyo.
	rs := NewFiscalReceiptService()
	for area, want := range map[string]int{models.ProductAreaAdministracion: 1, models.ProductAreaContabilidad: 1} {
		list, total, err := rs.ListFiscalReceiptsPaged(FiscalReceiptListParams{Area: area, Page: 1, PerPage: 20})
		if err != nil || total != int64(want) || len(list) != want {
			t.Errorf("comprobantes de %s: total=%d err=%v", area, total, err)
		}
	}
	ps := NewPaymentService()
	for area := range map[string]bool{models.ProductAreaAdministracion: true, models.ProductAreaContabilidad: true} {
		list, total, err := ps.ListPaged(PaymentListParams{Area: area}, 1, 20)
		if err != nil || total != 1 || len(list) != 1 {
			t.Errorf("pagos de %s: total=%d err=%v", area, total, err)
		}
	}
}

// Lo emitido antes de separar las áreas se reparte por la serie con la que salió.
func TestBackfillRecordAreasFollowsTheSeries(t *testing.T) {
	db := setupPaymentComprobanteTestDB(t)
	co := seedPWCCompany(t, db, "20990000022")
	adm := models.FiscalDocumentSeries{Name: "B admin", SunatCode: "03", Series: "B901", Active: true, Area: models.ProductAreaAdministracion}
	db.Create(&adm)
	cont := seedPWCSeries(t, db, "03", "B001")

	pay := models.Payment{CompanyID: co.ID, Type: "on_account", Amount: 10, FiscalStatus: "linked"}
	db.Create(&pay)
	pid := pay.ID
	a := models.TukifacFiscalReceipt{ExternalID: "x-adm", CompanyID: co.ID, Number: "B901-1", FiscalSeriesID: &adm.ID, LinkedPaymentID: &pid}
	b := models.TukifacFiscalReceipt{ExternalID: "x-cont", CompanyID: co.ID, Number: "B001-1", FiscalSeriesID: &cont.ID}
	db.Create(&a)
	db.Create(&b)
	nc := models.TukifacFiscalReceipt{ExternalID: "x-nc", CompanyID: co.ID, Number: "BC91-1", DocumentTypeID: "07", AffectedReceiptID: &a.ID}
	db.Create(&nc)

	for i := 0; i < 2; i++ { // idempotente
		if err := database.BackfillRecordAreas(db); err != nil {
			t.Fatal(err)
		}
	}
	area := func(m any, id uint) string {
		var out string
		db.Model(m).Where("id = ?", id).Select("area").Scan(&out)
		return out
	}
	if area(&models.TukifacFiscalReceipt{}, a.ID) != "administracion" || area(&models.TukifacFiscalReceipt{}, b.ID) != "contabilidad" ||
		area(&models.TukifacFiscalReceipt{}, nc.ID) != "administracion" || area(&models.Payment{}, pay.ID) != "administracion" {
		t.Errorf("áreas tras el backfill: adm=%s cont=%s nc=%s pago=%s",
			area(&models.TukifacFiscalReceipt{}, a.ID), area(&models.TukifacFiscalReceipt{}, b.ID),
			area(&models.TukifacFiscalReceipt{}, nc.ID), area(&models.Payment{}, pay.ID))
	}
}

// El historial de Administración se filtra por estado SUNAT, anulados, tipo, fechas y texto.
func TestListPosSalesFilters(t *testing.T) {
	db := setupPaymentComprobanteTestDB(t)
	co := seedPWCCompany(t, db, "20990000023")
	annul := uint(99)
	mk := func(ext, num, kind, status, name, date string, annulledBy *uint) {
		r := models.TukifacFiscalReceipt{
			ExternalID: ext, CompanyID: co.ID, Number: num, DocumentTypeID: kind, EInvoiceStatus: status,
			CustomerName: name, Origin: models.TukifacReceiptOriginPOS, Area: models.ProductAreaAdministracion,
			AnnulledByReceiptID: annulledBy,
		}
		d, _ := time.Parse("2006-01-02", date)
		r.IssueDate = d
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	mk("a", "B901-1", "03", "accepted", "Ana Perez", "2026-12-01", nil)
	mk("b", "B901-2", "03", "error", "Beto Ruiz", "2026-12-10", nil)
	mk("c", "F901-1", "01", "accepted", "Carla SAC", "2026-12-20", nil)
	mk("d", "B901-3", "03", "accepted", "Dina Lopez", "2026-12-21", &annul)
	// Contabilidad no entra al historial de Administración.
	db.Create(&models.TukifacFiscalReceipt{ExternalID: "e", CompanyID: co.ID, Number: "B001-1", Origin: models.TukifacReceiptOriginPOS, Area: models.ProductAreaContabilidad})

	svc := NewPosSaleService()
	count := func(p PosSaleListParams) int {
		p.Page, p.PerPage = 1, 50
		list, total, err := svc.ListPosSales(p)
		if err != nil || int64(len(list)) != total {
			t.Fatalf("%+v: total=%d len=%d err=%v", p, total, len(list), err)
		}
		return int(total)
	}
	cases := []struct {
		name string
		p    PosSaleListParams
		want int
	}{
		{"todas", PosSaleListParams{}, 4},
		{"aceptadas sin anuladas", PosSaleListParams{Status: "accepted"}, 2},
		{"con error", PosSaleListParams{Status: "error"}, 1},
		{"anuladas", PosSaleListParams{Status: "annulled"}, 1},
		{"facturas", PosSaleListParams{Kind: "01"}, 1},
		{"rango de fechas", PosSaleListParams{DateFrom: "2026-12-10", DateTo: "2026-12-20"}, 2},
		{"por cliente", PosSaleListParams{Search: "carla"}, 1},
		{"por número", PosSaleListParams{Search: "B901"}, 3},
	}
	for _, c := range cases {
		if got := count(c.p); got != c.want {
			t.Errorf("%s: %d, se esperaba %d", c.name, got, c.want)
		}
	}
}

// El POS de Contabilidad vende con series de Contabilidad y nunca cae en una serie de Administración.
func TestIssuePosSaleForContabilidadUsesItsOwnSeries(t *testing.T) {
	db := setupPosPaymentIntegrationTestDB(t)
	co := seedPPICompany(t, db, "20920000077")
	adm := seedPPISeries(t, db, "03", "B901") // Administración
	svc := NewPosSaleService()
	in := PosSaleIssueInput{
		Kind: "boleta", CompanyID: co.ID, Area: models.ProductAreaContabilidad,
		Lines: []PosSaleLineInput{ppiManualLine(40)}, PaymentMethod: "efectivo",
	}

	// Sin serie de Contabilidad: no usa la de Administración, pide crearla.
	if _, err := svc.IssuePosSale(0, in, false); err == nil || !strings.Contains(err.Error(), "Contabilidad") {
		t.Fatalf("debía pedir una serie de Contabilidad: %v", err)
	}
	in.SeriesID = adm.ID
	if _, err := svc.IssuePosSale(0, in, false); err == nil {
		t.Fatal("no debía aceptar la serie B901 (Administración) en una venta de Contabilidad")
	}

	cont := models.FiscalDocumentSeries{Name: "B cont", SunatCode: "03", Series: "B001", Active: true, Area: models.ProductAreaContabilidad, IsDefault: true}
	if err := db.Create(&cont).Error; err != nil {
		t.Fatal(err)
	}
	in.SeriesID = 0
	rec, err := svc.IssuePosSale(0, in, false)
	if err != nil {
		t.Fatalf("venta de Contabilidad con su serie: %v", err)
	}
	if rec.Area != models.ProductAreaContabilidad || !strings.HasPrefix(rec.Number, "B001-") {
		t.Errorf("área=%q número=%q", rec.Area, rec.Number)
	}
	// Cada historial ve solo lo suyo.
	for area, want := range map[string]int64{models.ProductAreaContabilidad: 1, models.ProductAreaAdministracion: 0} {
		_, total, err := svc.ListPosSales(PosSaleListParams{Area: area, Page: 1, PerPage: 20})
		if err != nil || total != want {
			t.Errorf("historial de %s: total=%d err=%v", area, total, err)
		}
	}
}

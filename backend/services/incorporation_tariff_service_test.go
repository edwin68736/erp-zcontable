package services

import (
	"testing"

	"miappfiber/database"
	"miappfiber/models"
)

func TestIncorporationTariff_EditarTramosYMontos(t *testing.T) {
	s, uid := setupIncorporationTest(t)
	tf, err := s.Tariff()
	if err != nil || len(tf.Plans) != 4 || len(tf.Plans[0].Tiers) == 0 || len(tf.Charges) == 0 {
		t.Fatalf("tarifario: %v %+v", err, tf)
	}
	// Tramos: validaciones.
	bad := [][]IncorporationTierDTO{
		nil,
		{{CapitalTo: 5000, Price: 300}, {CapitalTo: 5000, Price: 400}},
		{{CapitalTo: 5000, Price: 0}},
		{{CapitalTo: 5000, Price: 300, ClausesPrice: ptrF(200)}},
	}
	for i, b := range bad {
		if err := s.SaveTiers("ZS", b, uid); err == nil {
			t.Errorf("caso %d: debía fallar", i)
		}
	}
	if err := s.SaveTiers("MF", []IncorporationTierDTO{{CapitalTo: 5000, Price: 300}}, uid); err == nil {
		t.Error("las modificaciones no tienen tarifario por capital")
	}
	if err := s.SaveTiers("ZS", []IncorporationTierDTO{{CapitalTo: 5000, Price: 300, ClausesPrice: ptrF(520)}, {CapitalTo: 20000, Price: 600}}, uid); err != nil {
		t.Fatal(err)
	}
	q, _ := s.Quote("ZS", 5000, 0, false)
	if q == nil || q.Total != 300 {
		t.Fatalf("la cotización usa el tramo nuevo: %+v", q)
	}
	if q, _ = s.Quote("ZS", 30000, 0, false); q != nil {
		t.Errorf("sobre el último tramo se cotiza a mano: %+v", q)
	}

	// Servicios sueltos y costos estándar.
	if err := s.SaveCatalogPrices(IncorporationCatalogPriceInput{Scope: "charge", Amount: map[string]float64{"socio_adicional": 60, "certificado_adicional": 55}}, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCatalogPrices(IncorporationCatalogPriceInput{Scope: "charge", Amount: map[string]float64{"inventado": 1}}, uid); err == nil {
		t.Error("concepto fuera de la lista")
	}
	if err := s.SaveCatalogPrices(IncorporationCatalogPriceInput{Scope: "cost:ZA", Amount: map[string]float64{"reserva_nombre": 20}}, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCatalogPrices(IncorporationCatalogPriceInput{Scope: "charge", Amount: map[string]float64{"socio_adicional": -3}}, uid); err == nil {
		t.Error("monto negativo")
	}
	if incChargeAmount("socio_adicional") != 60 || s.MoneyCatalogs("ZA").StandardCosts[0].Amount != 20 {
		t.Errorf("los montos editados deben verse: %v %+v", incChargeAmount("socio_adicional"), s.MoneyCatalogs("ZA").StandardCosts)
	}
	// El certificado adicional usa el monto editado.
	f := newFile(t, s, uid, "70000555")
	database.DB.Model(&models.IncorporationFile{}).Where("id = ?", f.ID).Update("society_type", "SACS")
	pkg, err := s.SaveCertPackage(0, IncorporationCertPackageInput{StartedAt: todayLima().Format(incDateLayout), Total: 3}, uid)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCertificate(f.ID, 0, IncorporationCertInput{PackageID: pkg.ID, OrderNumber: "PD1", RequestedAt: todayLima().Format(incDateLayout), Status: "pendiente", Extra: true}, uid); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.GetMoney(f.ID, false); len(m.Charges) != 1 || m.Charges[0].Amount != 55 {
		t.Errorf("cargo con el monto editado: %+v", m.Charges)
	}
}

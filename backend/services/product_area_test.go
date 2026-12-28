package services

import (
	"testing"

	"miappfiber/database"
	"miappfiber/models"
)

func setupProductAreaTest(t *testing.T) *ProductService {
	t.Helper()
	db := setupCompanyRucTestDB(t)
	if err := db.AutoMigrate(&models.ProductCategory{}, &models.Product{}); err != nil {
		t.Fatal(err)
	}
	return NewProductService()
}

func mkProduct(t *testing.T, s *ProductService, area, desc string, catID *uint) models.Product {
	t.Helper()
	p := models.Product{Area: area, Description: desc, ProductKind: "service", Price: 100, Active: true, ProductCategoryID: catID}
	if err := s.Create(&p); err != nil {
		t.Fatalf("crear %q: %v", desc, err)
	}
	return p
}

func TestProductos_CadaAreaVeSoloSuCatalogo(t *testing.T) {
	s := setupProductAreaTest(t)
	mkProduct(t, s, "", "Declaración mensual", nil) // sin área: contabilidad (histórico)
	mkProduct(t, s, models.ProductAreaAdministracion, "Alquiler de sala", nil)

	cont, total, err := s.ListPaged(ProductListParams{}, 1, 20)
	if err != nil || total != 1 || cont[0].Description != "Declaración mensual" {
		t.Fatalf("sin área debe listar solo contabilidad: total=%d err=%v", total, err)
	}
	adm, total, _ := s.ListPaged(ProductListParams{Area: "administracion"}, 1, 20)
	if total != 1 || adm[0].Description != "Alquiler de sala" || adm[0].Area != models.ProductAreaAdministracion {
		t.Fatalf("administración debe listar solo lo suyo: %+v", adm)
	}
}

func TestProductos_CategoriaDeOtraAreaSeRechaza(t *testing.T) {
	s := setupProductAreaTest(t)
	catAdm := models.ProductCategory{Name: "Servicios", Area: models.ProductAreaAdministracion, Active: true}
	if err := database.DB.Create(&catAdm).Error; err != nil {
		t.Fatal(err)
	}
	p := models.Product{Area: models.ProductAreaContabilidad, Description: "X", ProductKind: "service", ProductCategoryID: &catAdm.ID}
	if err := s.Create(&p); err == nil {
		t.Fatal("un producto de contabilidad no debe aceptar una categoría de administración")
	}
}

func TestProductos_AreaNoCambiaAlEditar(t *testing.T) {
	s := setupProductAreaTest(t)
	p := mkProduct(t, s, models.ProductAreaAdministracion, "Libro contable", nil)
	upd := models.Product{Area: models.ProductAreaContabilidad, Description: "Libro contable 2", ProductKind: "service", Price: 5, Active: true}
	if err := s.Update(p.ID, &upd); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetByID(p.ID)
	if got.Area != models.ProductAreaAdministracion {
		t.Fatalf("el área no debe cambiar al editar, quedó %s", got.Area)
	}
}

func TestProductos_VentaYLiquidacionExigenSuCatalogo(t *testing.T) {
	s := setupProductAreaTest(t)
	c := mkProduct(t, s, models.ProductAreaContabilidad, "Declaración", nil)
	a := mkProduct(t, s, models.ProductAreaAdministracion, "Alquiler", nil)

	if err := EnsureProductsInArea([]uint{a.ID}, models.ProductAreaAdministracion); err != nil {
		t.Errorf("producto de administración en venta: %v", err)
	}
	if err := EnsureProductsInArea([]uint{c.ID}, models.ProductAreaAdministracion); err == nil {
		t.Error("una venta no debe aceptar un producto de contabilidad")
	}
	if err := EnsureProductsInArea([]uint{c.ID}, models.ProductAreaContabilidad); err != nil {
		t.Errorf("producto de contabilidad en liquidación: %v", err)
	}
	if err := EnsureProductsInArea([]uint{a.ID}, models.ProductAreaContabilidad); err == nil {
		t.Error("una liquidación no debe aceptar un producto de administración")
	}
	if err := EnsureProductsInArea([]uint{999999}, models.ProductAreaContabilidad); err == nil {
		t.Error("un producto inexistente debe rechazarse")
	}

	line := TaxSettlementLineInput{LineType: models.TaxSettlementLineTaxManual, Concept: "x", Amount: 1, ProductID: &a.ID}
	if err := (&TaxSettlementService{}).validateLine(line); err == nil {
		t.Error("validateLine debe rechazar un producto de administración")
	}
}

func TestProductos_CopiarEntreCatalogos(t *testing.T) {
	s := setupProductAreaTest(t)
	cat := models.ProductCategory{Name: "Servicios", Area: models.ProductAreaContabilidad, Active: true}
	database.DB.Create(&cat)
	mkProduct(t, s, models.ProductAreaContabilidad, "Declaración", &cat.ID)
	mkProduct(t, s, models.ProductAreaContabilidad, "Planilla", &cat.ID)

	res, err := s.CopyToArea("contabilidad", "administracion", nil)
	if err != nil || res.Copied != 2 || res.Skipped != 0 {
		t.Fatalf("primera copia: %+v err=%v", res, err)
	}
	// Repetir no duplica.
	res, _ = s.CopyToArea("contabilidad", "administracion", nil)
	if res.Copied != 0 || res.Skipped != 2 {
		t.Fatalf("la segunda copia debía omitir todo: %+v", res)
	}
	adm, total, _ := s.ListPaged(ProductListParams{Area: "administracion"}, 1, 20)
	if total != 2 {
		t.Fatalf("administración debía quedar con 2 productos, tiene %d", total)
	}
	// La categoría se crea en el destino y es de ese catálogo.
	if adm[0].ProductCategory == nil || adm[0].ProductCategory.Area != models.ProductAreaAdministracion {
		t.Fatalf("la categoría copiada debe ser de administración: %+v", adm[0].ProductCategory)
	}
	// Contabilidad no se altera.
	if _, total, _ := s.ListPaged(ProductListParams{}, 1, 20); total != 2 {
		t.Fatalf("contabilidad cambió: %d", total)
	}
	if _, err := s.CopyToArea("contabilidad", "contabilidad", nil); err == nil {
		t.Error("copiar al mismo catálogo debe fallar")
	}
}

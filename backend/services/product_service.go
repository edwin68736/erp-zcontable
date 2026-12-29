package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"miappfiber/database"
	"miappfiber/models"

	"gorm.io/gorm"
)

type ProductListParams struct {
	Query  string
	Kind   string
	Active string
	// Area: catálogo a listar (contabilidad | administracion). Vacío = contabilidad.
	Area string
}

func buildProductListQuery(params ProductListParams) *gorm.DB {
	q := database.DB.Model(&models.Product{}).Where("area = ?", models.NormalizeProductArea(params.Area))
	if s := strings.TrimSpace(params.Query); s != "" {
		like := "%" + s + "%"
		q = q.Where(
			"(description LIKE ? OR barcode LIKE ? OR internal_id LIKE ? OR IFNULL(name, '') LIKE ?)",
			like, like, like, like,
		)
	}
	if k := strings.TrimSpace(strings.ToLower(params.Kind)); k == "product" || k == "service" {
		q = q.Where("product_kind = ?", k)
	}
	if params.Active == "1" || strings.EqualFold(params.Active, "true") {
		q = q.Where("active = ?", true)
	}
	if params.Active == "0" || strings.EqualFold(params.Active, "false") {
		q = q.Where("active = ?", false)
	}
	return q
}

func formatSaleUnitPriceString(price float64, symbol string) string {
	sym := strings.TrimSpace(symbol)
	if sym == "" {
		sym = "S/"
	}
	return fmt.Sprintf("%s %.2f", sym, price)
}

// validateProductCategoryFK exige que la categoría exista y sea del mismo catálogo (área) que el producto.
func validateProductCategoryFK(id *uint, area string) error {
	if id == nil || *id == 0 {
		return nil
	}
	var n int64
	database.DB.Model(&models.ProductCategory{}).
		Where("id = ? AND area = ?", *id, models.NormalizeProductArea(area)).Count(&n)
	if n == 0 {
		return errors.New("categoría no válida para este catálogo")
	}
	return nil
}

// EnsureProductsInArea verifica que cada producto exista y pertenezca al catálogo del área indicada.
// Las pantallas ya filtran el selector; esto evita que un cliente mande el id de otro catálogo.
func EnsureProductsInArea(ids []uint, area string) error {
	area = models.NormalizeProductArea(area)
	seen := map[uint]bool{}
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		var p models.Product
		if err := database.DB.Select("id", "area").First(&p, id).Error; err != nil {
			return errors.New("producto no encontrado")
		}
		if models.NormalizeProductArea(p.Area) != area {
			if area == models.ProductAreaAdministracion {
				return errors.New("el producto pertenece al catálogo de Contabilidad y no se puede usar en esta venta")
			}
			return errors.New("el producto pertenece al catálogo de Administración y no se puede usar aquí")
		}
	}
	return nil
}

func applyIGVFromAffectation(p *models.Product) {
	a := strings.TrimSpace(p.SaleAffectationIGVTypeID)
	switch a {
	case "20", "30":
		p.HasIGV = false
		p.PriceIncludesIGV = false
	case "10":
		p.HasIGV = true
	default:
		if a == "" {
			p.SaleAffectationIGVTypeID = "10"
			p.HasIGV = true
		}
	}
}

func applyProductCreateDefaults(p *models.Product) {
	if p.ProductKind == "product" {
		p.UnitTypeID = "NIU"
	} else {
		u := strings.ToUpper(strings.TrimSpace(p.UnitTypeID))
		if u != "ZZ" && u != "NIU" {
			p.UnitTypeID = "ZZ"
		} else {
			p.UnitTypeID = u
		}
	}
	if strings.TrimSpace(p.CurrencyTypeID) == "" {
		p.CurrencyTypeID = "PEN"
	}
	if strings.TrimSpace(p.CurrencyTypeSymbol) == "" {
		p.CurrencyTypeSymbol = "S/"
	}
	applyIGVFromAffectation(p)
	if !p.TrackInventory {
		p.Stock = "0"
		p.StockMin = "0"
		p.PurchaseUnitPrice = ""
	}
	if strings.TrimSpace(p.SaleUnitPrice) == "" {
		p.SaleUnitPrice = formatSaleUnitPriceString(p.Price, p.CurrencyTypeSymbol)
	}
}

// DefaultProductCategoryIDForSync prioriza categoría "Servicios", si no existe la primera por orden.
func DefaultProductCategoryIDForSync() *uint {
	var cat models.ProductCategory
	if err := database.DB.Where("area = ? AND LOWER(TRIM(name)) = ?", models.ProductAreaContabilidad, "servicios").First(&cat).Error; err == nil && cat.ID > 0 {
		id := cat.ID
		return &id
	}
	if err := database.DB.Where("area = ?", models.ProductAreaContabilidad).Order("sort_order ASC, id ASC").First(&cat).Error; err == nil && cat.ID > 0 {
		id := cat.ID
		return &id
	}
	return nil
}

type ProductService struct{}

func NewProductService() *ProductService {
	return &ProductService{}
}

func (s *ProductService) ListPaged(params ProductListParams, page, perPage int) ([]models.Product, int64, error) {
	if page <= 0 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}
	if perPage > 200 {
		perPage = 200
	}

	var total int64
	if err := buildProductListQuery(params).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []models.Product
	err := buildProductListQuery(params).
		Preload("ProductCategory").
		Order("updated_at DESC, id DESC").
		Limit(perPage).
		Offset((page - 1) * perPage).
		Find(&list).Error
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (s *ProductService) GetByID(id uint) (*models.Product, error) {
	var p models.Product
	if err := database.DB.Preload("ProductCategory").First(&p, id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func normalizeProductKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "service":
		return "service"
	default:
		return "product"
	}
}

func (s *ProductService) Create(input *models.Product) error {
	input.Area = models.NormalizeProductArea(input.Area)
	input.ProductKind = normalizeProductKind(input.ProductKind)
	input.Description = strings.TrimSpace(input.Description)
	if input.Description == "" {
		return errors.New("la descripción es requerida")
	}
	codTuki := strings.TrimSpace(input.TukifacItemID)
	if codTuki != "" {
		var dup int64
		database.DB.Model(&models.Product{}).Where("tukifac_item_id = ? AND area = ?", codTuki, input.Area).Count(&dup)
		if dup > 0 {
			return errors.New("ya existe un producto con ese código interno Tukifac (tukifac_item_id) en este catálogo")
		}
	}
	input.TukifacItemID = codTuki
	input.ImageURL = ""
	if err := validateProductCategoryFK(input.ProductCategoryID, input.Area); err != nil {
		return err
	}
	applyProductCreateDefaults(input)
	return database.DB.Create(input).Error
}

func (s *ProductService) Update(id uint, input *models.Product) error {
	var p models.Product
	if err := database.DB.First(&p, id).Error; err != nil {
		return err
	}
	origImage := strings.TrimSpace(p.ImageURL)
	if strings.TrimSpace(input.Description) == "" {
		return errors.New("la descripción es requerida")
	}
	// El catálogo (área) de un producto no cambia: se ignora el que venga en el cuerpo.
	if err := validateProductCategoryFK(input.ProductCategoryID, p.Area); err != nil {
		return err
	}

	p.ProductKind = normalizeProductKind(input.ProductKind)
	if p.ProductKind == "product" {
		p.UnitTypeID = "NIU"
	} else {
		u := strings.TrimSpace(strings.ToUpper(input.UnitTypeID))
		if u == "ZZ" || u == "NIU" {
			p.UnitTypeID = u
		} else if strings.TrimSpace(p.TukifacItemID) != "" && u != "" {
			p.UnitTypeID = u
		} else {
			p.UnitTypeID = "ZZ"
		}
	}
	p.ProductCategoryID = input.ProductCategoryID
	p.CategoryID = input.CategoryID
	p.Description = strings.TrimSpace(input.Description)
	p.Name = input.Name
	p.SecondName = input.SecondName
	p.WarehouseID = input.WarehouseID
	p.InternalID = strings.TrimSpace(input.InternalID)
	p.Barcode = strings.TrimSpace(input.Barcode)
	p.ItemCode = input.ItemCode
	p.ItemCodeGS1 = input.ItemCodeGS1
	p.CurrencyTypeID = strings.TrimSpace(input.CurrencyTypeID)
	p.CurrencyTypeSymbol = strings.TrimSpace(input.CurrencyTypeSymbol)
	p.SaleAffectationIGVTypeID = strings.TrimSpace(input.SaleAffectationIGVTypeID)
	p.Price = input.Price
	p.CalculateQuantity = input.CalculateQuantity
	p.Active = input.Active
	p.ApplyStore = input.ApplyStore
	p.PriceIncludesIGV = input.PriceIncludesIGV
	p.TrackInventory = input.TrackInventory
	applyIGVFromAffectation(&p)
	if strings.TrimSpace(p.SaleAffectationIGVTypeID) == "10" {
		p.PriceIncludesIGV = input.PriceIncludesIGV
	}
	if !p.TrackInventory {
		p.Stock = "0"
		p.StockMin = "0"
		p.PurchaseUnitPrice = ""
	} else {
		p.Stock = strings.TrimSpace(input.Stock)
		p.StockMin = strings.TrimSpace(input.StockMin)
		p.PurchaseUnitPrice = strings.TrimSpace(input.PurchaseUnitPrice)
	}
	p.SaleUnitPrice = strings.TrimSpace(input.SaleUnitPrice)
	if p.SaleUnitPrice == "" {
		p.SaleUnitPrice = formatSaleUnitPriceString(p.Price, p.CurrencyTypeSymbol)
	}
	codTuki := strings.TrimSpace(input.TukifacItemID)
	if codTuki != "" {
		var dup int64
		database.DB.Model(&models.Product{}).
			Where("tukifac_item_id = ? AND area = ? AND id <> ?", codTuki, p.Area, id).
			Count(&dup)
		if dup > 0 {
			return errors.New("ya existe otro producto con ese código interno Tukifac (tukifac_item_id) en este catálogo")
		}
	}
	p.TukifacItemID = codTuki

	if p.TukifacCreatedAt != nil {
		p.ImageURL = origImage
	} else {
		p.ImageURL = ""
	}
	return database.DB.Save(&p).Error
}

func (s *ProductService) Delete(id uint) error {
	res := database.DB.Delete(&models.Product{}, id)
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

// ProductCopyResult resume una copia entre catálogos.
type ProductCopyResult struct {
	Copied  int `json:"copied"`
	Skipped int `json:"skipped"` // ya existían en el destino (misma descripción)
}

// CopyToArea copia productos del catálogo de origen al de destino. Con ids copia solo esos; sin ids,
// todos los activos del origen. Lo ya copiado (misma descripción y tipo en el destino) se omite, así
// que repetir la operación no duplica. Cada categoría se busca por nombre en el destino y, si no
// existe, se crea allí.
func (s *ProductService) CopyToArea(from, to string, ids []uint) (*ProductCopyResult, error) {
	from = models.NormalizeProductArea(from)
	to = models.NormalizeProductArea(to)
	if from == to {
		return nil, errors.New("el catálogo de origen y el de destino deben ser distintos")
	}
	q := database.DB.Preload("ProductCategory").Where("area = ?", from)
	if len(ids) > 0 {
		q = q.Where("id IN ?", ids)
	} else {
		q = q.Where("active = ?", true)
	}
	var src []models.Product
	if err := q.Order("id ASC").Find(&src).Error; err != nil {
		return nil, err
	}
	res := &ProductCopyResult{}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		catByName := map[string]*uint{}
		for _, p := range src {
			var dup int64
			if err := tx.Model(&models.Product{}).
				Where("area = ? AND product_kind = ? AND LOWER(TRIM(description)) = ?", to, p.ProductKind, strings.ToLower(strings.TrimSpace(p.Description))).
				Count(&dup).Error; err != nil {
				return err
			}
			if dup > 0 {
				res.Skipped++
				continue
			}
			var catID *uint
			if p.ProductCategory != nil && strings.TrimSpace(p.ProductCategory.Name) != "" {
				key := strings.ToLower(strings.TrimSpace(p.ProductCategory.Name))
				if cached, ok := catByName[key]; ok {
					catID = cached
				} else {
					var cat models.ProductCategory
					err := tx.Where("area = ? AND LOWER(TRIM(name)) = ?", to, key).First(&cat).Error
					if errors.Is(err, gorm.ErrRecordNotFound) {
						cat = models.ProductCategory{Name: strings.TrimSpace(p.ProductCategory.Name), Area: to, SortOrder: p.ProductCategory.SortOrder, Active: true}
						err = tx.Create(&cat).Error
					}
					if err != nil {
						return err
					}
					id := cat.ID
					catID = &id
					catByName[key] = catID
				}
			}
			c := p
			c.ID = 0
			c.Area = to
			c.ProductCategory = nil
			c.ProductCategoryID = catID
			c.CreatedAt = time.Time{}
			c.UpdatedAt = time.Time{}
			if err := tx.Create(&c).Error; err != nil {
				return err
			}
			res.Copied++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

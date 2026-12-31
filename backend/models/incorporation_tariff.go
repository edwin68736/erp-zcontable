package models

// IncorporationCatalogPrice monto sugerido que el estudio edita desde la pantalla Tarifario: un servicio suelto (scope «charge»,
// p. ej. socio adicional) o un costo estándar de un plan (scope «cost:ZA»). Sin fila vale el monto de fábrica del catálogo.
type IncorporationCatalogPrice struct {
	ID        uint    `gorm:"primaryKey" json:"id"`
	Scope     string  `gorm:"size:20;not null;uniqueIndex:idx_inc_cat_price,priority:1" json:"scope"`
	Key       string  `gorm:"size:30;not null;uniqueIndex:idx_inc_cat_price,priority:2" json:"key"`
	Amount    float64 `gorm:"type:decimal(12,2);not null" json:"amount"`
	UpdatedBy *uint   `json:"updated_by,omitempty"`
}

func (IncorporationCatalogPrice) TableName() string { return "incorporation_catalog_prices" }

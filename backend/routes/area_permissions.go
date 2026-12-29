package routes

import (
	"miappfiber/middleware"
	"miappfiber/models"
	"miappfiber/rbac"
)

// Permisos exigidos en cada área para las rutas que comparten las áreas (ver middleware/area_permission.go).
// Cada área tiene sus PROPIOS permisos: los de Contabilidad no valen en Administración ni al revés.
const (
	areaConta = models.ProductAreaContabilidad
	areaAdmin = models.ProductAreaAdministracion
)

var (
	permSalesEmit          = middleware.AreaPermissions{areaConta: {rbac.SalesEmit}, areaAdmin: {rbac.AdminSalesEmit}}
	permSalesHistory       = middleware.AreaPermissions{areaConta: {rbac.SalesHistory}, areaAdmin: {rbac.AdminSalesHistory}}
	permSalesCatalogPick   = middleware.AreaPermissions{areaConta: {rbac.SalesCatalogPick}, areaAdmin: {rbac.AdminSalesCatalogPick}}
	permSalesCompaniesPick = middleware.AreaPermissions{areaConta: {rbac.SalesCompaniesPick}, areaAdmin: {rbac.AdminSalesCompaniesPick}}

	permProductsView   = middleware.AreaPermissions{areaConta: {rbac.ProductsView}, areaAdmin: {rbac.AdminProductsView}}
	permProductsCreate = middleware.AreaPermissions{areaConta: {rbac.ProductsCreate}, areaAdmin: {rbac.AdminProductsCreate}}
	permProductsUpdate = middleware.AreaPermissions{areaConta: {rbac.ProductsUpdate}, areaAdmin: {rbac.AdminProductsUpdate}}
	permProductsDelete = middleware.AreaPermissions{areaConta: {rbac.ProductsDelete}, areaAdmin: {rbac.AdminProductsDelete}}

	permCategoriesView   = middleware.AreaPermissions{areaConta: {rbac.ProductCategoriesView}, areaAdmin: {rbac.AdminProductCategoriesView}}
	permCategoriesCreate = middleware.AreaPermissions{areaConta: {rbac.ProductCategoriesCreate}, areaAdmin: {rbac.AdminProductCategoriesCreate}}

	permSeriesView   = middleware.AreaPermissions{areaConta: {rbac.FiscalSeriesView}, areaAdmin: {rbac.SeriesAdministracionView}}
	permSeriesManage = middleware.AreaPermissions{areaConta: {rbac.FiscalSeriesManage}, areaAdmin: {rbac.SeriesAdministracionManage}}
	// Series que puede ver quien emite (la pantalla de venta necesita las de su área aunque no configure series).
	permSeriesForSelling = middleware.AreaPermissions{areaConta: {rbac.SalesEmit}, areaAdmin: {rbac.AdminSalesEmit}}

	// Comprobantes (por el área del comprobante).
	permReceiptView  = middleware.AreaPermissions{areaConta: {rbac.FiscalReceiptsList}, areaAdmin: {rbac.AdminSalesHistory}}
	permReceiptAnnul = middleware.AreaPermissions{areaConta: {rbac.FiscalReceiptsCreditNote}, areaAdmin: {rbac.AdminSalesAnnul}}
	permReceiptRetry = middleware.AreaPermissions{areaConta: {rbac.PaymentsIssueComprobante}, areaAdmin: {rbac.AdminSalesEmit}}
	// Acciones de cobranza/impuestos sobre comprobantes: solo Contabilidad (los de Administración son ventas).
	permContaOnlyCreatePayment = middleware.AreaPermissions{areaConta: {rbac.FiscalReceiptsCreatePayment}}
	permContaOnlyLinkPayment   = middleware.AreaPermissions{areaConta: {rbac.FiscalReceiptsLinkPayment}}
	permContaOnlyPatchTax      = middleware.AreaPermissions{areaConta: {rbac.FiscalReceiptsPatchTax}}
	permContaOnlyDiscard       = middleware.AreaPermissions{areaConta: {rbac.FiscalReceiptsDiscard}}
	permContaOnlyPaymentsView  = middleware.AreaPermissions{areaConta: {rbac.PaymentsView}}
	permContaOnlyVoidedView    = middleware.AreaPermissions{areaConta: {rbac.PaymentsViewVoided}}
)

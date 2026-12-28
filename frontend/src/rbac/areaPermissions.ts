import { P } from './codes';

/** Áreas con permisos propios. Cada una tiene sus códigos: los de Contabilidad no valen en Administración ni al revés. */
export type PermArea = 'contabilidad' | 'administracion';

/** Ventas (punto de venta) de cada área. */
export const SALES_PERMS = {
  contabilidad: {
    emit: P.salesEmit,
    history: P.salesHistory,
    historyAll: P.fiscalReceiptsList,
    catalogPick: P.salesCatalogPick,
    companiesPick: P.salesCompaniesPick,
    linePriceEdit: P.salesLinePriceEdit,
    annul: P.fiscalReceiptsCreditNote,
    retry: P.paymentsIssueComprobante,
  },
  administracion: {
    emit: P.adminSalesEmit,
    history: P.adminSalesHistory,
    historyAll: P.adminSalesHistoryAll,
    catalogPick: P.adminSalesCatalogPick,
    companiesPick: P.adminSalesCompaniesPick,
    linePriceEdit: P.adminSalesLinePriceEdit,
    annul: P.adminSalesAnnul,
    retry: P.adminSalesEmit,
  },
} as const;

/** Productos y servicios de cada área (catálogo propio). */
export const PRODUCT_PERMS = {
  contabilidad: {
    view: P.productsView,
    create: P.productsCreate,
    update: P.productsUpdate,
    remove: P.productsDelete,
    categoriesView: P.productCategoriesView,
    categoriesCreate: P.productCategoriesCreate,
  },
  administracion: {
    view: P.adminProductsView,
    create: P.adminProductsCreate,
    update: P.adminProductsUpdate,
    remove: P.adminProductsDelete,
    categoriesView: P.adminProductCategoriesView,
    categoriesCreate: P.adminProductCategoriesCreate,
  },
} as const;

/** Series y correlativos de cada área (se configuran en el área Estudio). */
export const SERIES_PERMS = {
  contabilidad: { view: P.fiscalSeriesView, manage: P.fiscalSeriesManage },
  administracion: { view: P.seriesAdministracionView, manage: P.seriesAdministracionManage },
} as const;

export const salesPerms = (area: PermArea) => SALES_PERMS[area];
export const productPerms = (area: PermArea) => PRODUCT_PERMS[area];
export const seriesPerms = (area: PermArea) => SERIES_PERMS[area];

/** Normaliza el área de un registro (vacío o desconocido = Contabilidad, como el backend). */
export const permAreaOf = (v?: string | null): PermArea => (v === 'administracion' ? 'administracion' : 'contabilidad');

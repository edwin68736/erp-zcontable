package rbac

// ─────────────────────────────────────────────────────────────────────────────
// FUENTE ÚNICA DE VERDAD del sistema de permisos.
//
// Todo lo demás (semilla de permisos, asociación a módulos, matriz rol→permiso,
// catálogo para la UI y tests) se DERIVA de este archivo. Agregar un permiso =
// una línea en `registryDefs`. Cambiar qué rol lo tiene = editar las listas de
// rol al final. No hay listas paralelas que mantener.
// ─────────────────────────────────────────────────────────────────────────────

// PermDef definición declarativa de un permiso.
//
//	Code   string único "modulo.accion" (identidad global; usado en rutas y frontend).
//	Module módulo OPERATIVO (igual que el sidebar): recursos, finanzas, supervisores, ventas, estudio.
//	Group  función / submenú dentro del módulo (Empresas, Deudas, Pagos, ...); agrupa las acciones.
//	Name   etiqueta legible mostrada al administrador.
//
// La estructura módulo→función→acciones refleja el menú lateral (frontend/src/navigation/sidebarConfig.ts).
// El módulo "Asistente" del sidebar NO tiene permisos propios: reutiliza los de "supervisores".
type PermDef struct {
	Code   string
	Module string
	Group  string
	Name   string
}

// Códigos de módulo operativo (coinciden con el sidebar).
const (
	ModRecursos     = "recursos"
	ModFinanzas     = "finanzas"
	ModSupervisores = "supervisores"
	ModVentas       = "ventas"
	ModEstudio      = "estudio"
	// ModAdministracion permisos propios del área Administración.
	ModAdministracion = "administracion"
)

// registryDefs — catálogo declarativo completo. El ORDEN define el orden en la matriz.
var registryDefs = []PermDef{
	// ───────────── Recursos ─────────────
	{FinanceCalendarView, ModRecursos, "Calendario", "Ver calendario contable global"},
	{FinanceCalendarManage, ModRecursos, "Calendario", "Gestionar calendario contable global"},
	{CompanyCredentialsView, ModRecursos, "Claves de acceso", "Ver claves de acceso por empresa"},
	{CompanyCredentialsManage, ModRecursos, "Claves de acceso", "Editar claves de acceso por empresa"},
	{CompanyCredentialsImport, ModRecursos, "Claves de acceso", "Importar claves de acceso desde Excel"},
	{CompanyCredentialsSolView, ModRecursos, "Claves de acceso", "Ver usuario y clave SOL"},
	{CompanyCredentialsInactiveView, ModRecursos, "Claves de acceso", "Ver claves de empresas inactivas (filtro Solo inactivas)"},
	{CompanyCredentialsSireEdit, ModRecursos, "Claves de acceso", "Registrar credenciales de API SIRE (solo Client ID y Secret)"},
	{FinanceSunatDueDatesView, ModRecursos, "Vencimientos", "Ver los vencimientos del estudio y el cronograma de SUNAT"},
	{FinanceSunatDueDatesManage, ModRecursos, "Vencimientos", "Editar los vencimientos del estudio y el cronograma de SUNAT"},

	// ───────────── Finanzas del estudio ─────────────
	{DashboardView, ModFinanzas, "Dashboard", "Ver dashboard"},

	{CompaniesView, ModFinanzas, "Empresas", "Ver empresas y detalle"},
	{CompaniesCreate, ModFinanzas, "Empresas", "Crear empresa"},
	{CompaniesUpdate, ModFinanzas, "Empresas", "Editar empresa"},
	{CompaniesStatus, ModFinanzas, "Empresas", "Cambiar estado de empresa"},
	{CompaniesDelete, ModFinanzas, "Empresas", "Eliminar empresa"},
	{CompaniesManagerUpdate, ModFinanzas, "Empresas", "Registrar gerente y fecha de nacimiento"},
	{CompaniesValidateRUC, ModFinanzas, "Empresas", "Validar RUC SUNAT"},
	{CompaniesValidateDNI, ModFinanzas, "Empresas", "Consultar DNI (RENIEC)"},
	{CompaniesNextCode, ModFinanzas, "Empresas", "Siguiente código interno"},
	{CompaniesImportTemplate, ModFinanzas, "Empresas", "Descargar plantilla importación"},
	{CompaniesImportSpreadsheet, ModFinanzas, "Empresas", "Importar empresas desde Excel"},
	{CompaniesAssignAccountant, ModFinanzas, "Empresas", "Puede asignarse como contador de empresa"},
	{CompaniesAssignSupervisor, ModFinanzas, "Empresas", "Puede asignarse como supervisor de empresa"},
	{CompaniesAssignAssistant, ModFinanzas, "Empresas", "Puede asignarse como asistente de empresa"},
	{CompaniesExternalView, ModFinanzas, "Clientes externos", "Ver clientes externos (POS)"},
	{CompaniesConvertToStudio, ModFinanzas, "Clientes externos", "Convertir cliente externo a cliente del estudio"},

	{ContactsView, ModFinanzas, "Contactos", "Ver contactos"},
	{ContactsCreate, ModFinanzas, "Contactos", "Crear contacto"},
	{ContactsUpdate, ModFinanzas, "Contactos", "Editar contacto"},
	{ContactsDelete, ModFinanzas, "Contactos", "Eliminar contacto"},

	{DocumentsView, ModFinanzas, "Deudas", "Ver deudas / documentos"},
	{DocumentsCreate, ModFinanzas, "Deudas", "Crear documento de deuda"},
	{DocumentsUpdate, ModFinanzas, "Deudas", "Editar documento de deuda"},
	{DocumentsDelete, ModFinanzas, "Deudas", "Eliminar documento de deuda"},

	{TaxSettlementsList, ModFinanzas, "Liquidaciones de impuestos", "Listar liquidaciones de impuestos"},
	{TaxSettlementsView, ModFinanzas, "Liquidaciones de impuestos", "Ver detalle liquidación"},
	{TaxSettlementsPreview, ModFinanzas, "Liquidaciones de impuestos", "Vista previa liquidaciones impuestos"},
	{TaxSettlementsPaymentSuggestions, ModFinanzas, "Liquidaciones de impuestos", "Sugerencias de pago liquidación"},
	{TaxSettlementsCreate, ModFinanzas, "Liquidaciones de impuestos", "Crear liquidación de impuestos"},
	{TaxSettlementsUpdate, ModFinanzas, "Liquidaciones de impuestos", "Editar liquidación de impuestos"},
	{TaxSettlementsEmit, ModFinanzas, "Liquidaciones de impuestos", "Emitir liquidación de impuestos"},
	{TaxSettlementsDelete, ModFinanzas, "Liquidaciones de impuestos", "Eliminar liquidación de impuestos"},
	{LiquidationRun, ModFinanzas, "Liquidaciones de impuestos", "Ejecutar liquidación masiva"},

	{FiscalReceiptsList, ModFinanzas, "Comprobantes", "Listar comprobantes fiscales"},
	{FiscalReceiptsCreatePayment, ModFinanzas, "Comprobantes", "Crear pago desde comprobante"},
	{FiscalReceiptsLinkPayment, ModFinanzas, "Comprobantes", "Vincular pago a comprobante"},
	{FiscalReceiptsPatchTax, ModFinanzas, "Comprobantes", "Asociar liquidación a comprobante"},
	{FiscalReceiptsDiscard, ModFinanzas, "Comprobantes", "Descartar comprobante fiscal"},
	{FiscalReceiptsCreditNote, ModFinanzas, "Comprobantes", "Anular comprobante electrónico con nota de crédito"},

	{PaymentsView, ModFinanzas, "Pagos", "Ver pagos"},
	{PaymentsCreate, ModFinanzas, "Pagos", "Registrar pago"},
	{PaymentsUpdate, ModFinanzas, "Pagos", "Editar pago"},
	{PaymentsDelete, ModFinanzas, "Pagos", "Eliminar pago"},
	{PaymentsIssueComprobante, ModFinanzas, "Pagos", "Emitir comprobante desde pago"},
	{PaymentsUploadAttachment, ModFinanzas, "Pagos", "Subir adjunto de pago"},
	{PaymentsViewVoided, ModFinanzas, "Pagos", "Ver auditoría de pagos anulados"},

	{ProductsView, ModFinanzas, "Productos", "Ver productos"},
	{ProductsCreate, ModFinanzas, "Productos", "Crear producto"},
	{ProductsUpdate, ModFinanzas, "Productos", "Editar producto"},
	{ProductsDelete, ModFinanzas, "Productos", "Eliminar producto"},
	{ProductCategoriesView, ModFinanzas, "Productos", "Ver categorías de producto"},
	{ProductCategoriesCreate, ModFinanzas, "Productos", "Crear categoría de producto"},

	{SubscriptionPlansView, ModFinanzas, "Planes", "Ver planes de suscripción"},
	{SubscriptionPlansCreate, ModFinanzas, "Planes", "Crear plan de suscripción"},
	{SubscriptionPlansUpdate, ModFinanzas, "Planes", "Editar plan de suscripción"},
	{SubscriptionPlansTiers, ModFinanzas, "Planes", "Gestionar tramos del plan"},
	{SubscriptionPlansDelete, ModFinanzas, "Planes", "Eliminar plan de suscripción"},
	{PlanCategoriesView, ModFinanzas, "Planes", "Ver categorías de plan"},
	{PlanCategoriesCreate, ModFinanzas, "Planes", "Crear categoría de plan"},
	{PlanCategoriesUpdate, ModFinanzas, "Planes", "Editar categoría de plan"},
	{PlanCategoriesDelete, ModFinanzas, "Planes", "Eliminar categoría de plan"},

	{ReportsFinancialView, ModFinanzas, "Informes", "Reporte financiero resumido"},

	// ───────────── Supervisores (también los usa el rol Asistente) ─────────────
	{SupervisorsDashboardView, ModSupervisores, "General", "Dashboard supervisores"},
	{SupervisorsReportsView, ModSupervisores, "General", "Reportes supervisores"},
	{SupervisorsHistoryView, ModSupervisores, "General", "Ver historial de cambios"},
	{SupervisorsAttachmentsUpload, ModSupervisores, "General", "Subir adjuntos supervisores"},
	{SupervisorsNotificationsView, ModSupervisores, "General", "Ver notificaciones supervisores"},

	{SupervisorsPeriodsView, ModSupervisores, "Períodos", "Ver períodos contables"},
	{SupervisorsPeriodsCreate, ModSupervisores, "Períodos", "Crear período contable"},
	{SupervisorsPeriodsUpdate, ModSupervisores, "Períodos", "Editar período contable"},
	{SupervisorsPeriodsDelete, ModSupervisores, "Períodos", "Eliminar período contable"},
	{SupervisorsPeriodsClose, ModSupervisores, "Períodos", "Cerrar período contable"},
	{SupervisorsPeriodsBootstrap, ModSupervisores, "Períodos", "Generar controles masivos del período"},

	{SupervisorsControlsView, ModSupervisores, "Control de actividades", "Ver control mensual"},
	{SupervisorsControlsCreate, ModSupervisores, "Control de actividades", "Crear control mensual"},
	{SupervisorsControlsUpdate, ModSupervisores, "Control de actividades", "Editar control mensual"},
	{SupervisorsControlsDelete, ModSupervisores, "Control de actividades", "Eliminar control mensual"},

	{SupervisorsDeclarationsView, ModSupervisores, "Declaraciones", "Ver declaraciones"},
	{SupervisorsDeclarationsCreate, ModSupervisores, "Declaraciones", "Crear declaración"},
	{SupervisorsDeclarationsUpdate, ModSupervisores, "Declaraciones", "Editar declaración"},
	{SupervisorsDeclarationsDelete, ModSupervisores, "Declaraciones", "Eliminar declaración"},
	{SupervisorsDeclarationsApprove, ModSupervisores, "Declaraciones", "Aprobar declaración"},
	{SupervisorsDetraccionesMarkStatus, ModSupervisores, "Declaraciones", "Marcar y quitar «No corresponde» en las actividades (y «Sin clave» en detracciones)"},
	{SupervisorsDeclarationsObserve, ModSupervisores, "Declaraciones", "Observar declaración"},
	{SupervisorsDeclarationsReopen, ModSupervisores, "Declaraciones", "Reabrir declaración entregada (PDT 601/621)"},
	{SupervisorsPdt621ReceiveAny, ModSupervisores, "Declaraciones", "Recepcionar archivador PDT 621 de cualquier empresa"},

	{SupervisorsLiquidationsView, ModSupervisores, "Liquidaciones", "Ver liquidación tributaria"},
	{SupervisorsLiquidationsCreate, ModSupervisores, "Liquidaciones", "Crear liquidación tributaria"},
	{SupervisorsLiquidationsUpdate, ModSupervisores, "Liquidaciones", "Editar liquidación tributaria"},
	{SupervisorsLiquidationsDelete, ModSupervisores, "Liquidaciones", "Eliminar liquidación tributaria"},
	{SupervisorsLiquidationsApprove, ModSupervisores, "Liquidaciones", "Aprobar liquidación tributaria"},

	{SupervisorsObservationsView, ModSupervisores, "Observaciones", "Ver observaciones"},
	{SupervisorsObservationsCreate, ModSupervisores, "Observaciones", "Registrar observaciones"},

	// ───────────── Ventas (POS) ─────────────
	{SalesEmit, ModVentas, "Punto de venta", "Emitir comprobante (venta rápida)"},
	{SalesHistory, ModVentas, "Punto de venta", "Historial de ventas emitidas"},
	{SalesCatalogPick, ModVentas, "Punto de venta", "Buscar productos en venta"},
	{SalesCompaniesPick, ModVentas, "Punto de venta", "Seleccionar cliente en venta"},
	{SalesLinePriceEdit, ModVentas, "Punto de venta", "Modificar precio al vender"},

	// ───────────── Estudio ─────────────
	{SettingsFirmView, ModEstudio, "Configuración", "Ver configuración fiscal completa"},
	{SettingsFirmBrandingView, ModEstudio, "Configuración", "Ver branding / datos públicos"},
	{SettingsFirmUpdate, ModEstudio, "Configuración", "Actualizar configuración del estudio"},
	{SettingsFirmUploadLogo, ModEstudio, "Configuración", "Subir logo del estudio"},
	{SettingsFirmUploadBankLogo, ModEstudio, "Configuración", "Subir logo banco en estado de cuenta"},
	{SettingsFirmUploadPaymentQR, ModEstudio, "Configuración", "Subir QR de pagos en estado de cuenta"},

	{SecurityEventsView, ModEstudio, "Seguridad", "Ver la bitácora de seguridad (accesos, fallos y bloqueos)"},
	{SecurityDevicesManage, ModEstudio, "Seguridad", "Administrar dispositivos de confianza y aprobar equipos nuevos"},
	{ClientAccessManage, ModEstudio, "Accesos de clientes", "Gestionar los accesos de los clientes a la app (crear, restablecer, bloquear, vincular empresas)"},
	{UsersView, ModEstudio, "Usuarios", "Ver usuarios"},
	{UsersCreate, ModEstudio, "Usuarios", "Crear usuario"},
	{UsersUpdate, ModEstudio, "Usuarios", "Editar usuario"},
	{UsersDelete, ModEstudio, "Usuarios", "Eliminar usuario"},

	{RBACRolesView, ModEstudio, "Roles y permisos", "Ver roles y matriz de permisos"},
	{RBACRolesManage, ModEstudio, "Roles y permisos", "Administrar roles y permisos"},
	{RBACPermissionsCatalog, ModEstudio, "Roles y permisos", "Ver catálogo de permisos"},

	{FiscalSeriesView, ModEstudio, "Series y correlativos", "Ver las series y correlativos de Contabilidad"},
	{FiscalSeriesManage, ModEstudio, "Series y correlativos", "Gestionar las series y correlativos de Contabilidad"},
	{SeriesAdministracionView, ModEstudio, "Series y correlativos", "Ver las series y correlativos de Administración"},
	{SeriesAdministracionManage, ModEstudio, "Series y correlativos", "Gestionar las series y correlativos de Administración"},

	{AccessStudio, ModFinanzas, "Alcance del estudio", "Ver TODAS las empresas del estudio (ignora el filtro por asignación)"},

	// ───────────── Administración ─────────────
	{AdminCalendarView, ModAdministracion, "Calendario", "Ver el calendario de Administración"},
	{AdminCalendarManage, ModAdministracion, "Calendario", "Crear, editar y eliminar eventos del calendario de Administración"},
	{AdminBirthdaysView, ModAdministracion, "Cumpleaños", "Ver el control de cumpleaños de gerentes de empresas"},
	{BooksView, ModAdministracion, "Archivos contables", "Ver el inventario de libros contables y societarios, y sus entregas"},
	{BooksManage, ModAdministracion, "Archivos contables", "Registrar y editar libros, imprimir etiquetas y archivarlos"},
	{BooksLoan, ModAdministracion, "Archivos contables", "Entregar libros a los clientes y registrar su devolución"},
	{BooksCatalog, ModAdministracion, "Archivos contables", "Administrar los tipos de libro"},

	{IncorporationView, ModAdministracion, "Constitución de empresas", "Ver los expedientes de constitución de empresas"},
	{IncorporationManage, ModAdministracion, "Constitución de empresas", "Abrir y editar expedientes de constitución, y marcarlos como abandonados"},
	{IncorporationSupervise, ModAdministracion, "Constitución de empresas", "Anular y reabrir expedientes de constitución"},
	{IncorporationCatalog, ModAdministracion, "Constitución de empresas", "Administrar las notarías y los catálogos de constitución"},
	{IncorporationFinance, ModAdministracion, "Constitución de empresas", "Ver márgenes y resultados de constitución y editar el tarifario"},

	// Ventas de Administración (permisos propios; los de Contabilidad son otros).
	{AdminSalesEmit, ModAdministracion, "Ventas", "Emitir comprobante (venta rápida)"},
	{AdminSalesHistory, ModAdministracion, "Ventas", "Historial de ventas emitidas (las propias)"},
	{AdminSalesHistoryAll, ModAdministracion, "Ventas", "Ver las ventas de todos los usuarios"},
	{AdminSalesCatalogPick, ModAdministracion, "Ventas", "Buscar productos en venta"},
	{AdminSalesCompaniesPick, ModAdministracion, "Ventas", "Seleccionar cliente en venta"},
	{AdminSalesLinePriceEdit, ModAdministracion, "Ventas", "Modificar precio al vender"},
	{AdminSalesAnnul, ModAdministracion, "Ventas", "Anular una venta con nota de crédito"},

	// Productos y servicios de Administración (catálogo propio).
	{AdminProductsView, ModAdministracion, "Productos y servicios", "Ver productos y servicios"},
	{AdminProductsCreate, ModAdministracion, "Productos y servicios", "Crear producto o servicio"},
	{AdminProductsUpdate, ModAdministracion, "Productos y servicios", "Editar producto o servicio"},
	{AdminProductsDelete, ModAdministracion, "Productos y servicios", "Eliminar producto o servicio"},
	{AdminProductCategoriesView, ModAdministracion, "Productos y servicios", "Ver categorías de producto"},
	{AdminProductCategoriesCreate, ModAdministracion, "Productos y servicios", "Crear categoría de producto"},
}

// ─────────────────────────── Roles del sistema ────────────────────────────

// Códigos de rol de sistema (fuente única; antes duplicados en database/rbac_seed.go).
const (
	RoleSuperusuario       = "super_usuario"
	RoleAdministrador      = "Administrador"
	RoleSupervisor         = "Supervisor"
	RoleContador           = "Contador"
	RoleAsistente          = "Asistente"
	RoleAnalista           = "Analista"
	RoleGerencia           = "Gerencia"
	RoleEmisorComprobantes = "EmisorComprobantes"
)

// Los roles de Administración y Estudio (RoleAdmin…, RoleEstudio…) están en role_areas.go.

// SystemRoleCodes todos los roles de sistema (para semilla y reconciliación).
func SystemRoleCodes() []string {
	return []string{
		RoleSuperusuario, RoleAdministrador, RoleSupervisor, RoleContador,
		RoleAsistente, RoleAnalista, RoleGerencia, RoleEmisorComprobantes,
		RoleAdminEncargadoArchivos, RoleAdminAdministrador, RoleAdminGerencia, RoleAdminConstitucion, RoleAdminSupervisorConst,
		RoleEstudioAdministrador, RoleEstudioFacturacion,
	}
}

// DefaultRoleCode rol asignado a usuarios sin roles.
const DefaultRoleCode = RoleAsistente

// supervisorDeny lo que NO tienen Supervisor / Administrador / Gerencia (tienen el resto).
// Nota: FinanceSunatDueDatesManage NO está aquí a propósito — Administrador lo tiene
// (ver administradorCodes) pero Supervisor y Gerencia no (ver gerenciaSupervisorCodes):
// es el primer permiso del sistema con separación real entre estos tres roles.
var supervisorDeny = []string{
	AccessStudio,
	UsersView, UsersCreate, UsersUpdate, UsersDelete,
	RBACRolesView, RBACRolesManage, RBACPermissionsCatalog,
	SettingsFirmView, SettingsFirmUpdate, SettingsFirmUploadLogo, SettingsFirmUploadBankLogo, SettingsFirmUploadPaymentQR,
	CompaniesDelete, SubscriptionPlansDelete, PlanCategoriesDelete, PaymentsDelete, PaymentsViewVoided,
	FinanceCalendarManage, CompanyCredentialsManage, CompanyCredentialsImport,
	CompanyCredentialsInactiveView,
	SupervisorsDeclarationsReopen,
}

// contadorDeny lo que NO tiene Contador (además de todo el módulo supervisores, ver contadorCodes).
var contadorDeny = []string{
	AccessStudio, AdminCalendarView, AdminCalendarManage, AdminBirthdaysView, BooksView, BooksManage, BooksLoan, BooksCatalog,
	IncorporationView, IncorporationManage, IncorporationSupervise, IncorporationCatalog, IncorporationFinance,
	UsersView, UsersCreate, UsersUpdate, UsersDelete,
	RBACRolesView, RBACRolesManage, RBACPermissionsCatalog,
	SettingsFirmView, SettingsFirmUpdate, SettingsFirmUploadLogo, SettingsFirmUploadBankLogo, SettingsFirmUploadPaymentQR,
	CompaniesValidateRUC, CompaniesNextCode, CompaniesImportTemplate, CompaniesImportSpreadsheet,
	CompaniesCreate, CompaniesUpdate, CompaniesStatus, CompaniesDelete,
	SubscriptionPlansCreate, SubscriptionPlansUpdate, SubscriptionPlansTiers, SubscriptionPlansDelete,
	PlanCategoriesDelete, PaymentsDelete, PaymentsViewVoided, ProductsDelete, AdminProductsDelete,
	FinanceSunatDueDatesManage,
	CompanyCredentialsSolView, CompanyCredentialsInactiveView,
	SecurityEventsView, SecurityDevicesManage,
	ClientAccessManage,
}

// asistenteCodes lista cerrada del rol Asistente.
var asistenteCodes = []string{
	DashboardView,
	CompaniesView, CompaniesAssignAssistant, CompaniesManagerUpdate,
	ContactsView, ContactsCreate, ContactsUpdate, ContactsDelete,
	DocumentsView,
	PaymentsView, PaymentsCreate, PaymentsIssueComprobante, PaymentsUploadAttachment,
	ProductsView, ProductCategoriesView, PlanCategoriesView, SubscriptionPlansView,
	FiscalSeriesView, FiscalReceiptsList, FiscalReceiptsCreatePayment, FiscalReceiptsLinkPayment,
	FiscalReceiptsPatchTax, FiscalReceiptsDiscard,
	TaxSettlementsPreview, TaxSettlementsList, TaxSettlementsView, TaxSettlementsPaymentSuggestions,
	FinanceCalendarView, CompanyCredentialsView, CompanyCredentialsSireEdit, FinanceSunatDueDatesView,
	SupervisorsDashboardView, SupervisorsPeriodsView,
	SupervisorsControlsView, SupervisorsControlsUpdate,
	SupervisorsDeclarationsView, SupervisorsDeclarationsUpdate,
	SupervisorsLiquidationsView, SupervisorsLiquidationsUpdate,
	SupervisorsObservationsView, SupervisorsObservationsCreate,
	SupervisorsHistoryView, SupervisorsAttachmentsUpload, SupervisorsNotificationsView,
	SupervisorsDetraccionesMarkStatus,
	// Membrete del estudio (sin tokens Tukifac) — necesario para generar el PDF de Preliminar de
	// Ventas desde el módulo del asistente.
	SettingsFirmBrandingView,
}

// analistaCodes lista cerrada del rol Analista (avance de trabajo; sin asignar).
var analistaCodes = []string{
	CompaniesManagerUpdate, SettingsFirmBrandingView,
	SupervisorsDashboardView, SupervisorsPeriodsView,
	SupervisorsControlsView, SupervisorsControlsUpdate,
	SupervisorsDeclarationsView, SupervisorsDeclarationsUpdate,
	SupervisorsLiquidationsView, SupervisorsLiquidationsCreate, SupervisorsLiquidationsUpdate,
	SupervisorsReportsView,
	SupervisorsObservationsView, SupervisorsObservationsCreate,
	SupervisorsHistoryView, SupervisorsAttachmentsUpload, SupervisorsNotificationsView,
	FinanceCalendarView, CompanyCredentialsView, FinanceSunatDueDatesView,
	FiscalSeriesView, FiscalReceiptsList, FiscalReceiptsLinkPayment,
	FiscalReceiptsPatchTax, FiscalReceiptsDiscard, PaymentsIssueComprobante,
}

// emisorCodes lista cerrada del rol Emisor de Comprobantes (POS).
var emisorCodes = []string{
	SalesEmit, SalesHistory, SalesCatalogPick, SalesCompaniesPick, SalesLinePriceEdit,
	AdminSalesEmit, AdminSalesHistory, AdminSalesCatalogPick, AdminSalesCompaniesPick, AdminSalesLinePriceEdit,
	SettingsFirmBrandingView,
}

// ─────────────────────────── Derivados (init) ────────────────────────────

var (
	// AllPermissionCodes lista completa (derivada del registro). Se conserva como var
	// para compatibilidad con quien la consume; ya no se mantiene a mano.
	AllPermissionCodes []string
	permByCode         map[string]PermDef
)

func init() {
	permByCode = make(map[string]PermDef, len(registryDefs))
	AllPermissionCodes = make([]string, 0, len(registryDefs))
	for _, d := range registryDefs {
		if _, dup := permByCode[d.Code]; dup {
			panic("rbac: permiso duplicado en el registro: " + d.Code)
		}
		permByCode[d.Code] = d
		AllPermissionCodes = append(AllPermissionCodes, d.Code)
	}
	// Validación de arranque: toda lista de rol debe referenciar permisos existentes.
	for _, rc := range SystemRoleCodes() {
		for _, code := range RolePermissionCodes(rc) {
			if _, ok := permByCode[code]; !ok {
				panic("rbac: rol " + rc + " referencia permiso inexistente: " + code)
			}
		}
	}
}

// PermDefs devuelve el catálogo declarativo (para la semilla).
func PermDefs() []PermDef { return registryDefs }

// LookupPerm devuelve la definición de un código.
func LookupPerm(code string) (PermDef, bool) {
	d, ok := permByCode[code]
	return d, ok
}

func codesExcept(deny []string) []string {
	skip := make(map[string]struct{}, len(deny))
	for _, c := range deny {
		skip[c] = struct{}{}
	}
	out := make([]string, 0, len(AllPermissionCodes))
	for _, c := range AllPermissionCodes {
		if _, ok := skip[c]; !ok {
			out = append(out, c)
		}
	}
	return out
}

func contadorCodes() []string {
	deny := append([]string(nil), contadorDeny...)
	for _, d := range registryDefs {
		if d.Module == ModSupervisores {
			deny = append(deny, d.Code)
		}
	}
	return codesExcept(deny)
}

// administradorCodes: todo lo del grupo "administración de área" (supervisorDeny) MÁS los
// permisos exclusivos de Administrador (hoy: gestionar el cronograma de vencimientos SUNAT).
func administradorCodes() []string {
	return codesExcept(supervisorDeny)
}

// gerenciaSupervisorCodes: mismo alcance que Administrador, salvo los permisos que son
// exclusivos de Administrador. Función compartida por Gerencia y Supervisor — hoy tienen
// exactamente el mismo conjunto entre sí, pero cada uno se resuelve por su propia función
// para poder diferenciarlos sin tocar Administrador si en el futuro hace falta.
func gerenciaSupervisorCodes() []string {
	deny := append([]string(nil), supervisorDeny...)
	deny = append(deny, FinanceSunatDueDatesManage, SupervisorsPdt621ReceiveAny, SecurityEventsView, SecurityDevicesManage, ClientAccessManage,
		AdminCalendarView, AdminCalendarManage, AdminBirthdaysView, BooksView, BooksManage, BooksLoan, BooksCatalog,
		IncorporationView, IncorporationManage, IncorporationSupervise, IncorporationCatalog, IncorporationFinance)
	return codesExcept(deny)
}

func removeCode(codes []string, code string) []string {
	out := codes[:0:0]
	for _, c := range codes {
		if c != code {
			out = append(out, c)
		}
	}
	return out
}

// RolePermissionCodes conjunto canónico de permisos de un rol de sistema.
// FUENTE ÚNICA: semilla, reconciliación y tests derivan de aquí.
func RolePermissionCodes(roleCode string) []string {
	codes := rolePermissionCodesRaw(roleCode)
	if roleCode == RoleSuperusuario || codes == nil {
		return codes
	}
	// Cada rol solo lleva permisos de su área (más los comunes) y su permiso de entrada.
	return restrictToArea(codes, RoleArea(roleCode))
}

func rolePermissionCodesRaw(roleCode string) []string {
	switch roleCode {
	case RoleSuperusuario:
		return append([]string(nil), AllPermissionCodes...)
	case RoleAdministrador:
		return administradorCodes()
	case RoleSupervisor:
		return gerenciaSupervisorCodes()
	case RoleGerencia:
		// Igual que Supervisor salvo ver usuario/clave SOL (solo Administrador, Supervisor y Super usuario).
		return removeCode(gerenciaSupervisorCodes(), CompanyCredentialsSolView)
	case RoleContador:
		return contadorCodes()
	case RoleAsistente:
		return append([]string(nil), asistenteCodes...)
	case RoleAnalista:
		return append([]string(nil), analistaCodes...)
	case RoleEmisorComprobantes:
		return append([]string(nil), emisorCodes...)
	case RoleAdminEncargadoArchivos:
		return adminEncargadoArchivosCodes()
	case RoleAdminConstitucion:
		return adminConstitucionCodes()
	case RoleAdminSupervisorConst:
		return adminSupervisorConstCodes()
	case RoleAdminAdministrador:
		return adminAdministradorCodes()
	case RoleAdminGerencia:
		return adminGerenciaCodes()
	case RoleEstudioAdministrador:
		return estudioAdministradorCodes()
	case RoleEstudioFacturacion:
		return estudioFacturacionCodes()
	default:
		return nil
	}
}

package rbac

// Códigos de permiso (module.action). Usar en rutas y frontend.
const (
	// AccessStudio ver todas las empresas / datos globales del estudio (antes ligado solo al rol administrador).
	AccessStudio = "contabilidad.access.studio"

	// Entrada a cada área. NO son permisos de la base de datos ni se asignan a roles: se DERIVAN de los roles del usuario
	// (tener un rol del área = entrar a ella; el Super usuario entra a todas). Viajan al frontend junto con sus permisos.
	AccessAccounting     = "area.contabilidad"
	AccessAdministration = "area.administracion"
	AccessStudioArea     = "area.estudio"

	// Área Administración: calendario propio (independiente del contable) y control de cumpleaños de gerentes.
	AdminCalendarView   = "administracion.calendar_view"
	AdminCalendarManage = "administracion.calendar_manage"
	AdminBirthdaysView  = "administracion.birthdays_view"

	// Área Administración → Archivos contables: libros físicos de las empresas clientes. Solo Super usuario y
	// Administrador por defecto (Contabilidad no entrega libros).
	BooksView    = "administracion.books.view"
	BooksManage  = "administracion.books.manage"  // registrar y editar libros, archivarlos
	BooksLoan    = "administracion.books.loan"    // entregar libros a un cliente y recibir su devolución
	BooksCatalog = "administracion.books.catalog" // administrar los tipos de libro

	// Área Administración → Constitución de empresas: expedientes de constitución de sociedades (reemplaza el Excel de control).
	IncorporationView      = "administracion.incorporation.view"      // ver los expedientes
	IncorporationManage    = "administracion.incorporation.manage"    // abrir y editar expedientes, abandonarlos
	IncorporationSupervise = "administracion.incorporation.supervise" // anular y reabrir expedientes, reasignar
	IncorporationCatalog   = "administracion.incorporation.catalog"   // notarías y catálogos del módulo
	IncorporationFinance   = "administracion.incorporation.finance"   // márgenes, resultados y tarifario de constitución

	DashboardView = "contabilidad.dashboard.view"

	SettingsFirmView            = "estudio.settings.firm_view"
	SettingsFirmBrandingView    = "comun.settings.firm_branding_view"
	SettingsFirmUpdate          = "estudio.settings.firm_update"
	SettingsFirmUploadLogo      = "estudio.settings.firm_upload_logo"
	SettingsFirmUploadBankLogo  = "estudio.settings.firm_upload_bank_logo"
	SettingsFirmUploadPaymentQR = "estudio.settings.firm_upload_payment_qr"

	CompaniesValidateRUC       = "contabilidad.companies.validate_ruc"
	CompaniesNextCode          = "contabilidad.companies.next_code"
	CompaniesImportTemplate    = "contabilidad.companies.import_template"
	CompaniesImportSpreadsheet = "contabilidad.companies.import_spreadsheet"
	CompaniesCreate            = "contabilidad.companies.create"
	CompaniesUpdate            = "contabilidad.companies.update"
	CompaniesStatus            = "contabilidad.companies.status"
	CompaniesDelete            = "contabilidad.companies.delete"
	CompaniesView              = "contabilidad.companies.view"
	CompaniesAssignAccountant  = "contabilidad.companies.assign_accountant"
	CompaniesAssignSupervisor  = "contabilidad.companies.assign_supervisor"
	CompaniesAssignAssistant   = "contabilidad.companies.assign_assistant"
	// CompaniesManagerUpdate registrar el gerente de la empresa y su fecha de nacimiento (Asistente → Empresas).
	CompaniesManagerUpdate   = "contabilidad.companies.manager_update"
	CompaniesExternalView    = "contabilidad.companies.external_view"
	CompaniesConvertToStudio = "contabilidad.companies.convert_to_studio"
	CompaniesValidateDNI     = "contabilidad.companies.validate_dni"

	ContactsView   = "contabilidad.contacts.view"
	ContactsCreate = "contabilidad.contacts.create"
	ContactsUpdate = "contabilidad.contacts.update"
	ContactsDelete = "contabilidad.contacts.delete"

	DocumentsView   = "contabilidad.documents.view"
	DocumentsCreate = "contabilidad.documents.create"
	DocumentsUpdate = "contabilidad.documents.update"
	DocumentsDelete = "contabilidad.documents.delete"

	PaymentsView             = "contabilidad.payments.view"
	PaymentsCreate           = "contabilidad.payments.create"
	PaymentsUpdate           = "contabilidad.payments.update"
	PaymentsDelete           = "contabilidad.payments.delete"
	PaymentsIssueComprobante = "contabilidad.payments.issue_comprobante"
	PaymentsUploadAttachment = "contabilidad.payments.upload_attachment"
	// PaymentsViewVoided (Fase 7, decisión J.2): permiso dedicado para la vía de auditoría de pagos
	// anulados — separado de PaymentsView (listado activo) y de PaymentsDelete (capacidad de anular),
	// para poder otorgar acceso de auditoría sin acoplarlo a ninguno de los otros dos.
	PaymentsViewVoided = "contabilidad.payments.view_voided"

	UsersView   = "estudio.users.view"
	UsersCreate = "estudio.users.create"
	UsersUpdate = "estudio.users.update"
	UsersDelete = "estudio.users.delete"

	ReportsFinancialView = "contabilidad.reports.financial_view"

	FiscalSeriesView            = "estudio.series_contabilidad.view"
	FiscalSeriesManage          = "estudio.series_contabilidad.manage"
	FiscalReceiptsList          = "contabilidad.fiscal.receipts_list"
	FiscalReceiptsCreatePayment = "contabilidad.fiscal.receipts_create_payment"
	FiscalReceiptsLinkPayment   = "contabilidad.fiscal.receipts_link_payment"
	FiscalReceiptsPatchTax      = "contabilidad.fiscal.receipts_patch_tax_settlement"
	FiscalReceiptsDiscard       = "contabilidad.fiscal.receipts_discard"
	FiscalReceiptsCreditNote    = "contabilidad.fiscal.receipts_credit_note"

	ProductsView   = "contabilidad.products.view"
	ProductsCreate = "contabilidad.products.create"
	ProductsUpdate = "contabilidad.products.update"
	ProductsDelete = "contabilidad.products.delete"

	ProductCategoriesView   = "contabilidad.product_categories.view"
	ProductCategoriesCreate = "contabilidad.product_categories.create"

	PlanCategoriesView   = "contabilidad.plan_categories.view"
	PlanCategoriesCreate = "contabilidad.plan_categories.create"
	PlanCategoriesUpdate = "contabilidad.plan_categories.update"
	PlanCategoriesDelete = "contabilidad.plan_categories.delete"

	SubscriptionPlansView   = "contabilidad.subscription_plans.view"
	SubscriptionPlansCreate = "contabilidad.subscription_plans.create"
	SubscriptionPlansUpdate = "contabilidad.subscription_plans.update"
	SubscriptionPlansTiers  = "contabilidad.subscription_plans.tiers"
	SubscriptionPlansDelete = "contabilidad.subscription_plans.delete"

	LiquidationRun = "contabilidad.liquidation.run"

	TaxSettlementsPreview            = "contabilidad.tax_settlements.preview"
	TaxSettlementsList               = "contabilidad.tax_settlements.list"
	TaxSettlementsView               = "contabilidad.tax_settlements.view"
	TaxSettlementsPaymentSuggestions = "contabilidad.tax_settlements.payment_suggestions"
	TaxSettlementsCreate             = "contabilidad.tax_settlements.create"
	TaxSettlementsUpdate             = "contabilidad.tax_settlements.update"
	TaxSettlementsEmit               = "contabilidad.tax_settlements.emit"
	TaxSettlementsDelete             = "contabilidad.tax_settlements.delete"

	RBACRolesView          = "estudio.rbac.roles_view"
	RBACRolesManage        = "estudio.rbac.roles_manage"
	RBACPermissionsCatalog = "estudio.rbac.permissions_catalog"

	SupervisorsDashboardView = "contabilidad.supervisors.dashboard_view"

	SupervisorsPeriodsView      = "contabilidad.supervisors.periods_view"
	SupervisorsPeriodsCreate    = "contabilidad.supervisors.periods_create"
	SupervisorsPeriodsUpdate    = "contabilidad.supervisors.periods_update"
	SupervisorsPeriodsDelete    = "contabilidad.supervisors.periods_delete"
	SupervisorsPeriodsClose     = "contabilidad.supervisors.periods_close"
	SupervisorsPeriodsBootstrap = "contabilidad.supervisors.periods_bootstrap"

	SupervisorsControlsView   = "contabilidad.supervisors.controls_view"
	SupervisorsControlsCreate = "contabilidad.supervisors.controls_create"
	SupervisorsControlsUpdate = "contabilidad.supervisors.controls_update"
	SupervisorsControlsDelete = "contabilidad.supervisors.controls_delete"

	SupervisorsDeclarationsView    = "contabilidad.supervisors.declarations_view"
	SupervisorsDeclarationsCreate  = "contabilidad.supervisors.declarations_create"
	SupervisorsDeclarationsUpdate  = "contabilidad.supervisors.declarations_update"
	SupervisorsDeclarationsDelete  = "contabilidad.supervisors.declarations_delete"
	SupervisorsDeclarationsApprove = "contabilidad.supervisors.declarations_approve"
	// SupervisorsDetraccionesMarkStatus marcar un registro de Estado cta. detracciones como «Sin clave» o «No corresponde».
	// Permiso propio (antes colgaba de «Aprobar declaración», que el asistente no tiene): lo usan el asistente y el supervisor.
	SupervisorsDetraccionesMarkStatus = "contabilidad.supervisors.detracciones_mark_status"
	SupervisorsDeclarationsObserve    = "contabilidad.supervisors.declarations_observe"
	// SupervisorsDeclarationsReopen (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §7): revertir una
	// declaración pdt_601/pdt_621 ya "entregada" de vuelta a "por_revisar". Permiso dedicado y separado
	// de Update/Approve/Observe, asignado únicamente a Super usuario — mismo criterio ya usado para
	// PaymentsViewVoided.
	SupervisorsDeclarationsReopen = "contabilidad.supervisors.declarations_reopen"
	// SupervisorsPdt621ReceiveAny recepcionar el archivador PDT 621 de CUALQUIER empresa, no solo de
	// las que el usuario supervisa (por defecto solo puede el supervisor asignado). Exclusivo de
	// Administrador (y Super usuario), mismo criterio que FinanceSunatDueDatesManage.
	SupervisorsPdt621ReceiveAny = "contabilidad.supervisors.pdt621_receive_any"

	SupervisorsLiquidationsView    = "contabilidad.supervisors.liquidations_view"
	SupervisorsLiquidationsCreate  = "contabilidad.supervisors.liquidations_create"
	SupervisorsLiquidationsUpdate  = "contabilidad.supervisors.liquidations_update"
	SupervisorsLiquidationsDelete  = "contabilidad.supervisors.liquidations_delete"
	SupervisorsLiquidationsApprove = "contabilidad.supervisors.liquidations_approve"

	SupervisorsReportsView = "contabilidad.supervisors.reports_view"

	SupervisorsObservationsView   = "contabilidad.supervisors.observations_view"
	SupervisorsObservationsCreate = "contabilidad.supervisors.observations_create"
	SupervisorsHistoryView        = "contabilidad.supervisors.history_view"
	SupervisorsAttachmentsUpload  = "contabilidad.supervisors.attachments_upload"
	SupervisorsNotificationsView  = "contabilidad.supervisors.notifications_view"

	FinanceCalendarView   = "contabilidad.finance.calendar_view"
	FinanceCalendarManage = "contabilidad.finance.calendar_manage"

	CompanyCredentialsView   = "contabilidad.finance.company_credentials_view"
	CompanyCredentialsManage = "contabilidad.finance.company_credentials_manage"
	CompanyCredentialsImport = "contabilidad.finance.company_credentials_import"
	// CompanyCredentialsSolView ver Usuario y Clave SOL en Claves SOL (Administrador, Supervisor y Super
	// usuario). Sin este permiso el servidor ni siquiera envía esos dos datos: el usuario solo usa el
	// acceso directo a SUNAT, que el servidor genera con la clave guardada.
	CompanyCredentialsSolView = "contabilidad.finance.company_credentials_sol_view"
	// SecurityDevicesManage administrar los dispositivos de confianza: aprobar equipos nuevos, quitar equipos, dejar a
	// alguien sin verificación en dos pasos y cambiar el modo. Por defecto Super usuario y Administrador.
	SecurityDevicesManage = "estudio.security.devices_manage"

	// ClientAccessManage gestionar los accesos de los clientes a la app Android: crear usuario, restablecer
	// contraseña, desbloquear, vincular o quitar empresas y cerrar sesiones; también la configuración de la app
	// (WhatsApp, equipo, cuentas de pago y comunicados). Es el ÚNICO permiso del módulo: el cliente no tiene roles ni
	// permisos. Es del área Estudio (configuración del estudio): por defecto Super usuario y Administrador del estudio.
	ClientAccessManage = "estudio.client_access.manage"

	// SecurityEventsView ver la bitácora de seguridad (inicios de sesión, fallos, bloqueos y cambios de contraseña).
	// Por defecto lo tienen Super usuario y Administrador.
	SecurityEventsView = "estudio.security.events_view"

	// CompanyCredentialsInactiveView filtro "Solo empresas inactivas" de Claves SOL. Por defecto solo el Super
	// usuario; el resto de roles lo recibe desde la matriz de permisos (Roles).
	CompanyCredentialsInactiveView = "contabilidad.finance.company_credentials_inactive_view"
	// CompanyCredentialsSireEdit registrar solo el Client ID y el Client Secret de la API SIRE de una empresa (desde
	// Herramientas → SIRE / RH). Es de escritura: nadie recibe de vuelta el secreto. El asistente lo tiene para dejar lista
	// la empresa sin necesitar editar el resto de las claves.
	CompanyCredentialsSireEdit = "contabilidad.finance.company_credentials_sire_edit"

	FinanceSunatDueDatesView   = "contabilidad.finance.sunat_due_dates_view"
	FinanceSunatDueDatesManage = "contabilidad.finance.sunat_due_dates_manage"

	SalesEmit          = "contabilidad.sales.emit"
	SalesHistory       = "contabilidad.sales.history"
	SalesCatalogPick   = "contabilidad.sales.catalog_pick"
	SalesCompaniesPick = "contabilidad.sales.companies_pick"
	SalesLinePriceEdit = "contabilidad.sales.line_price_edit"
)

// AllPermissionCodes y la matriz rol→permiso se derivan del registro declarativo
// (ver registry.go). Este archivo solo define las constantes de código.

// ───────── Área Administración: permisos PROPIOS (copias independientes de los de Contabilidad) ─────────
// Mismo nombre de módulo, permisos completamente distintos: ningún rol de Contabilidad los tiene por tener los de allá.
const (
	// Ventas de Administración.
	AdminSalesEmit    = "administracion.sales.emit"
	AdminSalesHistory = "administracion.sales.history"
	// AdminSalesHistoryAll ver las ventas de TODOS los usuarios (sin él, solo las propias). Copia de FiscalReceiptsList.
	AdminSalesHistoryAll    = "administracion.sales.history_all"
	AdminSalesCatalogPick   = "administracion.sales.catalog_pick"
	AdminSalesCompaniesPick = "administracion.sales.companies_pick"
	AdminSalesLinePriceEdit = "administracion.sales.line_price_edit"
	// AdminSalesAnnul anular una venta de Administración con nota de crédito.
	AdminSalesAnnul = "administracion.sales.annul"

	// Productos y servicios de Administración (catálogo propio, separado del de Contabilidad).
	AdminProductsView            = "administracion.products.view"
	AdminProductsCreate          = "administracion.products.create"
	AdminProductsUpdate          = "administracion.products.update"
	AdminProductsDelete          = "administracion.products.delete"
	AdminProductCategoriesView   = "administracion.products.categories_view"
	AdminProductCategoriesCreate = "administracion.products.categories_create"
)

// Configuración de las series de cada área (viven en el área Estudio, que es donde se configura todo). Las de Contabilidad
// son FiscalSeriesView / FiscalSeriesManage (sus nombres conservan el histórico).
const (
	SeriesAdministracionView   = "estudio.series_administracion.view"
	SeriesAdministracionManage = "estudio.series_administracion.manage"
)

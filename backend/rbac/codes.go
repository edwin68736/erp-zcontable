package rbac

// Códigos de permiso (module.action). Usar en rutas y frontend.
const (
	// AccessStudio ver todas las empresas / datos globales del estudio (antes ligado solo al rol administrador).
	AccessStudio = "access.studio"

	// AccessAccounting entrar al área Contabilidad (todo lo que el ERP tenía antes de separar áreas).
	AccessAccounting = "access.accounting"
	// AccessAdministration entrar al área Administración (gestión interna del estudio; en construcción).
	AccessAdministration = "access.administration"
	// AccessStudioArea entrar al área Estudio: ajustes generales del estudio (datos, usuarios, roles, seguridad, facturación)
	// y la configuración de cada área. Es un área independiente de Contabilidad y de Administración.
	AccessStudioArea = "access.study_area"

	// Área Administración: calendario propio (independiente del contable) y control de cumpleaños de gerentes.
	AdminCalendarView   = "admin.calendar_view"
	AdminCalendarManage = "admin.calendar_manage"
	AdminBirthdaysView  = "admin.birthdays_view"

	// Área Administración → Archivos contables: libros físicos de las empresas clientes. Solo Super usuario y
	// Administrador por defecto (Contabilidad no entrega libros).
	BooksView    = "books.view"
	BooksManage  = "books.manage"  // registrar y editar libros, archivarlos
	BooksLoan    = "books.loan"    // entregar libros a un cliente y recibir su devolución
	BooksCatalog = "books.catalog" // administrar los tipos de libro

	DashboardView = "dashboard.view"

	SettingsFirmView            = "settings.firm_view"
	SettingsFirmBrandingView    = "settings.firm_branding_view"
	SettingsFirmUpdate          = "settings.firm_update"
	SettingsFirmUploadLogo      = "settings.firm_upload_logo"
	SettingsFirmUploadBankLogo  = "settings.firm_upload_bank_logo"
	SettingsFirmUploadPaymentQR = "settings.firm_upload_payment_qr"

	CompaniesValidateRUC       = "companies.validate_ruc"
	CompaniesNextCode          = "companies.next_code"
	CompaniesImportTemplate    = "companies.import_template"
	CompaniesImportSpreadsheet = "companies.import_spreadsheet"
	CompaniesCreate            = "companies.create"
	CompaniesUpdate            = "companies.update"
	CompaniesStatus            = "companies.status"
	CompaniesDelete            = "companies.delete"
	CompaniesView              = "companies.view"
	CompaniesAssignAccountant  = "companies.assign_accountant"
	CompaniesAssignSupervisor  = "companies.assign_supervisor"
	CompaniesAssignAssistant   = "companies.assign_assistant"
	// CompaniesManagerUpdate registrar el gerente de la empresa y su fecha de nacimiento (Asistente → Empresas).
	CompaniesManagerUpdate   = "companies.manager_update"
	CompaniesExternalView    = "companies.external_view"
	CompaniesConvertToStudio = "companies.convert_to_studio"
	CompaniesValidateDNI     = "companies.validate_dni"

	ContactsView   = "contacts.view"
	ContactsCreate = "contacts.create"
	ContactsUpdate = "contacts.update"
	ContactsDelete = "contacts.delete"

	DocumentsView   = "documents.view"
	DocumentsCreate = "documents.create"
	DocumentsUpdate = "documents.update"
	DocumentsDelete = "documents.delete"

	PaymentsView             = "payments.view"
	PaymentsCreate           = "payments.create"
	PaymentsUpdate           = "payments.update"
	PaymentsDelete           = "payments.delete"
	PaymentsIssueComprobante = "payments.issue_comprobante"
	PaymentsUploadAttachment = "payments.upload_attachment"
	// PaymentsViewVoided (Fase 7, decisión J.2): permiso dedicado para la vía de auditoría de pagos
	// anulados — separado de PaymentsView (listado activo) y de PaymentsDelete (capacidad de anular),
	// para poder otorgar acceso de auditoría sin acoplarlo a ninguno de los otros dos.
	PaymentsViewVoided = "payments.view_voided"

	UsersView   = "users.view"
	UsersCreate = "users.create"
	UsersUpdate = "users.update"
	UsersDelete = "users.delete"

	ReportsFinancialView = "reports.financial_view"

	FiscalSeriesView            = "fiscal.series_view"
	FiscalSeriesManage          = "fiscal.series_manage"
	FiscalReceiptsList          = "fiscal.receipts_list"
	FiscalReceiptsCreatePayment = "fiscal.receipts_create_payment"
	FiscalReceiptsLinkPayment   = "fiscal.receipts_link_payment"
	FiscalReceiptsPatchTax      = "fiscal.receipts_patch_tax_settlement"
	FiscalReceiptsDiscard       = "fiscal.receipts_discard"
	FiscalReceiptsCreditNote    = "fiscal.receipts_credit_note"

	ProductsView   = "products.view"
	ProductsCreate = "products.create"
	ProductsUpdate = "products.update"
	ProductsDelete = "products.delete"

	ProductCategoriesView   = "product_categories.view"
	ProductCategoriesCreate = "product_categories.create"

	PlanCategoriesView   = "plan_categories.view"
	PlanCategoriesCreate = "plan_categories.create"
	PlanCategoriesUpdate = "plan_categories.update"
	PlanCategoriesDelete = "plan_categories.delete"

	SubscriptionPlansView   = "subscription_plans.view"
	SubscriptionPlansCreate = "subscription_plans.create"
	SubscriptionPlansUpdate = "subscription_plans.update"
	SubscriptionPlansTiers  = "subscription_plans.tiers"
	SubscriptionPlansDelete = "subscription_plans.delete"

	LiquidationRun = "liquidation.run"

	TaxSettlementsPreview            = "tax_settlements.preview"
	TaxSettlementsList               = "tax_settlements.list"
	TaxSettlementsView               = "tax_settlements.view"
	TaxSettlementsPaymentSuggestions = "tax_settlements.payment_suggestions"
	TaxSettlementsCreate             = "tax_settlements.create"
	TaxSettlementsUpdate             = "tax_settlements.update"
	TaxSettlementsEmit               = "tax_settlements.emit"
	TaxSettlementsDelete             = "tax_settlements.delete"

	RBACRolesView          = "rbac.roles_view"
	RBACRolesManage        = "rbac.roles_manage"
	RBACPermissionsCatalog = "rbac.permissions_catalog"

	SupervisorsDashboardView = "supervisors.dashboard_view"

	SupervisorsPeriodsView      = "supervisors.periods_view"
	SupervisorsPeriodsCreate    = "supervisors.periods_create"
	SupervisorsPeriodsUpdate    = "supervisors.periods_update"
	SupervisorsPeriodsDelete    = "supervisors.periods_delete"
	SupervisorsPeriodsClose     = "supervisors.periods_close"
	SupervisorsPeriodsBootstrap = "supervisors.periods_bootstrap"

	SupervisorsControlsView   = "supervisors.controls_view"
	SupervisorsControlsCreate = "supervisors.controls_create"
	SupervisorsControlsUpdate = "supervisors.controls_update"
	SupervisorsControlsDelete = "supervisors.controls_delete"

	SupervisorsDeclarationsView    = "supervisors.declarations_view"
	SupervisorsDeclarationsCreate  = "supervisors.declarations_create"
	SupervisorsDeclarationsUpdate  = "supervisors.declarations_update"
	SupervisorsDeclarationsDelete  = "supervisors.declarations_delete"
	SupervisorsDeclarationsApprove = "supervisors.declarations_approve"
	// SupervisorsDetraccionesMarkStatus marcar un registro de Estado cta. detracciones como «Sin clave» o «No corresponde».
	// Permiso propio (antes colgaba de «Aprobar declaración», que el asistente no tiene): lo usan el asistente y el supervisor.
	SupervisorsDetraccionesMarkStatus = "supervisors.detracciones_mark_status"
	SupervisorsDeclarationsObserve    = "supervisors.declarations_observe"
	// SupervisorsDeclarationsReopen (docs/diseno-estados-pdt601-pdt621-2026-09-16.md §7): revertir una
	// declaración pdt_601/pdt_621 ya "entregada" de vuelta a "por_revisar". Permiso dedicado y separado
	// de Update/Approve/Observe, asignado únicamente a Super usuario — mismo criterio ya usado para
	// PaymentsViewVoided.
	SupervisorsDeclarationsReopen = "supervisors.declarations_reopen"
	// SupervisorsPdt621ReceiveAny recepcionar el archivador PDT 621 de CUALQUIER empresa, no solo de
	// las que el usuario supervisa (por defecto solo puede el supervisor asignado). Exclusivo de
	// Administrador (y Super usuario), mismo criterio que FinanceSunatDueDatesManage.
	SupervisorsPdt621ReceiveAny = "supervisors.pdt621_receive_any"

	SupervisorsLiquidationsView    = "supervisors.liquidations_view"
	SupervisorsLiquidationsCreate  = "supervisors.liquidations_create"
	SupervisorsLiquidationsUpdate  = "supervisors.liquidations_update"
	SupervisorsLiquidationsDelete  = "supervisors.liquidations_delete"
	SupervisorsLiquidationsApprove = "supervisors.liquidations_approve"

	SupervisorsReportsView = "supervisors.reports_view"

	SupervisorsObservationsView   = "supervisors.observations_view"
	SupervisorsObservationsCreate = "supervisors.observations_create"
	SupervisorsHistoryView        = "supervisors.history_view"
	SupervisorsAttachmentsUpload  = "supervisors.attachments_upload"
	SupervisorsNotificationsView  = "supervisors.notifications_view"

	FinanceCalendarView   = "finance.calendar_view"
	FinanceCalendarManage = "finance.calendar_manage"

	CompanyCredentialsView   = "finance.company_credentials_view"
	CompanyCredentialsManage = "finance.company_credentials_manage"
	CompanyCredentialsImport = "finance.company_credentials_import"
	// CompanyCredentialsSolView ver Usuario y Clave SOL en Claves SOL (Administrador, Supervisor y Super
	// usuario). Sin este permiso el servidor ni siquiera envía esos dos datos: el usuario solo usa el
	// acceso directo a SUNAT, que el servidor genera con la clave guardada.
	CompanyCredentialsSolView = "finance.company_credentials_sol_view"
	// SecurityDevicesManage administrar los dispositivos de confianza: aprobar equipos nuevos, quitar equipos, dejar a
	// alguien sin verificación en dos pasos y cambiar el modo. Por defecto Super usuario y Administrador.
	SecurityDevicesManage = "security.devices_manage"

	// SecurityEventsView ver la bitácora de seguridad (inicios de sesión, fallos, bloqueos y cambios de contraseña).
	// Por defecto lo tienen Super usuario y Administrador.
	SecurityEventsView = "security.events_view"

	// CompanyCredentialsInactiveView filtro "Solo empresas inactivas" de Claves SOL. Por defecto solo el Super
	// usuario; el resto de roles lo recibe desde la matriz de permisos (Roles).
	CompanyCredentialsInactiveView = "finance.company_credentials_inactive_view"
	// CompanyCredentialsSireEdit registrar solo el Client ID y el Client Secret de la API SIRE de una empresa (desde
	// Herramientas → SIRE / RH). Es de escritura: nadie recibe de vuelta el secreto. El asistente lo tiene para dejar lista
	// la empresa sin necesitar editar el resto de las claves.
	CompanyCredentialsSireEdit = "finance.company_credentials_sire_edit"

	FinanceSunatDueDatesView   = "finance.sunat_due_dates_view"
	FinanceSunatDueDatesManage = "finance.sunat_due_dates_manage"

	SalesEmit          = "sales.emit"
	SalesHistory       = "sales.history"
	SalesCatalogPick   = "sales.catalog_pick"
	SalesCompaniesPick = "sales.companies_pick"
	SalesLinePriceEdit = "sales.line_price_edit"
)

// AllPermissionCodes y la matriz rol→permiso se derivan del registro declarativo
// (ver registry.go). Este archivo solo define las constantes de código.

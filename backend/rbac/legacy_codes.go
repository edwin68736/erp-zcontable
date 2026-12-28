package rbac

// legacyCodes códigos de permiso ANTERIORES a la separación por áreas (paso 2 de docs/permisos-por-area-propuesta-2026-12-28.md)
// → código actual con el área como prefijo. Sirve para migrar las bases existentes (los roles enlazan por id, así que
// renombrar no pierde nada) y para conservar el nombre de las marcas de migración ya aplicadas.
var legacyCodes = map[string]string{
	"access.accounting":                         "estudio.access.accounting",
	"access.administration":                     "estudio.access.administration",
	"access.studio":                             "contabilidad.access.studio",
	"access.study_area":                         "estudio.access.study_area",
	"admin.birthdays_view":                      "administracion.birthdays_view",
	"admin.calendar_manage":                     "administracion.calendar_manage",
	"admin.calendar_view":                       "administracion.calendar_view",
	"books.catalog":                             "administracion.books.catalog",
	"books.loan":                                "administracion.books.loan",
	"books.manage":                              "administracion.books.manage",
	"books.view":                                "administracion.books.view",
	"companies.assign_accountant":               "contabilidad.companies.assign_accountant",
	"companies.assign_assistant":                "contabilidad.companies.assign_assistant",
	"companies.assign_supervisor":               "contabilidad.companies.assign_supervisor",
	"companies.convert_to_studio":               "contabilidad.companies.convert_to_studio",
	"companies.create":                          "contabilidad.companies.create",
	"companies.delete":                          "contabilidad.companies.delete",
	"companies.external_view":                   "contabilidad.companies.external_view",
	"companies.import_spreadsheet":              "contabilidad.companies.import_spreadsheet",
	"companies.import_template":                 "contabilidad.companies.import_template",
	"companies.manager_update":                  "contabilidad.companies.manager_update",
	"companies.next_code":                       "contabilidad.companies.next_code",
	"companies.status":                          "contabilidad.companies.status",
	"companies.update":                          "contabilidad.companies.update",
	"companies.validate_dni":                    "contabilidad.companies.validate_dni",
	"companies.validate_ruc":                    "contabilidad.companies.validate_ruc",
	"companies.view":                            "contabilidad.companies.view",
	"contacts.create":                           "contabilidad.contacts.create",
	"contacts.delete":                           "contabilidad.contacts.delete",
	"contacts.update":                           "contabilidad.contacts.update",
	"contacts.view":                             "contabilidad.contacts.view",
	"dashboard.view":                            "contabilidad.dashboard.view",
	"documents.create":                          "contabilidad.documents.create",
	"documents.delete":                          "contabilidad.documents.delete",
	"documents.update":                          "contabilidad.documents.update",
	"documents.view":                            "contabilidad.documents.view",
	"finance.calendar_manage":                   "contabilidad.finance.calendar_manage",
	"finance.calendar_view":                     "contabilidad.finance.calendar_view",
	"finance.company_credentials_import":        "contabilidad.finance.company_credentials_import",
	"finance.company_credentials_inactive_view": "contabilidad.finance.company_credentials_inactive_view",
	"finance.company_credentials_manage":        "contabilidad.finance.company_credentials_manage",
	"finance.company_credentials_sire_edit":     "contabilidad.finance.company_credentials_sire_edit",
	"finance.company_credentials_sol_view":      "contabilidad.finance.company_credentials_sol_view",
	"finance.company_credentials_view":          "contabilidad.finance.company_credentials_view",
	"finance.sunat_due_dates_manage":            "contabilidad.finance.sunat_due_dates_manage",
	"finance.sunat_due_dates_view":              "contabilidad.finance.sunat_due_dates_view",
	"fiscal.receipts_create_payment":            "contabilidad.fiscal.receipts_create_payment",
	"fiscal.receipts_credit_note":               "contabilidad.fiscal.receipts_credit_note",
	"fiscal.receipts_discard":                   "contabilidad.fiscal.receipts_discard",
	"fiscal.receipts_link_payment":              "contabilidad.fiscal.receipts_link_payment",
	"fiscal.receipts_list":                      "contabilidad.fiscal.receipts_list",
	"fiscal.receipts_patch_tax_settlement":      "contabilidad.fiscal.receipts_patch_tax_settlement",
	"fiscal.series_manage":                      "estudio.series_contabilidad.manage",
	"fiscal.series_view":                        "estudio.series_contabilidad.view",
	"liquidation.run":                           "contabilidad.liquidation.run",
	"payments.create":                           "contabilidad.payments.create",
	"payments.delete":                           "contabilidad.payments.delete",
	"payments.issue_comprobante":                "contabilidad.payments.issue_comprobante",
	"payments.update":                           "contabilidad.payments.update",
	"payments.upload_attachment":                "contabilidad.payments.upload_attachment",
	"payments.view":                             "contabilidad.payments.view",
	"payments.view_voided":                      "contabilidad.payments.view_voided",
	"plan_categories.create":                    "contabilidad.plan_categories.create",
	"plan_categories.delete":                    "contabilidad.plan_categories.delete",
	"plan_categories.update":                    "contabilidad.plan_categories.update",
	"plan_categories.view":                      "contabilidad.plan_categories.view",
	"product_categories.create":                 "contabilidad.product_categories.create",
	"product_categories.view":                   "contabilidad.product_categories.view",
	"products.create":                           "contabilidad.products.create",
	"products.delete":                           "contabilidad.products.delete",
	"products.update":                           "contabilidad.products.update",
	"products.view":                             "contabilidad.products.view",
	"rbac.permissions_catalog":                  "estudio.rbac.permissions_catalog",
	"rbac.roles_manage":                         "estudio.rbac.roles_manage",
	"rbac.roles_view":                           "estudio.rbac.roles_view",
	"reports.financial_view":                    "contabilidad.reports.financial_view",
	"sales.catalog_pick":                        "contabilidad.sales.catalog_pick",
	"sales.companies_pick":                      "contabilidad.sales.companies_pick",
	"sales.emit":                                "contabilidad.sales.emit",
	"sales.history":                             "contabilidad.sales.history",
	"sales.line_price_edit":                     "contabilidad.sales.line_price_edit",
	"security.devices_manage":                   "estudio.security.devices_manage",
	"security.events_view":                      "estudio.security.events_view",
	"settings.firm_branding_view":               "comun.settings.firm_branding_view",
	"settings.firm_update":                      "estudio.settings.firm_update",
	"settings.firm_upload_bank_logo":            "estudio.settings.firm_upload_bank_logo",
	"settings.firm_upload_logo":                 "estudio.settings.firm_upload_logo",
	"settings.firm_upload_payment_qr":           "estudio.settings.firm_upload_payment_qr",
	"settings.firm_view":                        "estudio.settings.firm_view",
	"subscription_plans.create":                 "contabilidad.subscription_plans.create",
	"subscription_plans.delete":                 "contabilidad.subscription_plans.delete",
	"subscription_plans.tiers":                  "contabilidad.subscription_plans.tiers",
	"subscription_plans.update":                 "contabilidad.subscription_plans.update",
	"subscription_plans.view":                   "contabilidad.subscription_plans.view",
	"supervisors.attachments_upload":            "contabilidad.supervisors.attachments_upload",
	"supervisors.controls_create":               "contabilidad.supervisors.controls_create",
	"supervisors.controls_delete":               "contabilidad.supervisors.controls_delete",
	"supervisors.controls_update":               "contabilidad.supervisors.controls_update",
	"supervisors.controls_view":                 "contabilidad.supervisors.controls_view",
	"supervisors.dashboard_view":                "contabilidad.supervisors.dashboard_view",
	"supervisors.declarations_approve":          "contabilidad.supervisors.declarations_approve",
	"supervisors.declarations_create":           "contabilidad.supervisors.declarations_create",
	"supervisors.declarations_delete":           "contabilidad.supervisors.declarations_delete",
	"supervisors.declarations_observe":          "contabilidad.supervisors.declarations_observe",
	"supervisors.declarations_reopen":           "contabilidad.supervisors.declarations_reopen",
	"supervisors.declarations_update":           "contabilidad.supervisors.declarations_update",
	"supervisors.declarations_view":             "contabilidad.supervisors.declarations_view",
	"supervisors.detracciones_mark_status":      "contabilidad.supervisors.detracciones_mark_status",
	"supervisors.history_view":                  "contabilidad.supervisors.history_view",
	"supervisors.liquidations_approve":          "contabilidad.supervisors.liquidations_approve",
	"supervisors.liquidations_create":           "contabilidad.supervisors.liquidations_create",
	"supervisors.liquidations_delete":           "contabilidad.supervisors.liquidations_delete",
	"supervisors.liquidations_update":           "contabilidad.supervisors.liquidations_update",
	"supervisors.liquidations_view":             "contabilidad.supervisors.liquidations_view",
	"supervisors.notifications_view":            "contabilidad.supervisors.notifications_view",
	"supervisors.observations_create":           "contabilidad.supervisors.observations_create",
	"supervisors.observations_view":             "contabilidad.supervisors.observations_view",
	"supervisors.pdt621_receive_any":            "contabilidad.supervisors.pdt621_receive_any",
	"supervisors.periods_bootstrap":             "contabilidad.supervisors.periods_bootstrap",
	"supervisors.periods_close":                 "contabilidad.supervisors.periods_close",
	"supervisors.periods_create":                "contabilidad.supervisors.periods_create",
	"supervisors.periods_delete":                "contabilidad.supervisors.periods_delete",
	"supervisors.periods_update":                "contabilidad.supervisors.periods_update",
	"supervisors.periods_view":                  "contabilidad.supervisors.periods_view",
	"supervisors.reports_view":                  "contabilidad.supervisors.reports_view",
	"tax_settlements.create":                    "contabilidad.tax_settlements.create",
	"tax_settlements.delete":                    "contabilidad.tax_settlements.delete",
	"tax_settlements.emit":                      "contabilidad.tax_settlements.emit",
	"tax_settlements.list":                      "contabilidad.tax_settlements.list",
	"tax_settlements.payment_suggestions":       "contabilidad.tax_settlements.payment_suggestions",
	"tax_settlements.preview":                   "contabilidad.tax_settlements.preview",
	"tax_settlements.update":                    "contabilidad.tax_settlements.update",
	"tax_settlements.view":                      "contabilidad.tax_settlements.view",
	"users.create":                              "estudio.users.create",
	"users.delete":                              "estudio.users.delete",
	"users.update":                              "estudio.users.update",
	"users.view":                                "estudio.users.view",
}

// LegacyCodes devuelve (código anterior → código actual) para renombrar en la base de datos.
func LegacyCodes() map[string]string {
	out := make(map[string]string, len(legacyCodes))
	for o, n := range legacyCodes {
		out[o] = n
	}
	return out
}

// LegacyCodeOf devuelve el código que tenía el permiso antes de llevar el área ("" si es un permiso nuevo).
func LegacyCodeOf(current string) string {
	for o, n := range legacyCodes {
		if n == current {
			return o
		}
	}
	return ""
}

// Permisos de entrada a un área que existieron en la base de datos hasta el paso 6 (hoy la entrada se deriva de los roles
// del usuario). Se conservan solo para migrar las bases antiguas y luego se borran (RetireAreaAccessPermissions).
const (
	LegacyAccessAccounting     = "estudio.access.accounting"
	LegacyAccessAdministration = "estudio.access.administration"
	LegacyAccessStudioArea     = "estudio.access.study_area"
)

// LegacyAccessCodes los tres códigos antiguos de entrada a un área.
func LegacyAccessCodes() []string {
	return []string{LegacyAccessAccounting, LegacyAccessAdministration, LegacyAccessStudioArea}
}

// IsLegacyAccessCode indica si el código es uno de los antiguos permisos de entrada a un área.
func IsLegacyAccessCode(code string) bool {
	return code == LegacyAccessAccounting || code == LegacyAccessAdministration || code == LegacyAccessStudioArea
}

// LegacyAccessCodeOf antiguo permiso de entrada a un área ("" si el área no existe).
func LegacyAccessCodeOf(area string) string {
	switch area {
	case AreaContabilidad:
		return LegacyAccessAccounting
	case AreaAdministracion:
		return LegacyAccessAdministration
	case AreaEstudio:
		return LegacyAccessStudioArea
	}
	return ""
}

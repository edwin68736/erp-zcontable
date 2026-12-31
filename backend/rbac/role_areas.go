package rbac

// ─────────────────────────────────────────────────────────────────────────────
// ROLES POR ÁREA (paso 5 de docs/permisos-por-area-propuesta-2026-12-28.md).
//
// Cada rol pertenece a UNA sola área y solo puede llevar permisos de esa área (más los comunes). Cada usuario tiene a
// lo sumo un rol por área. El rol «Super usuario» es el único sin área: tiene todo en todas.
//
// Entrar a un área lo da su permiso «access.*»; ya no se asigna a mano: cada rol lleva automáticamente el de su área.
// ─────────────────────────────────────────────────────────────────────────────

// Roles de sistema nuevos (Administración y Estudio). Los de Contabilidad son los históricos (RoleAdministrador…).
const (
	// Administración.
	RoleAdminEncargadoArchivos = "encargado_archivos"
	RoleAdminAdministrador     = "administrador_administracion"
	RoleAdminGerencia          = "gerencia_administracion"
	RoleAdminConstitucion      = "constitucion_administracion"
	RoleAdminSupervisorConst   = "supervisor_constitucion"
	// Estudio.
	RoleEstudioAdministrador = "administrador_estudio"
	RoleEstudioFacturacion   = "facturacion_estudio"
)

// RoleArea área de un rol de sistema (AreaTodas = el Super usuario, que lo tiene todo en todas las áreas).
func RoleArea(roleCode string) string {
	switch roleCode {
	case RoleSuperusuario:
		return AreaTodas
	case RoleEmisorComprobantes, RoleAdminEncargadoArchivos, RoleAdminAdministrador, RoleAdminGerencia, RoleAdminConstitucion, RoleAdminSupervisorConst:
		return AreaAdministracion
	case RoleEstudioAdministrador, RoleEstudioFacturacion:
		return AreaEstudio
	default:
		return AreaContabilidad
	}
}

// AccessCodeOf código derivado que da entrada a un área ("" si el área no existe). No existe en la base de datos.
func AccessCodeOf(area string) string {
	switch area {
	case AreaContabilidad:
		return AccessAccounting
	case AreaAdministracion:
		return AccessAdministration
	case AreaEstudio:
		return AccessStudioArea
	}
	return ""
}

// IsAreaAccessCode indica si el código es uno de los de entrada a un área (derivados de los roles del usuario).
func IsAreaAccessCode(code string) bool {
	return code == AccessAccounting || code == AccessAdministration || code == AccessStudioArea
}

// IsCommonCode indica si el permiso es común a todas las áreas.
func IsCommonCode(code string) bool { return commonCodes[code] }

// RoleAssignableCodes permisos que se pueden asignar a un rol del área: los del área y los comunes.
func RoleAssignableCodes(area string) []string {
	out := make([]string, 0)
	for _, d := range registryDefs {
		if IsAreaAccessCode(d.Code) {
			continue
		}
		if a := d.Area(); a == area || a == AreaTodas {
			out = append(out, d.Code)
		}
	}
	return out
}

// CanRoleHold indica si un rol del área puede llevar el permiso.
func CanRoleHold(area, code string) bool {
	if IsAreaAccessCode(code) {
		return false
	}
	a := AreaOf(code)
	return a == area || a == AreaTodas
}

// restrictToArea deja solo lo que un rol del área puede llevar.
func restrictToArea(codes []string, area string) []string {
	out := make([]string, 0, len(codes)+1)
	seen := map[string]bool{}
	for _, c := range codes {
		if CanRoleHold(area, c) && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// pick devuelve los códigos que existen en el registro (evita errores de tipeo en las listas de roles).
func pickExisting(codes ...string) []string {
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		if _, ok := permByCode[c]; !ok {
			panic("rbac: permiso inexistente en una lista de rol: " + c)
		}
		out = append(out, c)
	}
	return out
}

// Roles de Administración.
func adminEncargadoArchivosCodes() []string {
	// El membrete del estudio (común a todas las áreas) sale en las etiquetas y constancias que imprime.
	return pickExisting(BooksView, BooksManage, BooksLoan, BooksCatalog, SettingsFirmBrandingView)
}

// Asistente de constitución: abre y edita expedientes (no anula ni reabre). Ver y editar; sin catálogos.
func adminConstitucionCodes() []string {
	return pickExisting(IncorporationView, IncorporationManage, SettingsFirmBrandingView)
}

// Supervisor de constitución: además anula, reabre y administra notarías.
func adminSupervisorConstCodes() []string {
	return pickExisting(IncorporationView, IncorporationManage, IncorporationSupervise, IncorporationCatalog, IncorporationFinance, SettingsFirmBrandingView)
}

func adminAdministradorCodes() []string { return RoleAssignableCodes(AreaAdministracion) }

func adminGerenciaCodes() []string {
	return pickExisting(
		AdminSalesHistory, AdminSalesHistoryAll, AdminProductsView, AdminProductCategoriesView,
		BooksView, AdminCalendarView, AdminBirthdaysView, IncorporationView, IncorporationFinance,
		SettingsFirmBrandingView, // membrete del PDF de los comprobantes
	)
}

// Roles de Estudio.
func estudioAdministradorCodes() []string { return RoleAssignableCodes(AreaEstudio) }

func estudioFacturacionCodes() []string {
	return pickExisting(
		SettingsFirmView, SettingsFirmUpdate,
		FiscalSeriesView, FiscalSeriesManage, SeriesAdministracionView, SeriesAdministracionManage,
	)
}

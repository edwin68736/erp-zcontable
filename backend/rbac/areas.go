package rbac

// ─────────────────────────────────────────────────────────────────────────────
// ÁREAS del ERP. Cada permiso pertenece a UNA sola área; las áreas son independientes: no comparten permisos, ni
// siquiera cuando tienen un módulo con el mismo nombre (p. ej. «Ventas»). Diseño completo:
// docs/permisos-por-area-propuesta-2026-12-28.md.
//
// Paso 1 (clasificación): el área de cada permiso se deduce de su módulo, sin tocar su código ni quién lo tiene.
// Pasos siguientes: códigos con prefijo de área, copias independientes por área (ventas, productos, series…) y roles por área.
// ─────────────────────────────────────────────────────────────────────────────

// Áreas del ERP (coinciden con frontend/src/navigation/areas.ts).
const (
	AreaContabilidad   = "contabilidad"
	AreaAdministracion = "administracion"
	// AreaEstudio ajustes generales del estudio y configuración de cada área.
	AreaEstudio = "estudio"
	// AreaTodas permisos COMUNES: los puede llevar un rol de cualquier área (p. ej. ver el membrete del estudio, que
	// necesita todo PDF). Un permiso común no pertenece a ninguna área en particular.
	AreaTodas = "todas"
)

// AreaCodes todas las áreas, en el orden del selector.
func AreaCodes() []string {
	return []string{AreaContabilidad, AreaAdministracion, AreaEstudio}
}

// IsArea indica si el valor es un área válida.
func IsArea(v string) bool {
	for _, a := range AreaCodes() {
		if a == v {
			return true
		}
	}
	return false
}

// moduleArea área dueña de cada módulo operativo del registro.
//
// Nota sobre «ventas»: hoy Contabilidad y Administración usan los MISMOS cinco permisos de venta; se clasifican en
// Contabilidad y el paso 2 crea la copia independiente de Administración. Igual pasa con productos, categorías, series y
// pagos, que viven en «finanzas»/«estudio» pero Administración también reutiliza.
var moduleArea = map[string]string{
	ModRecursos:       AreaContabilidad,
	ModFinanzas:       AreaContabilidad,
	ModSupervisores:   AreaContabilidad,
	ModVentas:         AreaContabilidad,
	ModAdministracion: AreaAdministracion,
	ModEstudio:        AreaEstudio,
}

// commonCodes permisos comunes a todas las áreas (ver AreaTodas).
var commonCodes = map[string]bool{SettingsFirmBrandingView: true}

// Area devuelve el área a la que pertenece el permiso.
func (d PermDef) Area() string {
	if commonCodes[d.Code] {
		return AreaTodas
	}
	if a, ok := moduleArea[d.Module]; ok {
		return a
	}
	panic("rbac: módulo sin área asignada: " + d.Module + " (permiso " + d.Code + ")")
}

// AreaOf área de un permiso por su código ("" si el código no existe).
func AreaOf(code string) string {
	if d, ok := permByCode[code]; ok {
		return d.Area()
	}
	return ""
}

// CodesOfArea códigos de permiso de un área, en el orden del registro.
func CodesOfArea(area string) []string {
	out := make([]string, 0)
	for _, d := range registryDefs {
		if d.Area() == area {
			out = append(out, d.Code)
		}
	}
	return out
}

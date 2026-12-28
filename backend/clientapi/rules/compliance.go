package rules

import "strings"

// Estados de declaración que ve el cliente (D-7, D-8, D-30). «Falta información» está APLAZADO: no existe.
const (
	DeclPresentado = "presentado"
	DeclEnProceso  = "en_proceso"
	DeclSuspendido = "suspendido"
	// DeclNoCorresponde la obligación no aplica este mes (status no_corresponde, sin planilla): no es «En proceso».
	DeclNoCorresponde = "no_corresponde"
)

// DeclarationLabel texto en español de peor caso a cliente.
func DeclarationLabel(state string) string {
	switch state {
	case DeclPresentado:
		return "Presentado"
	case DeclSuspendido:
		return "Servicio suspendido"
	case DeclNoCorresponde:
		return "No corresponde"
	default:
		return "En proceso"
	}
}

// DeclarationInput datos internos del ERP de una obligación del mes.
type DeclarationInput struct {
	// Suspended el control del mes está suspendido (supervisor_monthly_controls.suspendida). D-8: se muestra.
	Suspended bool
	// Status supervisor_declarations.status; vacío si la fila aún no existe (se crea al abrirla).
	Status string
	// SinPlanilla solo PDT 601: la empresa no tiene planilla este mes.
	SinPlanilla bool
	// Declared existe la fecha real de presentación (PDT 621: fecha_declaracion; PDT 601: fecha_declaracion_pdt;
	// SIRE: envío «sí» con fecha). Es la única prueba de «Presentado»: el estado «entregado» solo significa que el
	// supervisor aprobó la entrega, no que se haya presentado a SUNAT.
	Declared bool
}

// DeclarationState traduce los estados internos a lo que ve el cliente. Nunca devuelve observaciones ni motivos del
// supervisor. Reglas (mapa de pantallas, pantalla 10):
//   - control suspendido ⇒ Servicio suspendido (D-8)
//   - no_corresponde o sin planilla ⇒ No corresponde
//   - existe fecha de presentación ⇒ Presentado. También los estados viejos «presentado» y «cerrado», que pueden seguir en
//     filas antiguas de producción.
//   - cualquier otro caso (incluida una fila inexistente) ⇒ En proceso; nunca es un error.
func DeclarationState(in DeclarationInput) string {
	if in.Suspended {
		return DeclSuspendido
	}
	st := strings.ToLower(strings.TrimSpace(in.Status))
	if st == "no_corresponde" || in.SinPlanilla {
		return DeclNoCorresponde
	}
	if in.Declared || st == "presentado" || st == "cerrado" {
		return DeclPresentado
	}
	return DeclEnProceso
}

// Package rules reúne las reglas de negocio del cliente como FUNCIONES PURAS: sin base de datos, sin HTTP y sin
// importar nada del ERP. Cada regla se duplica a propósito respecto al ERP (ver diseño §3.3); las pruebas de contrato
// comparan ambos resultados con los mismos datos.
package rules

import (
	"fmt"
	"math"
	"time"
)

// Epsilon tolerancia monetaria (medio céntimo), igual que el ERP.
const Epsilon = 0.005

// Round2 redondea a 2 decimales.
func Round2(v float64) float64 { return math.Round(v*100) / 100 }

// Money importe como cadena decimal con 2 decimales («590.00»), el formato de todos los DTO.
func Money(v float64) string {
	v = Round2(v)
	if v == 0 { // evita «-0.00»
		v = 0
	}
	return fmt.Sprintf("%.2f", v)
}

// LimaLocation zona horaria de todas las fechas del cliente. Si el sistema no tiene tzdata se usa UTC-5 fijo (Perú no
// tiene horario de verano, así que es equivalente).
func LimaLocation() *time.Location {
	if loc, err := time.LoadLocation("America/Lima"); err == nil {
		return loc
	}
	return time.FixedZone("America/Lima", -5*3600)
}

// DateOnly fecha ISO (AAAA-MM-DD) de un instante, vista en Lima.
func DateOnly(t time.Time) string { return t.In(LimaLocation()).Format("2006-01-02") }

// Today el día de hoy en Lima, a medianoche.
func Today(now time.Time) time.Time {
	n := now.In(LimaLocation())
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, LimaLocation())
}

// Money4 tipo de cambio con 4 decimales («3.7450»).
func Money4(v float64) string { return fmt.Sprintf("%.4f", math.Round(v*10000)/10000) }

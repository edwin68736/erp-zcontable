package rules

import (
	"encoding/json"
	"strings"
	"time"
)

// FeeDueDate vencimiento de los honorarios de una liquidación: el último día del mes de la liquidación (D-27; la de
// diciembre vence el 31/12). periodYM es «AAAA-MM». ok=false si el periodo no es válido.
func FeeDueDate(periodYM string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(periodYM), LimaLocation())
	if err != nil {
		return time.Time{}, false
	}
	return t.AddDate(0, 1, -1), true
}

// Estados de vencimiento de un cargo.
const (
	DueNone    = ""         // sin saldo: no hay nada que vencer
	DueOnTime  = "en_plazo" // todavía no vence
	DueToday   = "hoy"
	DueOverdue = "vencido"
)

// DueInfo cómo se muestra el vencimiento de un cargo con saldo.
type DueInfo struct {
	State string
	// Days días que faltan (State en_plazo) o días de atraso (State vencido).
	Days  int
	Label string // «en 5 días», «vence hoy», «Vencido»
}

// FeeDueInfo calcula «en N días» / «Vencido» para un cargo con saldo. due y today son fechas en Lima; balance ≤ 0,005
// no vence.
func FeeDueInfo(due, today time.Time, balance float64) DueInfo {
	if balance <= Epsilon {
		return DueInfo{State: DueNone}
	}
	d := daysBetween(today, due)
	switch {
	case d < 0:
		return DueInfo{State: DueOverdue, Days: -d, Label: "Vencido"}
	case d == 0:
		return DueInfo{State: DueToday, Label: "vence hoy"}
	case d == 1:
		return DueInfo{State: DueOnTime, Days: 1, Label: "en 1 día"}
	default:
		return DueInfo{State: DueOnTime, Days: d, Label: "en " + itoa(d) + " días"}
	}
}

func daysBetween(from, to time.Time) int {
	f := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	t := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(t.Sub(f).Hours() / 24)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// RUCLastDigit último dígito del RUC (el que define el cronograma de SUNAT). Nunca se usa el «dig» de las claves de
// acceso, que es texto libre importado.
func RUCLastDigit(ruc string) (int, bool) {
	ruc = strings.TrimSpace(ruc)
	if ruc == "" {
		return 0, false
	}
	c := ruc[len(ruc)-1]
	if c < '0' || c > '9' {
		return 0, false
	}
	return int(c - '0'), true
}

// CronogramaDate fecha del cronograma de SUNAT para un último dígito, a partir de dates_json (arreglo de 10 fechas
// AAAA-MM-DD, una por dígito 0-9, vacía si no está definida). ok=false si no hay fecha válida.
func CronogramaDate(datesJSON string, digit int) (time.Time, bool) {
	if digit < 0 || digit > 9 || strings.TrimSpace(datesJSON) == "" {
		return time.Time{}, false
	}
	var dates []string
	if err := json.Unmarshal([]byte(datesJSON), &dates); err != nil || len(dates) <= digit {
		return time.Time{}, false
	}
	s := strings.TrimSpace(dates[digit])
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", s, LimaLocation())
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

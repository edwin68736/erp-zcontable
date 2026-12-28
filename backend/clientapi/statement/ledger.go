package statement

import (
	"sort"
	"strings"
	"time"

	"miappfiber/clientapi/rules"
)

// entry fila del libro antes de calcular el saldo corrido.
type entry struct {
	date      time.Time // día en Lima, a medianoche
	order     int       // 0 cargo, 1 abono (el cargo del día va antes que su pago)
	seq       int
	kind      string
	number    string
	detail    string
	method    string
	reference string
	charge    float64
	payment   float64
}

func methodLabel(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "yape":
		return "Yape"
	case "plin":
		return "Plin"
	case "efectivo":
		return "efectivo"
	case "transferencia":
		return "transferencia"
	case "deposito", "depósito":
		return "depósito"
	case "":
		return ""
	}
	return m
}

func day(t time.Time) time.Time {
	l := t.In(rules.LimaLocation())
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, rules.LimaLocation())
}

// buildLedger arma los asientos de TODOS los cargos del cliente:
//   - un cargo por cada documento (total_amount);
//   - un abono por cada imputación de pago vigente;
//   - para un cargo condonado (exonerado), un abono «Condonación» por lo que no se pagó, sin el motivo interno.
func buildLedger(charges []chargeRow, details map[uint]string, allocs []allocRow) []entry {
	paidByDoc := map[uint]float64{}
	for _, a := range allocs {
		paidByDoc[a.DocumentID] += a.Amount
	}
	var out []entry
	seq := 0
	for _, ch := range charges {
		seq++
		detail := strings.TrimSpace(ch.Description)
		if detail == "" {
			detail = details[ch.ID]
		}
		if detail == "" {
			detail = "Honorarios " + ch.ServiceMonth
			detail = strings.TrimSpace(detail)
		}
		out = append(out, entry{date: day(ch.IssueDate), order: 0, seq: seq, kind: "cargo", number: ch.Number,
			detail: detail, charge: rules.Round2(ch.TotalAmount)})
		if strings.EqualFold(ch.Status, rules.StatusExonerado) {
			rest := rules.Round2(ch.TotalAmount - paidByDoc[ch.ID])
			if rest > rules.Epsilon {
				d := day(ch.IssueDate)
				if ch.WriteoffAt != nil {
					d = day(*ch.WriteoffAt)
				}
				seq++
				out = append(out, entry{date: d, order: 1, seq: seq, kind: "abono", detail: "Condonación", payment: rest})
			}
		}
	}
	for _, a := range allocs {
		seq++
		detail := "Pago"
		if m := methodLabel(a.Method); m != "" {
			detail = "Pago por " + m
		}
		out = append(out, entry{date: day(a.Date), order: 1, seq: seq, kind: "abono", detail: detail,
			method: a.Method, reference: a.Reference, payment: rules.Round2(a.Amount)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].date.Equal(out[j].date) {
			return out[i].date.Before(out[j].date)
		}
		if out[i].order != out[j].order {
			return out[i].order < out[j].order
		}
		return out[i].seq < out[j].seq
	})
	return out
}

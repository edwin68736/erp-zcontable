package rules

import (
	"encoding/json"
	"strings"
)

// Taxes impuestos del mes de una liquidación, SOLO INFORMATIVOS: el cliente los paga en SUNAT, no al estudio. Salen de
// tax_settlements.pdt621_json y nunca se suman al saldo (D-26, D-36).
type Taxes struct {
	SalesBase     float64
	PurchasesBase float64
	IGV           float64
	IncomeTax     float64
	// Others PDT 601, ITAN, PDT 617, ICBPER y PDT 710 habilitados.
	Others float64
	Total  float64
}

type igvRow struct {
	Base float64 `json:"base"`
}

type pdt621Section struct {
	Enabled            bool    `json:"enabled"`
	VentasNetas        igvRow  `json:"ventas_netas"`
	Compras18          igvRow  `json:"compras_18"`
	Compras105         igvRow  `json:"compras_105"`
	ImpuestoAPagar     float64 `json:"impuesto_a_pagar"`
	RentaImpuestoPagar float64 `json:"renta_impuesto_a_pagar"`
}

type otherSection struct {
	Enabled        bool    `json:"enabled"`
	ImpuestoAPagar float64 `json:"impuesto_a_pagar"`
}

type sectionsPayload struct {
	Pdt621          *pdt621Section `json:"pdt621"`
	Pdt601          *otherSection  `json:"pdt601"`
	Itan            *otherSection  `json:"itan"`
	Pdt617          *otherSection  `json:"pdt617"`
	BolsasPlasticas *otherSection  `json:"bolsas_plasticas"`
	Pdt710          *otherSection  `json:"pdt710"`
	GrandTotal      float64        `json:"grand_total_impuesto_a_pagar"`
}

// ParseTaxes lee el JSON de impuestos de una liquidación. ok=false si está vacío o no se puede leer: el bloque
// «Impuestos del mes» se omite (en producción lo tiene el 93 % de las emitidas y el 73 % de las cerradas).
func ParseTaxes(pdt621JSON string) (Taxes, bool) {
	raw := strings.TrimSpace(pdt621JSON)
	if raw == "" || raw == "null" || raw == "{}" {
		return Taxes{}, false
	}
	var p sectionsPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return Taxes{}, false
	}
	var t Taxes
	if p.Pdt621 != nil && p.Pdt621.Enabled {
		t.SalesBase = p.Pdt621.VentasNetas.Base
		t.PurchasesBase = p.Pdt621.Compras18.Base + p.Pdt621.Compras105.Base
		t.IGV = p.Pdt621.ImpuestoAPagar
		t.IncomeTax = p.Pdt621.RentaImpuestoPagar
	}
	for _, s := range []*otherSection{p.Pdt601, p.Itan, p.Pdt617, p.BolsasPlasticas, p.Pdt710} {
		if s != nil && s.Enabled {
			t.Others += s.ImpuestoAPagar
		}
	}
	t.Total = p.GrandTotal
	if t.Total == 0 {
		t.Total = t.IGV + t.IncomeTax + t.Others
	}
	t.SalesBase, t.PurchasesBase = Round2(t.SalesBase), Round2(t.PurchasesBase)
	t.IGV, t.IncomeTax, t.Others, t.Total = Round2(t.IGV), Round2(t.IncomeTax), Round2(t.Others), Round2(t.Total)
	return t, true
}

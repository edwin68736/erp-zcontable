package services

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"miappfiber/models"
)

// CreditNoteReason motivo del catálogo 09 de SUNAT que el ERP sabe emitir.
//
// Solo se ofrecen los motivos que acreditan el comprobante COMPLETO (el sistema no arma notas parciales todavía):
// 01 anulación de la operación (el habitual), 02 anulación por error en el RUC (solo facturas) y 06 devolución total.
// Los demás (descuentos, devolución por ítem, disminución en el valor…) piden importes o ítems y quedan para después.
type CreditNoteReason struct {
	Code          string `json:"code"`
	Label         string `json:"label"`
	FacturaOnly   bool   `json:"factura_only"`
	AnnulsReceipt bool   `json:"annuls_receipt"`
}

var creditNoteReasons = []CreditNoteReason{
	{Code: "01", Label: "Anulación de la operación", AnnulsReceipt: true},
	{Code: "02", Label: "Anulación por error en el RUC", FacturaOnly: true, AnnulsReceipt: true},
	{Code: "06", Label: "Devolución total", AnnulsReceipt: true},
}

// CreditNoteReasons motivos disponibles (el primero es el que se propone por defecto).
func CreditNoteReasons() []CreditNoteReason {
	out := make([]CreditNoteReason, len(creditNoteReasons))
	copy(out, creditNoteReasons)
	return out
}

// CreditNoteReasonByCode busca un motivo soportado.
func CreditNoteReasonByCode(code string) (CreditNoteReason, bool) {
	code = strings.TrimSpace(code)
	for _, r := range creditNoteReasons {
		if r.Code == code {
			return r, true
		}
	}
	return CreditNoteReason{}, false
}

// buildEInvoiceCreditNote arma el JSON de la nota de crédito (tipo 07) en el formato Greenter que recibe el facturador.
// Acredita el total del comprobante afectado: mismas líneas y mismos importes. Un descuento global del comprobante
// original se reparte entre las líneas (la nota no lleva descuentos globales: cada línea se acredita por lo que costó).
func buildEInvoiceCreditNote(rec *models.TukifacFiscalReceipt, lines []models.FiscalReceiptLine, em EInvoiceEmitter) (map[string]any, *EInvoiceTotals, error) {
	serie, corr, err := SplitFiscalNumber(rec.Number)
	if err != nil {
		return nil, nil, err
	}
	if _, _, err := SplitFiscalNumber(rec.AffectedNumber); err != nil {
		return nil, nil, errors.New("la nota de crédito no indica el comprobante que corrige")
	}
	if rec.AffectedDocType != "01" && rec.AffectedDocType != "03" {
		return nil, nil, errors.New("la nota de crédito solo corrige facturas (01) o boletas (03)")
	}
	reason, ok := CreditNoteReasonByCode(rec.NoteReasonCode)
	if !ok {
		return nil, nil, fmt.Errorf("el motivo %q de nota de crédito no está soportado", rec.NoteReasonCode)
	}
	if strings.TrimSpace(em.RUC) == "" || len(strings.TrimSpace(em.Ubigeo)) != 6 || strings.TrimSpace(em.Address) == "" {
		return nil, nil, errors.New("faltan datos del emisor (RUC, dirección y ubigeo)")
	}

	// Descuento global: se reparte proporcionalmente entre las líneas gravadas.
	var gravadasBrutas, discount float64
	for _, ln := range lines {
		if ln.LineType == models.FiscalReceiptLineTypeDiscount || ln.LineTotal < 0 || ln.LineSubtotal < 0 {
			discount += -ln.LineSubtotal
			continue
		}
		if ln.IGVRate > 0 {
			gravadasBrutas += ln.LineSubtotal
		}
	}
	factor := 1.0
	if discount > 0.004 {
		if gravadasBrutas <= 0 || discount >= gravadasBrutas {
			return nil, nil, errors.New("el descuento no puede ser igual o mayor al importe de los ítems")
		}
		factor = (gravadasBrutas - discount) / gravadasBrutas
	}

	var details []map[string]any
	var gravadas, exoneradas, igv float64
	for _, ln := range lines {
		if ln.LineType == models.FiscalReceiptLineTypeDiscount || ln.LineTotal < 0 || ln.LineSubtotal < 0 {
			continue
		}
		qty := ln.Quantity
		if qty <= 0 {
			qty = 1
		}
		sub, lineIGV := ln.LineSubtotal, ln.IGVAmount
		afe := "10"
		if ln.IGVRate <= 0 {
			afe = "20"
			exoneradas += sub
		} else {
			if factor != 1.0 {
				sub = r2(sub * factor)
				lineIGV = r2(sub * ln.IGVRate / 100)
			}
			gravadas += sub
			igv += lineIGV
		}
		unit := strings.TrimSpace(ln.UnitTypeID)
		if unit == "" {
			unit = "NIU"
		}
		desc := strings.TrimSpace(ln.Description)
		if desc == "" {
			desc = strings.TrimSpace(ln.ProductName)
		}
		if n := strings.TrimSpace(ln.ItemNote); n != "" {
			desc += " - " + n
		}
		code := strings.TrimSpace(ln.InternalCode)
		if code == "" {
			code = "0001"
		}
		details = append(details, map[string]any{
			"unidad":            unit,
			"cantidad":          rN(qty, 4),
			"codProducto":       code,
			"descripcion":       desc,
			"mtoValorUnitario":  rN(sub/qty, 6),
			"mtoValorVenta":     r2(sub),
			"tipAfeIgv":         afe,
			"mtoBaseIgv":        r2(sub),
			"porcentajeIgv":     ln.IGVRate,
			"igv":               r2(lineIGV),
			"totalImpuestos":    r2(lineIGV),
			"mtoPrecioUnitario": rN((sub+lineIGV)/qty, 6),
		})
	}
	if len(details) == 0 {
		return nil, nil, errors.New("el comprobante no tiene ítems")
	}

	tot := &EInvoiceTotals{Gravadas: r2(gravadas), Exoneradas: r2(exoneradas), IGV: r2(igv)}
	tot.Total = r2(tot.Gravadas + tot.Exoneradas + tot.IGV)
	if math.Abs(tot.Total-rec.Total) > 0.02 {
		return nil, nil, fmt.Errorf("los ítems (S/ %.2f) no cuadran con el total de la nota (S/ %.2f)", tot.Total, rec.Total)
	}
	tot.Total = r2(rec.Total)

	docType, docNum := EInvoiceCustomerDoc(rec.CustomerNumber)
	if rec.CustomerDocType != "" {
		docType = rec.CustomerDocType
	}
	name := strings.TrimSpace(rec.CustomerName)
	if name == "" || name == "-" {
		name = "CLIENTES VARIOS"
	}
	client := map[string]any{"tipoDoc": docType, "numDoc": docNum, "rznSocial": name}
	if a := strings.TrimSpace(rec.CustomerAddress); a != "" {
		client["address"] = map[string]any{"direccion": a, "codigoPais": "PE"}
	}

	trade := strings.TrimSpace(em.TradeName)
	if trade == "" {
		trade = em.LegalName
	}
	affSerie, affCorr, _ := SplitFiscalNumber(rec.AffectedNumber)
	motivo := strings.TrimSpace(rec.NoteReason)
	if motivo == "" {
		motivo = reason.Label
	}
	doc := map[string]any{
		"ublVersion":     "2.1",
		"tipoDoc":        models.FiscalDocTypeCreditNote,
		"serie":          serie,
		"correlativo":    corr,
		"fechaEmision":   rec.IssueDate.In(fiscalPeruTZ()).Format("2006-01-02T15:04:05-07:00"),
		"tipoMoneda":     "PEN",
		"codMotivo":      reason.Code,
		"desMotivo":      motivo,
		"tipDocAfectado": rec.AffectedDocType,
		"numDocfectado":  affSerie + "-" + affCorr,
		"company": map[string]any{
			"ruc":             strings.TrimSpace(em.RUC),
			"razonSocial":     strings.TrimSpace(em.LegalName),
			"nombreComercial": trade,
			"address": map[string]any{
				"ubigueo":      strings.TrimSpace(em.Ubigeo),
				"codigoPais":   "PE",
				"departamento": em.Department,
				"provincia":    em.Province,
				"distrito":     em.District,
				"direccion":    strings.TrimSpace(em.Address),
			},
		},
		"client":          client,
		"mtoOperGravadas": tot.Gravadas,
		"mtoIGV":          tot.IGV,
		"totalImpuestos":  tot.IGV,
		"valorVenta":      r2(tot.Gravadas + tot.Exoneradas),
		"subTotal":        tot.Total,
		"mtoImpVenta":     tot.Total,
		"details":         details,
		"legends":         []map[string]any{{"code": "1000", "value": AmountInWords(tot.Total, "PEN")}},
	}
	if tot.Exoneradas > 0 {
		doc["mtoOperExoneradas"] = tot.Exoneradas
	}
	return doc, tot, nil
}

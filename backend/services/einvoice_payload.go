package services

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"miappfiber/models"
)

// SUNAT exige DNI (u otro documento) en boletas desde este monto.
const BoletaDocRequiredFrom = 700.00

var (
	onlyDigitsRe = regexp.MustCompile(`^\d+$`)
	// Prefijos de RUC válidos (persona natural 10, jurídica 20, otros 15/17).
	rucPrefixes = map[string]bool{"10": true, "15": true, "17": true, "20": true}
)

// EInvoiceEmitter datos del emisor que viajan en el comprobante.
type EInvoiceEmitter struct {
	RUC, LegalName, TradeName, Address     string
	Ubigeo, Department, Province, District string
}

// ValidRUC RUC de 11 dígitos con prefijo válido y dígito verificador correcto.
func ValidRUC(ruc string) bool {
	ruc = strings.TrimSpace(ruc)
	if len(ruc) != 11 || !onlyDigitsRe.MatchString(ruc) || !rucPrefixes[ruc[:2]] {
		return false
	}
	weights := []int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	sum := 0
	for i, w := range weights {
		sum += int(ruc[i]-'0') * w
	}
	check := 11 - sum%11
	if check == 10 {
		check = 0
	} else if check == 11 {
		check = 1
	}
	return check == int(ruc[10]-'0')
}

// EInvoiceCustomerDoc tipo (catálogo 06) y número del documento del cliente según lo que tiene registrado.
// 6 = RUC, 1 = DNI, 0 = sin documento.
func EInvoiceCustomerDoc(number string) (docType, docNumber string) {
	n := strings.TrimSpace(number)
	switch {
	case len(n) == 11 && onlyDigitsRe.MatchString(n):
		return "6", n
	case len(n) == 8 && onlyDigitsRe.MatchString(n):
		return "1", n
	}
	return "0", "-"
}

// ValidateEInvoiceCustomer reglas de SUNAT para el cliente antes de reservar el correlativo:
// la factura exige RUC válido; la boleta de S/ 700 o más exige documento de identidad.
func ValidateEInvoiceCustomer(sunatCode, customerNumber string, total float64) error {
	docType, num := EInvoiceCustomerDoc(customerNumber)
	switch sunatCode {
	case "01":
		if docType != "6" || !ValidRUC(num) {
			return errors.New("la factura requiere el RUC válido del cliente (11 dígitos)")
		}
	case "03":
		if docType == "6" && !ValidRUC(num) {
			return errors.New("el RUC del cliente no es válido")
		}
		if docType == "0" && total >= BoletaDocRequiredFrom {
			return fmt.Errorf("las boletas de S/ %.2f o más requieren el DNI del cliente", BoletaDocRequiredFrom)
		}
	}
	return nil
}

// SplitFiscalNumber separa «B001-00000003» en serie y correlativo sin ceros a la izquierda («3»).
func SplitFiscalNumber(full string) (series, correlative string, err error) {
	parts := strings.SplitN(strings.TrimSpace(full), "-", 2)
	if len(parts) != 2 || parts[0] == "" {
		return "", "", fmt.Errorf("número de comprobante inválido: %q", full)
	}
	n, e := strconv.Atoi(parts[1])
	if e != nil || n < 1 || n > 99999999 {
		return "", "", fmt.Errorf("correlativo inválido: %q", parts[1])
	}
	return strings.ToUpper(parts[0]), strconv.Itoa(n), nil
}

func r2(v float64) float64 { return math.Round(v*100) / 100 }
func rN(v float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}

// EInvoiceTotals totales del comprobante para SUNAT.
type EInvoiceTotals struct {
	Gravadas, Exoneradas, IGV, Total float64
	DiscountBase                     float64 // descuento global que afecta la base del IGV (positivo)
	GrossGravadas                    float64 // gravadas antes del descuento global
}

// BuildEInvoiceDocument arma el JSON del comprobante (mismo formato Greenter que usa Tukifac) a partir del
// comprobante ya guardado: el PDF, el QR y lo que se envía a SUNAT salen de los mismos datos congelados.
func BuildEInvoiceDocument(rec *models.TukifacFiscalReceipt, lines []models.FiscalReceiptLine, em EInvoiceEmitter) (map[string]any, *EInvoiceTotals, error) {
	if rec == nil {
		return nil, nil, errors.New("comprobante inválido")
	}
	tipo := strings.TrimSpace(rec.DocumentTypeID)
	if tipo == models.FiscalDocTypeCreditNote {
		return buildEInvoiceCreditNote(rec, lines, em)
	}
	if tipo != "01" && tipo != "03" {
		return nil, nil, fmt.Errorf("el tipo %q no se envía a SUNAT", tipo)
	}
	serie, corr, err := SplitFiscalNumber(rec.Number)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(em.RUC) == "" || len(strings.TrimSpace(em.Ubigeo)) != 6 || strings.TrimSpace(em.Address) == "" {
		return nil, nil, errors.New("faltan datos del emisor (RUC, dirección y ubigeo)")
	}

	var details []map[string]any
	var gravadas, exoneradas, igv, discount float64
	for _, ln := range lines {
		if ln.LineType == models.FiscalReceiptLineTypeDiscount || ln.LineTotal < 0 || ln.LineSubtotal < 0 {
			discount += -ln.LineSubtotal
			continue
		}
		qty := ln.Quantity
		if qty <= 0 {
			qty = 1
		}
		afe := "10"
		if ln.IGVRate <= 0 {
			afe = "20"
			exoneradas += ln.LineSubtotal
		} else {
			gravadas += ln.LineSubtotal
			igv += ln.IGVAmount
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
			"mtoValorUnitario":  rN(ln.LineSubtotal/qty, 6),
			"mtoValorVenta":     r2(ln.LineSubtotal),
			"tipAfeIgv":         afe,
			"mtoBaseIgv":        r2(ln.LineSubtotal),
			"porcentajeIgv":     ln.IGVRate,
			"igv":               r2(ln.IGVAmount),
			"totalImpuestos":    r2(ln.IGVAmount),
			"mtoPrecioUnitario": rN(ln.LineTotal/qty, 6),
		})
	}
	if len(details) == 0 {
		return nil, nil, errors.New("el comprobante no tiene ítems")
	}

	tot := &EInvoiceTotals{GrossGravadas: r2(gravadas), DiscountBase: r2(discount), Exoneradas: r2(exoneradas)}
	var descuentos []map[string]any
	if discount > 0.004 {
		if exoneradas > 0 {
			return nil, nil, errors.New("un descuento con ítems exonerados no se puede enviar a SUNAT")
		}
		if gravadas <= 0 || discount >= gravadas {
			return nil, nil, errors.New("el descuento no puede ser igual o mayor al importe de los ítems")
		}
		descuentos = []map[string]any{{
			"codTipo":   "02",
			"factor":    rN(discount/gravadas, 5),
			"monto":     r2(discount),
			"montoBase": r2(gravadas),
		}}
		gravadas -= discount
		igv = gravadas * 0.18
	}
	tot.Gravadas = r2(gravadas)
	tot.IGV = r2(igv)
	tot.Total = r2(tot.Gravadas + tot.Exoneradas + tot.IGV)
	if math.Abs(tot.Total-rec.Total) > 0.02 {
		return nil, nil, fmt.Errorf("los ítems (S/ %.2f) no cuadran con el total del comprobante (S/ %.2f)", tot.Total, rec.Total)
	}
	// El total que viaja es el del comprobante: lo que cobró el estudio y lo que se imprime.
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
	issue := rec.IssueDate.In(fiscalPeruTZ())
	doc := map[string]any{
		"ublVersion":    "2.1",
		"tipoOperacion": "0101",
		"tipoDoc":       tipo,
		"serie":         serie,
		"correlativo":   corr,
		"fechaEmision":  issue.Format("2006-01-02T15:04:05-07:00"),
		"formaPago":     map[string]any{"tipo": "Contado"},
		"tipoMoneda":    "PEN",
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
	if len(descuentos) > 0 {
		doc["descuentos"] = descuentos
	}
	if tipo == "01" {
		// La factura al contado no necesita vencimiento; se deja la misma fecha.
		doc["fecVencimiento"] = issue.Format("2006-01-02T15:04:05-07:00")
	}
	return doc, tot, nil
}

// BuildEInvoiceQR texto del QR de la representación impresa (anexo A de la RS 113-2018, 6.4.3):
// RUC | tipo | serie | número | IGV | total | fecha | tipo doc. cliente | nro. doc. cliente | valor resumen.
// Se congela al firmar: con el hash ya no cambia, así el PDF es siempre el mismo.
func BuildEInvoiceQR(rec *models.TukifacFiscalReceipt, emitterRUC, hash string) (string, error) {
	serie, corr, err := SplitFiscalNumber(rec.Number)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(hash) == "" {
		return "", errors.New("aún no hay valor resumen (hash) del comprobante")
	}
	docType, docNum := EInvoiceCustomerDoc(rec.CustomerNumber)
	if rec.CustomerDocType != "" {
		docType = rec.CustomerDocType
	}
	return strings.Join([]string{
		strings.TrimSpace(emitterRUC), strings.TrimSpace(rec.DocumentTypeID), serie, corr,
		fmt.Sprintf("%.2f", rec.TaxAmount), fmt.Sprintf("%.2f", rec.Total),
		rec.IssueDate.In(fiscalPeruTZ()).Format("2006-01-02"),
		docType, docNum, strings.TrimSpace(hash),
	}, "|"), nil
}

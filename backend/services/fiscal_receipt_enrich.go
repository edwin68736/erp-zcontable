package services

import (
	"fmt"
	"strings"
	"time"

	"miappfiber/models"
)

// FiscalReceiptEnriched comprobante fiscal + etiquetas para listados y trazabilidad con liquidaciones.
type FiscalReceiptEnriched struct {
	models.TukifacFiscalReceipt
	DocumentKindLabel        string `json:"document_kind_label"`
	OriginLabel              string `json:"origin_label"`
	ReconciliationLabel      string `json:"reconciliation_label"`
	EffectiveTaxSettlementID *uint  `json:"effective_tax_settlement_id,omitempty"`
	SettlementNumber         string `json:"settlement_number,omitempty"`
	SettlementLinkStatus     string `json:"settlement_link_status"`
	SettlementLinkMessage    string `json:"settlement_link_message"`
}

// FiscalDocumentKindLabel SUNAT / Tukifac → texto UI.
func FiscalDocumentKindLabel(documentTypeID string) string {
	s := strings.TrimSpace(strings.ToUpper(documentTypeID))
	switch s {
	case "01":
		return "Factura"
	case "03":
		return "Boleta"
	case "07":
		return "Nota de crédito"
	case "NV":
		return "Nota de venta"
	default:
		if strings.Contains(s, "NV") || strings.Contains(s, "NOTA") {
			return "Nota de venta"
		}
		if s == "" {
			return "Comprobante"
		}
		return s
	}
}

// FiscalReceiptOriginLabel origen técnico → texto UI.
func FiscalReceiptOriginLabel(origin string) string {
	switch strings.TrimSpace(origin) {
	case models.TukifacReceiptOriginIssuedLocal:
		return "Sistema"
	case models.TukifacReceiptOriginPOS:
		return "POS"
	case models.TukifacReceiptOriginSync:
		return "Importado"
	default:
		if origin == "" {
			return "—"
		}
		return origin
	}
}

// FiscalReceiptReconciliationLabel estado de conciliación local.
func FiscalReceiptReconciliationLabel(status string) string {
	switch strings.TrimSpace(status) {
	case models.TukifacReceiptPending:
		return "Pendiente de conciliación"
	case models.TukifacReceiptLinked:
		return "Vinculado a pago"
	case models.TukifacReceiptDiscarded:
		return "Descartado"
	case models.TukifacReceiptCreditNote:
		return "Nota de crédito"
	default:
		return status
	}
}

func effectiveSettlementFromReceipt(rec *models.TukifacFiscalReceipt) (id *uint, number string) {
	if rec == nil {
		return nil, ""
	}
	if rec.TaxSettlementID != nil && *rec.TaxSettlementID > 0 {
		if rec.TaxSettlement != nil && strings.TrimSpace(rec.TaxSettlement.Number) != "" {
			n := strings.TrimSpace(rec.TaxSettlement.Number)
			return rec.TaxSettlementID, n
		}
		return rec.TaxSettlementID, ""
	}
	if rec.LinkedPayment != nil && rec.LinkedPayment.TaxSettlementID != nil && *rec.LinkedPayment.TaxSettlementID > 0 {
		tid := rec.LinkedPayment.TaxSettlementID
		if rec.LinkedPayment.TaxSettlement != nil && strings.TrimSpace(rec.LinkedPayment.TaxSettlement.Number) != "" {
			return tid, strings.TrimSpace(rec.LinkedPayment.TaxSettlement.Number)
		}
		return tid, ""
	}
	return nil, ""
}

// resolveFiscalReceiptEmissionDate fecha de emisión efectiva: registro del pago vinculado o issue_date almacenado.
func resolveFiscalReceiptEmissionDate(rec *models.TukifacFiscalReceipt) time.Time {
	if rec == nil {
		return time.Time{}
	}
	if rec.LinkedPayment != nil && !rec.LinkedPayment.CreatedAt.IsZero() {
		return rec.LinkedPayment.CreatedAt.In(fiscalPeruTZ())
	}
	if !rec.IssueDate.IsZero() {
		return rec.IssueDate.In(fiscalPeruTZ())
	}
	if !rec.CreatedAt.IsZero() {
		return rec.CreatedAt.In(fiscalPeruTZ())
	}
	return time.Time{}
}

// ApplyFiscalReceiptEmissionDate ajusta IssueDate en la respuesta API (emisión ≠ fecha de pago).
func ApplyFiscalReceiptEmissionDate(rec *models.TukifacFiscalReceipt) {
	if rec == nil {
		return
	}
	if t := resolveFiscalReceiptEmissionDate(rec); !t.IsZero() {
		rec.IssueDate = t
	}
}

// EnrichFiscalReceipt construye la fila de listado (requiere preloads adecuados).
func EnrichFiscalReceipt(rec models.TukifacFiscalReceipt) FiscalReceiptEnriched {
	out := FiscalReceiptEnriched{TukifacFiscalReceipt: rec}
	ApplyFiscalReceiptEmissionDate(&out.TukifacFiscalReceipt)
	out.DocumentKindLabel = FiscalDocumentKindLabel(rec.DocumentTypeID)
	out.OriginLabel = FiscalReceiptOriginLabel(rec.Origin)
	out.ReconciliationLabel = FiscalReceiptReconciliationLabel(rec.ReconciliationStatus)

	effID, effNum := effectiveSettlementFromReceipt(&rec)
	out.EffectiveTaxSettlementID = effID
	out.SettlementNumber = effNum

	switch {
	case rec.ReconciliationStatus == models.TukifacReceiptDiscarded:
		out.SettlementLinkStatus = "descartado"
		out.SettlementLinkMessage = "Comprobante descartado"
	case rec.ReconciliationStatus == models.TukifacReceiptCreditNote:
		out.SettlementLinkStatus = "nota_credito"
		out.SettlementLinkMessage = "Nota de crédito: no se vincula a liquidaciones ni a pagos"
	case effID != nil:
		out.SettlementLinkStatus = "vinculado"
		if effNum != "" {
			out.SettlementLinkMessage = fmt.Sprintf("Este documento pertenece a la liquidación N° %s", effNum)
		} else {
			out.SettlementLinkMessage = fmt.Sprintf("Este documento pertenece a la liquidación #%d", *effID)
		}
	default:
		out.SettlementLinkStatus = "pendiente"
		out.SettlementLinkMessage = "Sin vinculación a liquidación — pendiente de conciliación"
	}
	return out
}

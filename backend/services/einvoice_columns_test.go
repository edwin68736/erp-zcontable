package services

import (
	"testing"

	"gorm.io/gorm/schema"
)

func TestEInvoiceColumnNames(t *testing.T) {
	ns := schema.NamingStrategy{}
	for in, want := range map[string]string{
		"EInvoiceStatus": "e_invoice_status", "EInvoiceAttempts": "e_invoice_attempts",
		"EInvoiceNextAttemptAt": "e_invoice_next_attempt_at", "EInvoiceLastError": "e_invoice_last_error",
		"FacturadorUUID": "facturador_uuid", "XmlSignedPath": "xml_signed_path", "CdrPath": "cdr_path",
		"SunatHash": "sunat_hash", "QRData": "qr_data", "SunatAcceptedAt": "sunat_accepted_at",
		"SunatCode": "sunat_code", "SunatMessage": "sunat_message", "IssuedFromReceiptID": "issued_from_receipt_id",
	} {
		if got := ns.ColumnName("", in); got != want {
			t.Errorf("%s -> %s (quería %s)", in, got, want)
		}
	}
}

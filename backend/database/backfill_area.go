package database

import "gorm.io/gorm"

// BackfillRecordAreas asigna el área (contabilidad | administracion) a los comprobantes y pagos que ya existían:
// el comprobante toma el área de su serie, y el pago la de su comprobante vinculado. Todo lo demás queda en
// Contabilidad (valor por defecto de la columna). Es idempotente y solo toca filas que cambiarían.
func BackfillRecordAreas(db *gorm.DB) error {
	if db == nil {
		db = DB
	}
	if err := db.Exec(`
		UPDATE tukifac_fiscal_receipts SET area = 'administracion'
		WHERE area <> 'administracion' AND fiscal_series_id IN (
			SELECT id FROM fiscal_document_series WHERE area = 'administracion')`).Error; err != nil {
		return err
	}
	// Una nota de crédito hereda el área del comprobante que anula.
	if err := db.Exec(`
		UPDATE tukifac_fiscal_receipts SET area = 'administracion'
		WHERE area <> 'administracion' AND affected_receipt_id IN (
			SELECT id FROM (SELECT id FROM tukifac_fiscal_receipts WHERE area = 'administracion') x)`).Error; err != nil {
		return err
	}
	return db.Exec(`
		UPDATE payments SET area = 'administracion'
		WHERE area <> 'administracion' AND id IN (
			SELECT linked_payment_id FROM (
				SELECT linked_payment_id FROM tukifac_fiscal_receipts
				WHERE area = 'administracion' AND linked_payment_id IS NOT NULL) y)`).Error
}

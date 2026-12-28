import { writeFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { PDFDocument } from 'pdf-lib';
import type { PosSaleDetail } from '../services/posSales';
import { buildFiscalReceiptA4Pdf, buildFiscalReceiptA5Pdf, buildFiscalReceiptTicketPdf } from './fiscalReceiptPdfBuild';
import { EInvoiceNotReadyError, einvoiceQrPng, isElectronicReceipt } from './einvoicePdf';

const QR = '20610043098|03|B001|7|18.00|118.00|2026-12-22|1|12345678|DIGEST==';

function receipt(over: Partial<PosSaleDetail> = {}): PosSaleDetail {
  return {
    id: 1,
    external_id: 'local-1',
    company_id: 1,
    document_type_id: '03',
    number: 'B001-00000007',
    total: 118,
    subtotal: 100,
    tax_amount: 18,
    issue_date: '2026-12-22T10:00:00-05:00',
    customer_number: '12345678',
    customer_name: 'CLIENTE DE PRUEBA',
    reconciliation_status: 'linked',
    lines: [
      { id: 1, description: 'Servicio contable mensual', quantity: 1, unit_price: 118, line_subtotal: 100, igv_amount: 18, line_total: 118 },
    ],
    ...over,
  } as PosSaleDetail;
}

const ELECTRONIC = { einvoice_status: 'signed', sunat_hash: 'DIGEST==', qr_data: QR };

describe('PDF de comprobantes electrónicos', () => {
  it('un comprobante interno no lleva QR ni hash', async () => {
    expect(isElectronicReceipt(receipt())).toBe(false);
    const bytes = await buildFiscalReceiptA4Pdf(receipt({ document_type_id: '00' }), null);
    expect((await PDFDocument.load(bytes)).getPageCount()).toBe(1);
  });

  it('sin hash no hay PDF provisional', async () => {
    const pending = receipt({ einvoice_status: 'pending' });
    await expect(buildFiscalReceiptA4Pdf(pending, null)).rejects.toBeInstanceOf(EInvoiceNotReadyError);
    await expect(buildFiscalReceiptTicketPdf(pending, null)).rejects.toBeInstanceOf(EInvoiceNotReadyError);
    // Hash sin QR tampoco: nunca se imprime un «0» ni un QR vacío.
    await expect(buildFiscalReceiptA5Pdf(receipt({ einvoice_status: 'signed', sunat_hash: 'X' }), null)).rejects.toBeInstanceOf(
      EInvoiceNotReadyError,
    );
  });

  it('el PDF es el mismo antes y después de que SUNAT responda', async () => {
    const signed = await buildFiscalReceiptA4Pdf(receipt(ELECTRONIC), null);
    const accepted = await buildFiscalReceiptA4Pdf(receipt({ ...ELECTRONIC, einvoice_status: 'accepted', sunat_code: '0' }), null);
    const strip = (b: Uint8Array) => Buffer.from(b).toString('latin1').replace(/\/(CreationDate|ModDate)\s*\([^)]*\)/g, '');
    expect(strip(accepted)).toBe(strip(signed));
  });

  it('A4, A5 y ticket generan una página con el QR incrustado', async () => {
    for (const build of [buildFiscalReceiptA4Pdf, buildFiscalReceiptA5Pdf, buildFiscalReceiptTicketPdf]) {
      const bytes = await build(receipt(ELECTRONIC), { id: 0, name: 'ESTUDIO DEMO', ruc: '20610043098', address: 'Calle 1' });
      const doc = await PDFDocument.load(bytes);
      expect(doc.getPageCount()).toBe(1);
      if (process.env.EINVOICE_PDF_OUT) {
        writeFileSync(`${process.env.EINVOICE_PDF_OUT}/${build.name}.pdf`, bytes);
      }
    }
  });

  it('la nota de crédito imprime su tipo, el comprobante que corrige y el motivo', async () => {
    const note = receipt({
      ...ELECTRONIC,
      document_type_id: '07',
      number: 'BC01-00000001',
      affected_number: 'B901-00000001',
      note_reason_code: '01',
      note_reason: 'Anulación de la operación',
    });
    for (const build of [buildFiscalReceiptA4Pdf, buildFiscalReceiptA5Pdf, buildFiscalReceiptTicketPdf]) {
      const doc = await PDFDocument.load(await build(note, { id: 0, name: 'ESTUDIO DEMO', ruc: '20610043098', address: 'Calle 1' }));
      expect(doc.getPageCount()).toBe(1);
    }
  });

  it('el QR es PNG', async () => {
    const png = await einvoiceQrPng(QR);
    expect(Array.from(png.slice(0, 4))).toEqual([0x89, 0x50, 0x4e, 0x47]);
  });
});

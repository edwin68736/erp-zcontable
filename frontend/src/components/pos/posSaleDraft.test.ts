import { describe, expect, it } from 'vitest';
import { PDFDocument } from 'pdf-lib';
import type { Company } from '../../types/dashboard';
import type { PosCartLine } from '../../services/posSales';
import { buildFiscalReceiptPreviewBlob } from '../../pdf/fiscalReceiptPdf';
import { PREVIEW_NUMBER, buildPosSaleDraft, validateDraft } from './posSaleDraft';

const company = { id: 7, ruc: '20610043098', business_name: 'CLIENTE SAC', address: 'AV. PRUEBA 123', status: 'active' } as Company;

const lines: PosCartLine[] = [
  { key: 'a', description: 'Servicio contable', quantity: 2, unitPrice: 59, isManual: true },
  { key: 'b', productId: 3, description: 'Declaración', quantity: 1, unitPrice: 118, isManual: false, itemNote: ' mes 11 ' },
];

const input = (over = {}) => ({
  sunatCode: '03',
  company,
  lines,
  payments: [{ method: 'efectivo', amount: 236 }],
  issueDate: '2026-12-26',
  ...over,
});

describe('vista previa de la nueva venta', () => {
  it('pide cliente y al menos un ítem', () => {
    expect(validateDraft({ company: null, lines })).toMatch(/cliente/i);
    expect(validateDraft({ company, lines: [] })).toMatch(/ítem/i);
    expect(validateDraft({ company, lines })).toBeNull();
  });

  it('el borrador calcula los totales como la venta real y no lleva número ni estado electrónico', () => {
    const d = buildPosSaleDraft(input());
    expect(d.total).toBe(236);
    expect(d.subtotal).toBe(200);
    expect(d.tax_amount).toBe(36);
    expect(d.lines).toHaveLength(2);
    expect(d.lines?.[1].item_note).toBe('mes 11');
    expect(d.number).toBe(PREVIEW_NUMBER);
    expect(d.einvoice_status).toBeUndefined();
    expect(d.customer_name).toBe('CLIENTE SAC');
  });

  it.each(['ticket', 'a4', 'a5'] as const)('genera el PDF %s aunque sea boleta electrónica (sin hash ni QR)', async (format) => {
    const blob = await buildFiscalReceiptPreviewBlob(buildPosSaleDraft(input()), { name: 'ESTUDIO' }, format);
    const doc = await PDFDocument.load(new Uint8Array(await blob.arrayBuffer()));
    expect(doc.getPageCount()).toBeGreaterThanOrEqual(1);
    expect(blob.type).toBe('application/pdf');
  });
});

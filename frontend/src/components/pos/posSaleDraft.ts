import type { Company } from '../../types/dashboard';
import type { FiscalReceiptLine, PosCartLine, PosSaleDetail } from '../../services/posSales';

/** Texto que ocupa el lugar del número: aún no existe, y así una vista previa impresa no pasa por comprobante. */
export const PREVIEW_NUMBER = 'PREVIA-SIN-VALIDEZ';

const round2 = (n: number) => Math.round(n * 100) / 100;

export type PosSaleDraftInput = {
  /** Código SUNAT del tipo: 01 factura, 03 boleta, 00 nota de venta. */
  sunatCode: string;
  company: Company | null;
  lines: PosCartLine[];
  payments: { method: string; amount: number; operationNumber?: string }[];
  notes?: string;
  sellerName?: string;
  /** Fecha de emisión AAAA-MM-DD (hoy, en hora local). */
  issueDate: string;
};

export function localIsoDate(d = new Date()): string {
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${d.getFullYear()}-${m}-${day}`;
}

/** Mensaje si falta algo para previsualizar; null si ya se puede. */
export function validateDraft(input: Pick<PosSaleDraftInput, 'company' | 'lines'>): string | null {
  if (!input.company) return 'Seleccione el cliente para previsualizar';
  if (input.lines.length === 0) return 'Agregue al menos un ítem para previsualizar';
  return null;
}

/**
 * Comprobante «de mentira» con lo que hay en pantalla, con la forma que lee el generador de PDF.
 * No lleva estado electrónico: por eso no pide hash ni QR y nunca se confunde con uno emitido.
 */
export function buildPosSaleDraft(input: PosSaleDraftInput): PosSaleDetail {
  const company = input.company as Company;
  let subtotal = 0;
  let tax = 0;
  let total = 0;
  const lines: FiscalReceiptLine[] = input.lines.map((l, i) => {
    const lineTotal = round2(l.quantity * l.unitPrice);
    const base = round2(lineTotal / 1.18);
    const igv = round2(lineTotal - base);
    subtotal += base;
    tax += igv;
    total += lineTotal;
    return {
      id: i + 1,
      line_type: l.isManual ? 'manual' : 'product',
      product_id: l.productId,
      product_name: l.description,
      description: l.description,
      item_note: l.itemNote?.trim() || undefined,
      unit_type_id: 'NIU',
      quantity: l.quantity,
      unit_price: l.unitPrice,
      line_subtotal: base,
      igv_amount: igv,
      line_total: lineTotal,
      sort_order: i,
    };
  });

  return {
    id: 0,
    external_id: 'preview',
    company_id: company.id,
    document_type_id: input.sunatCode,
    number: PREVIEW_NUMBER,
    total: round2(total),
    subtotal: round2(subtotal),
    tax_amount: round2(tax),
    issue_date: input.issueDate,
    customer_number: company.ruc,
    customer_name: company.business_name,
    reconciliation_status: 'preview',
    company,
    lines,
    notes: input.notes?.trim() || undefined,
    payments: input.payments.map((p, i) => ({
      id: i + 1,
      method: p.method,
      amount: p.amount,
      operation_number: p.operationNumber?.trim() || undefined,
    })),
    issued_by_user: input.sellerName ? { name: input.sellerName } : undefined,
  };
}

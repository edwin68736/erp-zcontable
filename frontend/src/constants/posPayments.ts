/** ¿El código de tipo de comprobante es el de una nota de venta ('00' o 'NV')? Esas no discriminan IGV: sus precios ya lo incluyen. */
export function isSaleNoteCode(code?: string | null): boolean {
  const c = (code ?? '').trim().toUpperCase();
  return c === '00' || c === 'NV';
}

export const POS_PAYMENT_METHODS = [
  { value: 'efectivo', label: 'Efectivo' },
  { value: 'transferencia', label: 'Transferencia' },
  { value: 'yape', label: 'Yape' },
  { value: 'plin', label: 'Plin' },
  { value: 'tarjeta', label: 'Tarjeta' },
  { value: 'otro', label: 'Otro' },
] as const;

export type PosPaymentMethod = (typeof POS_PAYMENT_METHODS)[number]['value'];

export const isCashPosMethod = (method: string) => {
  const m = method.trim().toLowerCase();
  return m === 'efectivo' || m === 'cash' || m === 'contado';
};

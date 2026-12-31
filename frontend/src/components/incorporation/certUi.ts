import type { Certificate } from '../../services/incorporation';
import { fmtDay } from '../../utils/bookFormat';

/** Texto corto del vencimiento de un certificado validado que aún no se descarga. */
export function certExpiryText(c: Certificate): string {
  if (c.state === 'descargado' || c.state === 'anulado' || !c.expires_at || c.days_left === undefined) return '';
  if (c.days_left < 0) return `venció el ${fmtDay(c.expires_at)}`;
  if (c.days_left === 0) return 'vence hoy';
  return `vence el ${fmtDay(c.expires_at)} (${c.days_left} ${c.days_left === 1 ? 'día' : 'días'})`;
}

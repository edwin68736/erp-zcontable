import type { SireCpeKind, SireCpeLine } from '../../../services/sire';
import { cpeLineKey } from '../../../services/sire';
import { parseSunatAmount } from '../../../utils/sunatAmount';

/**
 * Comprobantes por tanda. Debe coincidir con `cpeMaxPerBatch` del servidor (backend/services/sire_cpe.go): una tanda dura unos
 * 10 minutos y SUNAT corta las sesiones largas o muy insistentes, así que se baja de a 250 y se continúa con «los siguientes».
 */
export const CPE_BATCH = 250;

/** Filas por ZIP: con muchos comprobantes se baja por partes para que cada archivo no pese demasiado. */
export const CPE_ZIP_PART = 500;

export type CpeProgress = 'completo' | 'parcial' | 'pendiente' | 'en_proceso' | 'sin_cpe';

const HAS: Record<SireCpeKind, (l: SireCpeLine) => boolean> = {
  pdf: (l) => l.has_pdf,
  xml: (l) => l.has_xml,
  cdr: (l) => l.has_cdr,
};

/**
 * En qué va un comprobante respecto de los formatos elegidos:
 * completo (ya tiene todos los elegidos), parcial (tiene algunos), pendiente (ninguno), en proceso, o sin CPE
 * (SUNAT ya dijo que no tiene archivos: no es electrónico o no existe; no se vuelve a pedir en «los siguientes»).
 */
export function lineProgress(l: SireCpeLine, kinds: SireCpeKind[]): CpeProgress {
  if (l.status === 'en_proceso') return 'en_proceso';
  if (kinds.length === 0) return 'pendiente';
  const have = kinds.filter((k) => HAS[k](l)).length;
  if (have === kinds.length) return 'completo';
  if (l.status === 'sin_cpe' && !l.has_pdf && !l.has_xml && !l.has_cdr) return 'sin_cpe';
  return have > 0 ? 'parcial' : 'pendiente';
}

/** ¿Falta bajarle algo? (se marca y se pide en las tandas). */
export const isPending = (l: SireCpeLine, kinds: SireCpeKind[]): boolean => {
  const p = lineProgress(l, kinds);
  return p === 'pendiente' || p === 'parcial';
};

/** Las claves de los primeros `limit` comprobantes pendientes, en el orden de la tabla. */
export function nextPending(lines: SireCpeLine[], kinds: SireCpeKind[], limit = CPE_BATCH): string[] {
  const out: string[] = [];
  for (const l of lines) {
    if (out.length >= limit) break;
    if (isPending(l, kinds)) out.push(cpeLineKey(l));
  }
  return out;
}

export function countPending(lines: SireCpeLine[], kinds: SireCpeKind[]): number {
  return lines.reduce((n, l) => n + (isPending(l, kinds) ? 1 : 0), 0);
}

/** De lo marcado, lo que se manda en esta tanda: los primeros `limit` en el orden de la tabla. */
export function batchOf(lines: SireCpeLine[], picked: Set<string>, limit = CPE_BATCH): string[] {
  const out: string[] = [];
  for (const l of lines) {
    if (out.length >= limit) break;
    const k = cpeLineKey(l);
    if (picked.has(k)) out.push(k);
  }
  return out;
}

/** Parte una lista en tandas de `size`. */
export function chunk<T>(items: T[], size: number): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < items.length; i += size) out.push(items.slice(i, i + size));
  return out;
}

/** Texto de la columna «Descargado». */
export function progressLabel(l: SireCpeLine, kinds: SireCpeKind[]): { text: string; tone: 'ok' | 'warn' | 'muted' | 'busy' | 'bad' } {
  switch (lineProgress(l, kinds)) {
    case 'completo':
      return { text: 'Completo', tone: 'ok' };
    case 'parcial': {
      const have = (['pdf', 'xml', 'cdr'] as SireCpeKind[]).filter((k) => HAS[k](l)).map((k) => k.toUpperCase());
      return { text: `Parcial (${have.join(', ')})`, tone: 'warn' };
    }
    case 'en_proceso':
      return { text: (l.error_message ?? '').startsWith('Reintentando') ? 'Reintentando…' : 'Descargando…', tone: 'busy' };
    case 'sin_cpe':
      return { text: 'SUNAT no lo entrega', tone: 'bad' };
    default:
      return {
        text: l.status === 'error' ? 'Error temporal: reintentar' : 'Pendiente',
        tone: l.status === 'error' ? 'warn' : 'muted',
      };
  }
}

/**
 * Los que no se pudieron bajar: con error temporal de SUNAT (se vuelven a pedir solos en «Siguientes pendientes») y los que
 * SUNAT no entrega (no se piden solos; se pueden volver a intentar a mano).
 */
export function failedLines(lines: SireCpeLine[]): { temporary: SireCpeLine[]; absent: SireCpeLine[] } {
  const none = (l: SireCpeLine) => !l.has_pdf && !l.has_xml && !l.has_cdr;
  return {
    temporary: lines.filter((l) => l.status === 'error' && none(l)),
    absent: lines.filter((l) => l.status === 'sin_cpe' && none(l)),
  };
}

export type CpeStateFilter = 'todos' | 'pendientes' | 'completos' | 'error' | 'sin_cpe';

export const CPE_STATE_FILTERS: { value: CpeStateFilter; label: string }[] = [
  { value: 'todos', label: 'Todos los estados' },
  { value: 'pendientes', label: 'Pendientes' },
  { value: 'completos', label: 'Completos' },
  { value: 'error', label: 'Error temporal' },
  { value: 'sin_cpe', label: 'SUNAT no los entrega' },
];

/** La razón social tal como la entrega SUNAT trae a veces el texto escapado («J &amp; M WILS»): se muestra con el carácter de verdad. */
export const cpeName = (v: string | undefined): string =>
  (v ?? '').replace(/&amp;/gi, '&').replace(/&quot;/gi, '"').replace(/&#0?39;/g, "'").replace(/&lt;/gi, '<').replace(/&gt;/gi, '>');

/** El texto como se escribe a mano: sin mayúsculas y sin escapes. */
const plain = (v: string | undefined): string => cpeName(v).toLowerCase();

/**
 * ¿Coincide el comprobante con lo escrito en el buscador? Cada palabra escrita debe aparecer en el RUC, la serie, el número
 * (con o sin ceros a la izquierda), «serie-número» o la razón social. Así sirve «20608952757», «F001», «11041», «F001-11041»,
 * «f001 11041» o «wils».
 */
export function matchesQuery(l: SireCpeLine, query: string): boolean {
  const tokens = plain(query).split(/\s+/).filter(Boolean);
  if (tokens.length === 0) return true;
  const serie = plain(l.serie);
  const numero = plain(l.numero);
  const padded = numero.padStart(8, '0');
  const fields = [plain(l.ruc), serie, numero, padded, `${serie}-${numero}`, `${serie}-${padded}`, plain(l.nombre)];
  return tokens.every((t) => fields.some((f) => f.includes(t)));
}

/** Los comprobantes que cumplen el estado elegido. */
export function matchesState(l: SireCpeLine, kinds: SireCpeKind[], state: CpeStateFilter): boolean {
  switch (state) {
    case 'pendientes':
      return isPending(l, kinds);
    case 'completos':
      return lineProgress(l, kinds) === 'completo';
    case 'error':
      return l.status === 'error' && !l.has_pdf && !l.has_xml && !l.has_cdr;
    case 'sin_cpe':
      return l.status === 'sin_cpe' && !l.has_pdf && !l.has_xml && !l.has_cdr;
    default:
      return true;
  }
}

/** La lista que se ve: busca en TODA la propuesta, no solo en lo que está a la vista. */
export function filterLines(lines: SireCpeLine[], kinds: SireCpeKind[], query: string, state: CpeStateFilter): SireCpeLine[] {
  return lines.filter((l) => matchesQuery(l, query) && matchesState(l, kinds, state));
}

/** «1234.5» o «1,234.50» → «1,234.50»; si no es un número se deja tal cual. */
export function fmtCpeTotal(v: string | undefined): string {
  if (!v) return '—';
  const n = parseSunatAmount(v);
  return n != null
    ? n.toLocaleString('es-PE', {
        minimumFractionDigits: 2,
        maximumFractionDigits: 2,
      })
    : v;
}

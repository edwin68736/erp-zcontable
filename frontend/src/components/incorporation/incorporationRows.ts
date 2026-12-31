import { fmtDay } from '../../utils/bookFormat';
import { PAY_STATUS_LABEL, type IncorporationFile, type PayStatus, type StageDef } from '../../services/incorporation';

/** Fila que muestra la grilla: el expediente aplanado (cada etapa es una propiedad `s_<clave>`). */
export type GridRow = Record<string, unknown> & { id: number; status: IncorporationFile['status']; _file: IncorporationFile };

export const stageProp = (key: string) => `s_${key}`;

/** Propiedades de fecha que la grilla muestra y edita como dd/mm/aaaa (el servidor guarda aaaa-mm-dd). */
export const DATE_PROPS = new Set(['opened_at_v', 'finished_at_v']);

export function buildRow(f: IncorporationFile, stages: StageDef[]): GridRow {
  const row: GridRow = {
    id: f.id,
    status: f.status,
    _file: f,
    code: f.code,
    business_name: f.business_name,
    province: f.province,
    opened_at_v: f.opened_at ? fmtDay(f.opened_at) : '',
    finished_at_v: f.finished_at ? fmtDay(f.finished_at) : '',
    capital: f.capital ?? '',
    base_price: f.money.base_price ?? '',
    paid: f.money.paid,
    balance: f.money.balance,
    pay_status: f.money.pay_status,
    pay_label: PAY_STATUS_LABEL[f.money.pay_status],
    expenses_label: f.money.expenses_confirmed ? 'Confirmados' : 'Sin confirmar',
    ruc: f.ruc,
    responsible_name: f.responsible_name,
    applicant_name: f.applicant.name,
    company_label: f.company_name,
    other_files: f.other_files,
    days_view: f.status === 'terminado' && f.days != null ? f.days : f.status === 'en_curso' ? f.days_open : null,
  };
  for (const s of stages) {
    if (!s.field) row[stageProp(s.key)] = f.stages[s.key] ?? '';
  }
  return row;
}

/** «29/12/2026», «29-12-2026» o «2026-12-29» → «2026-12-29». Lo que no se reconoce se envía tal cual y el servidor lo rechaza. */
export function dateInputToIso(v: string): string {
  const t = v.trim();
  if (!t || /^\d{4}-\d{2}-\d{2}$/.test(t)) return t;
  const m = /^(\d{1,2})[/-](\d{1,2})[/-](\d{4})$/.exec(t);
  if (!m) return t;
  return `${m[3]}-${m[2].padStart(2, '0')}-${m[1].padStart(2, '0')}`;
}

/** Semáforo del plazo: terminado ≤ 30 días verde; en curso rojo si pasó el plazo del estudio, celeste si espera al cliente. */
export function daysClass(row: Pick<GridRow, 'status' | '_file'>): string {
  const f = row._file;
  if (row.status === 'terminado' && f.days != null) return f.days <= 30 ? 'inc-ok' : 'inc-bad';
  // En curso el semáforo mira los días del estudio (sin las esperas del cliente) y los avisos que calcula el servidor.
  if (row.status === 'en_curso') return f.control.late ? 'inc-bad' : f.control.paused_now ? 'inc-info' : f.control.net_days > 20 ? 'inc-warn' : '';
  return '';
}

/** Color de una celda de estado según su valor. */
export function statusValueClass(v: unknown): string {
  const s = String(v ?? '').trim().toUpperCase();
  if (s === 'OK') return 'inc-ok';
  if (s === 'ENVIADO' || s === 'BORRADOR ENVIADO') return 'inc-info';
  if (s === 'OBSERVADO' || s === 'LIQUIDADO' || s === 'REINGRESADO') return 'inc-bad';
  if (s) return 'inc-warn';
  return '';
}

/** Color del estado de cobro (el abandonado o anulado ya sale tachado por su fila). */
export function payClass(status: PayStatus): string {
  if (status === 'cancelado') return 'inc-ok';
  if (status === 'parcial' || status === 'sin_cobro') return 'inc-warn';
  return '';
}

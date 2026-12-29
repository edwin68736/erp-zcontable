/**
 * Cumpleaños de los gerentes de las empresas (área Administración → Recursos → Cumpleaños).
 * Todo trabaja con fechas de calendario AAAA-MM-DD (sin hora ni zona), para que el día no se corra por la zona horaria.
 */

export type BirthdayStatus = 'today' | 'soon' | 'later' | 'none';

export interface BirthdayInfo {
  status: BirthdayStatus;
  /** Días que faltan para el próximo cumpleaños (0 = hoy). null si no hay fecha. */
  daysUntil: number | null;
  /** Próxima fecha de cumpleaños AAAA-MM-DD. */
  nextDate: string | null;
  /** Años que cumple en esa fecha. */
  turns: number | null;
}

/** Días hasta los que se avisa «próximamente». */
export const BIRTHDAY_SOON_DAYS = 7;

const YMD = /^(\d{4})-(\d{2})-(\d{2})$/;

export function parseYmd(value: string | null | undefined): { y: number; m: number; d: number } | null {
  const mt = YMD.exec((value ?? '').trim());
  if (!mt) return null;
  const y = Number(mt[1]);
  const m = Number(mt[2]);
  const d = Number(mt[3]);
  const probe = new Date(Date.UTC(y, m - 1, d));
  if (probe.getUTCFullYear() !== y || probe.getUTCMonth() !== m - 1 || probe.getUTCDate() !== d) return null;
  return { y, m, d };
}

function pad(n: number, len = 2): string {
  return String(n).padStart(len, '0');
}

function isLeap(y: number): boolean {
  return (y % 4 === 0 && y % 100 !== 0) || y % 400 === 0;
}

const dayNumber = (y: number, m: number, d: number) => Math.round(Date.UTC(y, m - 1, d) / 86_400_000);

/** Fecha de hoy (AAAA-MM-DD) en hora de Lima, que es la del estudio. */
export function todayInLima(now: Date = new Date()): string {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'America/Lima',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(now);
  const get = (t: string) => parts.find((p) => p.type === t)?.value ?? '';
  return `${get('year')}-${get('month')}-${get('day')}`;
}

/**
 * Estado del cumpleaños respecto de `today` (AAAA-MM-DD). Quien nació un 29 de febrero celebra el 28 de febrero en los
 * años que no son bisiestos.
 */
export function birthdayInfo(birth: string | null | undefined, today: string, soonDays = BIRTHDAY_SOON_DAYS): BirthdayInfo {
  const b = parseYmd(birth);
  const t = parseYmd(today);
  if (!b || !t) return { status: 'none', daysUntil: null, nextDate: null, turns: null };

  const occurrence = (year: number) => {
    const day = b.m === 2 && b.d === 29 && !isLeap(year) ? 28 : b.d;
    return { year, m: b.m, d: day };
  };
  let next = occurrence(t.y);
  if (dayNumber(next.year, next.m, next.d) < dayNumber(t.y, t.m, t.d)) next = occurrence(t.y + 1);

  const daysUntil = dayNumber(next.year, next.m, next.d) - dayNumber(t.y, t.m, t.d);
  const status: BirthdayStatus = daysUntil === 0 ? 'today' : daysUntil <= soonDays ? 'soon' : 'later';
  return {
    status,
    daysUntil,
    nextDate: `${pad(next.year, 4)}-${pad(next.m)}-${pad(next.d)}`,
    turns: next.year - b.y,
  };
}

/** Texto corto de cuánto falta: «Hoy», «Mañana», «En 5 días». */
export function birthdayCountdown(info: BirthdayInfo): string {
  if (info.daysUntil === null) return '';
  if (info.daysUntil === 0) return 'Hoy';
  if (info.daysUntil === 1) return 'Mañana';
  return `En ${info.daysUntil} días`;
}

const MONTHS = ['enero', 'febrero', 'marzo', 'abril', 'mayo', 'junio', 'julio', 'agosto', 'setiembre', 'octubre', 'noviembre', 'diciembre'];

/** «18 de diciembre» (sin año: el cumpleaños se repite cada año). */
export function formatDayMonth(value: string | null | undefined): string {
  const p = parseYmd(value);
  return p ? `${p.d} de ${MONTHS[p.m - 1]}` : '';
}

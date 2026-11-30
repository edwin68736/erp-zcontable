import type { ExchangeRateDay } from '../services/exchangeRates';

/** Fecha de hoy (AAAA-MM-DD) en Lima, aunque el equipo tenga otra zona horaria. */
export function limaDateKey(now: Date = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'America/Lima', year: 'numeric', month: '2-digit', day: '2-digit' }).format(now);
}

/**
 * El tipo de cambio que rige hoy: el de la fecha o, si todavía no está, el último anterior. El calendario también trae el de
 * mañana, que no se toma.
 */
export function rateForDate(days: ExchangeRateDay[], date: string): ExchangeRateDay | null {
  let best: ExchangeRateDay | null = null;
  for (const d of days) {
    if (d.date <= date && (!best || d.date > best.date)) best = d;
  }
  return best;
}

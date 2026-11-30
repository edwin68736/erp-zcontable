import { describe, expect, it } from 'vitest';
import { limaDateKey, rateForDate } from './todayExchangeRate';

const day = (date: string, venta = 3.4) => ({ currency: 'USD', date, compra: venta - 0.01, venta });

describe('tipo de cambio de hoy', () => {
  it('usa la fecha de Lima y no la UTC', () => {
    expect(limaDateKey(new Date('2026-12-01T03:00:00Z'))).toBe('2026-11-30');
    expect(limaDateKey(new Date('2026-12-01T06:00:00Z'))).toBe('2026-12-01');
  });

  it('toma el de hoy y no el de mañana', () => {
    const days = [day('2026-11-29'), day('2026-11-30', 3.5), day('2026-12-01', 3.6)];
    expect(rateForDate(days, '2026-11-30')?.venta).toBe(3.5);
  });

  it('si hoy no está, toma el último anterior', () => {
    expect(rateForDate([day('2026-11-27'), day('2026-11-28', 3.45)], '2026-11-30')?.date).toBe('2026-11-28');
    expect(rateForDate([], '2026-11-30')).toBeNull();
  });
});

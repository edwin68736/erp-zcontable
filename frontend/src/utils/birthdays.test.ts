import { describe, expect, it } from 'vitest';
import { birthdayCountdown, birthdayInfo, formatDayMonth, parseYmd, todayInLima } from './birthdays';

describe('cumpleaños de gerentes', () => {
  it('hoy, próximos 7 días y más adelante', () => {
    expect(birthdayInfo('1980-12-18', '2026-12-18')).toMatchObject({ status: 'today', daysUntil: 0, turns: 46, nextDate: '2026-12-18' });
    expect(birthdayInfo('1980-12-25', '2026-12-18')).toMatchObject({ status: 'soon', daysUntil: 7 });
    expect(birthdayInfo('1980-12-26', '2026-12-18')).toMatchObject({ status: 'later', daysUntil: 8 });
  });

  it('si ya pasó este año, el próximo es el del año siguiente', () => {
    const i = birthdayInfo('1990-03-09', '2026-12-18');
    expect(i.nextDate).toBe('2027-03-09');
    expect(i.turns).toBe(37);
    expect(i.status).toBe('later');
  });

  it('cruza el fin de año: 28 de diciembre → 3 de enero', () => {
    expect(birthdayInfo('1975-01-03', '2026-12-28')).toMatchObject({ status: 'soon', daysUntil: 6, nextDate: '2027-01-03' });
  });

  it('quien nació un 29 de febrero celebra el 28 en años no bisiestos', () => {
    expect(birthdayInfo('2000-02-29', '2027-02-27')).toMatchObject({ nextDate: '2027-02-28', daysUntil: 1 });
    expect(birthdayInfo('2000-02-29', '2028-02-27')).toMatchObject({ nextDate: '2028-02-29', daysUntil: 2 });
  });

  it('sin fecha o con fecha inválida no hay estado', () => {
    for (const v of [undefined, null, '', '1980-13-01', '1980-02-30', 'x']) {
      expect(birthdayInfo(v, '2026-12-18').status).toBe('none');
    }
    expect(parseYmd('1980-02-29')).toEqual({ y: 1980, m: 2, d: 29 });
  });

  it('textos', () => {
    expect(birthdayCountdown(birthdayInfo('1980-12-18', '2026-12-18'))).toBe('Hoy');
    expect(birthdayCountdown(birthdayInfo('1980-12-19', '2026-12-18'))).toBe('Mañana');
    expect(birthdayCountdown(birthdayInfo('1980-12-23', '2026-12-18'))).toBe('En 5 días');
    expect(formatDayMonth('1980-12-18')).toBe('18 de diciembre');
  });

  it('hoy se toma en hora de Lima (UTC-5), no en UTC', () => {
    // 19 dic 02:30 UTC = 18 dic 21:30 en Lima.
    expect(todayInLima(new Date('2026-12-19T02:30:00Z'))).toBe('2026-12-18');
    expect(todayInLima(new Date('2026-12-19T05:30:00Z'))).toBe('2026-12-19');
  });
});

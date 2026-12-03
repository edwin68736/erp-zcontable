import { describe, expect, it } from 'vitest';
import { isCashPosMethod, isSaleNoteCode } from './posPayments';

describe('POS: nota de venta y métodos de pago', () => {
  it('la nota de venta se reconoce por su código y no discrimina IGV', () => {
    expect(isSaleNoteCode('00')).toBe(true);
    expect(isSaleNoteCode('nv')).toBe(true);
    expect(isSaleNoteCode(' NV ')).toBe(true);
    expect(isSaleNoteCode('01')).toBe(false); // factura
    expect(isSaleNoteCode('03')).toBe(false); // boleta
    expect(isSaleNoteCode(undefined)).toBe(false);
  });

  it('efectivo no pide datos extra', () => {
    expect(isCashPosMethod('Efectivo')).toBe(true);
    expect(isCashPosMethod('yape')).toBe(false);
  });
});

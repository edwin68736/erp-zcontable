import { describe, expect, it } from 'vitest';
import { MAILBOX_EXCEL_FILL, mailboxExcelCell, mailboxExcelSummary } from './sunatInboxExcelExport';
import type { SunatInboxCaptureSlot, SunatInboxMailboxSide } from '../services/sunatInbox';

const side = (status: string, timeliness?: string) =>
  ({ status, timeliness: timeliness ? { timeliness } : undefined }) as unknown as SunatInboxMailboxSide;

describe('Excel de Buzón SOL: cada casilla como en la lista', () => {
  it('muestra el estado y la puntualidad con el color que corresponde', () => {
    expect(mailboxExcelCell(side('verificado', 'on_time'), {})).toEqual({ text: 'VERIFICADO\nA TIEMPO', argb: MAILBOX_EXCEL_FILL.aTiempo });
    expect(mailboxExcelCell(side('cargado', 'late'), {})).toEqual({ text: 'CARGADO\nFUERA DE PLAZO', argb: MAILBOX_EXCEL_FILL.fueraDePlazo });
    expect(mailboxExcelCell(side('pendiente', 'missing'), {})).toEqual({ text: 'PENDIENTE\nVENCIDO', argb: MAILBOX_EXCEL_FILL.vencido });
    // Estado y puntualidad dicen lo mismo: una sola línea.
    expect(mailboxExcelCell(side('pendiente', 'pending'), {})).toEqual({ text: 'PENDIENTE', argb: MAILBOX_EXCEL_FILL.pendiente });
    expect(mailboxExcelCell(side('observado', 'late'), {}).argb).toBe(MAILBOX_EXCEL_FILL.observado);
    // Sin plazo en el calendario: no es obligación, no se pinta.
    expect(mailboxExcelCell(side('pendiente', 'no_rule'), {})).toEqual({ text: 'PENDIENTE\nSIN REGLA', argb: undefined });
  });

  it('suspendida y «no corresponde» pisan el estado de la captura', () => {
    expect(mailboxExcelCell(side('pendiente', 'missing'), { suspendida: true })).toEqual({ text: 'SUSPENDIDA', argb: MAILBOX_EXCEL_FILL.suspendida });
    expect(mailboxExcelCell(side('pendiente'), { noCorresponde: true })).toEqual({ text: 'NO CORRESPONDE', argb: MAILBOX_EXCEL_FILL.noCorresponde });
  });

  it('el resumen de la fila es el de la lista', () => {
    const slot = (a: string, b: string) => ({ slot_index: 1, sunat: side(a), sunafil: side(b) }) as SunatInboxCaptureSlot;
    expect(mailboxExcelSummary([slot('pendiente', 'pendiente')], {})).toBe('SIN SUBIDAS');
    expect(mailboxExcelSummary([slot('cargado', 'pendiente')], {})).toBe('AVANCE PARCIAL');
    expect(mailboxExcelSummary([slot('cargado', 'cargado')], {})).toBe('POR VERIFICAR');
    expect(mailboxExcelSummary([slot('verificado', 'verificado')], {})).toBe('SEMANA COMPLETA');
    expect(mailboxExcelSummary([], { suspendida: true })).toBe('SUSPENDIDA');
  });
});

import { describe, expect, it } from 'vitest';
import { isPdfFile, pdfReportRowCapabilities } from './pdfReportConfig';

const ALL = { upload: true, approve: true, observe: true };
const row = (status: string, extra: { suspendida?: boolean; declaration_id?: number } = {}) => ({ status, declaration_id: 7, ...extra });

describe('carga y revisión desde la fila de un informe en PDF', () => {
  it('el asistente puede cargar mientras la entrega no esté cerrada, pero nunca revisar', () => {
    for (const st of ['pendiente', 'por_revisar', 'observado']) {
      expect(pdfReportRowCapabilities(row(st), 'assistant', ALL)).toEqual({ canSubmit: true, canReview: false });
    }
  });

  it('una entrega aprobada, suspendida o «No corresponde» queda cerrada para todos', () => {
    const closed = { canSubmit: false, canReview: false };
    expect(pdfReportRowCapabilities(row('entregado'), 'assistant', ALL)).toEqual(closed);
    expect(pdfReportRowCapabilities(row('entregado'), 'supervisor', ALL)).toEqual(closed);
    expect(pdfReportRowCapabilities(row('no_corresponde'), 'supervisor', ALL)).toEqual(closed);
    expect(pdfReportRowCapabilities(row('por_revisar', { suspendida: true }), 'supervisor', ALL)).toEqual(closed);
  });

  it('el supervisor revisa solo lo que está «Por revisar» y existe como declaración', () => {
    expect(pdfReportRowCapabilities(row('por_revisar'), 'supervisor', ALL)).toEqual({ canSubmit: true, canReview: true });
    expect(pdfReportRowCapabilities(row('pendiente'), 'supervisor', ALL).canReview).toBe(false);
    expect(pdfReportRowCapabilities(row('observado'), 'supervisor', ALL).canReview).toBe(false);
    expect(pdfReportRowCapabilities({ status: 'por_revisar' }, 'supervisor', ALL).canReview).toBe(false);
  });

  it('respeta los permisos', () => {
    expect(pdfReportRowCapabilities(row('pendiente'), 'assistant', { upload: false, approve: false, observe: false }).canSubmit).toBe(false);
    expect(pdfReportRowCapabilities(row('por_revisar'), 'supervisor', { upload: true, approve: false, observe: false }).canReview).toBe(false);
    expect(pdfReportRowCapabilities(row('por_revisar'), 'supervisor', { upload: true, approve: false, observe: true }).canReview).toBe(true);
  });

  it('reconoce un PDF por su tipo o por su extensión', () => {
    expect(isPdfFile({ type: 'application/pdf', name: 'a.bin' })).toBe(true);
    expect(isPdfFile({ type: '', name: 'Balance.PDF' })).toBe(true);
    expect(isPdfFile({ type: 'image/png', name: 'a.png' })).toBe(false);
  });
});

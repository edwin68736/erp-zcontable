import { describe, expect, it } from 'vitest';
import { cpeLineKey, type SireCpeLine } from '../../../services/sire';
import { CPE_BATCH, batchOf, cpeName, chunk, countPending, failedLines, filterLines, fmtCpeTotal, isPending, lineProgress, matchesQuery, nextPending, progressLabel } from './sireCpeSelect';

const line = (n: number, over: Partial<SireCpeLine> = {}): SireCpeLine => ({
  ruc: '20100000001',
  tipo: '01',
  serie: 'F001',
  numero: String(n),
  has_pdf: false,
  has_xml: false,
  has_cdr: false,
  ...over,
});
const ALL = ['pdf', 'xml', 'cdr'] as const;

describe('descarga de CPE por tandas', () => {
  it('el tope por tanda es 250 (igual que el servidor)', () => {
    expect(CPE_BATCH).toBe(250);
  });

  it('el avance depende de los formatos elegidos', () => {
    const soloPdf = line(1, { has_pdf: true, status: 'listo' });
    expect(lineProgress(soloPdf, ['pdf'])).toBe('completo');
    expect(lineProgress(soloPdf, [...ALL])).toBe('parcial');
    expect(lineProgress(soloPdf, ['xml'])).toBe('pendiente');
    expect(lineProgress(line(2), [...ALL])).toBe('pendiente');
    expect(lineProgress(line(3, { status: 'en_proceso' }), [...ALL])).toBe('en_proceso');
    // SUNAT dijo que no hay archivos: no se vuelve a pedir; un error sí se puede reintentar.
    expect(lineProgress(line(4, { status: 'sin_cpe' }), [...ALL])).toBe('sin_cpe');
    expect(lineProgress(line(5, { status: 'error' }), [...ALL])).toBe('pendiente');
    expect(isPending(line(4, { status: 'sin_cpe' }), [...ALL])).toBe(false);
    expect(isPending(line(5, { status: 'error' }), [...ALL])).toBe(true);
  });

  it('marca los primeros 250 pendientes y salta los ya descargados', () => {
    const lines = Array.from({ length: 600 }, (_, i) => line(i + 1, i < 100 ? { has_pdf: true, has_xml: true, has_cdr: true, status: 'listo' } : {}));
    const first = nextPending(lines, [...ALL]);
    expect(first).toHaveLength(250);
    expect(first[0]).toBe(cpeLineKey(lines[100])); // los 100 primeros ya están completos
    expect(first[249]).toBe(cpeLineKey(lines[349]));
    expect(countPending(lines, [...ALL])).toBe(500);
    // Con otro límite o sin pendientes.
    expect(nextPending(lines, [...ALL], 10)).toHaveLength(10);
    expect(nextPending(lines.slice(0, 100), [...ALL])).toEqual([]);
  });

  it('«los siguientes»: al terminar una tanda, lo que sigue son los próximos 250', () => {
    const lines = Array.from({ length: 600 }, (_, i) => line(i + 1));
    const tanda1 = nextPending(lines, [...ALL]);
    const hechos = new Set(tanda1);
    const despues = lines.map((l) =>
      hechos.has(cpeLineKey(l))
        ? {
            ...l,
            has_pdf: true,
            has_xml: true,
            has_cdr: true,
            status: 'listo' as const,
          }
        : l,
    );
    const tanda2 = nextPending(despues, [...ALL]);
    expect(tanda2).toHaveLength(250);
    expect(tanda2.some((k) => hechos.has(k))).toBe(false);
    expect(tanda2[0]).toBe(cpeLineKey(lines[250]));
    expect(countPending(despues, [...ALL])).toBe(350);
  });

  it('de lo marcado solo se manda una tanda, en el orden de la tabla', () => {
    const lines = Array.from({ length: 400 }, (_, i) => line(i + 1));
    const picked = new Set(lines.map(cpeLineKey)); // «todos los pendientes»
    const b = batchOf(lines, picked);
    expect(b).toHaveLength(250);
    expect(b[0]).toBe(cpeLineKey(lines[0]));
    expect(batchOf(lines, new Set([cpeLineKey(lines[5])]))).toEqual([cpeLineKey(lines[5])]);
  });

  it('separa los fallidos: error temporal (se piden solos) y los que SUNAT no entrega', () => {
    const lines = [
      line(1, { status: 'error' }),
      line(2, { status: 'sin_cpe' }),
      line(3, { status: 'listo', has_pdf: true }),
      line(4, { status: 'error', has_xml: true }), // con algo bajado no cuenta como fallido
    ];
    const f = failedLines(lines);
    expect(f.temporary.map((l) => l.numero)).toEqual([lines[0].numero]);
    expect(f.absent.map((l) => l.numero)).toEqual([lines[1].numero]);
    // Un error temporal sigue siendo pendiente (entra en «Siguientes pendientes»); lo que SUNAT no entrega, no.
    expect(isPending(lines[0], [...ALL])).toBe(true);
    expect(isPending(lines[1], [...ALL])).toBe(false);
  });

  it('busca por RUC, serie, número, serie-número o razón social, en toda la lista', () => {
    const a = { ...line(1), ruc: '20608952757', serie: 'F001', numero: '11041', nombre: 'DISTRIBUIDORA J &amp; M WILS E.I.R.L.' };
    const b = { ...line(2), ruc: '20100047218', serie: 'FN01', numero: '46064975', nombre: 'BANCO DE CREDITO DEL PERU' };
    const all = [a, b];
    const hit = (q: string) => filterLines(all, ['pdf'], q, 'todos').map((l) => l.serie);
    expect(hit('')).toEqual(['F001', 'FN01']);
    expect(hit('20608952757')).toEqual(['F001']); // RUC
    expect(hit('2060895')).toEqual(['F001']); // parte del RUC
    expect(hit('fn01')).toEqual(['FN01']); // serie, sin importar mayúsculas
    expect(hit('11041')).toEqual(['F001']); // número
    expect(hit('00011041')).toEqual(['F001']); // número con ceros
    expect(hit('F001-11041')).toEqual(['F001']); // serie-número
    expect(hit('f001 11041')).toEqual(['F001']); // serie y número separados
    expect(hit('F001-99999')).toEqual([]);
    expect(hit('wils &')).toEqual(['F001']); // razón social, con el «&amp;» ya convertido
    expect(hit('credito')).toEqual(['FN01']);
    expect(matchesQuery(a, '   ')).toBe(true);
    expect(cpeName('DISTRIBUIDORA J &amp; M WILS')).toBe('DISTRIBUIDORA J & M WILS');
  });

  it('filtra por estado y por texto a la vez', () => {
    const lines = [
      { ...line(1), ruc: '20111111111', status: 'listo' as const, has_pdf: true, has_xml: true, has_cdr: true },
      { ...line(2), ruc: '20111111111', status: 'error' as const },
      { ...line(3), ruc: '20222222222', status: 'sin_cpe' as const },
      { ...line(4), ruc: '20111111111' },
    ];
    const n = (state: Parameters<typeof filterLines>[3], q = '') => filterLines(lines, [...ALL], q, state).map((l) => l.numero);
    expect(n('completos')).toEqual([lines[0].numero]);
    expect(n('error')).toEqual([lines[1].numero]);
    expect(n('sin_cpe')).toEqual([lines[2].numero]);
    expect(n('pendientes')).toEqual([lines[1].numero, lines[3].numero]);
    expect(n('pendientes', '20111111111')).toEqual([lines[1].numero, lines[3].numero]);
    expect(n('sin_cpe', '20111111111')).toEqual([]);
  });

  it('parte una lista en tandas', () => {
    expect(chunk([1, 2, 3, 4, 5], 2)).toEqual([[1, 2], [3, 4], [5]]);
    expect(chunk([], 3)).toEqual([]);
  });

  it('textos de la columna «Descargado» y del total', () => {
    expect(progressLabel(line(1, { has_pdf: true, has_cdr: true, status: 'listo' }), [...ALL])).toEqual({ text: 'Parcial (PDF, CDR)', tone: 'warn' });
    expect(
      progressLabel(
        line(1, {
          has_pdf: true,
          has_xml: true,
          has_cdr: true,
          status: 'listo',
        }),
        [...ALL],
      ),
    ).toEqual({ text: 'Completo', tone: 'ok' });
    expect(progressLabel(line(1), [...ALL]).text).toBe('Pendiente');
    expect(progressLabel(line(1, { status: 'error' }), [...ALL])).toEqual({ text: 'Error temporal: reintentar', tone: 'warn' });
    expect(progressLabel(line(1, { status: 'sin_cpe' }), [...ALL]).text).toBe('SUNAT no lo entrega');
    expect(progressLabel(line(1, { status: 'en_proceso', error_message: 'Reintentando: HTTP 503' }), [...ALL]).text).toBe('Reintentando…');
    expect(progressLabel(line(1, { status: 'en_proceso' }), [...ALL]).text).toBe('Descargando…');
    expect(fmtCpeTotal('1234.5')).toBe('1,234.50');
    expect(fmtCpeTotal('1,234.50')).toBe('1,234.50');
    expect(fmtCpeTotal(undefined)).toBe('—');
    expect(fmtCpeTotal('abc')).toBe('abc');
  });
});

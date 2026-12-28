import { printFiscalReceiptPdfBlob } from '../pdf/fiscalReceiptPdf';
import { buildBookLoanPdf } from '../pdf/bookLoanPdf';
import { saveAs } from 'file-saver';
import { booksService, type Loan } from '../services/books';
import { notify } from './notify';

/** «2026-12-24» → «24/12/2026». Las fechas de calendario no pasan por Date para que la zona horaria no corra el día. */
export function fmtDay(ymd: string | null | undefined): string {
  const [y, m, d] = (ymd ?? '').split('-');
  return y && m && d ? `${d}/${m}/${y}` : '';
}

/** Días que pasaron desde `ymd` hasta `today` (ambos AAAA-MM-DD). */
export function daysLate(ymd: string, today: string): number {
  const a = Date.parse(`${ymd}T00:00:00Z`);
  const b = Date.parse(`${today}T00:00:00Z`);
  return Number.isNaN(a) || Number.isNaN(b) ? 0 : Math.max(0, Math.round((b - a) / 86_400_000));
}

let firmCache: ReturnType<typeof booksService.firm> | null = null;

/** Imprime o descarga el cargo de entrega de una entrega (se pide completa para tener sus libros y la firma). */
export async function openLoanCargo(loanOrId: Loan | number, mode: 'print' | 'download'): Promise<void> {
  try {
    const loan = typeof loanOrId === 'number' || !loanOrId.items ? await booksService.getLoan(typeof loanOrId === 'number' ? loanOrId : loanOrId.id) : loanOrId;
    firmCache ??= booksService.firm();
    const firm = await firmCache.catch(() => null);
    const blob = await buildBookLoanPdf(loan, firm);
    if (mode === 'download') {
      saveAs(blob, `cargo-${loan.code}.pdf`);
      return;
    }
    if (!printFiscalReceiptPdfBlob(blob)) saveAs(blob, `cargo-${loan.code}.pdf`);
  } catch {
    firmCache = null;
    void notify.error('No se pudo generar el cargo', 'Intente de nuevo en unos segundos.');
  }
}

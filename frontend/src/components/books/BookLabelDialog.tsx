import { useEffect, useMemo, useState } from 'react';
import { createPortal } from 'react-dom';
import { saveAs } from 'file-saver';
import Button from '../ui/Button';
import { buildBookLabelsPdf, LABEL_SIZES, type LabelWidthMm } from '../../pdf/bookLabelPdf';
import { printFiscalReceiptPdfBlob } from '../../pdf/fiscalReceiptPdf';
import type { Book } from '../../services/books';
import { barcodeDataUrl } from '../../utils/barcode';
import { notify } from '../../utils/notify';

interface BookLabelDialogProps {
  books: Book[];
  onClose: () => void;
}

const STORAGE_KEY = 'books.labelWidth';

function savedWidth(): LabelWidthMm {
  try {
    return window.localStorage.getItem(STORAGE_KEY) === '58' ? 58 : 80;
  } catch {
    return 80;
  }
}

/** Imprime las etiquetas con código de barras en la ticketera (rollo de 80 o de 58 mm). */
const BookLabelDialog = ({ books, onClose }: BookLabelDialogProps) => {
  const [width, setWidth] = useState<LabelWidthMm>(savedWidth);
  const [copies, setCopies] = useState(1);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const first = books[0];
  const preview = useMemo(() => (first ? barcodeDataUrl(first.barcode, { moduleWidth: 2, height: 70 }) : ''), [first]);

  const pickWidth = (w: LabelWidthMm) => {
    setWidth(w);
    try {
      window.localStorage.setItem(STORAGE_KEY, String(w));
    } catch {
      /* sin almacenamiento */
    }
  };

  const build = async (): Promise<Blob | null> => {
    try {
      const labels = books.flatMap((b) =>
        Array.from({ length: copies }, () => ({
          barcode: b.barcode,
          companyName: b.company_name,
          typeName: b.type_name,
          volume: b.volume,
          period: b.period,
          totalFolios: b.total_folios,
        })),
      );
      return await buildBookLabelsPdf(labels, width);
    } catch {
      void notify.error('No se pudo generar la etiqueta', 'Intente de nuevo.');
      return null;
    }
  };

  const print = async () => {
    setBusy(true);
    const blob = await build();
    setBusy(false);
    if (blob && !printFiscalReceiptPdfBlob(blob)) saveAs(blob, 'etiquetas-libros.pdf');
  };

  const download = async () => {
    setBusy(true);
    const blob = await build();
    setBusy(false);
    if (blob) saveAs(blob, books.length === 1 ? `etiqueta-${first.barcode}.pdf` : 'etiquetas-libros.pdf');
  };

  if (!first) return null;
  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Imprimir etiquetas" className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Etiqueta con código de barras</h2>
          <p className="mt-1 text-sm text-slate-600">{books.length === 1 ? first.barcode : `${books.length} libros seleccionados`}</p>
        </div>
        <div className="space-y-4 px-5 py-4">
          <div className="rounded-xl border border-slate-200 bg-white p-3 text-center shadow-inner">
            <p className="truncate text-xs font-bold uppercase">{first.company_name}</p>
            <p className="truncate text-[11px] text-slate-600">{[first.type_name, first.volume, first.period && `Periodo ${first.period}`].filter(Boolean).join(' · ')}</p>
            <img src={preview} alt={`Código de barras ${first.barcode}`} className="mx-auto my-1.5 h-14 max-w-full" />
            <p className="font-mono text-sm font-bold tracking-wide">{first.barcode}</p>
            {books.length > 1 ? <p className="mt-1 text-[11px] text-slate-400">Vista previa de la primera etiqueta</p> : null}
          </div>

          <div>
            <p className="mb-1.5 text-sm font-medium text-slate-700">Papel de la ticketera</p>
            <div className="grid grid-cols-2 gap-2" role="group" aria-label="Ancho del rollo">
              {([80, 58] as LabelWidthMm[]).map((w) => (
                <button
                  key={w}
                  type="button"
                  aria-pressed={width === w}
                  onClick={() => pickWidth(w)}
                  className={`rounded-lg border px-3 py-2 text-sm font-medium ${width === w ? 'border-primary-600 bg-primary-600 text-white' : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'}`}
                >
                  {LABEL_SIZES[w].label}
                </button>
              ))}
            </div>
          </div>

          <div className="flex items-center gap-3">
            <label htmlFor="label-copies" className="text-sm font-medium text-slate-700">
              Copias por libro
            </label>
            <input
              id="label-copies"
              type="number"
              min={1}
              max={10}
              value={copies}
              onChange={(e) => setCopies(Math.min(10, Math.max(1, Number(e.target.value) || 1)))}
              className="w-20 rounded-lg border border-slate-300 px-3 py-1.5 text-sm"
            />
          </div>
          <p className="text-xs text-slate-500">
            Al imprimir, elija su ticketera y desactive «Encabezados y pies de página» y los márgenes; el tamaño de papel lo toma de la etiqueta.
          </p>
        </div>
        <div className="flex justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
          <Button variant="secondary" onClick={onClose}>
            Cerrar
          </Button>
          <Button variant="secondary" onClick={() => void download()} disabled={busy}>
            <i className="fas fa-download mr-1.5" aria-hidden />
            PDF
          </Button>
          <Button onClick={() => void print()} disabled={busy}>
            <i className="fas fa-print mr-1.5" aria-hidden />
            {busy ? 'Preparando…' : 'Imprimir'}
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default BookLabelDialog;

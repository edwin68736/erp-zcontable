import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { PosSaleDetail } from '../../services/posSales';
import FiscalReceiptPdfCanvasPreview from '../../pdf/FiscalReceiptPdfCanvasPreview';
import { buildFiscalReceiptPreviewBlob, type ReceiptPdfFormat } from '../../pdf/fiscalReceiptPdf';

const FORMAT_KEY = 'zc.receipt.format';

const FORMATS: { id: ReceiptPdfFormat; label: string; icon: string; active: string }[] = [
  { id: 'ticket', label: 'Ticket', icon: 'fas fa-receipt', active: 'bg-amber-600' },
  { id: 'a4', label: 'A4', icon: 'fas fa-file-lines', active: 'bg-red-600' },
  { id: 'a5', label: 'A5', icon: 'fas fa-file', active: 'bg-sky-600' },
];

function readFormat(): ReceiptPdfFormat {
  try {
    const v = window.localStorage.getItem(FORMAT_KEY);
    if (v === 'a4' || v === 'a5' || v === 'ticket') return v;
  } catch {
    /* sin almacenamiento */
  }
  return 'ticket';
}

type Props = {
  open: boolean;
  onClose: () => void;
  /** Venta armada con lo que hay en pantalla (aún sin emitir). */
  draft: PosSaleDetail | null;
  firm: Parameters<typeof buildFiscalReceiptPreviewBlob>[1];
  /** «Boleta», «Factura» o «Nota de venta»: va en el título. */
  kindLabel: string;
};

/**
 * Vista previa del comprobante antes de emitirlo (como «Previsualizar» de Tukifac): mismo diseño que el
 * comprobante real, con marca de agua y sin número ni QR. No registra nada.
 */
export default function PosSalePreviewModal({ open, onClose, draft, firm, kindLabel }: Props) {
  const [format, setFormat] = useState<ReceiptPdfFormat>(readFormat);
  const [blob, setBlob] = useState<Blob | null>(null);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  // Un PDF por formato mientras el modal esté abierto: cambiar de Ticket a A4 y volver no lo rearma.
  const cache = useRef<Map<ReceiptPdfFormat, Blob>>(new Map());

  useEffect(() => {
    // Cada apertura parte de la venta tal como está ahora: no se reutiliza un PDF de antes.
    cache.current.clear();
    setBlob(null);
    setFailed(false);
    if (open) setFormat(readFormat());
  }, [open, draft]);

  useEffect(() => {
    if (!open || !draft) return;
    const cached = cache.current.get(format);
    if (cached) {
      setBlob(cached);
      setFailed(false);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setFailed(false);
    void buildFiscalReceiptPreviewBlob(draft, firm, format)
      .then((b) => {
        cache.current.set(format, b);
        if (!cancelled) setBlob(b);
      })
      .catch((e) => {
        console.error(e);
        if (!cancelled) {
          setBlob(null);
          setFailed(true);
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, draft, firm, format]);

  useEffect(() => {
    if (!open) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  if (!open || !draft) return null;

  const pickFormat = (f: ReceiptPdfFormat) => {
    setFormat(f);
    try {
      window.localStorage.setItem(FORMAT_KEY, f);
    } catch {
      /* sin almacenamiento */
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-center justify-center p-3 sm:p-4 md:p-6">
      <button type="button" className="absolute inset-0 bg-slate-900/40 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="pos-preview-title"
        className="relative flex max-h-[min(92vh,760px)] w-full max-w-3xl flex-col overflow-hidden rounded-2xl bg-white shadow-2xl"
      >
        <div className="flex items-center justify-between gap-3 border-b border-slate-200 px-4 py-3 md:px-6">
          <div className="flex min-w-0 items-center gap-3">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-amber-100">
              <i className="fas fa-eye text-amber-600" />
            </div>
            <div className="min-w-0">
              <h2 id="pos-preview-title" className="truncate text-base font-bold text-slate-800">
                Vista previa · {kindLabel}
              </h2>
              <p className="truncate text-xs text-slate-500">Así se verá el comprobante al emitirlo. Todavía no se ha registrado nada.</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-slate-200 bg-white text-slate-600 hover:bg-slate-50"
            aria-label="Cerrar vista previa"
          >
            <i className="fas fa-times" />
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto bg-slate-50 p-3 md:p-4">
          <div className="overflow-hidden rounded-xl border border-slate-200 bg-slate-50">
            <div className="flex justify-center border-b border-slate-200 bg-slate-50 px-3 py-1.5">
              <div role="group" aria-label="Formato del comprobante" className="inline-flex rounded-lg border border-slate-200 bg-white p-0.5">
                {FORMATS.map((f) => (
                  <button
                    key={f.id}
                    type="button"
                    disabled={loading}
                    onClick={() => pickFormat(f.id)}
                    aria-label={`Vista ${f.label}`}
                    aria-pressed={format === f.id}
                    className={`inline-flex h-7 min-w-[4.25rem] items-center justify-center gap-1 rounded-md px-2.5 text-[11px] font-semibold uppercase tracking-wide transition-colors ${
                      format === f.id ? `${f.active} text-white shadow-sm` : 'text-slate-600 hover:bg-slate-100'
                    }`}
                  >
                    <i className={`${f.icon} text-[11px]`} />
                    {f.label}
                  </button>
                ))}
              </div>
            </div>
            <div className="max-h-[min(60vh,540px)] min-h-[280px] overflow-auto">
              {loading ? (
                <div className="flex min-h-[280px] items-center justify-center">
                  <i className="fas fa-spinner fa-spin text-2xl text-primary-600" />
                </div>
              ) : blob ? (
                <FiscalReceiptPdfCanvasPreview blob={blob} scale={format === 'ticket' ? 1.6 : 1.5} />
              ) : (
                <div className="flex min-h-[280px] flex-col items-center justify-center gap-2 p-6 text-center">
                  <i className="fas fa-file-pdf text-4xl text-slate-300" />
                  <p className="text-sm text-slate-600">{failed ? 'No se pudo generar la vista previa.' : 'Preparando la vista previa…'}</p>
                </div>
              )}
            </div>
          </div>
          <p className="mt-2 text-center text-[11px] text-red-600/80">
            Documento de vista previa con marca de agua: no es un comprobante emitido ni tiene validez.
          </p>
        </div>

        <div className="flex shrink-0 justify-end border-t border-slate-200 bg-slate-50/80 px-4 py-3 md:px-6">
          <button
            type="button"
            onClick={onClose}
            className="rounded-xl bg-slate-800 px-5 py-2.5 text-sm font-semibold text-white hover:bg-slate-900"
          >
            Cerrar
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

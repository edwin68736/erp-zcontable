import { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import { resolveBackendUrl } from '../../api/client';
import type { PosSaleDetail } from '../../services/posSales';
import FiscalReceiptPdfCanvasPreview from '../../pdf/FiscalReceiptPdfCanvasPreview';
import { pdfBlobToPngBlob } from '../../pdf/pdfToPng';
import {
  buildFiscalReceiptPdfBlob,
  docTypeLabel,
  downloadFiscalReceiptPdf,
  fiscalReceiptPdfFilename,
  printFiscalReceiptPdfBlob,
  type ReceiptPdfFormat,
} from '../../pdf/fiscalReceiptPdf';
import { formatAmount } from '../../utils/format';
import { notify } from '../../utils/notify';
import { useEInvoiceLive } from '../../hooks/useEInvoiceLive';

const FORMAT_KEY = 'zc.receipt.format';
const AUTOPRINT_KEY = 'zc.pos.autoprint';

const FORMATS: { id: ReceiptPdfFormat; label: string; icon: string; active: string }[] = [
  { id: 'ticket', label: 'Ticket', icon: 'fas fa-receipt', active: 'bg-amber-600' },
  { id: 'a4', label: 'A4', icon: 'fas fa-file-lines', active: 'bg-red-600' },
  { id: 'a5', label: 'A5', icon: 'fas fa-file', active: 'bg-sky-600' },
];

/** Botón de acción: icono + texto en color sólido, como el panel de acciones de Tukifac. */
const ACTION_BTN =
  'flex w-full min-w-0 min-h-[44px] items-center justify-center gap-2 rounded-xl px-2 py-2 text-white select-none transition hover:opacity-95 active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50';
const ACTION_LABEL = 'min-w-0 truncate text-xs font-semibold uppercase tracking-wider';

function readFormat(): ReceiptPdfFormat {
  try {
    const v = window.localStorage.getItem(FORMAT_KEY);
    if (v === 'a4' || v === 'a5' || v === 'ticket') return v;
  } catch {
    /* sin almacenamiento */
  }
  return 'ticket';
}

function readAutoPrint(): boolean {
  try {
    return window.localStorage.getItem(AUTOPRINT_KEY) === '1';
  } catch {
    return false;
  }
}

type Props = {
  open: boolean;
  receipt: PosSaleDetail | null;
  firm: {
    name?: string;
    ruc?: string;
    address?: string;
    phone?: string;
    email?: string;
    logo_url?: string;
    statement_bank_info?: string;
  };
  onClose: () => void;
  /** post_sale: POS; payment: tras pago con comprobante; history: listado comprobantes/POS. */
  variant?: 'post_sale' | 'payment' | 'history';
  /** Ruta del historial de ventas del área (botón «Ver historial»). */
  historyPath?: string;
};

const PosReceiptModal = ({
  open,
  receipt: receiptProp,
  firm,
  onClose,
  variant = 'history',
  historyPath = '/administracion/ventas/historial',
}: Props) => {
  // Boleta/factura electrónica: el estado (firmando → enviado → aceptado) se sigue solo y el PDF se habilita con el hash.
  const live = useEInvoiceLive(receiptProp, open);
  const receipt = live.receipt;
  // Se abre directo en el último formato usado (ticket la primera vez): el comprobante es lo primero que se ve.
  const [format, setFormat] = useState<ReceiptPdfFormat>(readFormat);
  const [previewBlob, setPreviewBlob] = useState<Blob | null>(null);
  const [loadingPreview, setLoadingPreview] = useState(false);
  const [previewFailed, setPreviewFailed] = useState(false);
  const [retryTick, setRetryTick] = useState(0);
  const [busy, setBusy] = useState('');
  const [downloadOpen, setDownloadOpen] = useState(false);
  const [autoPrint, setAutoPrint] = useState(readAutoPrint);
  const autoPrintedFor = useRef<number | null>(null);
  // Un PDF por formato y comprobante: al alternar Ticket/A4/A5 no se vuelve a armar.
  const cache = useRef(new Map<string, Blob>());

  const cacheKey = (f: ReceiptPdfFormat) => `${receipt?.id}|${receipt?.sunat_hash ?? ''}|${f}`;

  useEffect(() => {
    if (!open) {
      setFormat(readFormat());
      setLoadingPreview(false);
      setPreviewBlob(null);
      setPreviewFailed(false);
      setDownloadOpen(false);
      autoPrintedFor.current = null;
      cache.current.clear();
    }
  }, [open]);

  useEffect(() => {
    if (!open || !receipt) {
      setPreviewBlob(null);
      return;
    }
    const key = cacheKey(format);
    const cached = cache.current.get(key);
    if (cached) {
      setPreviewBlob(cached);
      setPreviewFailed(false);
      return;
    }
    let cancelled = false;
    setLoadingPreview(true);
    setPreviewFailed(false);
    void buildFiscalReceiptPdfBlob(receipt, firm, format)
      .then((blob) => {
        cache.current.set(key, blob);
        if (!cancelled) setPreviewBlob(blob);
      })
      .catch(() => {
        // Sin hash todavía (EInvoiceNotReadyError) o error de armado: la barra de estado lo explica.
        if (!cancelled) {
          setPreviewBlob(null);
          setPreviewFailed(true);
        }
      })
      .finally(() => {
        if (!cancelled) setLoadingPreview(false);
      });
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, receipt, format, firm, retryTick]);

  useEffect(() => {
    if (!open) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape' && !busy) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, busy, onClose]);

  // Tras una venta, si el usuario lo activó, el comprobante se manda a imprimir solo (una vez por venta).
  useEffect(() => {
    if (!open || variant !== 'post_sale' || !autoPrint || !receipt || !previewBlob) return;
    if (autoPrintedFor.current === receipt.id) return;
    autoPrintedFor.current = receipt.id;
    printFiscalReceiptPdfBlob(previewBlob);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, variant, autoPrint, receipt?.id, previewBlob]);

  const paid = useMemo(() => {
    if (!receipt) return 0;
    const rows = receipt.payments ?? [];
    return rows.length ? rows.reduce((a, p) => a + Number(p.amount || 0), 0) : Number(receipt.total);
  }, [receipt]);

  if (!open || !receipt) return null;

  const downloadName = fiscalReceiptPdfFilename(receipt);
  const docLabel = docTypeLabel(receipt.document_type_id ?? '');
  const customerEmail = (receipt.company?.email ?? '').trim();

  const pickFormat = (f: ReceiptPdfFormat) => {
    setFormat(f);
    try {
      window.localStorage.setItem(FORMAT_KEY, f);
    } catch {
      /* sin almacenamiento */
    }
  };

  const toggleAutoPrint = (on: boolean) => {
    setAutoPrint(on);
    try {
      window.localStorage.setItem(AUTOPRINT_KEY, on ? '1' : '0');
    } catch {
      /* sin almacenamiento */
    }
  };

  const blobFor = async (f: ReceiptPdfFormat): Promise<Blob | null> => {
    const cached = cache.current.get(cacheKey(f));
    if (cached) return cached;
    try {
      const blob = await buildFiscalReceiptPdfBlob(receipt, firm, f);
      cache.current.set(cacheKey(f), blob);
      return blob;
    } catch {
      return null;
    }
  };

  const run = async (name: string, fn: () => Promise<void>) => {
    try {
      setBusy(name);
      await fn();
    } finally {
      setBusy('');
    }
  };

  const saveFile = (file: File) => {
    const url = URL.createObjectURL(file);
    const a = document.createElement('a');
    a.href = url;
    a.download = file.name;
    a.click();
    URL.revokeObjectURL(url);
  };

  const message = `${docLabel} ${receipt.number} · ${firm.name ?? ''} · S/ ${formatAmount(Number(receipt.total))}`
    .replace(/\s·\s·/, ' ·')
    .trim();

  /** Comparte un archivo con las apps del dispositivo; si el navegador no puede, lo descarga y abre WhatsApp. */
  const shareToWhatsApp = async (file: File, what: string) => {
    const nav = navigator as Navigator & { canShare?: (d: ShareData) => boolean };
    if (nav.canShare?.({ files: [file] })) {
      try {
        await navigator.share({ files: [file], text: message });
        return;
      } catch (e) {
        if ((e as Error).name === 'AbortError') return;
      }
    }
    saveFile(file);
    window.open(`https://wa.me/?text=${encodeURIComponent(message)}`, '_blank', 'noopener');
    notify.warning(`${what} descargado`, 'Adjúntelo en la conversación de WhatsApp que se abrió.');
  };

  const printNow = async () => {
    const blob = await blobFor(format);
    if (!blob || !printFiscalReceiptPdfBlob(blob)) notify.error('No se pudo abrir la impresión');
  };

  const whatsappPdf = async () => {
    const blob = await blobFor('ticket');
    if (!blob) {
      notify.error('El comprobante aún no está listo para compartir');
      return;
    }
    await shareToWhatsApp(new File([blob], downloadName, { type: 'application/pdf' }), 'PDF');
  };

  const whatsappPng = async () => {
    const blob = await blobFor('ticket');
    if (!blob) {
      notify.error('El comprobante aún no está listo para compartir');
      return;
    }
    try {
      const png = await pdfBlobToPngBlob(blob, 2);
      await shareToWhatsApp(new File([png], downloadName.replace(/\.pdf$/i, '.png'), { type: 'image/png' }), 'Imagen');
    } catch {
      notify.error('No se pudo generar la imagen del ticket');
    }
  };

  const sendEmail = async () => {
    const blob = await blobFor('a4');
    if (!blob) {
      notify.error('El comprobante aún no está listo para enviar');
      return;
    }
    saveFile(new File([blob], downloadName, { type: 'application/pdf' }));
    const subject = `${docLabel} ${receipt.number}${firm.name ? ` · ${firm.name}` : ''}`;
    const body = `Estimado cliente,\n\nAdjuntamos su ${docLabel.toLowerCase()} ${receipt.number} por S/ ${formatAmount(Number(receipt.total))}.\n\nGracias por su preferencia.${firm.name ? `\n${firm.name}` : ''}`;
    window.location.href = `mailto:${encodeURIComponent(customerEmail)}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`;
    notify.warning('PDF descargado', 'Adjúntelo al correo que se abrió en su programa de correo.');
  };

  const heading =
    variant === 'post_sale'
      ? { title: 'Recibo de venta', subtitle: 'Comprobante generado correctamente', footer: 'Venta registrada' }
      : variant === 'payment'
        ? { title: 'Comprobante emitido', subtitle: `${docLabel} ${receipt.number}`, footer: 'Comprobante emitido' }
        : { title: `${docLabel} ${receipt.number}`, subtitle: receipt.customer_name ?? '', footer: 'Comprobante' };

  const payments = receipt.payments ?? [];
  const status = receipt.einvoice_status ?? '';

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-center justify-center p-3 sm:p-4 md:p-6">
      <button
        type="button"
        className="absolute inset-0 bg-slate-900/40 backdrop-blur-sm"
        onClick={() => !busy && onClose()}
        aria-label="Cerrar"
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="pos-receipt-title"
        className="relative flex max-h-[min(92vh,760px)] w-full max-w-5xl flex-col overflow-hidden rounded-2xl bg-white shadow-2xl"
      >
        <button
          type="button"
          onClick={onClose}
          disabled={!!busy}
          className="absolute right-3 top-3 z-20 inline-flex h-9 w-9 items-center justify-center rounded-full border border-slate-200 bg-white text-slate-600 shadow-md hover:bg-slate-50 sm:right-4 sm:top-4"
          aria-label="Cerrar modal"
        >
          <i className="fas fa-times" />
        </button>

        <div className="min-h-0 flex-1 overflow-y-auto p-3 md:p-6">
          <div className="mb-3 flex items-center gap-3 pr-10 md:mb-4">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-green-100 md:h-10 md:w-10">
              <i className="fas fa-receipt text-green-600 md:text-lg" />
            </div>
            <div className="min-w-0">
              <h2 id="pos-receipt-title" className="truncate text-base font-bold text-slate-800 md:text-lg">
                {heading.title}
              </h2>
              <p className="truncate text-xs text-slate-500 md:text-sm">{heading.subtitle}</p>
            </div>
          </div>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-5 lg:gap-6">
            {/* Panel izquierdo: resumen y acciones */}
            <div className="min-w-0 space-y-4 lg:col-span-2">
              <div className="rounded-xl border border-green-200/80 bg-green-50/60 p-3 md:p-4">
                <h3 className="mb-3 flex items-center gap-1.5 text-xs font-semibold text-slate-700">
                  <span className="text-green-600">●</span> Resumen de pago
                </h3>
                <div className="space-y-2 text-sm">
                  <div className="flex justify-between gap-3 py-1 text-slate-600">
                    <span>Cliente</span>
                    <span className="truncate text-right font-semibold text-slate-800" title={receipt.customer_name}>
                      {receipt.customer_name}
                    </span>
                  </div>
                  <div className="flex justify-between border-y border-slate-200/80 py-2">
                    <span className="font-semibold text-slate-800">Total</span>
                    <span className="text-lg font-bold text-green-700">S/ {formatAmount(Number(receipt.total))}</span>
                  </div>
                  <div className="flex justify-between py-1 text-slate-600">
                    <span>Pagado</span>
                    <span className="font-semibold text-slate-800">S/ {formatAmount(paid)}</span>
                  </div>
                  {payments.length > 0 ? (
                    <ul className="space-y-1 border-t border-slate-200/80 pt-2 text-xs text-slate-600">
                      {payments.map((p) => (
                        <li key={p.id} className="flex flex-wrap justify-between gap-x-2">
                          <span>
                            {p.method}
                            {p.operation_number ? <span className="text-slate-500"> · Op. {p.operation_number}</span> : null}
                          </span>
                          <span className="tabular-nums font-medium text-slate-700">S/ {formatAmount(Number(p.amount))}</span>
                          {p.proof_url ? (
                            <a
                              href={resolveBackendUrl(p.proof_url)}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="w-full text-primary-700"
                            >
                              Ver comprobante adjunto
                            </a>
                          ) : null}
                        </li>
                      ))}
                    </ul>
                  ) : receipt.payment_method ? (
                    <p className="border-t border-slate-200/80 pt-2 text-xs text-slate-600">Pago: {receipt.payment_method}</p>
                  ) : null}
                </div>
              </div>

              <div className="rounded-xl border border-slate-200 bg-slate-50/90 p-2 md:p-3">
                <h3 className="mb-2.5 hidden text-xs font-semibold text-slate-700 lg:block">Acciones</h3>
                <div className="grid min-w-0 grid-cols-2 gap-2">
                  <button
                    type="button"
                    disabled={!!busy || !live.pdfReady}
                    onClick={() => void run('print', printNow)}
                    title={`Imprimir ${downloadName}`}
                    className={`${ACTION_BTN} col-span-2 bg-slate-700 hover:bg-slate-800`}
                  >
                    <i className="fas fa-print" />
                    <span className={ACTION_LABEL}>Imprimir</span>
                  </button>
                  <button
                    type="button"
                    disabled={!!busy || !live.pdfReady}
                    onClick={() => void run('wa-pdf', whatsappPdf)}
                    title="Enviar el PDF por WhatsApp"
                    className={`${ACTION_BTN} bg-[#25D366]`}
                  >
                    <i className={busy === 'wa-pdf' ? 'fas fa-spinner fa-spin' : 'fab fa-whatsapp text-base'} />
                    <span className={ACTION_LABEL}>WhatsApp PDF</span>
                  </button>
                  <button
                    type="button"
                    disabled={!!busy || !live.pdfReady}
                    onClick={() => void run('wa-png', whatsappPng)}
                    title="Enviar el ticket como imagen por WhatsApp"
                    className={`${ACTION_BTN} bg-[#128C7E] hover:bg-[#0f7a6e]`}
                  >
                    <i className={busy === 'wa-png' ? 'fas fa-spinner fa-spin' : 'fas fa-image'} />
                    <span className={ACTION_LABEL}>WhatsApp PNG</span>
                  </button>
                  <button
                    type="button"
                    disabled={!!busy || !live.pdfReady}
                    onClick={() => void run('mail', sendEmail)}
                    title="Descarga el PDF y abre su programa de correo con el mensaje listo"
                    className={`${ACTION_BTN} bg-orange-500 hover:bg-orange-600`}
                  >
                    <i className="fas fa-envelope" />
                    <span className={ACTION_LABEL}>Correo</span>
                  </button>
                  <button
                    type="button"
                    disabled={!!busy || !live.pdfReady}
                    onClick={() => setDownloadOpen((v) => !v)}
                    aria-expanded={downloadOpen}
                    className={`${ACTION_BTN} bg-sky-600 hover:bg-sky-700`}
                  >
                    <i className="fas fa-download" />
                    <span className={ACTION_LABEL}>Descargar</span>
                  </button>
                  {downloadOpen ? (
                    <div className="col-span-2 grid grid-cols-3 gap-2">
                      {FORMATS.map((f) => (
                        <button
                          key={f.id}
                          type="button"
                          disabled={!!busy}
                          onClick={() => {
                            setDownloadOpen(false);
                            void run('download', async () => {
                              await downloadFiscalReceiptPdf(receipt, firm, undefined, f.id);
                            });
                          }}
                          className="rounded-lg border border-sky-200 bg-white px-2 py-2 text-xs font-semibold text-sky-800 hover:bg-sky-50 disabled:opacity-50"
                        >
                          PDF {f.label}
                        </button>
                      ))}
                    </div>
                  ) : null}
                </div>
                {variant === 'post_sale' ? (
                  <label className="mt-3 flex cursor-pointer items-center gap-2 text-xs text-slate-600">
                    <input
                      type="checkbox"
                      checked={autoPrint}
                      onChange={(e) => toggleAutoPrint(e.target.checked)}
                      className="h-4 w-4 rounded border-slate-300 text-primary-600"
                    />
                    Imprimir al terminar cada venta
                  </label>
                ) : null}
              </div>
            </div>

            {/* Panel derecho: el comprobante en PDF */}
            <div className="lg:col-span-3">
              <div className="overflow-hidden rounded-xl border border-slate-200 bg-slate-50">
                <div className="flex justify-center border-b border-slate-200 bg-slate-50 px-3 py-1.5">
                  <div role="group" aria-label="Formato del comprobante" className="inline-flex rounded-lg border border-slate-200 bg-white p-0.5">
                    {FORMATS.map((f) => (
                      <button
                        key={f.id}
                        type="button"
                        disabled={loadingPreview}
                        onClick={() => pickFormat(f.id)}
                        title={`Vista ${f.label}`}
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
                <div className="max-h-[min(62vh,560px)] min-h-[280px] overflow-auto md:min-h-[360px]">
                  {loadingPreview ? (
                    <div className="flex min-h-[280px] items-center justify-center md:min-h-[360px]">
                      <i className="fas fa-spinner fa-spin text-2xl text-primary-600" />
                    </div>
                  ) : previewBlob ? (
                    <FiscalReceiptPdfCanvasPreview blob={previewBlob} scale={format === 'ticket' ? 1.6 : 1.5} />
                  ) : (
                    <div className="flex min-h-[280px] flex-col items-center justify-center gap-3 p-6 text-center md:min-h-[360px]">
                      <i className="fas fa-file-pdf text-4xl text-slate-300" />
                      <p className="text-sm text-slate-600">
                        {live.pdfReady && previewFailed
                          ? 'No se pudo generar el comprobante.'
                          : status === 'rejected' || status === 'error'
                            ? 'El comprobante no pudo firmarse todavía. Revise el detalle de la venta en el historial.'
                            : 'Firmando el comprobante… aparecerá aquí en unos segundos.'}
                      </p>
                      {previewFailed && live.pdfReady ? (
                        <button
                          type="button"
                          onClick={() => setRetryTick((n) => n + 1)}
                          className="inline-flex items-center gap-2 rounded-xl bg-primary-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-primary-700"
                        >
                          <i className="fas fa-rotate" />
                          Reintentar
                        </button>
                      ) : null}
                    </div>
                  )}
                </div>
              </div>
            </div>
          </div>
        </div>

        <div className="flex shrink-0 items-center justify-between gap-3 border-t border-slate-200 bg-slate-50/80 px-4 py-3 md:px-6">
          <p className="hidden truncate text-xs text-green-700 sm:block">
            <span className="font-medium">✓</span> {heading.footer} · {receipt.number}
          </p>
          <div className="ml-auto flex items-center gap-2">
            {variant === 'post_sale' ? (
              <>
                <Link
                  to={historyPath}
                  onClick={onClose}
                  className="rounded-xl border border-slate-300 bg-white px-4 py-2.5 text-sm font-semibold text-slate-700 hover:bg-slate-100"
                >
                  Ver historial
                </Link>
                <button
                  type="button"
                  disabled={!!busy}
                  onClick={onClose}
                  className="rounded-xl bg-primary-600 px-5 py-2.5 text-sm font-semibold text-white hover:bg-primary-700 disabled:opacity-50"
                >
                  Nueva venta
                </button>
              </>
            ) : (
              <button
                type="button"
                disabled={!!busy}
                onClick={onClose}
                className="rounded-xl bg-primary-600 px-6 py-2.5 text-sm font-semibold text-white hover:bg-primary-700 disabled:opacity-50"
              >
                {variant === 'payment' ? 'Ir al listado de pagos' : 'Cerrar'}
              </button>
            )}
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default PosReceiptModal;

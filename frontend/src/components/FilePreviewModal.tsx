import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { usePdfObjectUrl } from '../hooks/usePdfObjectUrl';
import ZoomableImage from './ZoomableImage';

function isPdfUrl(url: string): boolean {
  return url.toLowerCase().split('?')[0].endsWith('.pdf');
}

type Props = {
  open: boolean;
  url: string | null;
  title?: string;
  onClose: () => void;
  onDownload?: () => void;
};

/** Vista previa de PDF o imagen en modal (misma pantalla). Las imágenes usan casi toda la pantalla y tienen zoom. */
export default function FilePreviewModal({ open, url, title = 'Archivo', onClose, onDownload }: Props) {
  const isPdf = !!url && isPdfUrl(url);
  const { blobUrl: pdfBlobUrl, error: pdfError } = usePdfObjectUrl(url, open && isPdf);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  // Con una imagen a pantalla casi completa los botones flotantes se esconden (taparían el visor; ver index.css).
  useEffect(() => {
    if (!open || !url || isPdf) return;
    document.body.dataset.fullPreview = 'true';
    return () => {
      delete document.body.dataset.fullPreview;
    };
  }, [open, url, isPdf]);

  if (!open || !url) return null;

  return createPortal(
    <div className={`fixed inset-0 z-dialog flex items-center justify-center ${isPdf ? 'p-4' : 'p-2 sm:p-3'}`}>
      <button
        type="button"
        aria-label="Cerrar vista previa"
        onClick={onClose}
        className="absolute inset-0 bg-slate-900/50 backdrop-blur-[1px]"
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={`relative flex w-full flex-col rounded-xl bg-white shadow-xl border border-slate-200 overflow-hidden ${
          isPdf ? 'max-w-4xl max-h-[min(92vh,900px)]' : 'h-[96vh] max-w-[97vw]'
        }`}
      >
        <div className="flex shrink-0 items-center justify-between gap-3 px-4 py-3 border-b border-slate-200">
          <div className="min-w-0 text-sm font-semibold text-slate-800 truncate">{title}</div>
          <div className="flex shrink-0 items-center gap-1">
            {onDownload ? (
              <button
                type="button"
                onClick={onDownload}
                className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
              >
                <i className="fas fa-download" aria-hidden />
                Descargar
              </button>
            ) : null}
            <button
              type="button"
              onClick={onClose}
              className="inline-flex items-center justify-center w-9 h-9 rounded-full hover:bg-slate-100 text-slate-600"
              aria-label="Cerrar"
            >
              <i className="fas fa-times" aria-hidden />
            </button>
          </div>
        </div>
        <div className={`min-h-0 flex-1 p-3 bg-slate-50 ${isPdf ? 'overflow-auto' : 'flex flex-col'}`}>
          {isPdf ? (
            pdfError ? (
              <p className="py-10 text-center text-sm text-red-600">
                No se pudo cargar la vista previa. Prueba descargándolo.
              </p>
            ) : pdfBlobUrl ? (
              <iframe
                title={title}
                src={pdfBlobUrl}
                className="w-full h-[min(70vh,720px)] rounded-lg bg-white border border-slate-200"
              />
            ) : (
              <p className="py-10 text-center text-sm text-slate-500">
                <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
                Cargando vista previa…
              </p>
            )
          ) : (
            // key: al cambiar de archivo el zoom vuelve a «ajustar».
            <ZoomableImage key={url} src={url} alt={title} />
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
}

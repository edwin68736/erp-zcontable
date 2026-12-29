import { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { saveAs } from 'file-saver';
import BirthdayCardPreview from '../../components/birthday/BirthdayCardPreview';
import Button from '../../components/ui/Button';
import type { AdminBirthdayRow } from '../../services/adminArea';
import type { BirthdayCardData } from '../../services/birthdayCard';
import {
  BIRTHDAY_CARD_LIMITS,
  birthdayCardFileName,
  birthdayCardShareText,
  canvasToPngBlob,
  defaultBirthdayCardTemplate,
  fillCardText,
} from '../../utils/birthdayCard';
import { notify } from '../../utils/notify';

interface BirthdayCardDialogProps {
  row: AdminBirthdayRow;
  card: BirthdayCardData;
  onClose: () => void;
}

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

/**
 * Genera la tarjeta de un gerente con el diseño global del estudio. Aquí solo se ajusta lo propio de esta tarjeta
 * (nombre, mensaje y firma); lo que se cambie NO modifica el diseño de Ajustes.
 */
const BirthdayCardDialog = ({ row, card, onClose }: BirthdayCardDialogProps) => {
  const template = useMemo(() => card.template ?? defaultBirthdayCardTemplate(card.firm_name || undefined), [card]);
  const original = useMemo(
    () => ({
      name: row.manager_name.trim(),
      message: fillCardText(template.message, { gerente: row.manager_name, empresa: row.business_name }),
      signature: template.signature,
    }),
    [template, row],
  );
  const [name, setName] = useState(original.name);
  const [message, setMessage] = useState(original.message);
  const [signature, setSignature] = useState(original.signature);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const content = useMemo(() => ({ title: template.title, name, message, signature }), [template.title, name, message, signature]);
  const changed = name !== original.name || message !== original.message || signature !== original.signature;

  const toBlob = async (): Promise<Blob | null> => {
    const canvas = canvasRef.current;
    if (!canvas) return null;
    const blob = await canvasToPngBlob(canvas);
    if (!blob) void notify.error('No se pudo generar la imagen', 'Intente de nuevo en unos segundos.');
    return blob;
  };

  const download = async () => {
    setBusy(true);
    try {
      const blob = await toBlob();
      if (blob) {
        saveAs(blob, birthdayCardFileName(row.business_name));
        void notify.success('Tarjeta descargada');
      }
    } finally {
      setBusy(false);
    }
  };

  const copyImage = async () => {
    setBusy(true);
    try {
      const blob = await toBlob();
      if (!blob) return;
      if (typeof ClipboardItem === 'undefined' || !navigator.clipboard?.write) {
        void notify.warning('Su navegador no permite copiar imágenes', 'Use «Descargar PNG» y adjunte el archivo.');
        return;
      }
      await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]);
      void notify.success('Imagen copiada', 'Péguela en WhatsApp con Ctrl+V.');
    } catch {
      void notify.warning('No se pudo copiar la imagen', 'Use «Descargar PNG» y adjunte el archivo.');
    } finally {
      setBusy(false);
    }
  };

  const copyText = async () => {
    try {
      await navigator.clipboard.writeText(birthdayCardShareText(content));
      void notify.success('Mensaje copiado');
    } catch {
      void notify.warning('No se pudo copiar el mensaje', 'Seleccione el texto del mensaje y cópielo a mano.');
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Generar tarjeta de cumpleaños" className="relative flex max-h-[95dvh] w-full max-w-4xl flex-col overflow-hidden rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="flex items-start justify-between gap-3 border-b border-slate-100 px-5 py-4">
          <div className="min-w-0">
            <h2 className="text-lg font-semibold text-slate-900">Tarjeta de cumpleaños</h2>
            <p className="truncate text-sm text-slate-600">{row.business_name}</p>
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-slate-400 hover:text-slate-600" aria-label="Cerrar">
            <i className="fas fa-xmark" aria-hidden />
          </button>
        </div>

        <div className="grid min-h-0 flex-1 grid-cols-1 gap-5 overflow-y-auto p-5 md:grid-cols-2">
          <div className="space-y-3">
            <div>
              <label htmlFor="bcd-name" className="mb-1 block text-xs font-medium text-slate-600">Nombre del gerente</label>
              <input id="bcd-name" className={FIELD} value={name} maxLength={80} onChange={(e) => setName(e.target.value)} placeholder="Ej. Sr. Juan Pérez" />
            </div>
            <div>
              <label htmlFor="bcd-msg" className="mb-1 block text-xs font-medium text-slate-600">Mensaje</label>
              <textarea id="bcd-msg" rows={5} className={FIELD} value={message} maxLength={BIRTHDAY_CARD_LIMITS.message} onChange={(e) => setMessage(e.target.value)} />
            </div>
            <div>
              <label htmlFor="bcd-sig" className="mb-1 block text-xs font-medium text-slate-600">Firma</label>
              <input id="bcd-sig" className={FIELD} value={signature} maxLength={BIRTHDAY_CARD_LIMITS.signature} onChange={(e) => setSignature(e.target.value)} />
            </div>
            <div className="flex items-center justify-between gap-2 text-xs text-slate-500">
              <span>El diseño (fondo, colores y letra) se cambia en Ajustes → Tarjeta de cumpleaños.</span>
              {changed ? (
                <button
                  type="button"
                  className="shrink-0 font-medium text-primary-700 hover:text-primary-800"
                  onClick={() => {
                    setName(original.name);
                    setMessage(original.message);
                    setSignature(original.signature);
                  }}
                >
                  Restaurar texto
                </button>
              ) : null}
            </div>
          </div>
          <div>
            <BirthdayCardPreview template={template} content={content} logoUrl={card.logo_url} backgroundUrl={card.background_url} canvasRef={canvasRef} />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
          <Button variant="secondary" onClick={() => void copyText()} disabled={busy}>
            <i className="fas fa-copy mr-1.5" aria-hidden />
            Copiar mensaje
          </Button>
          <Button variant="secondary" onClick={() => void copyImage()} disabled={busy}>
            <i className="fas fa-image mr-1.5" aria-hidden />
            Copiar imagen
          </Button>
          <Button onClick={() => void download()} disabled={busy}>
            <i className="fas fa-download mr-1.5" aria-hidden />
            Descargar PNG
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default BirthdayCardDialog;

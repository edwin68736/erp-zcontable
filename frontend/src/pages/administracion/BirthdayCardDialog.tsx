import { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { saveAs } from 'file-saver';
import CardCanvas from '../../components/birthday/CardCanvas';
import Button from '../../components/ui/Button';
import type { AdminBirthdayRow } from '../../services/adminArea';
import { designFromCard, type BirthdayCardData } from '../../services/birthdayCard';
import { birthdayCardFileName, canvasToPngBlob } from '../../utils/birthdayCard';
import { cardShareText, editableTexts, resolveElementText } from '../../utils/cardDesign';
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
  const design = useMemo(() => designFromCard(card), [card]);
  const vars = useMemo(() => ({ gerente: row.manager_name, empresa: row.business_name }), [row]);
  const fields = useMemo(() => editableTexts(design), [design]);
  // Texto inicial de cada campo editable: el del diseño con el nombre y la empresa de esta tarjeta.
  const original = useMemo(() => Object.fromEntries(fields.map((e) => [e.id, resolveElementText(e, vars)])), [fields, vars]);
  const [values, setValues] = useState<Record<string, string>>(original);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const changed = fields.some((e) => values[e.id] !== original[e.id]);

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
      await navigator.clipboard.writeText(cardShareText(design, vars, values));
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
            {fields.length === 0 ? <p className="text-sm text-slate-600">Este diseño no tiene textos editables: se genera tal cual. Márquelos en Ajustes → Tarjeta de cumpleaños.</p> : null}
            {fields.map((e, i) => {
              const multiline = e.h > (e.size ?? 40) * 3 || (original[e.id] ?? '').length > 60;
              const label = e.label?.trim() || `Texto ${i + 1}`;
              return (
                <div key={e.id}>
                  <label htmlFor={`bcd-${e.id}`} className="mb-1 block text-xs font-medium text-slate-600">{label}</label>
                  {multiline ? (
                    <textarea id={`bcd-${e.id}`} rows={5} className={FIELD} value={values[e.id] ?? ''} maxLength={600} onChange={(ev) => setValues((v) => ({ ...v, [e.id]: ev.target.value }))} />
                  ) : (
                    <input id={`bcd-${e.id}`} className={FIELD} value={values[e.id] ?? ''} maxLength={120} onChange={(ev) => setValues((v) => ({ ...v, [e.id]: ev.target.value }))} />
                  )}
                </div>
              );
            })}
            <div className="flex items-center justify-between gap-2 text-xs text-slate-500">
              <span>El diseño (fondo, colores, letra y posiciones) se cambia en Ajustes → Tarjeta de cumpleaños.</span>
              {changed ? (
                <button type="button" className="shrink-0 font-medium text-primary-700 hover:text-primary-800" onClick={() => setValues(original)}>
                  Restaurar texto
                </button>
              ) : null}
            </div>
          </div>
          <div>
            <CardCanvas design={design} vars={vars} overrides={values} logoUrl={card.logo_url} canvasRef={canvasRef} />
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

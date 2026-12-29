import { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import Button from '../ui/Button';

interface PosLineNoteDialogProps {
  /** Descripción del producto al que pertenece la nota. */
  description: string;
  /** Nota actual de la línea (vacía si no tiene). */
  initialNote: string;
  maxLength: number;
  onSave: (note: string) => void;
  onClose: () => void;
}

/** Nota opcional de una línea del comprobante; se imprime bajo la descripción del producto. */
const PosLineNoteDialog = ({ description, initialNote, maxLength, onSave, onClose }: PosLineNoteDialogProps) => {
  const [draft, setDraft] = useState(initialNote);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const save = () => onSave(draft);

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Nota de la línea" className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Nota de la línea</h2>
          <p className="mt-1 truncate text-sm text-slate-600">{description}</p>
        </div>
        <div className="px-5 py-4">
          <label htmlFor="pos-line-note" className="mb-1 block text-sm font-medium text-slate-700">
            Nota <span className="font-normal text-slate-400">(opcional; se imprime bajo la descripción)</span>
          </label>
          <textarea
            id="pos-line-note"
            autoFocus
            rows={4}
            maxLength={maxLength}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                save();
              }
            }}
            placeholder="Ej. Entrega en oficina, período enero–marzo…"
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30"
          />
          <p className="mt-1 text-right text-[11px] text-slate-400">
            {draft.length}/{maxLength}
          </p>
        </div>
        <div className="flex items-center justify-between gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
          {initialNote ? (
            <button type="button" onClick={() => onSave('')} className="text-sm font-medium text-red-600 hover:text-red-700">
              Quitar nota
            </button>
          ) : (
            <span />
          )}
          <div className="flex gap-2">
            <Button variant="secondary" onClick={onClose}>
              Cancelar
            </Button>
            <Button onClick={save}>Guardar nota</Button>
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default PosLineNoteDialog;

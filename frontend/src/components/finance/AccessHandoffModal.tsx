import { useEffect, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { notify } from '../../utils/notify';

type Field = { label: string; value: string; /** Se muestra oculto (••••) hasta pulsar el ojo; el botón copia siempre el valor real. */ secret?: boolean };

type Props = {
  title: string;
  companyName: string;
  /** Sitio que se abre en una pestaña nueva. */
  url: string;
  openLabel: string;
  fields: Field[];
  /** Nota opcional al pie (p. ej. cómo evitar copiar a mano). */
  hint?: ReactNode;
  onClose: () => void;
};

/**
 * Acceso a un sitio que no admite ingreso automático (AFP Net, facturador): abre el sitio en otra pestaña y deja a mano el usuario
 * y la clave guardados de la empresa para copiarlos con un clic.
 */
export default function AccessHandoffModal({ title, companyName, url, openLabel, fields, hint, onClose }: Props) {
  const [shown, setShown] = useState<Record<string, boolean>>({});

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const copy = async (f: Field) => {
    try {
      await navigator.clipboard.writeText(f.value);
      notify.success('Copiado al portapapeles', f.label);
    } catch {
      notify.error('No se pudo copiar');
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-center justify-center bg-slate-900/50 p-4" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div role="dialog" aria-modal="true" aria-labelledby="access-handoff-title" className="notify-pop w-full max-w-md rounded-xl bg-white p-5 shadow-2xl">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <h3 id="access-handoff-title" className="m-0 text-base font-bold text-slate-900">
              {title}
            </h3>
            <p className="m-0 mt-0.5 truncate text-sm text-slate-600" title={companyName}>
              {companyName}
            </p>
          </div>
          <button type="button" onClick={onClose} aria-label="Cerrar" className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-slate-400 hover:bg-slate-100 hover:text-slate-600">
            <i className="fas fa-times" aria-hidden />
          </button>
        </div>

        <a
          href={url}
          target="_blank"
          rel="noopener noreferrer"
          className="mt-4 inline-flex w-full items-center justify-center gap-2 rounded-lg bg-slate-900 px-4 py-2.5 text-sm font-semibold text-white hover:bg-slate-800"
        >
          <i className="fas fa-up-right-from-square text-xs" aria-hidden />
          {openLabel}
        </a>
        <p className="m-0 mt-1 truncate text-center text-2xs text-slate-400" title={url}>
          {url}
        </p>

        <div className="mt-4 space-y-2.5">
          {fields.map((f) => {
            const has = f.value.trim() !== '';
            const visible = !f.secret || shown[f.label];
            return (
              <div key={f.label}>
                <span className="text-2xs font-semibold uppercase tracking-wide text-slate-500">{f.label}</span>
                <div className="mt-1 flex items-center gap-1.5">
                  <div className={`min-w-0 flex-1 truncate rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm ${has ? 'text-slate-800' : 'text-slate-400'}`}>
                    {has ? (visible ? f.value : '••••••••') : 'No cargado'}
                  </div>
                  {f.secret && has ? (
                    <button
                      type="button"
                      onClick={() => setShown((s) => ({ ...s, [f.label]: !s[f.label] }))}
                      aria-label={shown[f.label] ? `Ocultar ${f.label.toLowerCase()}` : `Mostrar ${f.label.toLowerCase()}`}
                      className="inline-flex h-9 w-9 items-center justify-center rounded-lg border border-slate-200 text-slate-500 hover:bg-slate-50"
                    >
                      <i className={`fas ${shown[f.label] ? 'fa-eye-slash' : 'fa-eye'}`} aria-hidden />
                    </button>
                  ) : null}
                  <button
                    type="button"
                    disabled={!has}
                    onClick={() => void copy(f)}
                    aria-label={`Copiar ${f.label.toLowerCase()}`}
                    title={has ? `Copiar ${f.label.toLowerCase()}` : 'Falta este dato: complételo con "Editar"'}
                    className="inline-flex h-9 w-9 items-center justify-center rounded-lg border border-slate-200 text-slate-600 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-40"
                  >
                    <i className="fas fa-copy" aria-hidden />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
        {hint ? <p className="m-0 mt-4 rounded-lg bg-slate-50 px-3 py-2 text-xs text-slate-600">{hint}</p> : null}
      </div>
    </div>,
    document.body,
  );
}

import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import type { BuzonCutStatus, BuzonWeekDay, BuzonWeekItem } from '../../services/sunatInboxNotifications';
import { formatDateTime } from '../../utils/format';
import { BUZON_CUT } from './buzonCut';

/** Estado de SUNAT de la empresa: el de hoy en la semana en curso, o el resumen de la semana si ya pasó. */
export function BuzonEstado({ status, caption }: { status: BuzonCutStatus; caption: string }) {
  if (status === 'no_aplica') return <span className="text-slate-300">—</span>;
  const cut = BUZON_CUT[status];
  return (
    <span className="inline-flex flex-col items-start gap-0.5" title={cut.help}>
      <span className={`whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-semibold ${cut.cls}`}>{cut.label}</span>
      <span className="text-2xs text-slate-400">{caption}</span>
    </span>
  );
}

/** Pendientes de leer (rojo) y leídas (verde) de un día; al pulsar se ven los asuntos. */
export function BuzonDayCell({ day, onOpen }: { day: BuzonWeekDay; onOpen: () => void }) {
  if (day.leidas + day.no_leidas === 0) return <span className="text-slate-300">·</span>;
  return (
    <button
      type="button"
      onClick={onOpen}
      title={`${day.no_leidas} sin leer en su día · ${day.leidas} leídas en su día`}
      className="inline-flex flex-col items-center gap-0.5 rounded-md p-0.5 hover:bg-slate-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-400"
    >
      {day.no_leidas > 0 ? (
      <span className="whitespace-nowrap rounded-full bg-red-600 px-2 py-0.5 text-2xs font-semibold text-white tabular-nums">{day.no_leidas} pend.</span>
      ) : null}
      {day.leidas > 0 ? (
        <span className="whitespace-nowrap rounded-full bg-emerald-100 px-2 py-0.5 text-2xs font-semibold text-emerald-800 tabular-nums">{day.leidas} leíd.</span>
      ) : null}
    </button>
  );
}

/** Lo que se sabe de la lectura: dentro de su día, después (no cuenta) o todavía sin leer. */
function leidaTexto(item: BuzonWeekItem): string {
  if (item.leido_en_dia) return 'Leída en su día';
  if (!item.leido) return 'Sin leer';
  return item.leido_at ? `Sin leer en su día · se leyó el ${formatDateTime(item.leido_at)}` : 'Sin leer en su día · se leyó después';
}

export type BuzonModalData = { companyId: number; company: string; title: string; day: BuzonWeekDay };

export function BuzonNotificationsModal({ modal, onClose }: { modal: BuzonModalData; onClose: () => void }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);
  // En el body: dentro de la página, «fixed» queda relativo al contenedor y el diálogo sale descentrado.
  return createPortal(
    <div className="fixed inset-0 z-[60] flex items-center justify-center p-4">
      <button type="button" aria-label="Cerrar" onClick={onClose} className="absolute inset-0 bg-slate-900/50" />
      <div role="dialog" aria-modal="true" aria-label={modal.title} className="relative flex max-h-[80vh] w-full max-w-xl flex-col rounded-xl bg-white shadow-xl">
        <div className="flex items-start justify-between gap-3 border-b border-slate-100 p-4">
          <div className="min-w-0">
            <p className="truncate text-sm font-bold text-slate-800">{modal.company}</p>
            <p className="text-xs text-slate-500">{modal.title}</p>
          </div>
          <button type="button" onClick={onClose} aria-label="Cerrar" className="px-2 text-slate-400 hover:text-slate-700">
            <i className="fas fa-times" aria-hidden />
          </button>
        </div>
        <ul className="divide-y divide-slate-100 overflow-auto">
          {(modal.day.items ?? []).map((item, i) => (
            <li key={i} className="flex items-start gap-3 px-4 py-3">
              <span className={`mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full ${item.leido_en_dia ? 'bg-emerald-500' : 'bg-red-600'}`} aria-hidden />
              <div className="min-w-0">
                <p className={`text-sm ${item.leido_en_dia ? 'text-slate-600' : 'font-semibold text-slate-800'}`}>{item.asunto || '(sin asunto)'}</p>
                <p className="text-xs text-slate-400">
                  {leidaTexto(item)}
                  {item.fecha ? ` · ${formatDateTime(item.fecha)}` : ''}
                  {item.etiqueta ? ` · ${item.etiqueta}` : ''}
                  {item.urgente ? ' · Urgente' : ''}
                </p>
              </div>
            </li>
          ))}
        </ul>
        <div className="border-t border-slate-100 px-4 py-2 text-right">
          <Link to={`/tools/notificaciones-sunat/${modal.companyId}?tipo=2`} className="text-sm font-medium text-primary-700 hover:underline">
            Ver todo el buzón de la empresa →
          </Link>
        </div>
      </div>
    </div>,
    document.body,
  );
}

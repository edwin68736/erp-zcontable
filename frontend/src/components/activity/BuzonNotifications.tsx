import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import type { BuzonCutStatus, BuzonWeekDay } from '../../services/sunatInboxNotifications';
import { formatDateTime } from '../../utils/format';

const CUT: Record<Exclude<BuzonCutStatus, 'no_aplica'>, { label: string; cls: string; help: string }> = {
  cumplido: { label: 'Cumplido', cls: 'bg-emerald-100 text-emerald-800', help: 'Todo leído antes del plazo.' },
  fuera_de_hora: { label: 'Fuera de hora', cls: 'bg-amber-100 text-amber-800', help: 'Todo leído, pero se detectó después del plazo.' },
  vencido: { label: 'Vencido', cls: 'bg-red-100 text-red-800', help: 'Pasó el plazo y quedan notificaciones sin leer.' },
  pendiente: { label: 'Pendiente', cls: 'bg-orange-50 text-orange-800 ring-1 ring-orange-300', help: 'Hay sin leer y todavía hay plazo.' },
  sin_novedades: { label: 'Sin novedades', cls: 'bg-slate-100 text-slate-500', help: 'No hubo nada que atender: no cuenta.' },
  programado: { label: 'Por venir', cls: 'text-slate-500 ring-1 ring-slate-200', help: 'El corte todavía no llega.' },
  sin_verificar: { label: 'Sin verificar', cls: 'bg-violet-100 text-violet-800', help: 'No hubo sincronización posterior al corte: actualice lo leído.' },
  sin_sync: { label: 'Sin sincronizar', cls: 'bg-slate-200 text-slate-600', help: 'No se puede sincronizar: sigue con captura.' },
};

/** Lo que dicen las notificaciones sincronizadas sobre una carga, dentro de la tarjeta SUNAT. */
export function BuzonCutNote({ status }: { status: BuzonCutStatus }) {
  if (status === 'no_aplica') return null;
  const cut = CUT[status];
  return (
    <p className="m-0 flex items-center gap-1.5 text-2xs text-slate-500" title={cut.help}>
      Según el buzón:
      <span className={`rounded-full px-2 py-0.5 font-semibold ${cut.cls}`}>{cut.label}</span>
    </p>
  );
}

/** Sin leer (rojo) y leídas (verde) de un día; al pulsar se ven los asuntos. */
export function BuzonDayCell({ day, onOpen }: { day: BuzonWeekDay; onOpen: () => void }) {
  if (day.leidas + day.no_leidas === 0) return <span className="text-slate-300">·</span>;
  return (
    <button
      type="button"
      onClick={onOpen}
      title={`${day.no_leidas} sin leer · ${day.leidas} leídas`}
      className="inline-flex flex-col items-center gap-0.5 rounded-md p-0.5 hover:bg-slate-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-400"
    >
      {day.no_leidas > 0 ? (
        <span className="min-w-[1.6rem] rounded-full bg-red-600 px-1.5 py-0.5 text-xs font-semibold text-white tabular-nums">{day.no_leidas}</span>
      ) : null}
      {day.leidas > 0 ? (
        <span className="min-w-[1.6rem] rounded-full bg-emerald-100 px-1.5 py-0.5 text-xs font-semibold text-emerald-800 tabular-nums">{day.leidas}</span>
      ) : null}
    </button>
  );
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
              <span className={`mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full ${item.leido ? 'bg-emerald-500' : 'bg-red-600'}`} aria-hidden />
              <div className="min-w-0">
                <p className={`text-sm ${item.leido ? 'text-slate-600' : 'font-semibold text-slate-800'}`}>{item.asunto || '(sin asunto)'}</p>
                <p className="text-xs text-slate-400">
                  {item.leido ? 'Leída' : 'Sin leer'}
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

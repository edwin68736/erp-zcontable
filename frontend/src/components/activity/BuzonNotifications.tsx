import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import type { BuzonWeekDay, BuzonWeekItem, BuzonWeekRow, BuzonCutStatus } from '../../services/sunatInboxNotifications';
import { formatDateTime } from '../../utils/format';
import { BUZON_CUT } from './buzonCut';

const DAY_NAMES = ['Lun', 'Mar', 'Mié', 'Jue', 'Vie', 'Sáb'];
const shortDay = (value: string) => `${value.slice(8, 10)}/${value.slice(5, 7)}`;

/**
 * Estado de las notificaciones de SUNAT de la empresa: el de hoy en la semana en curso, o el resumen de la semana si ya pasó.
 * Con `day` muestra además cuántas siguen sin leer y cuántas se leyeron dentro de su día.
 */
export function BuzonEstado({ status, caption, day }: { status: BuzonCutStatus; caption: string; day?: BuzonWeekDay }) {
  if (status === 'no_aplica') return <span className="text-slate-300">—</span>;
  const cut = BUZON_CUT[status];
  return (
    <span className="inline-flex flex-col items-start gap-0.5" title={cut.help}>
      <span className={`whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-semibold ${cut.cls}`}>{cut.label}</span>
      {day && day.leidas + day.no_leidas > 0 ? (
        <span className="whitespace-nowrap text-2xs tabular-nums text-slate-600">
          {day.no_leidas > 0 ? <strong className="text-red-700">{day.no_leidas} sin leer</strong> : null}
          {day.no_leidas > 0 && day.leidas > 0 ? ' · ' : null}
          {day.leidas > 0 ? `${day.leidas} ${day.leidas === 1 ? 'leída' : 'leídas'}` : null}
        </span>
      ) : null}
      <span className="text-2xs text-slate-400">{caption}</span>
    </span>
  );
}

/** Lo que se sabe de la lectura: cuándo se leyó y si fue dentro del día que le tocaba. */
function leidaTexto(item: BuzonWeekItem): string {
  if (!item.leido) return 'Sin leer';
  if (item.leido_en_dia) return item.leido_at ? `Leída en su día · ${formatDateTime(item.leido_at)}` : 'Leída en su día (ya estaba leída al registrarla)';
  return item.leido_at ? `No leída en su día · se leyó el ${formatDateTime(item.leido_at)}` : 'No leída en su día · se leyó después';
}

export type BuzonHistoryData = {
  companyId: number;
  company: string;
  row: BuzonWeekRow;
  /** Los 6 días de la semana (AAAA-MM-DD, lunes a sábado). */
  dates: string[];
  today: string;
};

function ItemList({ items }: { items: BuzonWeekItem[] | null }) {
  return (
    <ul className="divide-y divide-slate-100">
      {(items ?? []).map((item, i) => (
        <li key={i} className="flex items-start gap-3 py-2">
          <span className={`mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full ${item.leido_en_dia ? 'bg-emerald-500' : 'bg-red-600'}`} aria-hidden />
          <div className="min-w-0">
            <p className={`text-sm ${item.leido_en_dia ? 'text-slate-600' : 'font-semibold text-slate-800'}`}>
              {item.urgente ? <i className="fas fa-flag mr-1 text-red-600" title="Urgente" aria-label="Urgente" /> : null}
              {item.asunto || '(sin asunto)'}
            </p>
            <p className="text-xs text-slate-500">
              {item.fecha ? `Publicada ${formatDateTime(item.fecha)}` : 'Publicada —'} · {leidaTexto(item)}
              {item.etiqueta ? ` · ${item.etiqueta}` : ''}
            </p>
          </div>
        </li>
      ))}
    </ul>
  );
}

/** Historial de la semana de una empresa: cada día con su estado y las notificaciones que le tocaban, con fecha de publicación y de lectura. */
export function BuzonHistoryModal({ data, onClose, buzonHref }: { data: BuzonHistoryData; onClose: () => void; buzonHref: string }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);
  const { row } = data;
  const anteriores = row.anteriores.items ?? [];
  // En el body: dentro de la página, «fixed» queda relativo al contenedor y el diálogo sale descentrado.
  return createPortal(
    <div className="fixed inset-0 z-[60] flex items-center justify-center p-4">
      <button type="button" aria-label="Cerrar" onClick={onClose} className="absolute inset-0 bg-slate-900/50" />
      <div role="dialog" aria-modal="true" aria-label="Historial de la semana" className="relative flex max-h-[85vh] w-full max-w-2xl flex-col rounded-xl bg-white shadow-xl">
        <div className="flex items-start justify-between gap-3 border-b border-slate-100 p-4">
          <div className="min-w-0">
            <p className="truncate text-sm font-bold text-slate-800">{data.company}</p>
            <p className="text-xs text-slate-500">
              Historial de la semana · del {shortDay(data.dates[0])} al {shortDay(data.dates[data.dates.length - 1])} · cada día cierra a las 18:00
            </p>
          </div>
          <button type="button" onClick={onClose} aria-label="Cerrar" className="px-2 text-slate-400 hover:text-slate-700">
            <i className="fas fa-times" aria-hidden />
          </button>
        </div>
        <div className="space-y-3 overflow-auto p-4">
          {!row.synced ? <p className="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-800">{row.sync_error || 'La empresa no se pudo sincronizar.'}</p> : null}
          {data.dates.map((d, i) => {
            const day = row.days[i];
            const cut = day.estado === 'no_aplica' ? null : BUZON_CUT[day.estado];
            const isToday = d === data.today;
            return (
              <section key={d} className={`rounded-lg border ${isToday ? 'border-primary-300 bg-primary-50/40' : 'border-slate-200'}`}>
                <header className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2">
                  <h3 className="text-sm font-semibold text-slate-800">
                    {DAY_NAMES[i]} {shortDay(d)}
                    {isToday ? <span className="ml-1.5 text-xs font-medium text-primary-700">hoy</span> : null}
                  </h3>
                  {cut ? <span className={`rounded-full px-2 py-0.5 text-xs font-semibold ${cut.cls}`}>{cut.label}</span> : <span className="text-xs text-slate-400">No corresponde</span>}
                  {day.leidas + day.no_leidas > 0 ? (
                    <span className="text-xs tabular-nums text-slate-600">
                      {day.no_leidas} sin leer en su día · {day.leidas} leídas en su día
                    </span>
                  ) : null}
                </header>
                {day.leidas + day.no_leidas > 0 ? (
                  <div className="border-t border-slate-100 px-3">
                    <ItemList items={day.items} />
                  </div>
                ) : null}
              </section>
            );
          })}
          {anteriores.length > 0 ? (
            <section className="rounded-lg border border-red-200 bg-red-50/40">
              <header className="px-3 py-2">
                <h3 className="text-sm font-semibold text-red-800">Sin leer de semanas anteriores · {row.anteriores.no_leidas}</h3>
              </header>
              <div className="border-t border-red-100 px-3">
                <ItemList items={anteriores} />
              </div>
            </section>
          ) : null}
          {row.antiguas > 0 ? <p className="text-xs text-slate-500">Además hay {row.antiguas} sin leer publicadas antes del inicio del control: no cuentan.</p> : null}
        </div>
        <div className="border-t border-slate-100 px-4 py-2 text-right">
          <Link to={buzonHref} className="text-sm font-medium text-primary-700 hover:underline">
            Ver todo el buzón de la empresa →
          </Link>
        </div>
      </div>
    </div>,
    document.body,
  );
}

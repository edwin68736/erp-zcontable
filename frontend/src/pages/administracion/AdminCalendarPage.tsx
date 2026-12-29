import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { P } from '../../rbac/codes';
import { adminAreaService, type AdminCalendarEvent, type AdminCalendarEventInput, type AdminEventColor } from '../../services/adminArea';
import { auth } from '../../services/auth';
import { extractApiErrorMessage } from '../../utils/apiError';
import { parseYmd, todayInLima } from '../../utils/birthdays';
import { notify } from '../../utils/notify';

/**
 * Calendario propio del área Administración: eventos y recordatorios del estudio. Es independiente del calendario
 * contable de Contabilidad (otras tablas, otros permisos, otra pantalla).
 */

const MONTHS = ['Enero', 'Febrero', 'Marzo', 'Abril', 'Mayo', 'Junio', 'Julio', 'Agosto', 'Setiembre', 'Octubre', 'Noviembre', 'Diciembre'];
const WEEKDAYS = ['Lun', 'Mar', 'Mié', 'Jue', 'Vie', 'Sáb', 'Dom'];
const MAX_CHIPS = 3;

const COLORS: { key: AdminEventColor; label: string; chip: string; dot: string }[] = [
  { key: 'green', label: 'Verde', chip: 'bg-emerald-100 text-emerald-800 hover:bg-emerald-200', dot: 'bg-emerald-500' },
  { key: 'blue', label: 'Azul', chip: 'bg-sky-100 text-sky-800 hover:bg-sky-200', dot: 'bg-sky-500' },
  { key: 'amber', label: 'Ámbar', chip: 'bg-amber-100 text-amber-800 hover:bg-amber-200', dot: 'bg-amber-500' },
  { key: 'red', label: 'Rojo', chip: 'bg-red-100 text-red-800 hover:bg-red-200', dot: 'bg-red-500' },
  { key: 'violet', label: 'Violeta', chip: 'bg-violet-100 text-violet-800 hover:bg-violet-200', dot: 'bg-violet-500' },
  { key: 'slate', label: 'Gris', chip: 'bg-slate-200 text-slate-700 hover:bg-slate-300', dot: 'bg-slate-500' },
];
const COLOR_BY_KEY = Object.fromEntries(COLORS.map((c) => [c.key, c])) as Record<AdminEventColor, (typeof COLORS)[number]>;

const pad = (n: number) => String(n).padStart(2, '0');
const ymd = (y: number, m: number, d: number) => `${y}-${pad(m)}-${pad(d)}`;

/** Celdas del mes (semanas de lunes a domingo), con los días de relleno del mes anterior y siguiente. */
function buildGrid(year: number, month: number): string[] {
  const first = new Date(Date.UTC(year, month - 1, 1));
  const offset = (first.getUTCDay() + 6) % 7; // lunes = 0
  const start = Date.UTC(year, month - 1, 1 - offset);
  const daysInMonth = new Date(Date.UTC(year, month, 0)).getUTCDate();
  const weeks = Math.ceil((offset + daysInMonth) / 7);
  return Array.from({ length: weeks * 7 }, (_, i) => {
    const d = new Date(start + i * 86_400_000);
    return ymd(d.getUTCFullYear(), d.getUTCMonth() + 1, d.getUTCDate());
  });
}

interface DraftEvent extends AdminCalendarEventInput {
  id?: number;
}

const emptyDraft = (date: string): DraftEvent => ({ title: '', description: '', event_date: date, start_time: '', end_time: '', color: 'green' });

const EventDialog = ({
  draft,
  canManage,
  saving,
  error,
  onChange,
  onSave,
  onDelete,
  onClose,
}: {
  draft: DraftEvent;
  canManage: boolean;
  saving: boolean;
  error: string;
  onChange: (next: DraftEvent) => void;
  onSave: () => void;
  onDelete: () => void;
  onClose: () => void;
}) => {
  const submit = (e: FormEvent) => {
    e.preventDefault();
    onSave();
  };
  const set = <K extends keyof DraftEvent>(key: K, value: DraftEvent[K]) => onChange({ ...draft, [key]: value });
  const field = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm disabled:bg-slate-50';

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !saving && onClose()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Evento" className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">{draft.id ? (canManage ? 'Editar evento' : 'Evento') : 'Nuevo evento'}</h2>
        </div>
        <form onSubmit={submit} className="space-y-3 px-5 py-4">
          {error ? <Alert variant="error">{error}</Alert> : null}
          <div>
            <label htmlFor="ev-title" className="mb-1 block text-sm font-medium text-slate-700">Título</label>
            <input id="ev-title" value={draft.title} onChange={(e) => set('title', e.target.value)} className={field} maxLength={200} autoFocus disabled={!canManage} required />
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div className="col-span-3 sm:col-span-1">
              <label htmlFor="ev-date" className="mb-1 block text-sm font-medium text-slate-700">Fecha</label>
              <input id="ev-date" type="date" value={draft.event_date} onChange={(e) => set('event_date', e.target.value)} className={field} disabled={!canManage} required />
            </div>
            <div className="col-span-3 grid grid-cols-2 gap-3 sm:col-span-2">
              <div>
                <label htmlFor="ev-start" className="mb-1 block text-sm font-medium text-slate-700">Inicio</label>
                <input id="ev-start" type="time" value={draft.start_time} onChange={(e) => set('start_time', e.target.value)} className={field} disabled={!canManage} />
              </div>
              <div>
                <label htmlFor="ev-end" className="mb-1 block text-sm font-medium text-slate-700">Fin</label>
                <input id="ev-end" type="time" value={draft.end_time} onChange={(e) => set('end_time', e.target.value)} className={field} disabled={!canManage || !draft.start_time} />
              </div>
            </div>
          </div>
          <p className="-mt-1 text-xs text-slate-500">Sin hora, el evento es de todo el día.</p>
          <fieldset>
            <legend className="mb-1 block text-sm font-medium text-slate-700">Color</legend>
            <div className="flex gap-2">
              {COLORS.map((c) => (
                <button
                  key={c.key}
                  type="button"
                  disabled={!canManage}
                  onClick={() => set('color', c.key)}
                  aria-label={c.label}
                  aria-pressed={draft.color === c.key}
                  title={c.label}
                  className={`h-7 w-7 rounded-full ${c.dot} ring-offset-2 transition ${draft.color === c.key ? 'ring-2 ring-slate-700' : 'opacity-70 hover:opacity-100'}`}
                />
              ))}
            </div>
          </fieldset>
          <div>
            <label htmlFor="ev-desc" className="mb-1 block text-sm font-medium text-slate-700">Descripción</label>
            <textarea id="ev-desc" value={draft.description} onChange={(e) => set('description', e.target.value)} rows={3} className={field} disabled={!canManage} />
          </div>
          <div className="flex items-center justify-between gap-2 pt-1">
            <div>
              {canManage && draft.id ? (
                <Button variant="danger" onClick={onDelete} disabled={saving}>
                  Eliminar
                </Button>
              ) : null}
            </div>
            <div className="flex gap-2">
              <Button variant="secondary" onClick={onClose} disabled={saving}>
                {canManage ? 'Cancelar' : 'Cerrar'}
              </Button>
              {canManage ? (
                <Button type="submit" disabled={saving}>
                  {saving ? 'Guardando…' : 'Guardar'}
                </Button>
              ) : null}
            </div>
          </div>
        </form>
      </div>
    </div>,
    document.body,
  );
};

const AdminCalendarPage = () => {
  const todayStr = useMemo(() => todayInLima(), []);
  const initial = parseYmd(todayStr) ?? { y: new Date().getFullYear(), m: new Date().getMonth() + 1, d: 1 };
  const [year, setYear] = useState(initial.y);
  const [month, setMonth] = useState(initial.m);
  const [events, setEvents] = useState<AdminCalendarEvent[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [draft, setDraft] = useState<DraftEvent | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const canManage = useMemo(() => auth.hasPermission(P.adminCalendarManage), []);

  const grid = useMemo(() => buildGrid(year, month), [year, month]);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      setEvents(await adminAreaService.listEvents(grid[0], grid[grid.length - 1]));
    } catch (err) {
      setLoadError(extractApiErrorMessage(err, 'No se pudieron cargar los eventos.'));
    } finally {
      setLoading(false);
    }
  }, [grid]);

  useEffect(() => {
    void load();
  }, [load]);

  const byDay = useMemo(() => {
    const map = new Map<string, AdminCalendarEvent[]>();
    for (const ev of events) {
      const list = map.get(ev.event_date) ?? [];
      list.push(ev);
      map.set(ev.event_date, list);
    }
    return map;
  }, [events]);

  const shiftMonth = (delta: number) => {
    const d = new Date(Date.UTC(year, month - 1 + delta, 1));
    setYear(d.getUTCFullYear());
    setMonth(d.getUTCMonth() + 1);
  };
  const goToday = () => {
    setYear(initial.y);
    setMonth(initial.m);
  };

  const openNew = (date: string) => {
    if (!canManage) return;
    setFormError('');
    setDraft(emptyDraft(date));
  };
  const openEdit = (ev: AdminCalendarEvent) => {
    setFormError('');
    setDraft({ ...ev });
  };
  const close = () => {
    if (!saving) setDraft(null);
  };

  const save = async () => {
    if (!draft) return;
    setSaving(true);
    setFormError('');
    try {
      const { id, ...body } = draft;
      if (id) await adminAreaService.updateEvent(id, body);
      else await adminAreaService.createEvent(body);
      setDraft(null);
      await load();
      void notify.success(id ? 'Evento actualizado' : 'Evento creado');
    } catch (err) {
      setFormError(extractApiErrorMessage(err, 'No se pudo guardar el evento.'));
    } finally {
      setSaving(false);
    }
  };

  const remove = async () => {
    if (!draft?.id) return;
    const ok = await notify.confirm({ message: `¿Eliminar el evento «${draft.title}»?`, confirmLabel: 'Eliminar', danger: true });
    if (!ok) return;
    setSaving(true);
    try {
      await adminAreaService.deleteEvent(draft.id);
      setDraft(null);
      await load();
      void notify.success('Evento eliminado');
    } catch (err) {
      setFormError(extractApiErrorMessage(err, 'No se pudo eliminar el evento.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Recursos</p>
          <PageHeading hint="Eventos y recordatorios propios de Administración. Es independiente del calendario contable de Contabilidad.">
            Calendario
          </PageHeading>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="secondary" onClick={() => shiftMonth(-1)} aria-label="Mes anterior">
            <i className="fas fa-chevron-left" aria-hidden />
          </Button>
          <div className="min-w-[10rem] text-center text-base font-semibold text-slate-800" aria-live="polite">
            {MONTHS[month - 1]} {year}
          </div>
          <Button variant="secondary" onClick={() => shiftMonth(1)} aria-label="Mes siguiente">
            <i className="fas fa-chevron-right" aria-hidden />
          </Button>
          <Button variant="secondary" onClick={goToday}>
            Hoy
          </Button>
          {canManage ? (
            <Button onClick={() => openNew(todayStr)}>
              <i className="fas fa-plus mr-1.5" aria-hidden />
              Nuevo evento
            </Button>
          ) : null}
        </div>
      </div>

      {loadError ? <Alert variant="error">{loadError}</Alert> : null}

      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm" aria-busy={loading}>
        <div className="grid grid-cols-7 border-b border-slate-200 bg-slate-50 text-center text-xs font-semibold uppercase tracking-wide text-slate-500">
          {WEEKDAYS.map((w) => (
            <div key={w} className="py-2">
              {w}
            </div>
          ))}
        </div>
        <div className="grid grid-cols-7">
          {grid.map((date) => {
            const p = parseYmd(date)!;
            const inMonth = p.m === month;
            const isToday = date === todayStr;
            const list = byDay.get(date) ?? [];
            return (
              <div
                key={date}
                className={`min-h-[6.5rem] border-b border-r border-slate-100 p-1.5 ${inMonth ? 'bg-white' : 'bg-slate-50/70'} ${canManage ? 'cursor-pointer hover:bg-primary-50/40' : ''}`}
                onClick={() => openNew(date)}
              >
                <div className="mb-1 flex justify-end">
                  <span
                    className={`inline-flex h-6 min-w-[1.5rem] items-center justify-center rounded-full px-1 text-xs font-medium ${
                      isToday ? 'bg-primary-600 text-white' : inMonth ? 'text-slate-700' : 'text-slate-400'
                    }`}
                  >
                    {p.d}
                  </span>
                </div>
                <div className="space-y-0.5">
                  {list.slice(0, MAX_CHIPS).map((ev) => (
                    <button
                      key={ev.id}
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        openEdit(ev);
                      }}
                      title={`${ev.start_time ? `${ev.start_time} · ` : ''}${ev.title}`}
                      className={`block w-full truncate rounded px-1.5 py-0.5 text-left text-[11px] font-medium ${COLOR_BY_KEY[ev.color]?.chip ?? COLOR_BY_KEY.green.chip}`}
                    >
                      {ev.start_time ? <span className="mr-1 opacity-70">{ev.start_time}</span> : null}
                      {ev.title}
                    </button>
                  ))}
                  {list.length > MAX_CHIPS ? (
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        openEdit(list[MAX_CHIPS]);
                      }}
                      className="block w-full px-1.5 text-left text-[11px] font-medium text-slate-500 hover:text-slate-700"
                    >
                      +{list.length - MAX_CHIPS} más
                    </button>
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>
      </div>
      {!loading && events.length === 0 && !loadError ? (
        <p className="text-sm text-slate-500">
          No hay eventos este mes.{canManage ? ' Haga clic en un día o en «Nuevo evento» para agregar uno.' : ''}
        </p>
      ) : null}

      {draft ? (
        <EventDialog draft={draft} canManage={canManage} saving={saving} error={formError} onChange={setDraft} onSave={() => void save()} onDelete={() => void remove()} onClose={close} />
      ) : null}
    </div>
  );
};

export default AdminCalendarPage;

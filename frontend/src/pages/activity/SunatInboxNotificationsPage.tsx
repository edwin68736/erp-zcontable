import { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link, useSearchParams } from 'react-router-dom';
import Pagination from '../../components/Pagination';
import ActivityOwnerFilters from '../../components/activity/ActivityOwnerFilters';
import { mailboxSideStatusLabel, mailboxStatusBadgeClass } from '../../components/activity/sunatInboxConfig';
import SunatAccessModal from '../../components/finance/SunatAccessModal';
import LongTaskPanel from '../../components/LongTaskPanel';
import Alert from '../../components/ui/Alert';
import PageHeading from '../../components/ui/PageHeading';
import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import { activityModulePath, type ActivityWorkspace } from '../../navigation/activityRoutes';
import { companyAccessCredentialsService, type CompanyAccessCredentialRow } from '../../services/companyAccessCredentials';
import { sunatBuzonService } from '../../services/sunatBuzon';
import {
  fetchBuzonWeek,
  type BuzonCutStatus,
  type BuzonWeek,
  type BuzonWeekDay,
  type BuzonWeekRow,
} from '../../services/sunatInboxNotifications';
import { extractApiErrorMessage } from '../../utils/apiError';
import { emitBuzonUpdated } from '../../utils/buzonUnread';
import { formatDateTime } from '../../utils/format';
import { failTask, finishTask, startTask, taskKey } from '../../utils/longTasks';
import { formatWeekStart, mondayOfWeekContaining } from '../../utils/mailboxWeek';
import { notify } from '../../utils/notify';
import { useTask } from '../../utils/useLongTasks';

const TH = 'px-2 py-2 text-left text-2xs font-semibold uppercase text-slate-500 whitespace-nowrap';
const TD = 'px-2 py-2 text-sm text-slate-700 border-t border-slate-100 align-middle';
const SELECT = 'w-full px-3 py-2 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500';
const NAV_BTN = 'px-3 py-2 text-sm text-slate-600 hover:bg-slate-50';

const DAY_NAMES = ['Lun', 'Mar', 'Mié', 'Jue', 'Vie', 'Sáb'];

const CUT: Record<BuzonCutStatus, { label: string; cls: string; help: string }> = {
  cumplido: { label: 'Cumplido', cls: 'bg-emerald-100 text-emerald-800', help: 'Todo leído antes del plazo.' },
  fuera_de_hora: { label: 'Fuera de hora', cls: 'bg-amber-100 text-amber-800', help: 'Todo leído, pero se detectó después del plazo.' },
  vencido: { label: 'Vencido', cls: 'bg-red-100 text-red-800', help: 'Pasó el plazo y quedan notificaciones sin leer.' },
  pendiente: { label: 'Pendiente', cls: 'bg-orange-50 text-orange-800 ring-1 ring-orange-300', help: 'Hay sin leer y todavía hay plazo.' },
  sin_novedades: { label: 'Sin novedades', cls: 'bg-slate-100 text-slate-500', help: 'No hubo nada que atender: no cuenta.' },
  programado: { label: 'Por venir', cls: 'text-slate-400 ring-1 ring-slate-200', help: 'El corte todavía no llega.' },
  sin_verificar: { label: 'Sin verificar', cls: 'bg-violet-100 text-violet-800', help: 'No hubo sincronización posterior al corte: actualice lo leído.' },
  sin_sync: { label: 'Sin sincronizar', cls: 'bg-slate-200 text-slate-600', help: 'No se puede sincronizar: sigue con captura manual.' },
  no_aplica: { label: '—', cls: 'text-slate-400', help: 'No aplica (suspendida, «no corresponde» o antes del inicio del control).' },
};

/** '2026-12-07' como fecha local (sin pasar por UTC). */
function parseDay(value: string): Date {
  const [y, m, d] = value.split('-').map(Number);
  return new Date(y, m - 1, d);
}

const shortDay = (value: string) => `${value.slice(8, 10)}/${value.slice(5, 7)}`;
const weekdayName = (value: string) => DAY_NAMES[(parseDay(value).getDay() + 6) % 7] ?? 'Dom';

function addDays(value: string, n: number): string {
  const d = parseDay(value);
  d.setDate(d.getDate() + n);
  return formatWeekStart(d);
}

const currentWeek = () => formatWeekStart(mondayOfWeekContaining(new Date()));

type DayModal = { company: string; title: string; day: BuzonWeekDay };

/** Leídas (verde) y sin leer (rojo) de un día; al pulsar se ven los asuntos. */
function DayCell({ day, onOpen }: { day: BuzonWeekDay; onOpen: () => void }) {
  if (day.leidas + day.no_leidas === 0) return <span className="text-slate-300">·</span>;
  return (
    <button
      type="button"
      onClick={onOpen}
      title={`${day.no_leidas} sin leer · ${day.leidas} leídas`}
      className="inline-flex items-center gap-1 rounded-md p-0.5 hover:bg-slate-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-400"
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

function NotificationsModal({ modal, onClose }: { modal: DayModal; onClose: () => void }) {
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
      </div>
    </div>,
    document.body,
  );
}

/**
 * Buzón SOL por día con las notificaciones sincronizadas de SUNAT (solo notificaciones, no mensajes). Vista informativa:
 * los paneles de cumplimiento siguen midiendo las capturas de la vista «Buzón SOL SUNAT – SUNAFIL».
 */
const SunatInboxNotificationsPage = ({ workspace }: { workspace: ActivityWorkspace }) => {
  const [searchParams, setSearchParams] = useSearchParams();
  const weekStart = searchParams.get('week_start') || currentWeek();
  const [q, setQ] = useState('');
  const [debouncedQ, setDebouncedQ] = useState('');
  const [status, setStatus] = useState('');
  const [assistantId, setAssistantId] = useState<number | null>(null);
  const [supervisorId, setSupervisorId] = useState<number | null>(null);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [week, setWeek] = useState<BuzonWeek | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [modal, setModal] = useState<DayModal | null>(null);
  const [sunatRow, setSunatRow] = useState<CompanyAccessCredentialRow | null>(null);
  const [syncingId, setSyncingId] = useState(0);
  const syncTask = useTask(taskKey('buzon', syncingId));
  const latest = useRef(0);

  const goToWeek = (value: string) => {
    setPage(1);
    setSearchParams({ week_start: value }, { replace: true });
  };

  useEffect(() => {
    const id = window.setTimeout(() => {
      setDebouncedQ(q);
      setPage(1);
    }, 400);
    return () => window.clearTimeout(id);
  }, [q]);

  const load = useCallback(async () => {
    const turn = ++latest.current;
    setLoading(true);
    setError('');
    try {
      const res = await fetchBuzonWeek({
        week_start: weekStart,
        q: debouncedQ.trim().length >= 2 ? debouncedQ.trim() : undefined,
        status: status || undefined,
        assistant_user_id: assistantId ?? undefined,
        supervisor_user_id: supervisorId ?? undefined,
        page,
        per_page: perPage,
      });
      if (turn === latest.current) setWeek(res);
    } catch (err) {
      if (turn !== latest.current) return;
      setError(extractApiErrorMessage(err, 'No se pudo cargar la semana del buzón.'));
      setWeek(null);
    } finally {
      if (turn === latest.current) setLoading(false);
    }
  }, [weekStart, debouncedQ, status, assistantId, supervisorId, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  const openSunat = async (row: BuzonWeekRow) => {
    try {
      setSunatRow(await companyAccessCredentialsService.get(row.company_id));
    } catch (err) {
      notify.error('No se pudo abrir SUNAT', extractApiErrorMessage(err, 'No se pudo leer la clave SOL de la empresa.'));
    }
  };

  /** Entra a SOL y actualiza lo leído de una empresa (cierra la sesión que la persona tenga abierta en SUNAT). */
  const sync = async (row: BuzonWeekRow) => {
    setSyncingId(row.company_id);
    const task = startTask({
      tool: 'buzon',
      toolLabel: 'Buzón SOL',
      companyId: row.company_id,
      companyName: row.business_name,
      detail: 'Actualizando lo leído',
      href: `${activityModulePath(workspace, 'sunat-inbox')}/notificaciones`,
    });
    try {
      await sunatBuzonService.sync(row.company_id);
      finishTask(task.id, { summary: 'Buzón actualizado' });
      emitBuzonUpdated();
      await load();
      void notify.success('Buzón actualizado', row.business_name);
    } catch (err) {
      failTask(task.id, err);
      notify.error('No se pudo actualizar', (err as { message?: string }).message || 'SUNAT no respondió.');
      await load();
    }
  };

  const cuts = week?.meta.cuts ?? [];
  const days = week?.meta.days ?? Array.from({ length: 6 }, (_, i) => addDays(weekStart, i));
  const today = formatWeekStart(new Date());
  const totals = week?.totals;
  const totalCols = 3 + 6 + 3 + 1;

  return (
    <div className={PAGE_WORKSPACE_CLASS}>
      <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
        <PageHeading hint="Notificaciones de SUNAT (no mensajes) leídas y sin leer por día. En cada corte no deben quedar sin leer las publicadas hasta el día anterior.">
          Buzón SOL por día
        </PageHeading>
        <Link to={activityModulePath(workspace, 'sunat-inbox')} className="text-primary-700 text-sm font-medium hover:underline shrink-0 whitespace-nowrap">
          ← Capturas SUNAT – SUNAFIL
        </Link>
      </div>

      <Alert variant="info">
        Vista nueva, solo informativa: todavía no cambia los paneles de cumplimiento.
        {week ? ` Cuentan las notificaciones publicadas desde el ${shortDay(week.meta.control_desde)}/${week.meta.control_desde.slice(0, 4)}.` : ''}
        {week && !week.meta.from_calendar ? ' Esta semana no tiene fechas en el calendario: se usan miércoles y sábado a las 10:30.' : ''}
      </Alert>

      <div className="flex flex-wrap items-end gap-3 bg-white rounded-xl border border-slate-200 p-3 shadow-sm">
        <div>
          <span className="block text-xs font-medium text-slate-500 mb-1">Semana</span>
          <div className="inline-flex items-center rounded-lg border border-slate-300 overflow-hidden">
            <button type="button" className={NAV_BTN} onClick={() => goToWeek(addDays(weekStart, -7))} aria-label="Semana anterior">
              <i className="fas fa-chevron-left" aria-hidden />
            </button>
            <span className="px-3 py-2 text-sm font-medium text-slate-700 tabular-nums border-x border-slate-300 whitespace-nowrap">
              {shortDay(weekStart)} – {shortDay(addDays(weekStart, 5))}
            </span>
            <button type="button" className={NAV_BTN} onClick={() => goToWeek(addDays(weekStart, 7))} aria-label="Semana siguiente">
              <i className="fas fa-chevron-right" aria-hidden />
            </button>
          </div>
        </div>
        {weekStart !== currentWeek() ? (
          <button type="button" onClick={() => goToWeek(currentWeek())} className="px-3 py-2 rounded-lg border border-slate-300 text-sm text-slate-600 hover:bg-slate-50">
            Semana actual
          </button>
        ) : null}
        <label className="flex-1 min-w-[200px]">
          <span className="block text-xs font-medium text-slate-500 mb-1">Buscar</span>
          <input type="text" value={q} onChange={(e) => setQ(e.target.value)} placeholder="RUC o razón social (mín. 2 caracteres)…" className={SELECT} />
        </label>
        <ActivityOwnerFilters
          assistantId={assistantId}
          supervisorId={supervisorId}
          onAssistantChange={(id) => {
            setAssistantId(id);
            setPage(1);
          }}
          onSupervisorChange={(id) => {
            setSupervisorId(id);
            setPage(1);
          }}
        />
        <label className="min-w-[12rem]">
          <span className="block text-xs font-medium text-slate-500 mb-1">Filtrar empresas</span>
          <select
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setPage(1);
            }}
            className={SELECT}
          >
            <option value="">Todas</option>
            <option value="pendientes">Con notificaciones sin leer</option>
            <option value="vencidas">Con corte vencido</option>
            <option value="sin_sync">Sin sincronizar</option>
          </select>
        </label>
      </div>

      {totals ? (
        <div className="flex flex-wrap gap-2 text-xs">
          <span className="rounded-lg border border-slate-200 bg-white px-3 py-1.5">Empresas <b className="tabular-nums">{totals.empresas}</b></span>
          <span className="rounded-lg border border-red-200 bg-red-50 px-3 py-1.5 text-red-800">Con sin leer <b className="tabular-nums">{totals.con_pendientes}</b></span>
          <span className="rounded-lg border border-slate-200 bg-white px-3 py-1.5">
            Esta semana: <b className="text-red-700 tabular-nums">{totals.no_leidas}</b> sin leer · <b className="text-emerald-700 tabular-nums">{totals.leidas}</b> leídas
          </span>
          <span className="rounded-lg border border-slate-200 bg-white px-3 py-1.5">Con corte vencido <b className="tabular-nums">{totals.vencidas}</b></span>
          <span className="rounded-lg border border-slate-200 bg-white px-3 py-1.5">Sin sincronizar <b className="tabular-nums">{totals.sin_sync}</b></span>
        </div>
      ) : null}

      <LongTaskPanel task={syncTask} title="Actualizando lo leído en SUNAT" hint="Entra a SOL con la clave de la empresa. Si la tiene abierta en SUNAT, esa sesión se cerrará." />
      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="bg-white rounded-xl border border-slate-200 shadow-sm overflow-auto">
        <table className="w-full border-collapse">
          <thead className="bg-slate-50">
            <tr>
              <th className={TH}>Cód</th>
              <th className={TH}>Razón social</th>
              <th className={TH}>Asistente</th>
              {days.map((d, i) => {
                const isCut = cuts.some((c) => c.date === d);
                return (
                  <th key={d} className={`${TH} text-center ${d === today ? 'bg-primary-50 text-primary-800' : ''}`}>
                    {DAY_NAMES[i]} {d.slice(8, 10)}
                    {isCut ? <i className="fas fa-flag ml-1 text-amber-500" title="Día de corte" aria-label="día de corte" /> : null}
                  </th>
                );
              })}
              <th className={`${TH} text-center`} title="Sin leer de semanas anteriores">Anteriores</th>
              <th className={TH}>SUNAT</th>
              <th className={TH}>SUNAFIL</th>
              <th className={`${TH} sticky right-0 bg-slate-50 text-right shadow-[-4px_0_8px_-4px_rgba(0,0,0,0.12)]`}>Acciones</th>
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr>
                <td colSpan={totalCols} className="px-4 py-8 text-center text-sm text-slate-500">Cargando…</td>
              </tr>
            ) : !week?.data.length ? (
              <tr>
                <td colSpan={totalCols} className="px-4 py-8 text-center text-sm text-slate-500">No hay empresas con esos filtros.</td>
              </tr>
            ) : (
              week.data.map((row) => (
                <tr key={row.company_id} className="hover:bg-slate-50/60">
                  <td className={`${TD} font-mono`}>{row.code || '—'}</td>
                  <td className={`${TD} min-w-[13rem] max-w-[16rem]`}>
                    <Link to={`/tools/notificaciones-sunat/${row.company_id}?tipo=2`} className="block truncate font-medium text-slate-800 hover:underline" title={row.business_name}>
                      {row.business_name}
                    </Link>
                    <span className="text-xs text-slate-400">
                      <span className="font-mono">{row.ruc}</span>
                      {row.synced && row.last_sync_at ? ` · al ${formatDateTime(row.last_sync_at)}` : ''}
                      {row.sync_error ? <span className="text-amber-700"> · {row.sync_error}</span> : null}
                    </span>
                  </td>
                  <td className={`${TD} text-xs`}>{row.assistant_username || '—'}</td>
                  {row.days.map((day, i) => (
                    <td key={i} className={`${TD} text-center ${days[i] === today ? 'bg-primary-50/40' : ''}`}>
                      <DayCell day={day} onOpen={() => setModal({ company: row.business_name, title: `Notificaciones del ${DAY_NAMES[i]} ${shortDay(days[i])}`, day })} />
                    </td>
                  ))}
                  <td className={`${TD} text-center`}>
                    <DayCell day={row.anteriores} onOpen={() => setModal({ company: row.business_name, title: 'Sin leer de semanas anteriores', day: row.anteriores })} />
                    {row.antiguas > 0 ? (
                      <span className="block text-2xs text-slate-400" title="Sin leer publicadas antes del inicio del control: no cuentan">
                        +{row.antiguas} antiguas
                      </span>
                    ) : null}
                  </td>
                  <td className={TD}>
                    <div className="flex flex-col gap-1">
                      {row.cuts.map((c, i) => (
                        <span key={i} className="inline-flex items-center gap-1.5 whitespace-nowrap">
                          <span className="w-7 text-2xs text-slate-400">{cuts[i] ? weekdayName(cuts[i].date) : ''}</span>
                          <span className={`rounded-full px-2 py-0.5 text-2xs font-semibold ${CUT[c.sunat].cls}`} title={CUT[c.sunat].help}>
                            {CUT[c.sunat].label}
                          </span>
                        </span>
                      ))}
                    </div>
                  </td>
                  <td className={TD}>
                    <Link
                      to={`${activityModulePath(workspace, 'sunat-inbox')}/${row.company_id}?period_ym=${weekStart.slice(0, 7)}&week_start=${weekStart}`}
                      className="flex flex-col gap-1"
                      title="Ver o subir las capturas de SUNAFIL"
                    >
                      {row.cuts.map((c, i) => (
                        <span key={i} className={`w-fit whitespace-nowrap rounded-full px-2 py-0.5 text-2xs font-semibold ${c.sunafil === 'no_aplica' ? 'text-slate-400' : mailboxStatusBadgeClass(c.sunafil)}`}>
                          {c.sunafil === 'no_aplica' ? '—' : mailboxSideStatusLabel(c.sunafil)}
                        </span>
                      ))}
                    </Link>
                  </td>
                  <td className={`${TD} sticky right-0 bg-white text-right whitespace-nowrap shadow-[-4px_0_8px_-4px_rgba(0,0,0,0.12)]`}>
                    <button
                      type="button"
                      onClick={() => void openSunat(row)}
                      title="Ingresar a SUNAT para leer las notificaciones"
                      aria-label={`Ingresar a SUNAT: ${row.business_name}`}
                      className="mr-1 h-8 w-8 rounded-lg border border-slate-200 text-primary-700 hover:bg-primary-50"
                    >
                      <i className="fas fa-external-link-alt text-xs" aria-hidden />
                    </button>
                    <button
                      type="button"
                      onClick={() => void sync(row)}
                      disabled={syncTask?.status === 'running'}
                      title="Actualizar lo leído"
                      aria-label={`Actualizar lo leído: ${row.business_name}`}
                      className="h-8 w-8 rounded-lg border border-slate-200 text-slate-600 hover:bg-slate-100 disabled:opacity-40"
                    >
                      <i className={`fas fa-sync-alt text-xs ${syncTask?.status === 'running' && syncingId === row.company_id ? 'fa-spin' : ''}`} aria-hidden />
                    </button>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      <Pagination
        page={page}
        perPage={perPage}
        total={week?.total ?? 0}
        onPageChange={setPage}
        onPerPageChange={(n) => {
          setPerPage(n);
          setPage(1);
        }}
      />

      {modal ? <NotificationsModal modal={modal} onClose={() => setModal(null)} /> : null}
      {sunatRow ? <SunatAccessModal row={sunatRow} onClose={() => setSunatRow(null)} /> : null}
    </div>
  );
};

export default SunatInboxNotificationsPage;

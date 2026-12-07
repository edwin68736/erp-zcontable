import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import Pagination from '../../components/Pagination';
import ActivityPeriodFilter from '../../components/activity/ActivityPeriodFilter';
import {
  MailboxCaptureSlotCell,
  MailboxCaptureSlotHeader,
} from '../../components/activity/MailboxCaptureSlotCell';
import { RowActionLink } from '../../components/activity/RowActionLink';
import ActivityOwnerFilters from '../../components/activity/ActivityOwnerFilters';
import SuspendCompanyAction from '../../components/activity/SuspendCompanyAction';
import NotApplicableAction from '../../components/activity/NotApplicableAction';
import LockedRowAction from '../../components/activity/LockedRowAction';
import NotApplicableCarryOver from '../../components/activity/NotApplicableCarryOver';
import { BuzonDayCell, BuzonNotificationsModal, BuzonSlotStates, type BuzonModalData } from '../../components/activity/BuzonNotifications';
import { useBuzonWeek } from '../../components/activity/useBuzonWeek';
import SunatAccessModal from '../../components/finance/SunatAccessModal';
import LongTaskPanel from '../../components/LongTaskPanel';
import { companyAccessCredentialsService, type CompanyAccessCredentialRow } from '../../services/companyAccessCredentials';
import { sunatBuzonService } from '../../services/sunatBuzon';
import { emitBuzonUpdated } from '../../utils/buzonUnread';
import { formatDateTime } from '../../utils/format';
import { failTask, finishTask, startTask, taskKey } from '../../utils/longTasks';
import { useTask } from '../../utils/useLongTasks';
import {
  mailboxStatusBadgeClass,
  mailboxStatusLabel,
  MAILBOX_LIST_STATUS_FILTER,
} from '../../components/activity/sunatInboxConfig';
import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import {
  activityModulePath,
  workspaceHomePath,
  type ActivityWorkspace,
} from '../../navigation/activityRoutes';
import { auth } from '../../services/auth';
import { P } from '../../rbac/codes';
import {
  sunatInboxService,
  type MailboxType,
  type SunatInboxCaptureSlot,
  type SunatInboxExportRow,
  type SunatInboxListMeta,
  type SunatInboxListRow,
  type SunatInboxScope,
} from '../../services/sunatInbox';
import { currentPeriodYM } from '../../utils/supervisorLabels';
import { defaultWeekStartForPeriod, formatMailboxWeekContext, formatWeekOptionLabel, formatWeekStart, weeksInPeriodYM } from '../../utils/mailboxWeek';
import { countMailboxWeekProgress, summarizeMailboxSlots } from '../../utils/mailboxCaptureUtils';
import { extractApiErrorMessage } from '../../utils/apiError';
import { exportSunatInboxReportExcel } from '../../utils/sunatInboxExcelExport';
import { useElementHeight } from '../../hooks/useElementHeight';
import { Z_HEAD_ROW, Z_HEAD_ROW1, frozenIdBodyCellStyle, frozenIdHeadCellStyle } from '../../components/activity/stickyTable';
import PageHeading from '../../components/ui/PageHeading';
import Alert from '../../components/ui/Alert';
import { notify } from '../../utils/notify';

function useDebouncedValue<T>(value: T, ms: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const id = window.setTimeout(() => setDebounced(value), ms);
    return () => window.clearTimeout(id);
  }, [value, ms]);
  return debounced;
}

type SunatInboxListPageProps = {
  workspace: ActivityWorkspace;
};

const TH = 'px-3 py-3 text-left text-xs font-semibold uppercase text-slate-500 whitespace-nowrap';
const TD = 'px-3 py-3 text-sm text-slate-700 border-t border-slate-100 align-top';
const TH_DAY = 'px-1.5 py-3 text-center text-xs font-semibold uppercase text-slate-500 whitespace-nowrap';
const TD_DAY = 'px-1.5 py-3 text-center text-sm border-t border-slate-100 align-top';
const DAY_NAMES = ['Lun', 'Mar', 'Mié', 'Jue', 'Vie', 'Sáb'];
const ID_LABELS = { code: 'Código', dig: 'Dígito', name: 'Razón social', ruc: 'RUC', assistant: 'Asistente' };

/** '2026-12-07' → '07/12'. */
const shortDay = (value: string) => `${value.slice(8, 10)}/${value.slice(5, 7)}`;

/** Los seis días (lun–sáb) de la semana, como AAAA-MM-DD. */
function weekDates(weekStart: string): string[] {
  const [y, m, d] = weekStart.split('-').map(Number);
  return DAY_NAMES.map((_, i) => formatWeekStart(new Date(y, m - 1, d + i)));
}

const EMPTY_SLOT_FALLBACK = (slotIndex: number): SunatInboxCaptureSlot => ({
  slot_index: slotIndex,
  sunat: { status: 'pendiente' },
  sunafil: { status: 'pendiente' },
});

/** Con la actividad bloqueada las casillas se muestran (solo para ver) si ya había archivos. */
const hasCaptureFiles = (slots: SunatInboxCaptureSlot[]) => slots.some((s) => !!s.sunat.file_url || !!s.sunafil.file_url);

const SunatInboxListPage = ({ workspace }: SunatInboxListPageProps) => {
  const homePath = workspaceHomePath(workspace);
  const canUpload = useMemo(
    () => workspace === 'assistant' && auth.hasPermission(P.supervisorsAttachmentsUpload),
    [workspace],
  );
  const canVerify = useMemo(
    () => workspace === 'supervisor' && auth.hasPermission(P.supervisorsDeclarationsApprove),
    [workspace],
  );

  const [searchParams, setSearchParams] = useSearchParams();
  const initialPeriod = searchParams.get('period_ym') || currentPeriodYM();
  const initialWeek =
    searchParams.get('week_start') || defaultWeekStartForPeriod(initialPeriod);
  const initialScope: SunatInboxScope = searchParams.get('scope') === 'month' ? 'month' : 'week';

  const [periodYm, setPeriodYm] = useState(initialPeriod);
  const [weekStart, setWeekStart] = useState(initialWeek);
  const [scope, setScope] = useState<SunatInboxScope>(initialScope);
  const [meta, setMeta] = useState<SunatInboxListMeta | null>(null);
  const [q, setQ] = useState('');
  const debouncedQ = useDebouncedValue(q, 400);
  const [statusFilter, setStatusFilter] = useState('');
  const [filterAssistantId, setFilterAssistantId] = useState<number | null>(null);
  const [filterSupervisorId, setFilterSupervisorId] = useState<number | null>(null);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [rows, setRows] = useState<SunatInboxListRow[]>([]);
  const [monthRows, setMonthRows] = useState<SunatInboxExportRow[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [verifyError, setVerifyError] = useState('');
  const [exportingExcel, setExportingExcel] = useState(false);
  const [headRow1Ref, headRow1H] = useElementHeight<HTMLTableCellElement>();
  const [soloSinLeer, setSoloSinLeer] = useState(false);
  const [buzonModal, setBuzonModal] = useState<BuzonModalData | null>(null);
  const [sunatRow, setSunatRow] = useState<CompanyAccessCredentialRow | null>(null);
  const [syncingId, setSyncingId] = useState(0);
  const syncTask = useTask(taskKey('buzon', syncingId));

  // Las notificaciones sincronizadas se ven en esta misma tabla (vista semanal) si puede usar las claves SOL.
  const showBuzon = scope === 'week' && auth.hasPermission(P.companyCredentialsView);
  const buzon = useBuzonWeek(showBuzon, weekStart, rows);
  const dates = useMemo(() => weekDates(weekStart), [weekStart]);
  const today = formatWeekStart(new Date());

  const capturesPerWeek = meta?.captures_per_week ?? 2;
  const weekOptions = meta?.weeks?.length ? meta.weeks : weeksInPeriodYM(periodYm);
  const selectedWeek = useMemo(
    () => weekOptions.find((w) => w.week_start === weekStart),
    [weekOptions, weekStart],
  );
  const weekContextLabel = formatMailboxWeekContext(selectedWeek, capturesPerWeek, periodYm);
  const contextLabel =
    scope === 'month'
      ? `Mes completo · ${weekOptions.length} semana${weekOptions.length === 1 ? '' : 's'} · ${capturesPerWeek} carga${capturesPerWeek === 1 ? '' : 's'} por semana · ${periodYm}`
      : weekContextLabel;

  const weekProgress = useMemo(() => {
    const acc = { total: 0, pendiente: 0, cargado: 0, verificado: 0, observado: 0, opcional: 0 };
    const addSlots = (slots: SunatInboxCaptureSlot[]) => {
      const p = countMailboxWeekProgress(slots);
      acc.total += p.total;
      acc.pendiente += p.pendiente;
      acc.cargado += p.cargado;
      acc.verificado += p.verificado;
      acc.observado += p.observado;
      acc.opcional += p.opcional;
    };
    if (scope === 'month') {
      for (const row of monthRows) {
        if (row.no_corresponde || row.suspendida) continue;
        for (const slots of Object.values(row.weeks)) addSlots(slots);
      }
    } else {
      for (const row of rows) if (!row.no_corresponde && !row.suspendida) addSlots(row.slots);
    }
    return acc;
  }, [rows, monthRows, scope]);

  useEffect(() => {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.set('period_ym', periodYm);
        next.set('week_start', weekStart);
        next.set('scope', scope);
        return next;
      },
      { replace: true },
    );
  }, [periodYm, weekStart, scope, setSearchParams]);

  const handlePeriodChange = (nextPeriod: string) => {
    setPeriodYm(nextPeriod);
    setWeekStart(defaultWeekStartForPeriod(nextPeriod));
  };

  const load = useCallback(async () => {
    try {
      setLoading(true);
      setError('');
      const qParam = debouncedQ.trim().length >= 2 ? debouncedQ.trim() : undefined;
      if (scope === 'month') {
        const res = await sunatInboxService.listMonth({
          period_ym: periodYm,
          q: qParam,
          status: statusFilter || undefined,
          assistant_user_id: filterAssistantId ?? undefined,
          supervisor_user_id: filterSupervisorId ?? undefined,
          page,
          per_page: perPage,
        });
        setMeta(res.meta);
        setMonthRows(res.data ?? []);
        setRows([]);
        setTotal(res.pagination?.total ?? 0);
      } else {
        const res = await sunatInboxService.list({
          period_ym: periodYm,
          week_start: weekStart,
          q: qParam,
          status: statusFilter || undefined,
          assistant_user_id: filterAssistantId ?? undefined,
          supervisor_user_id: filterSupervisorId ?? undefined,
          page,
          per_page: perPage,
          notif_sin_leer: soloSinLeer ? '1' : undefined,
        });
        setMeta(res.meta);
        setRows(res.data ?? []);
        setMonthRows([]);
        setTotal(res.pagination?.total ?? 0);
        if (res.meta?.week_start && res.meta.week_start !== weekStart) {
          setWeekStart(res.meta.week_start);
        }
      }
    } catch (err) {
      console.error(err);
      setError(extractApiErrorMessage(err, 'No se pudo cargar el Buzón SOL.'));
      setRows([]);
      setMonthRows([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [scope, periodYm, weekStart, debouncedQ, statusFilter, filterAssistantId, filterSupervisorId, page, perPage, soloSinLeer]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    setPage(1);
  }, [periodYm, weekStart, debouncedQ, statusFilter, filterAssistantId, filterSupervisorId, scope, soloSinLeer]);

  const detailLink = (companyId: number) => {
    const path = `${activityModulePath(workspace, 'sunat-inbox')}/${companyId}`;
    return `${path}?period_ym=${encodeURIComponent(periodYm)}&week_start=${encodeURIComponent(weekStart)}`;
  };

  const openSunat = async (companyId: number) => {
    try {
      setSunatRow(await companyAccessCredentialsService.get(companyId));
    } catch (err) {
      notify.error('No se pudo abrir SUNAT', extractApiErrorMessage(err, 'No se pudo leer la clave SOL de la empresa.'));
    }
  };

  /** Entra a SOL y actualiza lo leído de una empresa (cierra la sesión que la persona tenga abierta en SUNAT). */
  const syncBuzon = async (companyId: number, companyName: string) => {
    setSyncingId(companyId);
    const task = startTask({
      tool: 'buzon',
      toolLabel: 'Buzón SOL',
      companyId,
      companyName,
      detail: 'Actualizando lo leído',
      href: activityModulePath(workspace, 'sunat-inbox'),
    });
    try {
      await sunatBuzonService.sync(companyId);
      finishTask(task.id, { summary: 'Buzón actualizado' });
      emitBuzonUpdated();
      await load();
      void notify.success('Buzón actualizado', companyName);
    } catch (err) {
      failTask(task.id, err);
      notify.error('No se pudo actualizar', (err as { message?: string }).message || 'SUNAT no respondió.');
      await load();
    }
  };

  const patchRowSlot = (companyId: number, updatedSlotIndex: number, slotData: SunatInboxListRow['slots'][0]) => {
    setRows((prev) =>
      prev.map((row) => {
        if (row.company_id !== companyId) return row;
        const slots = row.slots.map((s) => (s.slot_index === updatedSlotIndex ? slotData : s));
        return { ...row, slots, summary_status: summarizeMailboxSlots(slots) };
      }),
    );
  };

  const handleUpload = async (companyId: number, slotIndex: number, mailboxType: MailboxType, file: File) => {
    try {
      const slot = await sunatInboxService.uploadCapture(companyId, slotIndex, file, mailboxType, periodYm, weekStart);
      patchRowSlot(companyId, slotIndex, slot);
      notify.success('Archivo subido');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo subir archivo'));
    }
  };

  const handleVerify = async (companyId: number, slotId: number, mailboxType: MailboxType) => {
    if (!slotId) {
      setVerifyError('No hay slot de captura registrado. Abra el detalle de la empresa primero.');
      return;
    }
    try {
      setVerifyError('');
      const slot = await sunatInboxService.verifyCapture(slotId, mailboxType);
      patchRowSlot(companyId, slot.slot_index, slot);
      notify.success('Buzón verificado');
    } catch (err) {
      const text = extractApiErrorMessage(err, 'No se pudo verificar.');
      setVerifyError(text);
    }
  };

  const handleObserve = async (companyId: number, slotId: number, mailboxType: MailboxType, observation: string) => {
    const slot = await sunatInboxService.observeCapture(slotId, mailboxType, observation);
    patchRowSlot(companyId, slot.slot_index, slot);
    setVerifyError('');
    notify.success('Captura observada: el asistente verá el motivo');
  };

  // Vista "Mes completo": cada celda pertenece a una semana distinta, así que a diferencia de
  // handleUpload/handleVerify (que usan el `weekStart` único de la página), estos reciben la semana
  // de la columna concreta que se editó.
  const patchMonthRowSlot = (
    companyId: number,
    weekStartKey: string,
    updatedSlotIndex: number,
    slotData: SunatInboxCaptureSlot,
  ) => {
    setMonthRows((prev) =>
      prev.map((row) => {
        if (row.company_id !== companyId) return row;
        const weekSlots = (row.weeks[weekStartKey] ?? []).map((s) => (s.slot_index === updatedSlotIndex ? slotData : s));
        return { ...row, weeks: { ...row.weeks, [weekStartKey]: weekSlots } };
      }),
    );
  };

  const handleMonthUpload = async (
    companyId: number,
    weekStartKey: string,
    slotIndex: number,
    mailboxType: MailboxType,
    file: File,
  ) => {
    try {
      const slot = await sunatInboxService.uploadCapture(companyId, slotIndex, file, mailboxType, periodYm, weekStartKey);
      patchMonthRowSlot(companyId, weekStartKey, slotIndex, slot);
      notify.success('Archivo subido');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo subir archivo'));
    }
  };

  const handleMonthVerify = async (companyId: number, weekStartKey: string, slotId: number, mailboxType: MailboxType) => {
    if (!slotId) {
      setVerifyError('No hay slot de captura registrado. Abra el detalle de la empresa primero.');
      return;
    }
    try {
      setVerifyError('');
      const slot = await sunatInboxService.verifyCapture(slotId, mailboxType);
      patchMonthRowSlot(companyId, weekStartKey, slot.slot_index, slot);
      notify.success('Buzón verificado');
    } catch (err) {
      const text = extractApiErrorMessage(err, 'No se pudo verificar.');
      setVerifyError(text);
    }
  };

  const handleMonthObserve = async (companyId: number, weekStartKey: string, slotId: number, mailboxType: MailboxType, observation: string) => {
    const slot = await sunatInboxService.observeCapture(slotId, mailboxType, observation);
    patchMonthRowSlot(companyId, weekStartKey, slot.slot_index, slot);
    setVerifyError('');
    notify.success('Captura observada: el asistente verá el motivo');
  };

  const handleExportExcel = async () => {
    if (exportingExcel) return;
    try {
      setExportingExcel(true);
      setError('');
      const qParam = debouncedQ.trim().length >= 2 ? debouncedQ.trim() : undefined;
      const { meta: exportMeta, data } = await sunatInboxService.fetchExportData({
        period_ym: periodYm,
        week_start: scope === 'week' ? weekStart : undefined,
        q: qParam,
        status: statusFilter || undefined,
        assistant_user_id: filterAssistantId ?? undefined,
        supervisor_user_id: filterSupervisorId ?? undefined,
        scope,
      });
      await exportSunatInboxReportExcel({
        periodYm,
        weeks: exportMeta.weeks,
        rows: data,
        capturesPerWeek: exportMeta.captures_per_week,
        workspace,
        scope,
      });
      notify.success('Excel generado');
    } catch (err) {
      const text = extractApiErrorMessage(err, 'No se pudo exportar a Excel.');
      setError(text);
    } finally {
      setExportingExcel(false);
    }
  };

  const slotIndices = useMemo(
    () => Array.from({ length: capturesPerWeek }, (_, i) => i + 1),
    [capturesPerWeek],
  );

  const fixedColSpan = 7;
  const soloSunafil = (slots: SunatInboxCaptureSlot[]) => slots.length > 0 && slots.every((s) => !!s.sunat.buzon);
  const weekNarrow = rows.length > 0 && rows.every((r) => soloSunafil(r.slots));
  const monthNarrow = (ws: string) => monthRows.length > 0 && monthRows.every((r) => soloSunafil(r.weeks[ws] ?? []));
  const slotTd = (narrow: boolean) =>
    `px-2 py-2 text-sm text-slate-700 border-t border-slate-100 align-top ${narrow ? 'min-w-[18.5rem] w-[18.5rem]' : 'min-w-[36.5rem] w-[36.5rem]'}`;
  const buzonCols = showBuzon ? DAY_NAMES.length + 1 : 0;
  // Desde que SUNAT se mide con el buzón, su estado va en el bloque SUNAT y las cargas son solo de SUNAFIL.
  const sunatState = rows.some((r) => r.slots.some((s) => !!s.sunat.buzon));
  const sunatCols = buzonCols + (showBuzon ? 1 : 0) + (sunatState ? 1 : 0);
  const headRows = sunatCols > 0 ? 2 : 1;
  const totalCols = scope === 'month' ? fixedColSpan + weekOptions.length * capturesPerWeek : fixedColSpan + sunatCols + capturesPerWeek;

  return (
    <div className={PAGE_WORKSPACE_CLASS}>
      <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
        <div>
          <PageHeading hint={`SUNAT se controla con las notificaciones del buzón (por día) y SUNAFIL con la captura. Semana laborable lun–sáb; ${capturesPerWeek} carga${capturesPerWeek === 1 ? '' : 's'} por semana en Ajustes.`}>Buzón SOL SUNAT – SUNAFIL</PageHeading>
        </div>
        <Link to={homePath} className="text-primary-700 text-sm font-medium hover:underline shrink-0 whitespace-nowrap">
          ← Volver
        </Link>
      </div>

      <div className="flex flex-wrap items-end gap-3 bg-white rounded-xl border border-slate-200 p-3 shadow-sm">
        <ActivityPeriodFilter value={periodYm} onChange={handlePeriodChange} />
        <div className="min-w-[11rem]">
          <label className="block text-xs font-medium text-slate-500 mb-1">Vista</label>
          <div className="inline-flex w-full rounded-lg border border-slate-300 overflow-hidden text-sm">
            <button
              type="button"
              onClick={() => setScope('week')}
              className={`flex-1 whitespace-nowrap px-3 py-2 font-medium transition-colors ${
                scope === 'week' ? 'bg-primary-600 text-white' : 'bg-white text-slate-600 hover:bg-slate-50'
              }`}
            >
              Semana
            </button>
            <button
              type="button"
              onClick={() => setScope('month')}
              className={`flex-1 whitespace-nowrap px-3 py-2 font-medium border-l border-slate-300 transition-colors ${
                scope === 'month' ? 'bg-primary-600 text-white' : 'bg-white text-slate-600 hover:bg-slate-50'
              }`}
            >
              Mes
            </button>
          </div>
        </div>
        {scope === 'week' ? (
          <div className="min-w-[14rem]">
            <label className="block text-xs font-medium text-slate-500 mb-1">Semana</label>
            <select
              value={weekStart}
              onChange={(e) => setWeekStart(e.target.value)}
              className="w-full px-3 py-2 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500"
            >
              {(weekOptions.length ? weekOptions : [{ week_start: weekStart, week_index: 1, label: 'Semana 1' }]).map((w) => (
                <option key={w.week_start} value={w.week_start}>
                  {formatWeekOptionLabel(w)}
                </option>
              ))}
            </select>
          </div>
        ) : null}
        <div className="flex-1 min-w-[200px]">
          <label className="block text-xs font-medium text-slate-500 mb-1">Buscar</label>
          <input
            type="text"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="RUC o razón social (mín. 2 caracteres)…"
            className="w-full px-3 py-2 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500"
          />
        </div>
        <ActivityOwnerFilters
          assistantId={filterAssistantId}
          supervisorId={filterSupervisorId}
          onAssistantChange={setFilterAssistantId}
          onSupervisorChange={setFilterSupervisorId}
        />
        <div className="min-w-[12rem]">
          <label className="block text-xs font-medium text-slate-500 mb-1">Filtrar empresas</label>
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="w-full px-3 py-2 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500"
          >
            {MAILBOX_LIST_STATUS_FILTER.map((opt) => (
              <option key={opt.value || 'all'} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>
        {showBuzon ? (
          <label className="flex items-center gap-2 py-2 text-sm text-slate-700 whitespace-nowrap">
            <input type="checkbox" checked={soloSinLeer} onChange={(e) => setSoloSinLeer(e.target.checked)} className="h-4 w-4 rounded border-slate-300" />
            Solo con notificaciones sin leer
          </label>
        ) : null}
        {!loading && weekProgress.total > 0 ? (
          <div className="rounded-lg border border-slate-200 bg-slate-50/80 px-3 py-2 shrink-0 min-w-[11rem]">
            <p className="text-2xs font-semibold uppercase tracking-wide text-slate-500">Buzones (página)</p>
            <p className="text-xs text-slate-700 mt-0.5 tabular-nums leading-snug">
              <span className="text-primary-700">{weekProgress.verificado} verif.</span>
              {' · '}
              <span className="text-blue-700">{weekProgress.cargado} por verif.</span>
              {' · '}
              <span className="text-slate-600">{weekProgress.pendiente} pend.</span>
              {weekProgress.observado > 0 ? (
                <span className="text-orange-700">
                  {' · '}
                  {weekProgress.observado} obs.
                </span>
              ) : null}
              {weekProgress.opcional > 0 ? (
                <span
                  className="text-slate-400"
                  title="Cargas de más que permite la grilla pero que no tienen plazo en el calendario: no cuentan como obligación ni como vencidas."
                >
                  {' · '}
                  {weekProgress.opcional} opcionales
                </span>
              ) : null}
            </p>
          </div>
        ) : null}
        <div className="flex shrink-0 items-baseline gap-2 rounded-lg border border-slate-200 bg-slate-50/80 px-3 py-1.5">
          <p className="text-2xs font-semibold uppercase tracking-wide text-slate-500">Empresas</p>
          <p className="text-base font-semibold text-slate-800 tabular-nums leading-tight">{loading ? '—' : total}</p>
        </div>
        <button
          type="button"
          onClick={() => void handleExportExcel()}
          disabled={loading || exportingExcel}
          className="inline-flex items-center gap-2 px-4 py-2 rounded-lg border border-primary-200 bg-primary-50 text-primary-800 text-sm font-medium hover:bg-primary-100 disabled:opacity-50 shrink-0"
        >
          <i className={`fas ${exportingExcel ? 'fa-spinner fa-spin' : 'fa-file-excel'} text-xs`} aria-hidden />
          Excel {scope === 'month' ? '(mes completo)' : '(semana)'}
        </button>
      </div>

      {verifyError ? (
        <Alert variant="error">{verifyError}</Alert>
      ) : null}


      {error ? (
        <Alert variant="error">{error}</Alert>
      ) : null}
      {showBuzon && buzon.error ? <Alert variant="error">{buzon.error}</Alert> : null}
      <LongTaskPanel task={syncTask} title="Actualizando lo leído en SUNAT" hint="Entra a SOL con la clave de la empresa. Si la tiene abierta en SUNAT, esa sesión se cerrará." />

      {/*
        La tabla es su PROPIO panel de scroll (alto acotado + overflow-auto), en vez de dejar
        que <main> (la página completa) haga el scroll vertical de la tabla en sí. En cuanto un
        contenedor tiene `overflow-x: auto`, el navegador fuerza también su `overflow-y` a
        comportarse como `auto` — aunque no se haya pedido — y ESE contenedor pasa a ser el
        ancestro de scroll que usa `position: sticky`, no <main>. La página en sí sigue siendo
        scroll normal de <main> — la paginación queda después de la tabla, dentro de ese scroll,
        no fija a la vista. Ver Pdt601ListPage.tsx para más detalle.
      */}
      <div className="bg-white rounded-xl border border-slate-200 shadow-sm max-w-full overflow-clip">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-2 border-b border-slate-100 bg-slate-50/80 text-xs text-slate-600">
          <span>{contextLabel}</span>
          {showBuzon && buzon.week ? (
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="font-semibold">Notificaciones SUNAT:</span>
              <span className="inline-flex items-center gap-1">
                <span className="h-2.5 w-2.5 rounded-full bg-red-600" aria-hidden />
                sin leer
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="h-2.5 w-2.5 rounded-full bg-emerald-300" aria-hidden />
                leídas
              </span>
              <span>
                cuentan desde el {shortDay(buzon.week.meta.control_desde)}/{buzon.week.meta.control_desde.slice(0, 4)}
              </span>
              {!buzon.week.meta.from_calendar ? <span>sin fechas en el calendario: cortes miércoles y sábado 10:30</span> : null}
            </span>
          ) : null}
        </div>
        <div className="overflow-auto max-w-full max-h-[75vh] custom-scrollbar">
          <table className="w-max min-w-full text-left table-auto">
            {scope === 'week' ? (
              <>
                <thead style={{ position: 'sticky', top: 0, zIndex: Z_HEAD_ROW }}>
                  <tr className="bg-slate-50">
                    {(['code', 'dig', 'name', 'ruc', 'assistant'] as const).map((col) => (
                      <th key={col} rowSpan={headRows} className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle(col)}>
                        {ID_LABELS[col]}
                      </th>
                    ))}
                    <th rowSpan={headRows} className={TH}>Acciones</th>
                    <th rowSpan={headRows} className={TH}>Resumen</th>
                    {sunatCols > 0 ? (
                      <th colSpan={sunatCols} className="border-x border-sky-200 bg-sky-50 px-2 py-1.5 text-center text-xs font-semibold uppercase text-sky-800">
                        Notificaciones SUNAT
                      </th>
                    ) : null}
                    {slotIndices.map((idx) => (
                      <MailboxCaptureSlotHeader key={idx} rowSpan={headRows} slotIndex={idx} totalSlots={capturesPerWeek} narrow={weekNarrow} prefix={sunatState ? 'SUNAFIL' : undefined} />
                    ))}
                  </tr>
                  {sunatCols > 0 ? (
                    <tr className="bg-sky-50">
                      {showBuzon
                        ? dates.map((d, i) => (
                            <th key={d} className={`${TH_DAY} ${d === today ? 'bg-primary-100 text-primary-800' : ''}`}>
                              {DAY_NAMES[i]}
                              {buzon.week?.meta.cuts?.some((c) => c.date === d) ? (
                                <i className="fas fa-flag ml-1 text-amber-500" title="Día de corte" aria-label="día de corte" />
                              ) : null}
                              <span className="block font-normal">{shortDay(d)}</span>
                            </th>
                          ))
                        : null}
                      {showBuzon ? (
                        <th className={TH_DAY} title="Sin leer de semanas anteriores">
                          Anteriores
                        </th>
                      ) : null}
                      {sunatState ? <th className={TH}>Estado</th> : null}
                      {showBuzon ? <th className={TH}>Buzón</th> : null}
                    </tr>
                  ) : null}
                </thead>
                <tbody>
                  {loading && rows.length === 0 ? (
                    <tr>
                      <td colSpan={totalCols} className="px-4 py-8 text-center text-slate-500 text-sm">
                        <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
                        Cargando…
                      </td>
                    </tr>
                  ) : rows.length === 0 ? (
                    <tr>
                      <td colSpan={totalCols} className="px-4 py-8 text-center text-slate-500 text-sm">
                        No hay empresas para mostrar.
                      </td>
                    </tr>
                  ) : (
                    rows.map((row) => {
                      const notif = buzon.rows.get(row.company_id);
                      const sinDatos = !!notif && !notif.synced && !notif.antiguas && [...notif.days, notif.anteriores].every((d) => d.leidas + d.no_leidas === 0);
                      const abrirDia = (title: string, day: BuzonModalData['day']) =>
                        setBuzonModal({ companyId: row.company_id, company: row.business_name, title, day });
                      return (
                      <tr key={row.company_id} className="group hover:bg-slate-50/80">
                        <td className={`${TD} font-mono bg-white group-hover:bg-slate-50`} style={frozenIdBodyCellStyle('code')}>
                          {row.code || '—'}
                        </td>
                        <td className={`${TD} bg-white group-hover:bg-slate-50`} style={frozenIdBodyCellStyle('dig')}>
                          {row.dig || '—'}
                        </td>
                        <td
                          className={`${TD} font-medium bg-white group-hover:bg-slate-50 truncate`}
                          style={frozenIdBodyCellStyle('name')}
                          title={row.business_name}
                        >
                          {row.business_name || '—'}
                        </td>
                        <td
                          className={`${TD} font-mono whitespace-nowrap bg-white group-hover:bg-slate-50`}
                          style={frozenIdBodyCellStyle('ruc')}
                        >
                          {row.ruc || '—'}
                        </td>
                        <td className={`${TD} bg-white group-hover:bg-slate-50`} style={frozenIdBodyCellStyle('assistant')} title={row.assistant_username}>
                          <span className="block truncate">{row.assistant_username || '—'}</span>
                        </td>
                        <td className={TD}>
                          <div className="flex items-center gap-1.5">
                            {row.suspendida || row.no_corresponde ? (
                              <LockedRowAction suspendida={row.suspendida} />
                            ) : (
                              <RowActionLink to={detailLink(row.company_id)} icon="fa-eye" label="Detalle" />
                            )}
                            <SuspendCompanyAction
                              companyId={row.company_id}
                              companyName={row.business_name}
                              periodYm={periodYm}
                              suspendida={!!row.suspendida}
                              onChanged={() => void load()}
                            />
                            {!row.suspendida ? (
                              <NotApplicableAction
                                activity="sunat_inbox"
                                companyId={row.company_id}
                                companyName={row.business_name}
                                periodYm={periodYm}
                                marked={!!row.no_corresponde}
                                onChanged={() => void load()}
                              />
                            ) : null}
                          </div>
                        </td>
                        <td className={TD}>
                          {/* Suspendida es un overlay global del periodo (§5.9.7/§5.9.8), no un
                              estado más del buzón — pisa el label/color acá en vez de mostrarse
                              aparte junto a la razón social (mismo criterio que Detracciones y
                              Preliminar de Ventas). */}
                          <span
                            className={`inline-block whitespace-nowrap px-2 py-0.5 rounded-full text-xs font-medium ${
                              row.suspendida
                                ? 'bg-purple-100 text-purple-900'
                                : row.no_corresponde
                                  ? 'bg-slate-200 text-slate-700'
                                  : mailboxStatusBadgeClass(row.summary_status)
                            }`}
                          >
                            {row.suspendida ? 'Suspendida' : row.no_corresponde ? 'No corresponde' : mailboxStatusLabel(row.summary_status)}
                          </span>
                        </td>
                        {!showBuzon ? null : sinDatos ? (
                          <td colSpan={buzonCols} className={`${TD_DAY} text-xs text-amber-700 whitespace-nowrap`}>
                            {notif?.sync_error}
                          </td>
                        ) : (
                          <>
                            {dates.map((d, i) => (
                              <td key={d} className={`${TD_DAY} ${d === today ? 'bg-primary-50/40' : ''}`}>
                                {notif ? (
                                  <BuzonDayCell day={notif.days[i]} onOpen={() => abrirDia(`Notificaciones del ${DAY_NAMES[i]} ${shortDay(d)}`, notif.days[i])} />
                                ) : (
                                  <span className="text-slate-300">…</span>
                                )}
                              </td>
                            ))}
                            <td className={TD_DAY}>
                              {notif ? <BuzonDayCell day={notif.anteriores} onOpen={() => abrirDia('Sin leer de semanas anteriores', notif.anteriores)} /> : null}
                              {notif && notif.antiguas > 0 ? (
                                <span className="block text-2xs text-slate-400 whitespace-nowrap" title="Sin leer publicadas antes del inicio del control: no cuentan">
                                  +{notif.antiguas} antiguas
                                </span>
                              ) : null}
                              {notif?.last_sync_at ? (
                                <span
                                  className={`block text-2xs whitespace-nowrap ${notif.sync_error ? 'text-amber-700' : 'text-slate-400'}`}
                                  title={notif.sync_error || `Sincronizado con SUNAT: ${formatDateTime(notif.last_sync_at)}`}
                                >
                                  al {formatDateTime(notif.last_sync_at).slice(0, 5)}
                                </span>
                              ) : null}
                            </td>
                          </>
                        )}
                        {sunatState ? (
                          <td className={TD}>
                            <BuzonSlotStates slots={row.slots} />
                          </td>
                        ) : null}
                        {showBuzon ? (
                          <td className={TD}>
                            <div className="flex items-center gap-1.5">
                                <button
                                  type="button"
                                  onClick={() => void openSunat(row.company_id)}
                                  title="Ingresar a SUNAT para leer las notificaciones"
                                  aria-label={`Ingresar a SUNAT: ${row.business_name}`}
                                  className="h-8 w-8 shrink-0 rounded-lg border border-slate-200 text-primary-700 hover:bg-primary-50"
                                >
                                  <i className="fas fa-external-link-alt text-xs" aria-hidden />
                                </button>
                                <button
                                  type="button"
                                  onClick={() => void syncBuzon(row.company_id, row.business_name)}
                                  disabled={syncTask?.status === 'running'}
                                  title="Actualizar lo leído"
                                  aria-label={`Actualizar lo leído: ${row.business_name}`}
                                  className="h-8 w-8 shrink-0 rounded-lg border border-slate-200 text-slate-600 hover:bg-slate-100 disabled:opacity-40"
                                >
                                  <i className={`fas fa-sync-alt text-xs ${syncTask?.status === 'running' && syncingId === row.company_id ? 'fa-spin' : ''}`} aria-hidden />
                                </button>
                            </div>
                          </td>
                        ) : null}
                        {(row.suspendida || row.no_corresponde) && !hasCaptureFiles(row.slots) ? (
                          <td colSpan={capturesPerWeek} className="px-3 py-3 text-sm text-slate-400 border-t border-slate-100">
                            {row.suspendida ? 'Suspendida' : 'No corresponde'} en este periodo
                          </td>
                        ) : slotIndices.map((idx) => {
                          const slot = row.slots.find((s) => s.slot_index === idx) ?? EMPTY_SLOT_FALLBACK(idx);
                          return (
                            <td key={idx} className={slotTd(weekNarrow)}>
                              <MailboxCaptureSlotCell
                                slot={slot}
                                canUpload={canUpload && !row.suspendida && !row.no_corresponde}
                                canVerify={canVerify && !row.suspendida && !row.no_corresponde}
                                uploadKey={`${row.company_id}-${weekStart}`}
                                showBuzonNote={false}
                                onUpload={(slotIndex, mailboxType, file) =>
                                  handleUpload(row.company_id, slotIndex, mailboxType, file)
                                }
                                onVerify={(slotId, mailboxType) =>
                                  handleVerify(row.company_id, slotId, mailboxType)
                                }
                                onObserve={(slotId, mailboxType, observation) =>
                                  handleObserve(row.company_id, slotId, mailboxType, observation)
                                }
                              />
                            </td>
                          );
                        })}
                      </tr>
                      );
                    })
                  )}
                </tbody>
              </>
            ) : (
              <>
                <thead>
                  <tr className="bg-slate-50" style={{ position: 'sticky', top: 0, zIndex: Z_HEAD_ROW1 }}>
                    <th rowSpan={2} className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('code')}>Código</th>
                    <th rowSpan={2} className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('dig')}>Dígito</th>
                    <th rowSpan={2} className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('name')}>Razón social</th>
                    <th rowSpan={2} className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('ruc')}>RUC</th>
                    <th rowSpan={2} className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('assistant')}>Asistente</th>
                    <th rowSpan={2} className={TH}>Acciones</th>
                    <th rowSpan={2} className={TH}>Resumen (mes)</th>
                    {weekOptions.map((w, i) => (
                      <th
                        key={w.week_start}
                        ref={i === 0 ? headRow1Ref : undefined}
                        colSpan={capturesPerWeek}
                        className="px-2 py-2.5 text-center text-xs font-semibold uppercase text-slate-500 whitespace-nowrap border-l border-slate-200"
                      >
                        {formatWeekOptionLabel(w)}
                      </th>
                    ))}
                  </tr>
                  <tr className="bg-slate-50" style={{ position: 'sticky', top: headRow1H, zIndex: Z_HEAD_ROW }}>
                    {weekOptions.flatMap((w) =>
                      slotIndices.map((idx) => (
                        <MailboxCaptureSlotHeader key={`${w.week_start}-${idx}`} slotIndex={idx} totalSlots={capturesPerWeek} narrow={monthNarrow(w.week_start)} />
                      )),
                    )}
                  </tr>
                </thead>
                <tbody>
                  {loading && monthRows.length === 0 ? (
                    <tr>
                      <td colSpan={totalCols} className="px-4 py-8 text-center text-slate-500 text-sm">
                        <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
                        Cargando…
                      </td>
                    </tr>
                  ) : monthRows.length === 0 ? (
                    <tr>
                      <td colSpan={totalCols} className="px-4 py-8 text-center text-slate-500 text-sm">
                        No hay empresas para mostrar.
                      </td>
                    </tr>
                  ) : (
                    monthRows.map((row) => {
                      const monthSummary = summarizeMailboxSlots(Object.values(row.weeks).flat());
                      return (
                        <tr key={row.company_id} className="group hover:bg-slate-50/80">
                          <td className={`${TD} font-mono bg-white group-hover:bg-slate-50`} style={frozenIdBodyCellStyle('code')}>
                            {row.code || '—'}
                          </td>
                          <td className={`${TD} bg-white group-hover:bg-slate-50`} style={frozenIdBodyCellStyle('dig')}>
                            {row.dig || '—'}
                          </td>
                          <td
                            className={`${TD} font-medium bg-white group-hover:bg-slate-50 truncate`}
                            style={frozenIdBodyCellStyle('name')}
                            title={row.business_name}
                          >
                            {row.business_name || '—'}
                          </td>
                          <td
                            className={`${TD} font-mono whitespace-nowrap bg-white group-hover:bg-slate-50`}
                            style={frozenIdBodyCellStyle('ruc')}
                          >
                            {row.ruc || '—'}
                          </td>
                          <td className={`${TD} bg-white group-hover:bg-slate-50`} style={frozenIdBodyCellStyle('assistant')} title={row.assistant_username}>
                            <span className="block truncate">{row.assistant_username || '—'}</span>
                          </td>
                          <td className={TD}>
                            <div className="flex items-center gap-1.5">
                              {row.suspendida || row.no_corresponde ? (
                                <LockedRowAction suspendida={row.suspendida} />
                              ) : (
                                <RowActionLink to={detailLink(row.company_id)} icon="fa-eye" label="Detalle" />
                              )}
                              <SuspendCompanyAction
                                companyId={row.company_id}
                                companyName={row.business_name}
                                periodYm={periodYm}
                                suspendida={!!row.suspendida}
                                onChanged={() => void load()}
                              />
                              {!row.suspendida ? (
                                <NotApplicableAction
                                  activity="sunat_inbox"
                                  companyId={row.company_id}
                                  companyName={row.business_name}
                                  periodYm={periodYm}
                                  marked={!!row.no_corresponde}
                                  onChanged={() => void load()}
                                />
                              ) : null}
                            </div>
                          </td>
                          <td className={TD}>
                            <span
                              className={`inline-block whitespace-nowrap px-2 py-0.5 rounded-full text-xs font-medium ${
                                row.suspendida
                                  ? 'bg-purple-100 text-purple-900'
                                  : row.no_corresponde
                                    ? 'bg-slate-200 text-slate-700'
                                    : mailboxStatusBadgeClass(monthSummary)
                              }`}
                            >
                              {row.suspendida ? 'Suspendida' : row.no_corresponde ? 'No corresponde' : mailboxStatusLabel(monthSummary)}
                            </span>
                          </td>
                          {(row.suspendida || row.no_corresponde) && !hasCaptureFiles(Object.values(row.weeks).flat()) ? (
                            <td colSpan={weekOptions.length * capturesPerWeek} className="px-3 py-3 text-sm text-slate-400 border-t border-slate-100">
                              {row.suspendida ? 'Suspendida' : 'No corresponde'} en este periodo
                            </td>
                          ) : weekOptions.flatMap((w) => {
                            const weekSlots = row.weeks[w.week_start] ?? [];
                            return slotIndices.map((idx) => {
                              const slot = weekSlots.find((s) => s.slot_index === idx) ?? EMPTY_SLOT_FALLBACK(idx);
                              return (
                                <td
                                  key={`${w.week_start}-${idx}`}
                                  className={slotTd(monthNarrow(w.week_start))}
                                >
                                  <MailboxCaptureSlotCell
                                    slot={slot}
                                    canUpload={canUpload && !row.suspendida && !row.no_corresponde}
                                    canVerify={canVerify && !row.suspendida && !row.no_corresponde}
                                    uploadKey={`${row.company_id}-${w.week_start}`}
                                    onUpload={(slotIndex, mailboxType, file) =>
                                      handleMonthUpload(row.company_id, w.week_start, slotIndex, mailboxType, file)
                                    }
                                    onVerify={(slotId, mailboxType) =>
                                      handleMonthVerify(row.company_id, w.week_start, slotId, mailboxType)
                                    }
                                    onObserve={(slotId, mailboxType, observation) =>
                                      handleMonthObserve(row.company_id, w.week_start, slotId, mailboxType, observation)
                                    }
                                  />
                                </td>
                              );
                            });
                          })}
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </>
            )}
          </table>
        </div>
      </div>

      <Pagination
        page={page}
        perPage={perPage}
        total={total}
        onPageChange={setPage}
        onPerPageChange={(next) => {
          setPerPage(next);
          setPage(1);
        }}
      />

      <NotApplicableCarryOver activity="sunat_inbox" periodYm={periodYm} onApplied={() => void load()} />
      {buzonModal ? <BuzonNotificationsModal modal={buzonModal} onClose={() => setBuzonModal(null)} /> : null}
      {sunatRow ? <SunatAccessModal row={sunatRow} onClose={() => setSunatRow(null)} /> : null}
    </div>
  );
};

export default SunatInboxListPage;

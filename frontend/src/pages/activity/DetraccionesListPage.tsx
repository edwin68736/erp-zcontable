import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import Pagination from '../../components/Pagination';
import ActivityPeriodFilter from '../../components/activity/ActivityPeriodFilter';
import DetraccionesRowActions from '../../components/activity/DetraccionesRowActions';
import { RowActionLink } from '../../components/activity/RowActionLink';
import ActivityOwnerFilters from '../../components/activity/ActivityOwnerFilters';
import SuspendCompanyAction from '../../components/activity/SuspendCompanyAction';
import NotApplicableAction from '../../components/activity/NotApplicableAction';
import LockedRowAction from '../../components/activity/LockedRowAction';
import NotApplicableCarryOver from '../../components/activity/NotApplicableCarryOver';
import SuspensionCarryOverModal from '../../components/activity/SuspensionCarryOverModal';
import {
  formatStoredAt,
  DETRACCIONES_STATUS_FILTER,
} from '../../components/activity/detraccionesConfig';
import {
  timelinessBadgeClass,
  timelinessLabel,
  timelinessRowBorderClass,
} from '../../components/activity/timelinessConfig';
import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import {
  activityModulePath,
  workspaceHomePath,
  type ActivityWorkspace,
} from '../../navigation/activityRoutes';
import { auth } from '../../services/auth';
import { P } from '../../rbac/codes';
import {
  detraccionesService,
  type DetraccionesListRow,
  type SuspensionCarryOverRow,
} from '../../services/detracciones';
import { previousMonthPeriodYM } from '../../utils/supervisorLabels';
import { extractApiErrorMessage } from '../../utils/apiError';
import { exportDetraccionesReportExcel } from '../../utils/detraccionesExcelExport';
import { Z_HEAD_ROW, frozenIdBodyCellStyle, frozenIdHeadCellStyle } from '../../components/activity/stickyTable';
import PageHeading from '../../components/ui/PageHeading';
import { formatDateTime } from '../../utils/format';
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

type DetraccionesListPageProps = {
  workspace: ActivityWorkspace;
};

const TH = 'px-4 py-3 text-left text-xs font-semibold uppercase text-slate-500 whitespace-nowrap';
const TD = 'px-4 py-3 text-sm text-slate-700 border-t border-slate-100';

const DetraccionesListPage = ({ workspace }: DetraccionesListPageProps) => {
  const homePath = workspaceHomePath(workspace);
  const [searchParams, setSearchParams] = useSearchParams();
  // Las detracciones se registran "pasando el mes": en noviembre se trabaja octubre.
  const initialPeriod = searchParams.get('period_ym') || previousMonthPeriodYM();

  const canUpload = useMemo(
    () => workspace === 'assistant' && auth.hasPermission(P.supervisorsAttachmentsUpload),
    [workspace],
  );
  const canVerify = useMemo(
    () => workspace === 'supervisor' && auth.hasPermission(P.supervisorsDeclarationsApprove),
    [workspace],
  );
  // «Sin clave» / «No corresponde»: permiso propio, lo pueden tener el asistente y el supervisor (no depende de la pantalla).
  const canSetStatus = useMemo(() => auth.hasPermission(P.supervisorsDetraccionesMarkStatus), []);

  const [periodYm, setPeriodYm] = useState(initialPeriod);
  const [q, setQ] = useState('');
  const debouncedQ = useDebouncedValue(q, 400);
  const [statusFilter, setStatusFilter] = useState('');
  const [filterAssistantId, setFilterAssistantId] = useState<number | null>(null);
  const [filterSupervisorId, setFilterSupervisorId] = useState<number | null>(null);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [rows, setRows] = useState<DetraccionesListRow[]>([]);
  // El mes en curso y los futuros se pueden mirar pero no cargar, marcar ni verificar nada.
  const [periodEnabled, setPeriodEnabled] = useState(true);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [exportingExcel, setExportingExcel] = useState(false);

  // Modal de arrastre de suspensión entre periodos (§5.9.9) — "cualquier usuario" puede resolverlo
  // (§5.9.9.3), así que no se acota a canVerify/canUpload.
  const [carryOverCompanies, setCarryOverCompanies] = useState<SuspensionCarryOverRow[]>([]);
  const [carryOverOpen, setCarryOverOpen] = useState(false);
  const [carryOverSaving, setCarryOverSaving] = useState(false);
  const [carryOverError, setCarryOverError] = useState('');

  useEffect(() => {
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.set('period_ym', periodYm);
        return next;
      },
      { replace: true },
    );
  }, [periodYm, setSearchParams]);

  const load = useCallback(async () => {
    try {
      setLoading(true);
      setError('');
      const res = await detraccionesService.list({
        period_ym: periodYm,
        q: debouncedQ.trim().length >= 2 ? debouncedQ.trim() : undefined,
        status: statusFilter || undefined,
        assistant_user_id: filterAssistantId ?? undefined,
        supervisor_user_id: filterSupervisorId ?? undefined,
        page,
        per_page: perPage,
      });
      setRows(res.data ?? []);
      setPeriodEnabled(res.period_enabled !== false);
      setTotal(res.pagination?.total ?? 0);
    } catch (err) {
      console.error(err);
      setError(extractApiErrorMessage(err, 'No se pudo cargar Estado cta. detracciones.'));
      setRows([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [periodYm, debouncedQ, statusFilter, filterAssistantId, filterSupervisorId, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    setPage(1);
  }, [periodYm, debouncedQ, statusFilter, filterAssistantId, filterSupervisorId]);

  // Al entrar (o cambiar de periodo), se consulta si hay un arrastre de suspensión sin resolver — si
  // el usuario cierra el modal sin decidir, NO se recuerda acá: la próxima vez que se entre a este
  // periodo (nuevo mount o cambio de periodYm) se vuelve a preguntar, tal como pide §5.9.9.2.
  useEffect(() => {
    let cancelled = false;
    detraccionesService
      .getSuspensionCarryOverStatus(periodYm)
      .then((status) => {
        if (cancelled) return;
        setCarryOverCompanies(status.companies ?? []);
        setCarryOverOpen(status.pending);
        setCarryOverError('');
      })
      .catch((err: unknown) => {
        console.error(err);
        // Silencioso: no bloquea el uso normal del listado si esta consulta falla.
      });
    return () => {
      cancelled = true;
    };
  }, [periodYm]);

  const handleCarryOverConfirm = async (keepSuspendedCompanyIds: number[]) => {
    try {
      setCarryOverSaving(true);
      setCarryOverError('');
      await detraccionesService.applySuspensionCarryOver(periodYm, keepSuspendedCompanyIds);
      void notify.success('Decisión aplicada');
      setCarryOverOpen(false);
      await load();
    } catch (err) {
      // Si ya lo resolvió otro usuario (§5.9.9.4), recargar el estado en vez de reintentar — deja de
      // mostrar el modal porque el backend ya quedó "resuelto".
      setCarryOverError(extractApiErrorMessage(err, 'No se pudo aplicar la decisión.'));
      try {
        const status = await detraccionesService.getSuspensionCarryOverStatus(periodYm);
        setCarryOverCompanies(status.companies ?? []);
        setCarryOverOpen(status.pending);
        if (!status.pending) await load();
      } catch (reloadErr) {
        console.error(reloadErr);
      }
    } finally {
      setCarryOverSaving(false);
    }
  };

  const detailLink = (companyId: number) => {
    const path = `${activityModulePath(workspace, 'detracciones')}/${companyId}`;
    return `${path}?period_ym=${encodeURIComponent(periodYm)}`;
  };

  const handleExportExcel = async () => {
    if (exportingExcel) return;
    try {
      setExportingExcel(true);
      setError('');
      const exportRows = await detraccionesService.fetchExportData({
        period_ym: periodYm,
        q: debouncedQ.trim().length >= 2 ? debouncedQ.trim() : undefined,
        status: statusFilter || undefined,
        assistant_user_id: filterAssistantId ?? undefined,
        supervisor_user_id: filterSupervisorId ?? undefined,
      });
      await exportDetraccionesReportExcel({ periodYm, rows: exportRows, workspace });
      notify.success('Excel generado');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo exportar a Excel.'));
    } finally {
      setExportingExcel(false);
    }
  };

  const handleUpload = async (companyId: number, file: File) => {
    try {
      await detraccionesService.uploadPdf(companyId, periodYm, file);
      void notify.success('Comprobante cargado');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo subir el PDF.'));
      throw err;
    }
  };

  const handleVerify = async (declarationId: number) => {
    try {
      await detraccionesService.verify(declarationId);
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo verificar.'));
      throw err;
    }
  };

  const handleSetStatus = async (
    companyId: number,
    declarationId: number | undefined,
    status: 'sin_clave' | 'no_corresponde',
  ) => {
    try {
      let id = declarationId;
      if (!id) {
        const detail = await detraccionesService.getDetail(companyId, periodYm);
        id = detail.declaration.id;
      }
      await detraccionesService.setSupervisorStatus(id, status);
      void notify.success('Estado actualizado');
    } catch (err) {
      notify.fromMessage('error', extractApiErrorMessage(err, 'No se pudo cambiar el estado.'));
      throw err;
    }
  };

  return (
    <div className={PAGE_WORKSPACE_CLASS}>
      <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
        <div>
          <PageHeading hint="Carga de comprobante PDF por el asistente y verificación por el supervisor.">Estado cta. detracciones SUNAT</PageHeading>
        </div>
        <Link to={homePath} className="text-primary-700 text-sm font-medium hover:underline shrink-0 whitespace-nowrap">
          ← Volver
        </Link>
      </div>

      <div className="flex flex-wrap items-end gap-3 bg-white rounded-xl border border-slate-200 p-3 shadow-sm">
        <ActivityPeriodFilter value={periodYm} onChange={setPeriodYm} />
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
        <div className="min-w-[10rem]">
          <label className="block text-xs font-medium text-slate-500 mb-1">Estado</label>
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="w-full px-3 py-2 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500"
          >
            {DETRACCIONES_STATUS_FILTER.map((opt) => (
              <option key={opt.value || 'all'} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>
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
          Excel
        </button>
      </div>

      {error ? (
        <Alert variant="error">{error}</Alert>
      ) : null}
      {!periodEnabled ? (
        <Alert variant="warning">
          <strong>Periodo {periodYm} aún no habilitado.</strong> Las detracciones se registran «pasando el mes»: solo se puede cargar, marcar o
          verificar información de periodos ya terminados. Este periodo se muestra únicamente para consulta.
        </Alert>
      ) : null}

      {/*
        La tabla es su PROPIO panel de scroll (alto acotado + overflow-auto), en vez de dejar
        que <main> (la página completa) haga el scroll vertical de la tabla en sí. En cuanto un
        contenedor tiene `overflow-x: auto`, el navegador fuerza también su `overflow-y` a
        comportarse como `auto` — aunque no se haya pedido — y ESE contenedor pasa a ser el
        ancestro de scroll que usa `position: sticky`, no <main>. La página en sí sigue siendo
        scroll normal de <main> — la paginación queda después de la tabla, dentro de ese scroll,
        no fija a la vista. Ver Pdt601ListPage.tsx para más detalle.
      */}
      <div className="bg-white rounded-xl border border-slate-200 shadow-sm overflow-clip">
        <div className="overflow-auto max-h-[75vh]">
          <table className="min-w-full w-full text-left">
            <thead>
              <tr className="bg-slate-50" style={{ position: 'sticky', top: 0, zIndex: Z_HEAD_ROW }}>
                <th className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('code')}>Código</th>
                <th className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('dig')}>Dígito</th>
                <th className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('name')}>Razón social</th>
                <th className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('ruc')}>RUC</th>
                <th className={`${TH} bg-slate-50`} style={frozenIdHeadCellStyle('assistant')}>Asistente</th>
                <th className={TH}>Estado</th>
                <th className={TH}>Cumplimiento</th>
                <th className={TH}>Fecha almacenamiento</th>
                <th className={TH} />
              </tr>
            </thead>
            <tbody>
              {loading && rows.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-4 py-8 text-center text-slate-500 text-sm">
                    <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
                    Cargando…
                  </td>
                </tr>
              ) : rows.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-4 py-8 text-center text-slate-500 text-sm">
                    No hay empresas para mostrar.
                  </td>
                </tr>
              ) : (
                rows.map((row) => (
                  <tr
                    key={row.company_id}
                    className={`group hover:bg-slate-50/80 border-l-4 ${timelinessRowBorderClass(row.timeliness?.timeliness)}`}
                  >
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
                      <DetraccionesRowActions
                        row={row}
                        periodYm={periodYm}
                        workspace={workspace}
                        canUpload={canUpload && periodEnabled}
                        canVerify={canVerify && periodEnabled}
                        canSetStatus={canSetStatus && periodEnabled}
                        onUpdated={() => void load()}
                        onUpload={handleUpload}
                        onVerify={handleVerify}
                        onSetStatus={handleSetStatus}
                      />
                    </td>
                    <td className={TD}>
                      <span
                        className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${timelinessBadgeClass(row.timeliness?.timeliness)}`}
                        title={
                          row.timeliness?.due_at
                            ? `Plazo: ${formatDateTime(row.timeliness.due_at)}`
                            : undefined
                        }
                      >
                        {timelinessLabel(row.timeliness?.timeliness)}
                      </span>
                    </td>
                    <td className={`${TD} whitespace-nowrap text-slate-600`}>{formatStoredAt(row.last_stored_at)}</td>
                    <td className={TD}>
                      <div className="flex items-center gap-1.5">
                        {row.suspendida || row.status === 'no_corresponde' ? (
                          <LockedRowAction suspendida={row.suspendida} />
                        ) : (
                          <RowActionLink to={detailLink(row.company_id)} icon="fa-eye" label="Ver" />
                        )}
                        {periodEnabled ? (
                          <SuspendCompanyAction
                            companyId={row.company_id}
                            companyName={row.business_name}
                            periodYm={periodYm}
                            suspendida={!!row.suspendida}
                            onChanged={() => void load()}
                          />
                        ) : null}
                        {periodEnabled && !row.suspendida && ['no_corresponde', 'sin_clave'].includes(row.status) ? (
                          <NotApplicableAction
                            activity="detracciones"
                            companyId={row.company_id}
                            companyName={row.business_name}
                            periodYm={periodYm}
                            marked
                            onChanged={() => void load()}
                          />
                        ) : null}
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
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

      <SuspensionCarryOverModal
        open={carryOverOpen}
        companies={carryOverCompanies}
        saving={carryOverSaving}
        error={carryOverError}
        onClose={() => setCarryOverOpen(false)}
        onConfirm={(ids) => void handleCarryOverConfirm(ids)}
      />

      <NotApplicableCarryOver activity="detracciones" periodYm={periodYm} hold={carryOverOpen} onApplied={() => void load()} />
    </div>
  );
};

export default DetraccionesListPage;

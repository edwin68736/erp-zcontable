import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import IncorporationFormDialog from '../../components/incorporation/IncorporationFormDialog';
import IncorporationGrid from '../../components/incorporation/IncorporationGrid';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { incorporationService, type IncorporationFile, type IncorporationList, type IncorporationPlan, type Responsible } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { notify } from '../../utils/notify';

type StatusFilter = '' | 'en_curso' | 'terminado' | 'abandonado' | 'anulado';

const FILTERS: { key: StatusFilter; label: string; count: keyof IncorporationList['counts'] }[] = [
  { key: '', label: 'Todos', count: 'todos' },
  { key: 'en_curso', label: 'En curso', count: 'en_curso' },
  { key: 'terminado', label: 'Terminados', count: 'terminado' },
  { key: 'abandonado', label: 'Abandonados', count: 'abandonado' },
  { key: 'anulado', label: 'Anulados', count: 'anulado' },
];
const EMPTY_COUNTS: IncorporationList['counts'] = { todos: 0, en_curso: 0, terminado: 0, abandonado: 0, anulado: 0 };

/** Administración → Constitución de empresas: expedientes de cada plan en una grilla tipo Excel (edición por celda, paginada). */
const IncorporationPage = () => {
  const navigate = useNavigate();
  const canManage = auth.hasPermission(P.incorporationManage);
  const me = auth.getUser();

  const [plans, setPlans] = useState<IncorporationPlan[]>([]);
  const [planCode, setPlanCode] = useState('');
  const [responsibles, setResponsibles] = useState<Responsible[]>([]);
  const [files, setFiles] = useState<IncorporationFile[]>([]);
  const [total, setTotal] = useState(0);
  const [counts, setCounts] = useState(EMPTY_COUNTS);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [q, setQ] = useState('');
  const [status, setStatus] = useState<StatusFilter>('');
  const [responsibleId, setResponsibleId] = useState('');
  const [order, setOrder] = useState<'asc' | 'desc'>('desc');
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(50);
  const [saving, setSaving] = useState(0);
  const [form, setForm] = useState(false);

  const plan = useMemo(() => plans.find((p) => p.code === planCode) ?? null, [plans, planCode]);

  useEffect(() => {
    Promise.all([incorporationService.plans(true), incorporationService.responsibles()])
      .then(([p, r]) => {
        setPlans(p);
        setResponsibles(r);
        setPlanCode((cur) => cur || p[0]?.code || '');
        if (p.length === 0) setLoading(false);
      })
      .catch((err) => {
        setError(extractApiErrorMessage(err, 'No se pudieron cargar los planes.'));
        setLoading(false);
      });
  }, []);

  // La búsqueda espera a que se deje de escribir y vuelve a la primera página.
  useEffect(() => {
    const id = window.setTimeout(() => {
      setQ(search.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(id);
  }, [search]);

  const load = useCallback(
    async (silent = false) => {
      if (!planCode) return;
      if (!silent) setLoading(true);
      setError('');
      try {
        const res = await incorporationService.list({
          plan: planCode,
          q: q || undefined,
          status: status || undefined,
          responsible_id: responsibleId ? Number(responsibleId) : undefined,
          order,
          page,
          per_page: perPage,
        });
        setFiles(res.data);
        setTotal(res.total);
        setCounts(res.counts);
        if (res.page !== page) setPage(res.page);
      } catch (err) {
        setError(extractApiErrorMessage(err, 'No se pudo cargar la lista de expedientes.'));
      } finally {
        setLoading(false);
      }
    },
    [planCode, q, status, responsibleId, order, page, perPage],
  );

  useEffect(() => {
    void load();
  }, [load]);

  const filesRef = useRef(files);
  useEffect(() => {
    filesRef.current = files;
  }, [files]);

  const onFileChanged = useCallback(
    (saved: IncorporationFile) => {
      const prev = filesRef.current.find((f) => f.id === saved.id);
      setFiles((cur) => cur.map((f) => (f.id === saved.id ? saved : f)));
      // Si cambió de estado (p. ej. terminó) los contadores y el filtro cambian: se refrescan sin mostrar «Cargando».
      if (prev && prev.status !== saved.status) void load(true);
    },
    [load],
  );

  const reload = useCallback(() => void load(true), [load]);
  const open = useCallback((id: number) => navigate(`/administracion/constitucion-empresas/${id}`), [navigate]);
  const changeFilter = (key: StatusFilter) => {
    setStatus(key);
    setPage(1);
  };

  const gridHeight = 'clamp(340px, calc(100dvh - 400px), 720px)';

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Constitución de empresas</p>
          <PageHeading hint="Cada fila es un expediente. Edite una celda y se guarda sola; pegue un bloque copiado de Excel para cargar varias a la vez. Haga clic en «Ficha» para ver el historial, el solicitante y los otros trámites del cliente.">
            Expedientes
          </PageHeading>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-slate-500" aria-live="polite">
            {saving > 0 ? (
              <>
                <i className="fas fa-spinner fa-spin mr-1" aria-hidden />
                Guardando…
              </>
            ) : (
              <>
                <i className="fas fa-check mr-1 text-emerald-600" aria-hidden />
                Todo guardado
              </>
            )}
          </span>
          {canManage && plan ? (
            <Button onClick={() => setForm(true)}>
              <i className="fas fa-plus mr-1.5" aria-hidden />
              Nuevo expediente
            </Button>
          ) : null}
        </div>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {plans.length === 0 && !loading && !error ? <Alert variant="info">Todavía no hay planes habilitados para constitución de empresas.</Alert> : null}

      {plans.length > 1 ? (
        <div className="flex flex-wrap gap-1.5" role="tablist" aria-label="Plan">
          {plans.map((p) => (
            <button
              key={p.code}
              type="button"
              role="tab"
              aria-selected={p.code === planCode}
              onClick={() => {
                setPlanCode(p.code);
                setPage(1);
                setStatus('');
              }}
              className={`rounded-lg border px-3 py-1.5 text-sm font-medium ${p.code === planCode ? 'border-primary-600 bg-primary-600 text-white' : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'}`}
            >
              {p.name}
            </button>
          ))}
        </div>
      ) : plan ? (
        <p className="text-sm text-slate-600">
          <span className="font-semibold text-slate-800">{plan.name}</span> · {plan.scope}
        </p>
      ) : null}

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative w-full sm:w-72">
          <i className="fas fa-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-xs text-slate-400" aria-hidden />
          <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Buscar razón social, RUC, N.º o solicitante…" aria-label="Buscar expedientes" className="w-full rounded-lg border border-slate-300 bg-white py-2 pl-8 pr-3 text-sm" />
        </div>
        <select value={responsibleId} onChange={(e) => { setResponsibleId(e.target.value); setPage(1); }} aria-label="Filtrar por responsable" className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm">
          <option value="">Todos los responsables</option>
          {responsibles.map((r) => (
            <option key={r.id} value={r.id}>{r.name}</option>
          ))}
        </select>
        <select value={order} onChange={(e) => { setOrder(e.target.value as 'asc' | 'desc'); setPage(1); }} aria-label="Orden" className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm">
          <option value="desc">Más recientes primero</option>
          <option value="asc">Más antiguos primero</option>
        </select>
      </div>

      <div className="flex flex-wrap gap-1.5" role="group" aria-label="Filtrar por estado">
        {FILTERS.map((f) => {
          const active = status === f.key;
          return (
            <button
              key={f.key || 'todos'}
              type="button"
              aria-pressed={active}
              onClick={() => changeFilter(f.key)}
              className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${active ? 'border-primary-600 bg-primary-600 text-white' : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-50'}`}
            >
              {f.label}
              <span className={`ml-1.5 ${active ? 'text-white/80' : 'text-slate-400'}`}>{counts[f.count]}</span>
            </button>
          );
        })}
      </div>

      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white p-1 shadow-sm">
        {plan ? (
          loading ? (
            <div className="flex items-center justify-center text-slate-500" style={{ height: gridHeight }}>
              <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
              Cargando…
            </div>
          ) : files.length === 0 ? (
            <div className="flex items-center justify-center px-4 text-center text-slate-500" style={{ height: 160 }}>
              {counts.todos === 0 ? 'Todavía no hay expedientes en este plan. Use «Nuevo expediente» para abrir el primero.' : 'Ningún expediente coincide con el filtro.'}
            </div>
          ) : (
            <IncorporationGrid
              plan={plan}
              files={files}
              responsibles={responsibles}
              canEdit={canManage}
              height={gridHeight}
              onFileChanged={onFileChanged}
              onReload={reload}
              onOpen={open}
              onSaving={setSaving}
            />
          )
        ) : null}
      </div>

      <Pagination page={page} perPage={perPage} total={total} onPageChange={setPage} onPerPageChange={(n) => { setPerPage(n); setPage(1); }} perPageOptions={[25, 50, 100]} />

      {form && plan ? (
        <IncorporationFormDialog
          plan={plan}
          responsibles={responsibles}
          defaultResponsibleId={responsibles.find((r) => r.id === me?.id)?.id}
          onClose={() => setForm(false)}
          onCreated={(f) => {
            setForm(false);
            void notify.success('Expediente abierto', `Le tocó el N.º ${f.code}`);
            incorporationService.plans(true).then(setPlans).catch(() => undefined);
            void load(true);
          }}
        />
      ) : null}
    </div>
  );
};

export default IncorporationPage;

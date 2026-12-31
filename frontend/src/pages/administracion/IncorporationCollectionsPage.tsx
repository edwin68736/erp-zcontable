import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import PageHeading from '../../components/ui/PageHeading';
import {
  STATUS_LABEL,
  incorporationMoneyService,
  incorporationService,
  type IncorporationFile,
  type IncorporationPlan,
  type Responsible,
} from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { formatMoneyPen } from '../../utils/format';

const FIELD = 'rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

/** Antigüedad del saldo: más de 30 días desde la apertura se marca en rojo, más de 20 en ámbar (mismo semáforo que el plazo). */
const ageClass = (d: number) => (d > 30 ? 'text-red-700 font-semibold' : d > 20 ? 'text-amber-700' : 'text-slate-700');

/** Cobranzas: expedientes vigentes con saldo por cobrar, del más antiguo al más nuevo. Los abandonados y anulados no son deuda. */
const IncorporationCollectionsPage = () => {
  const [plans, setPlans] = useState<IncorporationPlan[]>([]);
  const [responsibles, setResponsibles] = useState<Responsible[]>([]);
  const [plan, setPlan] = useState('');
  const [responsibleId, setResponsibleId] = useState('');
  const [q, setQ] = useState('');
  const [qDebounced, setQDebounced] = useState('');
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(50);
  const [rows, setRows] = useState<IncorporationFile[]>([]);
  const [total, setTotal] = useState(0);
  const [totalBalance, setTotalBalance] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    incorporationService.plans(true).then(setPlans).catch(() => undefined);
    incorporationService.responsibles().then(setResponsibles).catch(() => undefined);
  }, []);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setQDebounced(q);
      setPage(1);
    }, 350);
    return () => window.clearTimeout(t);
  }, [q]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await incorporationMoneyService.collections({
        plan: plan || undefined,
        q: qDebounced || undefined,
        responsible_id: responsibleId ? Number(responsibleId) : undefined,
        page,
        per_page: perPage,
      });
      setRows(res.data);
      setTotal(res.total);
      setTotalBalance(res.total_balance);
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudieron cargar las cobranzas.'));
    } finally {
      setLoading(false);
    }
  }, [plan, qDebounced, responsibleId, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="space-y-3">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Constitución de empresas</p>
        <PageHeading hint="Expedientes en curso o terminados que aún tienen saldo por cobrar, del más antiguo al más reciente. Los abandonados y anulados no se consideran deuda.">
          Cobranzas
        </PageHeading>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <input className={`${FIELD} min-w-[16rem] flex-1`} value={q} onChange={(e) => setQ(e.target.value)} placeholder="Buscar razón social, RUC, N.º o solicitante" aria-label="Buscar" />
        <select className={FIELD} value={plan} onChange={(e) => { setPlan(e.target.value); setPage(1); }} aria-label="Plan">
          <option value="">Todos los planes</option>
          {plans.map((p) => <option key={p.code} value={p.code}>{p.name}</option>)}
        </select>
        <select className={FIELD} value={responsibleId} onChange={(e) => { setResponsibleId(e.target.value); setPage(1); }} aria-label="Responsable">
          <option value="">Todos los responsables</option>
          {responsibles.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
        </select>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="rounded-2xl border border-slate-200 bg-white p-3 shadow-sm">
        <p className="mb-2 text-sm text-slate-700">
          <strong>{total}</strong> {total === 1 ? 'expediente' : 'expedientes'} con saldo · por cobrar <strong className="tabular-nums text-amber-700">{formatMoneyPen(totalBalance)}</strong>
        </p>
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead>
              <tr className="border-b border-slate-200 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                <th className="py-2 pr-3">N.º</th>
                <th className="py-2 pr-3">Razón social</th>
                <th className="py-2 pr-3">Solicitante</th>
                <th className="py-2 pr-3">Responsable</th>
                <th className="py-2 pr-3">Apertura</th>
                <th className="py-2 pr-3 text-right">Días</th>
                <th className="py-2 pr-3 text-right">Total</th>
                <th className="py-2 pr-3 text-right">Cobrado</th>
                <th className="py-2 pr-3 text-right">Saldo</th>
                <th className="py-2">Estado</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((f) => (
                <tr key={f.id} className="border-b border-slate-100 hover:bg-slate-50">
                  <td className="py-2 pr-3 font-mono font-semibold">
                    <Link to={`/administracion/constitucion-empresas/${f.id}`} className="text-primary-700 hover:underline">{f.code}</Link>
                  </td>
                  <td className="py-2 pr-3">{f.business_name}</td>
                  <td className="py-2 pr-3">{f.applicant.name}</td>
                  <td className="py-2 pr-3">{f.responsible_name}</td>
                  <td className="py-2 pr-3">{fmtDay(f.opened_at)}</td>
                  <td className={`py-2 pr-3 text-right tabular-nums ${ageClass(f.days_open)}`}>{f.days_open}</td>
                  <td className="py-2 pr-3 text-right tabular-nums">{formatMoneyPen(f.money.total)}</td>
                  <td className="py-2 pr-3 text-right tabular-nums">{formatMoneyPen(f.money.paid)}</td>
                  <td className="py-2 pr-3 text-right font-semibold tabular-nums text-amber-700">{formatMoneyPen(f.money.balance)}</td>
                  <td className="py-2">{STATUS_LABEL[f.status]}</td>
                </tr>
              ))}
              {!loading && rows.length === 0 ? (
                <tr><td colSpan={10} className="py-6 text-center text-slate-500">No hay saldos por cobrar con esos filtros.</td></tr>
              ) : null}
            </tbody>
          </table>
        </div>
      </div>
      <Pagination page={page} perPage={perPage} total={total} onPageChange={setPage} onPerPageChange={(n) => { setPerPage(n); setPage(1); }} perPageOptions={[25, 50, 100]} />
    </div>
  );
};

export default IncorporationCollectionsPage;

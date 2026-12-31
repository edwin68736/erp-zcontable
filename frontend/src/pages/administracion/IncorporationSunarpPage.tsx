import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import PageHeading from '../../components/ui/PageHeading';
import { incorporationDocsService, type SunarpPendingRow } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { formatDateTime } from '../../utils/format';

const FIELD = 'rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

const STATUS_BADGE: Record<string, string> = {
  OBSERVADO: 'bg-red-100 text-red-700',
  LIQUIDADO: 'bg-amber-100 text-amber-800',
  REINGRESADO: 'bg-sky-100 text-sky-800',
};

/** Títulos en SUNARP por consultar: expedientes en curso con n.º de título y sin inscripción. Los que nunca se consultaron van primero. */
const IncorporationSunarpPage = () => {
  const [q, setQ] = useState('');
  const [qDebounced, setQDebounced] = useState('');
  const [onlyToday, setOnlyToday] = useState(false);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(50);
  const [rows, setRows] = useState<SunarpPendingRow[]>([]);
  const [total, setTotal] = useState(0);
  const [toQuery, setToQuery] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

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
      const res = await incorporationDocsService.sunarpPending({ q: qDebounced || undefined, only_today: onlyToday, page, per_page: perPage });
      setRows(res.data);
      setTotal(res.total);
      setToQuery(res.to_query_now);
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudieron cargar los títulos pendientes.'));
    } finally {
      setLoading(false);
    }
  }, [qDebounced, onlyToday, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="space-y-3">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Constitución de empresas</p>
        <PageHeading hint="Expedientes en curso con número de título en SUNARP que aún no figuran como inscritos. Síguelo Plus pide un código de imagen en cada consulta: abra cada ficha, consulte y registre el resultado.">
          Títulos en SUNARP
        </PageHeading>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <input className={`${FIELD} min-w-[16rem] flex-1`} value={q} onChange={(e) => setQ(e.target.value)} placeholder="Buscar razón social, N.º o n.º de título" aria-label="Buscar" />
        <label className="flex items-center gap-2 text-sm text-slate-700">
          <input type="checkbox" checked={onlyToday} onChange={(e) => { setOnlyToday(e.target.checked); setPage(1); }} />
          Solo los que faltan consultar hoy
        </label>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="rounded-2xl border border-slate-200 bg-white p-3 shadow-sm">
        <p className="mb-2 text-sm text-slate-700">
          <strong>{total}</strong> {total === 1 ? 'título' : 'títulos'} en seguimiento · <strong className={toQuery > 0 ? 'text-amber-700' : 'text-emerald-700'}>{toQuery}</strong> por consultar hoy
        </p>
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead>
              <tr className="border-b border-slate-200 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                <th className="py-2 pr-3">N.º</th>
                <th className="py-2 pr-3">Razón social</th>
                <th className="py-2 pr-3">N.º de título</th>
                <th className="py-2 pr-3">Estado</th>
                <th className="py-2 pr-3">Última consulta</th>
                <th className="py-2 pr-3 text-right">Obs.</th>
                <th className="py-2 pr-3 text-right">Reing.</th>
                <th className="py-2">Hoy</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.file_id} className="border-b border-slate-100 hover:bg-slate-50">
                  <td className="py-2 pr-3 font-mono font-semibold">
                    <Link to={`/administracion/constitucion-empresas/${r.file_id}?tab=sunarp`} className="text-primary-700 hover:underline">{r.code}</Link>
                  </td>
                  <td className="py-2 pr-3">{r.business_name}</td>
                  <td className="py-2 pr-3 font-mono">{r.title_number}</td>
                  <td className="py-2 pr-3">
                    {r.status ? <span className={`rounded-full px-2 py-0.5 text-xs font-semibold ${STATUS_BADGE[r.status] ?? 'bg-slate-100 text-slate-700'}`}>{r.status}</span> : <span className="text-slate-400">—</span>}
                  </td>
                  <td className="py-2 pr-3 text-slate-600">
                    {r.last_at ? <>{r.last_result} · {formatDateTime(r.last_at)}<span className="block text-xs text-slate-400">{r.last_by}</span></> : <span className="text-amber-700">Nunca consultado</span>}
                  </td>
                  <td className="py-2 pr-3 text-right tabular-nums">{r.observations || '—'}</td>
                  <td className="py-2 pr-3 text-right tabular-nums">{r.reentries || '—'}</td>
                  <td className="py-2">{r.queried_today ? <i className="fas fa-circle-check text-emerald-600" title="Consultado hoy" aria-label="Consultado hoy" /> : <i className="far fa-clock text-amber-600" title="Falta consultar" aria-label="Falta consultar" />}</td>
                </tr>
              ))}
              {!loading && rows.length === 0 ? (
                <tr><td colSpan={8} className="py-6 text-center text-slate-500">No hay títulos por consultar.</td></tr>
              ) : null}
            </tbody>
          </table>
        </div>
      </div>
      <Pagination page={page} perPage={perPage} total={total} onPageChange={setPage} onPerPageChange={(n) => { setPerPage(n); setPage(1); }} perPageOptions={[25, 50, 100]} />
    </div>
  );
};

export default IncorporationSunarpPage;

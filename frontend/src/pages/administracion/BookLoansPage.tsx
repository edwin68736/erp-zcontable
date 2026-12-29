import { useCallback, useEffect, useMemo, useState } from 'react';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import BookLoanDialog from '../../components/books/BookLoanDialog';
import BookReturnDialog from '../../components/books/BookReturnDialog';
import LoanDetailDialog from '../../components/books/LoanDetailDialog';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { booksService, type BookCompany, type Loan, type LoanList, type LoanListStatus } from '../../services/books';
import { extractApiErrorMessage } from '../../utils/apiError';
import { todayInLima } from '../../utils/birthdays';
import { daysLate, fmtDay } from '../../utils/bookFormat';
import { formatDateTime } from '../../utils/format';

const FILTERS: { key: '' | LoanListStatus; label: string; count?: keyof LoanList['counts'] }[] = [
  { key: 'pending', label: 'Pendientes', count: 'pending' },
  { key: 'overdue', label: 'Vencidas', count: 'overdue' },
  { key: 'closed', label: 'Devueltas', count: 'closed' },
  { key: 'voided', label: 'Anuladas', count: 'voided' },
  { key: '', label: 'Todas' },
];

/** Archivos contables → Entregas y devoluciones: quién tiene los libros, para cuándo y qué falta devolver. */
const BookLoansPage = () => {
  const canLoan = auth.hasPermission(P.booksLoan);
  const today = useMemo(() => todayInLima(), []);

  const [rows, setRows] = useState<Loan[]>([]);
  const [total, setTotal] = useState(0);
  const [counts, setCounts] = useState<LoanList['counts']>({ pending: 0, overdue: 0, closed: 0, voided: 0 });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [q, setQ] = useState('');
  const [status, setStatus] = useState<'' | LoanListStatus>('pending');
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [companies, setCompanies] = useState<BookCompany[]>([]);

  const [detailId, setDetailId] = useState<number | null>(null);
  const [returnId, setReturnId] = useState<number | null>(null);
  const [newLoan, setNewLoan] = useState(false);

  useEffect(() => {
    if (canLoan) booksService.companies().then(setCompanies).catch(() => undefined);
  }, [canLoan]);

  useEffect(() => {
    const id = window.setTimeout(() => {
      setQ(search.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(id);
  }, [search]);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await booksService.listLoans({ q: q || undefined, status: status || undefined, today, page, per_page: perPage });
      setRows(res.data);
      setTotal(res.total);
      setCounts(res.counts);
      if (res.page !== page) setPage(res.page);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar la lista de entregas.'));
    } finally {
      setLoading(false);
    }
  }, [q, status, today, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Archivos contables</p>
          <PageHeading hint="Cada entrega agrupa los libros que un cliente se llevó, con su firma y la fecha en que debe devolverlos. La devolución puede ser parcial.">
            Entregas y devoluciones
          </PageHeading>
        </div>
        {canLoan ? (
          <Button onClick={() => setNewLoan(true)}>
            <i className="fas fa-hand-holding mr-1.5" aria-hidden />
            Nueva entrega
          </Button>
        ) : null}
      </div>

      {counts.overdue > 0 ? (
        <Alert variant="error">
          <i className="fas fa-triangle-exclamation mr-2" aria-hidden />
          {counts.overdue === 1 ? 'Hay 1 entrega con la devolución vencida.' : `Hay ${counts.overdue} entregas con la devolución vencida.`}
        </Alert>
      ) : null}
      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative w-full sm:w-72">
          <i className="fas fa-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-xs text-slate-400" aria-hidden />
          <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Buscar empresa, RUC o persona…" aria-label="Buscar entregas" className="w-full rounded-lg border border-slate-300 bg-white py-2 pl-8 pr-3 text-sm" />
        </div>
        <div className="flex flex-wrap gap-1.5" role="group" aria-label="Filtrar por estado">
          {FILTERS.map((f) => {
            const active = status === f.key;
            const n = f.count ? counts[f.count] : null;
            return (
              <button
                key={f.key || 'all'}
                type="button"
                aria-pressed={active}
                onClick={() => {
                  setStatus(f.key);
                  setPage(1);
                }}
                className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                  active ? 'border-primary-600 bg-primary-600 text-white' : f.key === 'overdue' && (n ?? 0) > 0 ? 'border-red-300 bg-white text-red-700 hover:bg-red-50' : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-50'
                }`}
              >
                {f.label}
                {n != null ? <span className={`ml-1.5 ${active ? 'text-white/80' : 'text-slate-400'}`}>{n}</span> : null}
              </button>
            );
          })}
        </div>
      </div>

      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="px-3 py-2.5">N°</th>
                <th className="px-3 py-2.5">Empresa</th>
                <th className="px-3 py-2.5">Retiró</th>
                <th className="px-3 py-2.5">Entregado</th>
                <th className="px-3 py-2.5">Devolver el</th>
                <th className="px-3 py-2.5">Libros</th>
                <th className="px-3 py-2.5 text-right">Acciones</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={7} className="px-3 py-8 text-center text-slate-500">
                    <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
                    Cargando…
                  </td>
                </tr>
              ) : rows.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-3 py-8 text-center text-slate-500">
                    {status === 'pending' ? 'No hay libros pendientes de devolución.' : 'No hay entregas con ese filtro.'}
                  </td>
                </tr>
              ) : (
                rows.map((l) => (
                  <tr key={l.id} className={l.overdue ? 'bg-red-50/50' : l.voided ? 'opacity-60' : undefined}>
                    <td className="whitespace-nowrap px-3 py-2 font-mono text-xs font-semibold text-slate-800">{l.code}</td>
                    <td className="px-3 py-2">
                      <span className="font-medium text-slate-800">{l.company_name}</span>
                      <span className="block font-mono text-xs text-slate-500">{l.company_ruc}</span>
                    </td>
                    <td className="px-3 py-2 text-slate-700">
                      {l.person_name}
                      {l.person_phone ? <span className="block text-xs text-slate-500">{l.person_phone}</span> : null}
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 text-slate-600">{formatDateTime(l.delivered_at)}</td>
                    <td className="whitespace-nowrap px-3 py-2">
                      <span className={l.overdue ? 'font-semibold text-red-700' : 'text-slate-700'}>{fmtDay(l.due_date)}</span>
                      {l.overdue ? <span className="block text-xs text-red-600">{daysLate(l.due_date, today)} d. de retraso</span> : null}
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 text-slate-700">
                      {l.voided ? (
                        <span className="rounded-full border border-slate-200 bg-slate-100 px-2 py-0.5 text-xs text-slate-600">Anulada</span>
                      ) : l.items_pending === 0 ? (
                        <span className="rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-xs text-emerald-700">Devuelta ({l.items_total})</span>
                      ) : (
                        <span className="rounded-full border border-amber-200 bg-amber-50 px-2 py-0.5 text-xs text-amber-800">
                          Faltan {l.items_pending} de {l.items_total}
                        </span>
                      )}
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 text-right">
                      <button type="button" onClick={() => setDetailId(l.id)} className="rounded-full border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50">
                        Ver
                      </button>
                      {canLoan && !l.voided && l.items_pending > 0 ? (
                        <button type="button" onClick={() => setReturnId(l.id)} className="ml-1 rounded-full border border-primary-600 bg-primary-600 px-2.5 py-1 text-xs font-medium text-white hover:bg-primary-700">
                          Recibir
                        </button>
                      ) : null}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <div className="border-t border-slate-100 px-4 py-2 sm:px-6">
          <Pagination
            page={page}
            perPage={perPage}
            total={total}
            onPageChange={setPage}
            onPerPageChange={(n) => {
              setPerPage(n);
              setPage(1);
            }}
          />
        </div>
      </div>

      {detailId != null ? (
        <LoanDetailDialog
          loanId={detailId}
          canLoan={canLoan}
          onClose={() => setDetailId(null)}
          onChanged={() => void load()}
          onReturn={(id) => {
            setDetailId(null);
            setReturnId(id);
          }}
        />
      ) : null}
      {returnId != null ? (
        <BookReturnDialog
          loanId={returnId}
          onClose={() => setReturnId(null)}
          onDone={() => {
            setReturnId(null);
            void load();
          }}
        />
      ) : null}
      {newLoan ? <BookLoanDialog companies={companies} onClose={() => setNewLoan(false)} onCreated={() => void load()} /> : null}
    </div>
  );
};

export default BookLoansPage;

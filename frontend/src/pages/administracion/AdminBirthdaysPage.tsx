import { useCallback, useEffect, useMemo, useState } from 'react';
import Alert from '../../components/ui/Alert';
import Pagination from '../../components/Pagination';
import PageHeading from '../../components/ui/PageHeading';
import { adminAreaService, type AdminBirthdayFilter, type AdminBirthdayList, type AdminBirthdayRow } from '../../services/adminArea';
import { birthdayCardService, type BirthdayCardData } from '../../services/birthdayCard';
import { notify } from '../../utils/notify';
import BirthdayCardDialog from './BirthdayCardDialog';
import { extractApiErrorMessage } from '../../utils/apiError';
import { birthdayCountdown, birthdayInfo, formatDayMonth, todayInLima, type BirthdayInfo } from '../../utils/birthdays';

type Row = AdminBirthdayRow & { info: BirthdayInfo };

const FILTERS: { key: AdminBirthdayFilter; label: string }[] = [
  { key: 'all', label: 'Todas' },
  { key: 'today', label: 'Hoy' },
  { key: 'week', label: 'Próximos 7 días' },
  { key: 'month', label: 'Este mes' },
  { key: 'missing', label: 'Sin fecha' },
];

/** Cumpleaños de los gerentes de todas las empresas del estudio (Administración → Recursos → Cumpleaños). */
const AdminBirthdaysPage = () => {
  const [rows, setRows] = useState<AdminBirthdayRow[]>([]);
  const [total, setTotal] = useState(0);
  const [counts, setCounts] = useState<AdminBirthdayList['counts']>({ all: 0, today: 0, soon: 0, missing: 0 });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [q, setQ] = useState('');
  const [filter, setFilter] = useState<AdminBirthdayFilter>('all');
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [today] = useState(() => todayInLima());
  const [cardRow, setCardRow] = useState<Row | null>(null);
  const [card, setCard] = useState<BirthdayCardData | null>(null);
  const [cardLoading, setCardLoading] = useState(false);

  /** Abre «Generar tarjeta»: el diseño global se pide la primera vez y queda en memoria. */
  const openCard = async (row: Row) => {
    setCardLoading(true);
    try {
      const data = card ?? (await birthdayCardService.getForAdmin());
      setCard(data);
      setCardRow(row);
    } catch (err) {
      void notify.error('No se pudo abrir la tarjeta', extractApiErrorMessage(err, 'No se pudo cargar el diseño de la tarjeta.'));
    } finally {
      setCardLoading(false);
    }
  };

  // La búsqueda espera a que se deje de escribir y vuelve a la primera página.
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
      const res = await adminAreaService.listBirthdays({ q: q || undefined, filter, today, page, per_page: perPage });
      setRows(res.data);
      setTotal(res.total);
      setCounts(res.counts);
      // El servidor acota la página si quedó fuera de rango (p. ej. al cambiar de filtro).
      if (res.page !== page) setPage(res.page);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar la lista de cumpleaños.'));
    } finally {
      setLoading(false);
    }
  }, [q, filter, today, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  const visible: Row[] = useMemo(() => rows.map((r) => ({ ...r, info: birthdayInfo(r.manager_birth_date, today) })), [rows, today]);

  return (
    <div className="space-y-3">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Recursos</p>
        <PageHeading hint="Cumpleaños de los gerentes de las empresas. La fecha de nacimiento se registra en Contabilidad → Asistente → Empresas.">
          Cumpleaños
        </PageHeading>
      </div>

      {counts.today > 0 ? (
        <Alert variant="success">
          <i className="fas fa-cake-candles mr-2" aria-hidden />
          {counts.today === 1 ? 'Hoy cumple años 1 gerente.' : `Hoy cumplen años ${counts.today} gerentes.`}
        </Alert>
      ) : null}
      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative w-full sm:w-72">
          <i className="fas fa-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-xs text-slate-400" aria-hidden />
          <input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Buscar empresa, RUC o gerente…"
            aria-label="Buscar empresa, RUC o gerente"
            className="w-full rounded-lg border border-slate-300 bg-white py-2 pl-8 pr-3 text-sm"
          />
        </div>
        <div className="flex flex-wrap gap-1.5" role="group" aria-label="Filtrar cumpleaños">
          {FILTERS.map((f) => {
            const active = filter === f.key;
            const badge = f.key === 'today' ? counts.today : f.key === 'week' ? counts.today + counts.soon : f.key === 'missing' ? counts.missing : null;
            return (
              <button
                key={f.key}
                type="button"
                aria-pressed={active}
                onClick={() => {
                  setFilter(f.key);
                  setPage(1);
                }}
                className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                  active ? 'border-primary-600 bg-primary-600 text-white' : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-50'
                }`}
              >
                {f.label}
                {badge ? <span className={`ml-1.5 ${active ? 'text-white/80' : 'text-slate-400'}`}>{badge}</span> : null}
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
                <th className="w-14 px-3 py-2.5 text-center">
                  <span className="sr-only">Cumpleaños</span>
                  <i className="fas fa-cake-candles" aria-hidden />
                </th>
                <th className="px-3 py-2.5">Empresa</th>
                <th className="px-3 py-2.5">RUC</th>
                <th className="px-3 py-2.5">Gerente</th>
                <th className="px-3 py-2.5">Cumpleaños</th>
                <th className="px-3 py-2.5">Falta</th>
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
              ) : visible.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-3 py-8 text-center text-slate-500">
                    {counts.all === 0 ? 'No hay empresas registradas.' : 'Ninguna empresa coincide con el filtro.'}
                  </td>
                </tr>
              ) : (
                visible.map((r) => (
                  <tr key={r.company_id} className={r.info.status === 'today' ? 'bg-emerald-50/60' : undefined}>
                    <td className="px-3 py-2 text-center">
                      {r.info.status === 'today' ? (
                        <span title="¡Hoy es su cumpleaños!" aria-label="Hoy es su cumpleaños" className="text-lg text-emerald-600">
                          <i className="fas fa-cake-candles" aria-hidden />
                        </span>
                      ) : r.info.status === 'soon' ? (
                        <span title="Cumple años esta semana" aria-label="Cumple años en los próximos 7 días" className="text-base text-amber-500">
                          <i className="fas fa-gift" aria-hidden />
                        </span>
                      ) : null}
                    </td>
                    <td className="px-3 py-2 font-medium text-slate-800">{r.business_name}</td>
                    <td className="px-3 py-2 font-mono text-xs text-slate-600">{r.ruc}</td>
                    <td className="px-3 py-2 text-slate-700">{r.manager_name || <span className="text-slate-400">—</span>}</td>
                    <td className="px-3 py-2 text-slate-700">
                      {r.info.status === 'none' ? (
                        <span className="text-slate-400">Sin registrar</span>
                      ) : (
                        <>
                          {formatDayMonth(r.manager_birth_date)}
                          {r.info.turns ? <span className="ml-1 text-xs text-slate-400">· cumple {r.info.turns}</span> : null}
                        </>
                      )}
                    </td>
                    <td className="px-3 py-2">
                      {r.info.status === 'none' ? (
                        <span className="text-slate-400">—</span>
                      ) : (
                        <span
                          className={
                            r.info.status === 'today'
                              ? 'font-semibold text-emerald-700'
                              : r.info.status === 'soon'
                                ? 'font-medium text-amber-700'
                                : 'text-slate-500'
                          }
                        >
                          {birthdayCountdown(r.info)}
                        </span>
                      )}
                    </td>
                    <td className="px-3 py-2 text-right">
                      {r.info.status === 'none' ? (
                        <span className="text-slate-400" title="Registre la fecha de nacimiento en Asistente → Empresas">—</span>
                      ) : (
                        <button
                          type="button"
                          disabled={cardLoading}
                          onClick={() => void openCard(r)}
                          className={`inline-flex items-center whitespace-nowrap rounded-full border px-2.5 py-1 text-xs font-medium disabled:opacity-50 ${
                            r.info.status === 'today' || r.info.status === 'soon'
                              ? 'border-primary-600 bg-primary-600 text-white hover:bg-primary-700'
                              : 'border-slate-200 text-slate-700 hover:bg-slate-50'
                          }`}
                        >
                          <i className="fas fa-wand-magic-sparkles mr-1" aria-hidden />
                          Generar tarjeta
                        </button>
                      )}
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
      {cardRow && card ? <BirthdayCardDialog row={cardRow} card={card} onClose={() => setCardRow(null)} /> : null}
      <p className="text-xs text-slate-500">
        {counts.all} empresas · {counts.all - counts.missing} con fecha registrada · {counts.missing} sin fecha.
      </p>
    </div>
  );
};

export default AdminBirthdaysPage;

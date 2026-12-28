import { useCallback, useEffect, useMemo, useState } from 'react';
import Pagination from '../../components/Pagination';
import SearchableSelect from '../../components/SearchableSelect';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import BarcodeScanDialog from '../../components/books/BarcodeScanDialog';
import BookDetailDialog from '../../components/books/BookDetailDialog';
import BookFormDialog from '../../components/books/BookFormDialog';
import BookLabelDialog from '../../components/books/BookLabelDialog';
import BookLoanDialog from '../../components/books/BookLoanDialog';
import BookReturnDialog from '../../components/books/BookReturnDialog';
import BookStatusBadge from '../../components/books/BookStatusBadge';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { booksService, type Book, type BookCompany, type BookList, type BookListStatus, type BookType } from '../../services/books';
import { extractApiErrorMessage } from '../../utils/apiError';
import { todayInLima } from '../../utils/birthdays';
import { daysLate, fmtDay } from '../../utils/bookFormat';
import { notify } from '../../utils/notify';

const FILTERS: { key: '' | BookListStatus; label: string; count?: keyof BookList['counts'] }[] = [
  { key: '', label: 'Todos', count: 'all' },
  { key: 'custodia', label: 'En el estudio', count: 'custodia' },
  { key: 'entregado', label: 'Entregados', count: 'entregado' },
  { key: 'overdue', label: 'Vencidos', count: 'overdue' },
  { key: 'archivado', label: 'Archivados', count: 'archivado' },
  { key: 'observado', label: 'Observados', count: 'observado' },
];

const EMPTY_COUNTS: BookList['counts'] = { all: 0, custodia: 0, entregado: 0, archivado: 0, observado: 0, overdue: 0 };

/** Archivos contables → Libros: inventario de los libros de las empresas, con código de barras, entregas y archivo. */
const BooksPage = () => {
  const canManage = auth.hasPermission(P.booksManage);
  const canLoan = auth.hasPermission(P.booksLoan);
  const today = useMemo(() => todayInLima(), []);

  const [rows, setRows] = useState<Book[]>([]);
  const [total, setTotal] = useState(0);
  const [counts, setCounts] = useState(EMPTY_COUNTS);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [q, setQ] = useState('');
  const [status, setStatus] = useState<'' | BookListStatus>('');
  const [typeId, setTypeId] = useState('');
  const [companyId, setCompanyId] = useState('');
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [types, setTypes] = useState<BookType[]>([]);
  const [companies, setCompanies] = useState<BookCompany[]>([]);

  const [scanText, setScanText] = useState('');
  const [scanOpen, setScanOpen] = useState(false);
  const [selected, setSelected] = useState<Map<number, Book>>(new Map());

  const [detailId, setDetailId] = useState<number | null>(null);
  const [form, setForm] = useState<{ book: Book | null } | null>(null);
  const [labelBooks, setLabelBooks] = useState<Book[] | null>(null);
  const [loanDialog, setLoanDialog] = useState<{ companyId?: number; bookIds?: number[] } | null>(null);
  const [returnLoanId, setReturnLoanId] = useState<number | null>(null);

  useEffect(() => {
    Promise.all([booksService.listTypes(), booksService.companies()])
      .then(([t, c]) => {
        setTypes(t);
        setCompanies(c);
      })
      .catch((err) => setError(extractApiErrorMessage(err, 'No se pudieron cargar los catálogos.')));
  }, []);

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
      const res = await booksService.listBooks({
        q: q || undefined,
        status: status || undefined,
        type_id: typeId ? Number(typeId) : undefined,
        company_id: companyId ? Number(companyId) : undefined,
        today,
        page,
        per_page: perPage,
      });
      setRows(res.data);
      setTotal(res.total);
      setCounts(res.counts);
      if (res.page !== page) setPage(res.page);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar la lista de libros.'));
    } finally {
      setLoading(false);
    }
  }, [q, status, typeId, companyId, today, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  const companyOptions = useMemo(
    () => [
      { value: '', label: 'Todas las empresas' },
      ...companies.map((c) => ({ value: String(c.id), label: `${c.business_name} · ${c.ruc}`, searchText: `${c.business_name} ${c.ruc} ${c.code}` })),
    ],
    [companies],
  );

  /** Abre la ficha del libro cuyo código se leyó (lector USB, cámara o escrito a mano). */
  const openByCode = useCallback(async (code: string) => {
    const clean = code.trim();
    if (!clean) return;
    try {
      const book = await booksService.getByCode(clean);
      setDetailId(book.id);
      setScanText('');
    } catch (err) {
      void notify.error('Código no encontrado', extractApiErrorMessage(err, `No hay ningún libro con el código ${clean}.`));
    }
  }, []);

  const onCameraCode = useCallback(
    (code: string) => {
      setScanOpen(false);
      void openByCode(code);
    },
    [openByCode],
  );
  const closeScan = useCallback(() => setScanOpen(false), []);

  const toggleRow = (b: Book) =>
    setSelected((prev) => {
      const next = new Map(prev);
      if (next.has(b.id)) next.delete(b.id);
      else next.set(b.id, b);
      return next;
    });
  const allOnPage = rows.length > 0 && rows.every((r) => selected.has(r.id));
  const togglePage = () =>
    setSelected((prev) => {
      const next = new Map(prev);
      if (allOnPage) rows.forEach((r) => next.delete(r.id));
      else rows.forEach((r) => next.set(r.id, r));
      return next;
    });

  const changeFilter = (key: '' | BookListStatus) => {
    setStatus(key);
    setPage(1);
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Archivos contables</p>
          <PageHeading hint="Inventario de los libros contables y societarios de las empresas. Cada libro tiene su código de barras (TIPO-RUC-N°) para entregarlo y recibirlo con el lector o la cámara.">
            Libros
          </PageHeading>
        </div>
        <div className="flex flex-wrap gap-2">
          {selected.size > 0 ? (
            <Button variant="secondary" onClick={() => setLabelBooks([...selected.values()])}>
              <i className="fas fa-barcode mr-1.5" aria-hidden />
              Etiquetas ({selected.size})
            </Button>
          ) : null}
          {canLoan ? (
            <Button variant="secondary" onClick={() => setLoanDialog({})}>
              <i className="fas fa-hand-holding mr-1.5" aria-hidden />
              Entregar libros
            </Button>
          ) : null}
          {canManage ? (
            <Button onClick={() => setForm({ book: null })}>
              <i className="fas fa-plus mr-1.5" aria-hidden />
              Nuevo libro
            </Button>
          ) : null}
        </div>
      </div>

      {counts.overdue > 0 ? (
        <Alert variant="error">
          <i className="fas fa-triangle-exclamation mr-2" aria-hidden />
          {counts.overdue === 1 ? 'Hay 1 libro con la devolución vencida.' : `Hay ${counts.overdue} libros con la devolución vencida.`}
        </Alert>
      ) : null}
      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="flex flex-wrap items-center gap-2">
        <form
          className="relative w-full sm:w-72"
          onSubmit={(e) => {
            e.preventDefault();
            void openByCode(scanText);
          }}
        >
          <i className="fas fa-barcode pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-xs text-slate-400" aria-hidden />
          <input
            value={scanText}
            onChange={(e) => setScanText(e.target.value)}
            autoFocus
            placeholder="Escanee o escriba el código…"
            aria-label="Escanear código de barras"
            className="w-full rounded-lg border border-primary-300 bg-primary-50/30 py-2 pl-8 pr-9 text-sm font-mono"
          />
          <button type="button" onClick={() => setScanOpen(true)} title="Escanear con la cámara" aria-label="Escanear con la cámara" className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded-md px-1.5 py-1 text-slate-500 hover:bg-slate-100">
            <i className="fas fa-camera" aria-hidden />
          </button>
        </form>
        <div className="relative w-full sm:w-64">
          <i className="fas fa-search pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-xs text-slate-400" aria-hidden />
          <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Buscar empresa, RUC, libro…" aria-label="Buscar libros" className="w-full rounded-lg border border-slate-300 bg-white py-2 pl-8 pr-3 text-sm" />
        </div>
        <div className="w-full sm:w-64">
          <SearchableSelect value={companyId} onChange={(v) => { setCompanyId(v); setPage(1); }} options={companyOptions} placeholder="Todas las empresas" searchPlaceholder="Buscar empresa…" />
        </div>
        <select
          value={typeId}
          onChange={(e) => {
            setTypeId(e.target.value);
            setPage(1);
          }}
          aria-label="Filtrar por tipo de libro"
          className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm"
        >
          <option value="">Todos los tipos</option>
          {types.map((t) => (
            <option key={t.id} value={t.id}>
              {t.name}
            </option>
          ))}
        </select>
      </div>

      <div className="flex flex-wrap gap-1.5" role="group" aria-label="Filtrar por estado">
        {FILTERS.map((f) => {
          const active = status === f.key;
          const n = f.count ? counts[f.count] : 0;
          return (
            <button
              key={f.key || 'all'}
              type="button"
              aria-pressed={active}
              onClick={() => changeFilter(f.key)}
              className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                active ? 'border-primary-600 bg-primary-600 text-white' : f.key === 'overdue' && n > 0 ? 'border-red-300 bg-white text-red-700 hover:bg-red-50' : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-50'
              }`}
            >
              {f.label}
              <span className={`ml-1.5 ${active ? 'text-white/80' : 'text-slate-400'}`}>{n}</span>
            </button>
          );
        })}
      </div>

      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="w-10 px-3 py-2.5">
                  <input type="checkbox" aria-label="Seleccionar la página" className="h-4 w-4 rounded border-slate-300 text-primary-600" checked={allOnPage} onChange={togglePage} />
                </th>
                <th className="px-3 py-2.5">Código</th>
                <th className="px-3 py-2.5">Empresa</th>
                <th className="px-3 py-2.5">Libro</th>
                <th className="px-3 py-2.5">Folios</th>
                <th className="px-3 py-2.5">Estado</th>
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
                    {counts.all === 0 ? 'Todavía no hay libros registrados. Use «Nuevo libro» para empezar.' : 'Ningún libro coincide con el filtro.'}
                  </td>
                </tr>
              ) : (
                rows.map((b) => (
                  <tr key={b.id} className={b.holder?.overdue ? 'bg-red-50/50' : undefined}>
                    <td className="px-3 py-2">
                      <input type="checkbox" aria-label={`Seleccionar ${b.barcode}`} className="h-4 w-4 rounded border-slate-300 text-primary-600" checked={selected.has(b.id)} onChange={() => toggleRow(b)} />
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 font-mono text-xs font-semibold text-slate-800">{b.barcode}</td>
                    <td className="px-3 py-2">
                      <span className="font-medium text-slate-800">{b.company_name}</span>
                      <span className="block font-mono text-xs text-slate-500">{b.company_ruc}</span>
                    </td>
                    <td className="px-3 py-2 text-slate-700">
                      {b.type_name}
                      <span className="block text-xs text-slate-500">{[b.volume, b.period && `Periodo ${b.period}`].filter(Boolean).join(' · ')}</span>
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 text-slate-600">{b.total_folios > 0 ? `${b.last_folio} / ${b.total_folios}` : b.last_folio || '—'}</td>
                    <td className="px-3 py-2">
                      <BookStatusBadge status={b.status} />
                      {b.holder ? (
                        <span className={`mt-0.5 block text-xs ${b.holder.overdue ? 'font-semibold text-red-700' : 'text-slate-500'}`}>
                          {b.holder.person_name} · {fmtDay(b.holder.due_date)}
                          {b.holder.overdue ? ` (${daysLate(b.holder.due_date, today)} d. de retraso)` : ''}
                        </span>
                      ) : null}
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 text-right">
                      <button type="button" onClick={() => setDetailId(b.id)} className="rounded-full border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50">
                        Ficha
                      </button>
                      <button type="button" onClick={() => setLabelBooks([b])} title="Imprimir etiqueta" aria-label={`Imprimir etiqueta de ${b.barcode}`} className="ml-1 rounded-full border border-slate-200 px-2 py-1 text-xs text-slate-700 hover:bg-slate-50">
                        <i className="fas fa-barcode" aria-hidden />
                      </button>
                      {canLoan && b.status === 'custodia' ? (
                        <button type="button" onClick={() => setLoanDialog({ companyId: b.company_id, bookIds: [b.id] })} className="ml-1 rounded-full border border-primary-600 bg-primary-600 px-2.5 py-1 text-xs font-medium text-white hover:bg-primary-700">
                          Entregar
                        </button>
                      ) : null}
                      {canLoan && b.status === 'entregado' && b.holder ? (
                        <button type="button" onClick={() => setReturnLoanId(b.holder!.loan_id)} className="ml-1 rounded-full border border-primary-600 bg-primary-600 px-2.5 py-1 text-xs font-medium text-white hover:bg-primary-700">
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

      {scanOpen ? <BarcodeScanDialog onDetected={onCameraCode} onClose={closeScan} /> : null}
      {detailId != null ? (
        <BookDetailDialog
          bookId={detailId}
          canManage={canManage}
          canLoan={canLoan}
          onClose={() => setDetailId(null)}
          onChanged={() => void load()}
          onEdit={(b) => {
            setDetailId(null);
            setForm({ book: b });
          }}
          onLabel={(b) => setLabelBooks([b])}
          onLoan={(b) => {
            setDetailId(null);
            setLoanDialog({ companyId: b.company_id, bookIds: [b.id] });
          }}
          onReturn={(loanId) => {
            setDetailId(null);
            setReturnLoanId(loanId);
          }}
        />
      ) : null}
      {form ? (
        <BookFormDialog
          book={form.book}
          types={types}
          companies={companies}
          onClose={() => setForm(null)}
          onSaved={(saved, created) => {
            setForm(null);
            void load();
            if (created) {
              void notify.success('Libro registrado', `Código ${saved.barcode}`);
              setLabelBooks([saved]);
            } else {
              void notify.success('Libro actualizado');
            }
          }}
        />
      ) : null}
      {labelBooks ? <BookLabelDialog books={labelBooks} onClose={() => setLabelBooks(null)} /> : null}
      {loanDialog ? <BookLoanDialog companies={companies} initialCompanyId={loanDialog.companyId} initialBookIds={loanDialog.bookIds} onClose={() => setLoanDialog(null)} onCreated={() => void load()} /> : null}
      {returnLoanId != null ? (
        <BookReturnDialog
          loanId={returnLoanId}
          onClose={() => setReturnLoanId(null)}
          onDone={() => {
            setReturnLoanId(null);
            void load();
          }}
        />
      ) : null}
    </div>
  );
};

export default BooksPage;

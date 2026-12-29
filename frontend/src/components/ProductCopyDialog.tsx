import { useCallback, useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import Pagination from './Pagination';
import { productsService, type Product } from '../services/products';
import { formatAmount } from '../utils/format';
import { notify } from '../utils/notify';

type Props = {
  open: boolean;
  onClose: () => void;
  /** Se llama tras copiar, para que el catálogo de Administración se recargue. */
  onCopied: () => void;
};

/**
 * Copia productos del catálogo de Contabilidad al de Administración. Se eligen los que se quieren (la
 * selección se conserva al cambiar de página) o se copian todos los activos. Lo que ya existe en
 * Administración (misma descripción) se omite, así que se puede repetir sin duplicar.
 */
const ProductCopyDialog = ({ open, onClose, onCopied }: Props) => {
  const [qInput, setQInput] = useState('');
  const [q, setQ] = useState('');
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [items, setItems] = useState<Product[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setQ(qInput.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(t);
  }, [qInput]);

  useEffect(() => {
    if (open) {
      setQInput('');
      setQ('');
      setPage(1);
      setSelected(new Set());
      setError('');
    }
  }, [open]);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await productsService.listPaged({
        q: q || undefined,
        active: '1',
        area: 'contabilidad',
        page,
        per_page: perPage,
      });
      setItems(res.items);
      setTotal(res.pagination.total ?? 0);
    } catch {
      setItems([]);
      setTotal(0);
      setError('No se pudo cargar el catálogo de Contabilidad.');
    } finally {
      setLoading(false);
    }
  }, [q, page, perPage]);

  useEffect(() => {
    if (open) void load();
  }, [open, load]);

  const toggle = (id: number) =>
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  const allOnPage = items.length > 0 && items.every((p) => selected.has(p.id));
  const togglePage = () =>
    setSelected((prev) => {
      const next = new Set(prev);
      if (allOnPage) items.forEach((p) => next.delete(p.id));
      else items.forEach((p) => next.add(p.id));
      return next;
    });

  const run = async (ids?: number[]) => {
    setBusy(true);
    try {
      const res = await productsService.copy('contabilidad', 'administracion', ids);
      const parts = [`${res.copied} copiado${res.copied === 1 ? '' : 's'}`];
      if (res.skipped > 0) parts.push(`${res.skipped} ya existía${res.skipped === 1 ? '' : 'n'}`);
      notify.success('Catálogo de Administración actualizado', parts.join(' · '));
      onCopied();
    } catch (err: unknown) {
      const msg =
        err && typeof err === 'object' && 'response' in err
          ? (err as { response?: { data?: { error?: string } } }).response?.data?.error
          : undefined;
      notify.error(msg || 'No se pudo copiar');
    } finally {
      setBusy(false);
    }
  };

  const copyAll = async () => {
    const ok = await notify.confirm({
      title: 'Copiar todo el catálogo',
      message: 'Se copiarán a Administración todos los productos y servicios activos de Contabilidad que aún no estén allí. ¿Continuar?',
      confirmLabel: 'Copiar todos',
    });
    if (ok) await run();
  };

  if (!open) return null;

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end sm:items-center justify-center p-0 sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/40 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div className="relative w-full max-w-2xl bg-white rounded-t-2xl sm:rounded-2xl shadow-2xl border border-slate-200 flex flex-col max-h-[min(92vh,720px)]">
        <div className="flex items-center justify-between px-4 py-3 border-b border-slate-100 shrink-0">
          <div>
            <h3 className="text-base font-semibold text-slate-800">Copiar desde Contabilidad</h3>
            <p className="text-xs text-slate-500">Elija los productos y servicios que también venderá Administración.</p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="inline-flex items-center justify-center w-9 h-9 rounded-full border border-slate-200 text-slate-500 hover:bg-slate-50"
            aria-label="Cerrar"
          >
            <i className="fas fa-times text-xs" />
          </button>
        </div>

        <div className="px-4 py-3 border-b border-slate-50 shrink-0">
          <input
            type="search"
            value={qInput}
            onChange={(e) => setQInput(e.target.value)}
            placeholder="Buscar por descripción o código…"
            className="w-full px-3 py-2 rounded-lg border border-slate-300 text-sm focus:ring-2 focus:ring-primary-500/30 focus:border-primary-500 outline-none"
          />
        </div>

        <div className="flex-1 overflow-y-auto min-h-0">
          {error ? (
            <div className="m-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700">{error}</div>
          ) : loading ? (
            <div className="py-12 text-center text-sm text-slate-500">
              <i className="fas fa-spinner fa-spin mr-2" />
              Cargando…
            </div>
          ) : items.length === 0 ? (
            <div className="py-12 text-center text-sm text-slate-500">No hay productos activos en Contabilidad con ese criterio.</div>
          ) : (
            <table className="min-w-full text-sm text-left">
              <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500 sticky top-0">
                <tr>
                  <th className="px-4 py-2 w-10">
                    <input type="checkbox" checked={allOnPage} onChange={togglePage} aria-label="Seleccionar la página" />
                  </th>
                  <th className="px-2 py-2">Descripción</th>
                  <th className="px-2 py-2">Categoría</th>
                  <th className="px-4 py-2 text-right">Precio</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {items.map((p) => (
                  <tr key={p.id} className="hover:bg-slate-50 cursor-pointer" onClick={() => toggle(p.id)}>
                    <td className="px-4 py-2">
                      <input
                        type="checkbox"
                        checked={selected.has(p.id)}
                        onChange={() => toggle(p.id)}
                        onClick={(e) => e.stopPropagation()}
                        aria-label={`Seleccionar ${p.description}`}
                      />
                    </td>
                    <td className="px-2 py-2 text-slate-800">
                      <span className="line-clamp-2">{p.description}</span>
                    </td>
                    <td className="px-2 py-2 text-xs text-slate-600">{p.product_category?.name ?? '—'}</td>
                    <td className="px-4 py-2 text-right tabular-nums">
                      {p.currency_type_symbol || 'S/'} {formatAmount(Number(p.price ?? 0))}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>

        <div className="border-t border-slate-100 px-4 py-2 sm:px-6 shrink-0">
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

        <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 border-t border-slate-100 shrink-0">
          <button
            type="button"
            disabled={busy || total === 0}
            onClick={() => void copyAll()}
            className="px-3 py-2 rounded-lg border border-slate-300 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-40"
          >
            Copiar todos los activos
          </button>
          <button
            type="button"
            disabled={busy || selected.size === 0}
            onClick={() => void run([...selected])}
            className="px-4 py-2 rounded-lg bg-primary-600 text-white text-sm font-semibold hover:bg-primary-700 disabled:opacity-40"
          >
            {busy ? 'Copiando…' : `Copiar seleccionados (${selected.size})`}
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default ProductCopyDialog;

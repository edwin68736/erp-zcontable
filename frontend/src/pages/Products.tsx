import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { productsService, productPaths, PRODUCT_AREA_LABEL, type Product, type ProductArea } from '../services/products';
import ProductCopyDialog from '../components/ProductCopyDialog';
import { auth } from '../services/auth';
import { productPerms } from '../rbac/areaPermissions';
import { P } from '../rbac/codes';
import Pagination from '../components/Pagination';
import PageHeading from '../components/ui/PageHeading';
import { formatAmount } from '../utils/format';
import { confirmDialog } from '../utils/confirmDialog';
import { notify } from '../utils/notify';

function parsePositiveInt(value: string | null, fallback: number): number {
  if (!value) return fallback;
  const n = Number(value);
  if (!Number.isFinite(n)) return fallback;
  const i = Math.trunc(n);
  if (i <= 0) return fallback;
  return i;
}

/** Catálogo de productos y servicios. Cada área del estudio tiene el suyo: la pantalla trabaja solo con el de `area`. */
const Products = ({ area = 'contabilidad' }: { area?: ProductArea }) => {
  const paths = productPaths(area);
  const [copyOpen, setCopyOpen] = useState(false);
  const pp = productPerms(area);
  // Copiar del catálogo de Contabilidad al de Administración: ver el de origen y crear en el de destino.
  const canCopy = area === 'administracion' && auth.hasPermission(P.productsView) && auth.hasPermission(pp.create);
  const [searchParams, setSearchParams] = useSearchParams();
  const canUpsert = useMemo(
    () => auth.hasPermission(pp.create) || auth.hasPermission(pp.update),
    [pp],
  );
  const canDelete = useMemo(() => auth.hasPermission(pp.remove), [pp]);

  const initialQuery = searchParams.get('q') ?? '';
  const initialKind = searchParams.get('kind') ?? '';
  const initialActive = searchParams.get('active') ?? '';
  const initialPage = parsePositiveInt(searchParams.get('page'), 1);
  const initialPerPage = parsePositiveInt(searchParams.get('per_page'), 20);

  const [query, setQuery] = useState(initialQuery);
  const [kind, setKind] = useState(initialKind);
  const [active, setActive] = useState(initialActive);
  const [items, setItems] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [pagination, setPagination] = useState({
    page: initialPage,
    per_page: initialPerPage,
    total: 0,
    total_pages: 0,
  });

  useEffect(() => {
    setQuery(initialQuery);
    setKind(initialKind);
    setActive(initialActive);
  }, [initialQuery, initialKind, initialActive]);

  const loadSystem = useCallback(async () => {
    try {
      setLoading(true);
      const res = await productsService.listPaged({
        q: initialQuery || undefined,
        kind: initialKind || undefined,
        active: initialActive || undefined,
        area,
        page: initialPage,
        per_page: initialPerPage,
      });
      setItems(res.items);
      setPagination(res.pagination);
    } catch {
      setItems([]);
    } finally {
      setLoading(false);
    }
  }, [area, initialQuery, initialKind, initialActive, initialPage, initialPerPage]);

  useEffect(() => {
    void loadSystem();
  }, [loadSystem]);

  const handleFilterSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev);
      if (query) next.set('q', query);
      else next.delete('q');
      if (kind) next.set('kind', kind);
      else next.delete('kind');
      if (active) next.set('active', active);
      else next.delete('active');
      next.set('page', '1');
      if (next.get('per_page') == null) next.set('per_page', String(initialPerPage));
      return next;
    });
  };

  const handlePageChange = (nextPage: number) => {
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev);
      next.set('page', String(nextPage));
      if (next.get('per_page') == null) next.set('per_page', String(initialPerPage));
      return next;
    });
  };

  const handlePerPageChange = (nextPerPage: number) => {
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev);
      next.set('per_page', String(nextPerPage));
      next.set('page', '1');
      return next;
    });
  };

  const handleDelete = async (p: Product) => {
    if (!canDelete) return;
    if (!(await confirmDialog({ message: `¿Eliminar «${p.description}»?`, confirmLabel: 'Eliminar', danger: true }))) return;
    try {
      await productsService.remove(p.id);
      notify.success('Ítem eliminado');
      void loadSystem();
    } catch {
      notify.error('No se pudo eliminar');
    }
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-col lg:flex-row lg:items-center lg:justify-between gap-4">
        <div>
          <PageHeading
            hint={
              area === 'administracion'
                ? 'Catálogo de Administración: lo que se vende en el punto de venta. Es independiente del de Contabilidad.'
                : 'Catálogo de Contabilidad: lo que se cobra en liquidaciones y comprobantes de pago. Es independiente del de Administración.'
            }
          >
            Productos y servicios · {PRODUCT_AREA_LABEL[area]}
          </PageHeading>
        </div>
        <div className="flex flex-wrap gap-2">
          {canCopy ? (
            <button
              type="button"
              onClick={() => setCopyOpen(true)}
              className="inline-flex items-center justify-center gap-2 px-4 py-2 rounded-lg border border-slate-300 bg-white text-slate-700 text-sm font-medium hover:bg-slate-50"
            >
              <i className="fas fa-copy text-xs"></i> Copiar desde Contabilidad
            </button>
          ) : null}
          {canUpsert ? (
            <Link
              to={paths.create}
              className="inline-flex items-center justify-center gap-2 px-4 py-2 rounded-lg bg-primary-600 text-white text-sm font-medium"
            >
              <i className="fas fa-plus text-xs"></i> Nuevo ítem
            </Link>
          ) : null}
        </div>
      </div>

      <form
        onSubmit={handleFilterSubmit}
        className="flex flex-wrap items-end gap-3 bg-white rounded-xl border border-slate-200 p-3 shadow-sm"
      >
        <div className="flex-1 min-w-[180px]">
          <label className="block text-xs font-medium text-slate-500 mb-1">Buscar</label>
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="w-full px-3 py-2 rounded-lg border border-slate-300 text-sm"
            placeholder="Descripción, barras, código interno…"
          />
        </div>
        <div>
          <label className="block text-xs font-medium text-slate-500 mb-1">Tipo</label>
          <select
            value={kind}
            onChange={(e) => setKind(e.target.value)}
            className="px-3 py-2 rounded-lg border border-slate-300 text-sm min-w-[140px]"
          >
            <option value="">Todos</option>
            <option value="service">Servicio</option>
            <option value="product">Producto</option>
          </select>
        </div>
        <div>
          <label className="block text-xs font-medium text-slate-500 mb-1">Activo</label>
          <select
            value={active}
            onChange={(e) => setActive(e.target.value)}
            className="px-3 py-2 rounded-lg border border-slate-300 text-sm min-w-[120px]"
          >
            <option value="">Todos</option>
            <option value="1">Sí</option>
            <option value="0">No</option>
          </select>
        </div>
        <button
          type="submit"
          className="inline-flex items-center px-4 py-2 rounded-full bg-slate-800 text-white text-sm font-medium"
        >
          <i className="fas fa-search mr-2 text-xs"></i> Filtrar
        </button>
      </form>

      <div className="bg-white rounded-xl border border-slate-200 shadow-sm">
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm text-left">
            <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
              <tr>
                <th className="px-4 py-3">Tipo</th>
                <th className="px-4 py-3">Descripción</th>
                <th className="px-4 py-3">Categoría</th>
                <th className="px-4 py-3">Unidad</th>
                <th className="px-4 py-3">Precio</th>
                <th className="px-4 py-3">Cód. interno</th>
                <th className="px-4 py-3">Activo</th>
                <th className="px-4 py-3 text-right">Acciones</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={8} className="px-4 py-6 text-center text-slate-500">
                    <i className="fas fa-spinner fa-spin mr-2"></i> Cargando…
                  </td>
                </tr>
              ) : items.length ? (
                items.map((p) => (
                  <tr key={p.id} className="hover:bg-slate-50">
                    <td className="px-4 py-3">
                      <span
                        className={`inline-flex px-2 py-0.5 rounded-full text-xs font-medium border ${
                          p.product_kind === 'service'
                            ? 'bg-violet-50 text-violet-800 border-violet-200'
                            : 'bg-sky-50 text-sky-800 border-sky-200'
                        }`}
                      >
                        {p.product_kind === 'service' ? 'Servicio' : 'Producto'}
                      </span>
                    </td>
                    <td className="px-4 py-3 font-medium text-slate-800 max-w-[280px]">
                      <span className="line-clamp-2">{p.description}</span>
                      {p.barcode ? (
                        <div className="text-xs font-mono text-slate-500 mt-0.5">{p.barcode}</div>
                      ) : null}
                    </td>
                    <td className="px-4 py-3 text-slate-600 text-xs">{p.product_category?.name ?? '—'}</td>
                    <td className="px-4 py-3 font-mono text-xs">{p.unit_type_id || '—'}</td>
                    <td className="px-4 py-3">
                      <div className="font-semibold text-slate-800">
                        {p.currency_type_symbol || ''} {formatAmount(Number(p.price ?? 0))}
                      </div>
                      {p.sale_unit_price ? (
                        <div className="text-xs text-slate-500">{p.sale_unit_price}</div>
                      ) : null}
                    </td>
                    <td className="px-4 py-3 text-xs font-mono text-slate-700">
                      {(() => {
                        const cod =
                          (p.internal_id && String(p.internal_id).trim()) ||
                          (p.tukifac_item_id != null && String(p.tukifac_item_id).trim() !== ''
                            ? String(p.tukifac_item_id).trim()
                            : '');
                        return cod || '—';
                      })()}
                    </td>
                    <td className="px-4 py-3">{p.active ? 'Sí' : 'No'}</td>
                    <td className="px-4 py-3 text-right">
                      <div className="flex justify-end gap-1.5">
                        {canUpsert ? (
                          <Link
                            to={paths.edit(p.id)}
                            title="Editar"
                            aria-label="Editar"
                            className="inline-flex items-center justify-center w-9 h-9 rounded-full border border-amber-300 text-amber-700 hover:bg-amber-50 transition-colors"
                          >
                            <i className="fas fa-pen text-xs" aria-hidden="true"></i>
                          </Link>
                        ) : null}
                        {canDelete ? (
                          <button
                            type="button"
                            title="Eliminar"
                            aria-label="Eliminar"
                            onClick={() => void handleDelete(p)}
                            className="inline-flex items-center justify-center w-9 h-9 rounded-full border border-red-200 text-red-700 hover:bg-red-50 transition-colors"
                          >
                            <i className="fas fa-trash text-xs" aria-hidden="true"></i>
                          </button>
                        ) : null}
                      </div>
                    </td>
                  </tr>
                ))
              ) : (
                <tr>
                  <td colSpan={8} className="px-4 py-6 text-center text-slate-500">
                    No hay ítems. Cree uno con el botón «Nuevo ítem».
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        <div className="px-4 sm:px-6 py-4 border-t border-slate-100">
          <Pagination
            page={pagination.page || initialPage}
            perPage={pagination.per_page || initialPerPage}
            total={pagination.total ?? 0}
            onPageChange={handlePageChange}
            onPerPageChange={handlePerPageChange}
          />
        </div>
      </div>

      {canCopy ? (
        <ProductCopyDialog
          open={copyOpen}
          onClose={() => setCopyOpen(false)}
          onCopied={() => {
            setCopyOpen(false);
            void loadSystem();
          }}
        />
      ) : null}
    </div>
  );
};

export default Products;

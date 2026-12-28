import { useEffect, useState } from 'react';
import { companiesService } from '../../services/companies';
import type { Company } from '../../types/dashboard';
import Alert from '../ui/Alert';

export interface PickedCompany {
  id: number;
  ruc: string;
  business_name: string;
}

type Props = {
  selected: PickedCompany[];
  onChange: (next: PickedCompany[]) => void;
  /** Tope de empresas elegidas (1 = elección única). */
  max?: number;
  /** Empresas que no se pueden elegir (por ejemplo, las que ya tiene la cuenta). */
  excludeIds?: number[];
  disabled?: boolean;
};

const PER_PAGE = 8;

const pick = (c: Company): PickedCompany => ({ id: c.id, ruc: c.ruc, business_name: c.business_name });

/**
 * Selector de empresas del estudio (activas) con búsqueda y paginación en el servidor. Sirve para elegir una sola empresa
 * (`max={1}`) o varias (comunicados). Las elegidas quedan como etiquetas arriba de la lista.
 */
const CompanyPicker = ({ selected, onChange, max = 500, excludeIds = [], disabled = false }: Props) => {
  const [q, setQ] = useState('');
  const [debounced, setDebounced] = useState('');
  const [page, setPage] = useState(1);
  const [rows, setRows] = useState<Company[]>([]);
  const [totalPages, setTotalPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    const t = window.setTimeout(() => {
      setDebounced(q.trim());
      setPage(1);
    }, 350);
    return () => window.clearTimeout(t);
  }, [q]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError('');
    companiesService
      .listPaged({ q: debounced || undefined, client_type: 'estudio', status: 'activo', page, per_page: PER_PAGE })
      .then((r) => {
        if (cancelled) return;
        setRows(r.items);
        setTotalPages(Math.max(1, r.pagination.total_pages));
        setTotal(r.pagination.total);
      })
      .catch(() => {
        if (!cancelled) setError('No se pudo cargar la lista de empresas. Vuelva a intentarlo.');
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [debounced, page]);

  const isSelected = (id: number) => selected.some((s) => s.id === id);
  const full = selected.length >= max;

  const toggle = (c: Company) => {
    if (disabled) return;
    if (isSelected(c.id)) {
      onChange(selected.filter((s) => s.id !== c.id));
    } else if (max === 1) {
      onChange([pick(c)]);
    } else if (!full) {
      onChange([...selected, pick(c)]);
    }
  };

  const addPage = () => {
    const next = [...selected];
    for (const c of rows) {
      if (next.length >= max) break;
      if (!excludeIds.includes(c.id) && !next.some((s) => s.id === c.id)) next.push(pick(c));
    }
    onChange(next);
  };

  return (
    <div className="space-y-2">
      {selected.length > 0 ? (
        <div className="flex max-h-28 flex-wrap gap-1.5 overflow-y-auto" aria-label="Empresas elegidas">
          {selected.map((s) => (
            <span key={s.id} className="inline-flex items-center gap-1 rounded-full border border-primary-200 bg-primary-50 px-2 py-0.5 text-xs text-primary-800">
              <span className="max-w-[16rem] truncate">{s.business_name}</span>
              {disabled ? null : (
                <button
                  type="button"
                  aria-label={`Quitar ${s.business_name}`}
                  onClick={() => onChange(selected.filter((x) => x.id !== s.id))}
                  className="text-primary-600 hover:text-primary-900"
                >
                  <i className="fas fa-xmark text-2xs" />
                </button>
              )}
            </span>
          ))}
        </div>
      ) : null}

      <input
        type="search"
        value={q}
        disabled={disabled}
        onChange={(e) => setQ(e.target.value)}
        placeholder="Buscar por RUC o razón social"
        aria-label="Buscar empresa"
        className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-primary-500 focus:ring-2 focus:ring-primary-500 disabled:opacity-60"
      />

      {error ? <Alert variant="error" className="m-0">{error}</Alert> : null}

      <div className="max-h-56 overflow-y-auto rounded-lg border border-slate-200">
        {loading ? (
          <p className="m-0 px-3 py-3 text-sm text-slate-500"><i className="fas fa-spinner fa-spin mr-2" />Buscando…</p>
        ) : rows.length === 0 ? (
          <p className="m-0 px-3 py-3 text-sm text-slate-500">No hay empresas que coincidan.</p>
        ) : (
          <ul className="m-0 list-none divide-y divide-slate-100 p-0">
            {rows.map((c) => {
              const excluded = excludeIds.includes(c.id);
              const checked = isSelected(c.id);
              return (
                <li key={c.id}>
                  <label className={`flex items-center gap-2 px-3 py-2 text-sm ${excluded ? 'cursor-not-allowed opacity-50' : 'cursor-pointer hover:bg-slate-50'}`}>
                    <input
                      type={max === 1 ? 'radio' : 'checkbox'}
                      checked={checked}
                      disabled={disabled || excluded || (!checked && full && max !== 1)}
                      onChange={() => toggle(c)}
                      className="h-4 w-4"
                    />
                    <span className="font-mono text-xs text-slate-500">{c.ruc}</span>
                    <span className="min-w-0 flex-1 truncate text-slate-800">{c.business_name}</span>
                    {excluded ? <span className="text-2xs text-slate-500">Ya tiene acceso</span> : null}
                  </label>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
        <span>
          {total} {total === 1 ? 'empresa' : 'empresas'} · página {page} de {totalPages}
          {max > 1 ? ` · ${selected.length} elegida${selected.length === 1 ? '' : 's'}` : ''}
        </span>
        <span className="flex gap-1.5">
          {max > 1 ? (
            <button type="button" disabled={disabled || loading || rows.length === 0} onClick={addPage} className="rounded border border-slate-300 px-2 py-1 hover:bg-slate-50 disabled:opacity-50">
              Elegir las de esta página
            </button>
          ) : null}
          {max > 1 && selected.length > 0 ? (
            <button type="button" disabled={disabled} onClick={() => onChange([])} className="rounded border border-slate-300 px-2 py-1 hover:bg-slate-50 disabled:opacity-50">
              Quitar todas
            </button>
          ) : null}
          <button type="button" disabled={loading || page <= 1} onClick={() => setPage((p) => p - 1)} className="rounded border border-slate-300 px-2 py-1 hover:bg-slate-50 disabled:opacity-50" aria-label="Página anterior">
            <i className="fas fa-chevron-left" />
          </button>
          <button type="button" disabled={loading || page >= totalPages} onClick={() => setPage((p) => p + 1)} className="rounded border border-slate-300 px-2 py-1 hover:bg-slate-50 disabled:opacity-50" aria-label="Página siguiente">
            <i className="fas fa-chevron-right" />
          </button>
        </span>
      </div>
    </div>
  );
};

export default CompanyPicker;

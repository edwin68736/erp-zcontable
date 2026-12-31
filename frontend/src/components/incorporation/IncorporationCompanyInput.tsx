import { useEffect, useRef, useState } from 'react';
import { searchIncorporationCompanies, type CompanyLookup } from '../../services/incorporation';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

interface Props {
  id?: string;
  /** Id de la empresa elegida ('' = ninguna). */
  value: string;
  onChange: (companyId: string) => void;
  disabled?: boolean;
}

/** Elegir una empresa del ERP por RUC o razón social. Usa el buscador del módulo, que funciona con el permiso de Administración. */
const IncorporationCompanyInput = ({ id, value, onChange, disabled }: Props) => {
  const [text, setText] = useState('');
  const [results, setResults] = useState<CompanyLookup[]>([]);
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (value || text.trim().length < 2) {
      setResults([]);
      return undefined;
    }
    let cancelled = false;
    const t = window.setTimeout(() => {
      setLoading(true);
      searchIncorporationCompanies(text.trim())
        .then((r) => !cancelled && setResults(r))
        .catch(() => !cancelled && setResults([]))
        .finally(() => !cancelled && setLoading(false));
    }, 300);
    return () => {
      cancelled = true;
      window.clearTimeout(t);
    };
  }, [text, value]);

  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    return () => document.removeEventListener('mousedown', onDown);
  }, []);

  const showList = open && !value && text.trim().length >= 2;
  return (
    <div ref={rootRef} className="relative">
      <div className="flex gap-2">
        <input
          id={id}
          className={FIELD}
          value={text}
          disabled={disabled}
          autoComplete="off"
          placeholder="Buscar por RUC o razón social…"
          onChange={(e) => {
            setText(e.target.value);
            setOpen(true);
            if (value) onChange('');
          }}
          onFocus={() => setOpen(true)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') setOpen(false);
          }}
        />
        {value ? (
          <button type="button" className="rounded-lg border border-slate-300 px-3 text-sm text-slate-600 hover:bg-slate-50" onClick={() => { onChange(''); setText(''); }} aria-label="Quitar empresa">
            Quitar
          </button>
        ) : null}
      </div>
      {showList ? (
        <ul role="listbox" className="absolute z-20 mt-1 max-h-56 w-full overflow-y-auto rounded-lg border border-slate-200 bg-white text-sm shadow-lg">
          {loading ? <li className="px-3 py-2 text-slate-500">Buscando…</li> : null}
          {!loading && results.length === 0 ? <li className="px-3 py-2 text-slate-500">Sin coincidencias</li> : null}
          {results.map((c) => (
            <li key={c.id} role="option" aria-selected={false}>
              <button
                type="button"
                className="flex w-full items-center justify-between gap-2 px-3 py-2 text-left hover:bg-primary-50"
                onClick={() => {
                  onChange(String(c.id));
                  setText(`${c.ruc} · ${c.business_name}`);
                  setOpen(false);
                }}
              >
                <span className="font-medium text-slate-800">{c.business_name}</span>
                <span className="font-mono text-xs text-slate-500">{c.ruc}</span>
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
};

export default IncorporationCompanyInput;

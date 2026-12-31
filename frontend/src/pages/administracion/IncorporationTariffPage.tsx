import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { incorporationTariffService as api, type PlanTariff, type Tariff } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { notify } from '../../utils/notify';

const FIELD = 'w-full rounded-lg border border-slate-300 px-2 py-1.5 text-sm tabular-nums focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';
const TH = 'py-2 pr-3 text-xs font-semibold uppercase tracking-wide text-slate-500';

type TierRow = { capital_to: string; price: string; clauses_price: string };

const toRows = (p: PlanTariff): TierRow[] =>
  p.tiers.map((t) => ({ capital_to: String(t.capital_to), price: String(t.price), clauses_price: t.clauses_price != null ? String(t.clauses_price) : '' }));

const num = (v: string): number => Number(v.replace(',', '.'));

/** Tarifario: precios por tramo de capital de cada plan, servicios sueltos y costos estándar. Se edita con el permiso de catálogo. */
export default function IncorporationTariffPage() {
  const canEdit = auth.hasPermission(P.incorporationCatalog);
  const [data, setData] = useState<Tariff | null>(null);
  const [plan, setPlan] = useState('');
  const [rows, setRows] = useState<TierRow[]>([]);
  const [charges, setCharges] = useState<Record<string, string>>({});
  const [costs, setCosts] = useState<Record<string, string>>({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const apply = useCallback((t: Tariff, keep?: string) => {
    setData(t);
    const code = keep && t.plans.some((p) => p.plan_code === keep) ? keep : t.plans[0]?.plan_code ?? '';
    setPlan(code);
    const cur = t.plans.find((p) => p.plan_code === code);
    setRows(cur ? toRows(cur) : []);
    setCosts(Object.fromEntries((cur?.costs ?? []).map((c) => [c.key, String(c.amount)])));
    setCharges(Object.fromEntries(t.charges.map((c) => [c.key, String(c.amount)])));
  }, []);

  useEffect(() => {
    api.get().then((t) => apply(t)).catch((err) => setError(extractApiErrorMessage(err, 'No se pudo cargar el tarifario.')));
  }, [apply]);

  const current = data?.plans.find((p) => p.plan_code === plan);

  const pick = (code: string) => {
    setPlan(code);
    const cur = data?.plans.find((p) => p.plan_code === code);
    setRows(cur ? toRows(cur) : []);
    setCosts(Object.fromEntries((cur?.costs ?? []).map((c) => [c.key, String(c.amount)])));
  };

  const setRow = (i: number, k: keyof TierRow, v: string) => setRows((rs) => rs.map((r, j) => (j === i ? { ...r, [k]: v } : r)));

  const run = async (op: () => Promise<Tariff>, ok: string) => {
    setBusy(true);
    setError('');
    try {
      apply(await op(), plan);
      notify.success(ok);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo guardar.'));
    } finally {
      setBusy(false);
    }
  };

  const saveTiers = () => {
    const tiers = rows.map((r) => ({ capital_to: num(r.capital_to), price: num(r.price), clauses_price: r.clauses_price.trim() === '' ? null : num(r.clauses_price) }));
    if (tiers.some((t) => !Number.isFinite(t.capital_to) || !Number.isFinite(t.price) || (t.clauses_price != null && !Number.isFinite(t.clauses_price)))) {
      setError('Revise los tramos: todos los montos deben ser números.');
      return;
    }
    void run(() => api.saveTiers(plan, tiers), `Tarifario de ${plan} guardado`);
  };

  const savePrices = (scope: string, values: Record<string, string>, label: string) => {
    const amounts = Object.fromEntries(Object.entries(values).map(([k, v]) => [k, num(v)]));
    if (Object.values(amounts).some((n) => !Number.isFinite(n))) {
      setError('Revise los montos: deben ser números.');
      return;
    }
    void run(() => api.savePrices(scope, amounts), `${label} guardados`);
  };

  return (
    <div className="space-y-4">
      <div>
        <Link to="/administracion/constitucion-empresas" className="text-xs font-semibold text-primary-700 hover:underline">
          ← Administración · Constitución de empresas
        </Link>
        <PageHeading hint="Precios por tramo de capital de cada plan, servicios sueltos y costos estándar. Los cambios valen para los expedientes nuevos y las cotizaciones; los costos ya definidos en un expediente no se tocan.">
          Tarifario
        </PageHeading>
      </div>
      {error ? <Alert variant="error">{error}</Alert> : null}
      {!canEdit ? <Alert variant="info">Solo se consulta: para cambiar precios se necesita el permiso de catálogo.</Alert> : null}

      <section className={CARD} aria-label="Precios por tramo de capital">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-bold text-slate-800">Precio por tramo de capital</h2>
          <div className="flex flex-wrap gap-1.5">
            {data?.plans.map((p) => (
              <button key={p.plan_code} type="button" onClick={() => pick(p.plan_code)}
                className={`rounded-full border px-3 py-1 text-xs font-semibold ${p.plan_code === plan ? 'border-primary-600 bg-primary-600 text-white' : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'}`}>
                {p.plan_code} · {p.plan_name}
              </button>
            ))}
          </div>
        </div>
        <p className="mt-1 text-xs text-slate-500">Cada tramo vale hasta el capital indicado (empieza donde termina el anterior). Si la minuta lleva cláusulas o facultades especiales se usa el precio de la última columna.</p>
        <div className="mt-2 max-h-[28rem] overflow-auto">
          <table className="w-full text-left text-sm">
            <thead className="sticky top-0 bg-white">
              <tr className="border-b border-slate-200">
                <th className={TH}>Capital hasta (S/)</th>
                <th className={TH}>Precio (S/)</th>
                <th className={TH}>Con cláusulas (S/)</th>
                <th className={TH} />
              </tr>
            </thead>
            <tbody>
              {rows.map((r, i) => (
                <tr key={i} className="border-b border-slate-100">
                  <td className="py-1 pr-3"><input className={FIELD} inputMode="decimal" value={r.capital_to} disabled={!canEdit} onChange={(e) => setRow(i, 'capital_to', e.target.value)} aria-label={`Capital tope del tramo ${i + 1}`} /></td>
                  <td className="py-1 pr-3"><input className={FIELD} inputMode="decimal" value={r.price} disabled={!canEdit} onChange={(e) => setRow(i, 'price', e.target.value)} aria-label={`Precio del tramo ${i + 1}`} /></td>
                  <td className="py-1 pr-3"><input className={FIELD} inputMode="decimal" value={r.clauses_price} disabled={!canEdit} placeholder="No aplica" onChange={(e) => setRow(i, 'clauses_price', e.target.value)} aria-label={`Precio con cláusulas del tramo ${i + 1}`} /></td>
                  <td className="py-1">
                    {canEdit ? <button type="button" className="text-xs text-red-700 hover:underline" onClick={() => setRows((rs) => rs.filter((_, j) => j !== i))}>Quitar</button> : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {canEdit ? (
          <div className="mt-3 flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => setRows((rs) => [...rs, { capital_to: '', price: '', clauses_price: '' }])}>Agregar tramo</Button>
            <Button onClick={saveTiers} disabled={busy}>{busy ? 'Guardando…' : `Guardar tarifario de ${plan}`}</Button>
          </div>
        ) : null}
      </section>

      <div className="grid gap-4 lg:grid-cols-2">
        <section className={CARD} aria-label="Servicios sueltos">
          <h2 className="text-sm font-bold text-slate-800">Servicios sueltos (cargos adicionales)</h2>
          <p className="mt-1 text-xs text-slate-500">Monto que se sugiere al agregar el cargo. Los derechos de terceros se cobran al costo y no llevan monto fijo.</p>
          <ul className="mt-2 space-y-1.5">
            {data?.charges.map((c) => (
              <li key={c.key} className="flex items-center justify-between gap-3 text-sm">
                <span className="text-slate-700">{c.label}</span>
                <input className={`${FIELD} !w-28`} inputMode="decimal" value={charges[c.key] ?? ''} disabled={!canEdit} onChange={(e) => setCharges((p) => ({ ...p, [c.key]: e.target.value }))} aria-label={c.label} />
              </li>
            ))}
          </ul>
          {canEdit ? <div className="mt-3"><Button onClick={() => savePrices('charge', charges, 'Servicios sueltos')} disabled={busy}>Guardar servicios</Button></div> : null}
        </section>

        <section className={CARD} aria-label="Costos estándar">
          <h2 className="text-sm font-bold text-slate-800">Costos estándar de {plan}</h2>
          <p className="mt-1 text-xs text-slate-500">Lo que paga el estudio a terceros y se precarga como egreso en cada expediente de este plan.</p>
          {current && current.costs.length === 0 ? <p className="mt-2 text-sm text-slate-500">Este plan no tiene costos estándar.</p> : null}
          <ul className="mt-2 space-y-1.5">
            {current?.costs.map((c) => (
              <li key={c.key} className="flex items-center justify-between gap-3 text-sm">
                <span className="text-slate-700">{c.label}</span>
                <input className={`${FIELD} !w-28`} inputMode="decimal" value={costs[c.key] ?? ''} disabled={!canEdit} onChange={(e) => setCosts((p) => ({ ...p, [c.key]: e.target.value }))} aria-label={c.label} />
              </li>
            ))}
          </ul>
          {canEdit && current && current.costs.length > 0 ? <div className="mt-3"><Button onClick={() => savePrices(`cost:${plan}`, costs, `Costos de ${plan}`)} disabled={busy}>Guardar costos</Button></div> : null}
        </section>
      </div>
    </div>
  );
}

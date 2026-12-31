import { useCallback, useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import {
  incorporationCertService,
  incorporationControlService as api,
  incorporationService,
  type CertAlerts,
  type ControlDashboard,
  type ControlKind,
  type ControlRow,
  type IncorporationPlan,
  type Productivity,
  type Results,
  type Thresholds,
} from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { formatMoneyPen } from '../../utils/format';
import { notify } from '../../utils/notify';

const FIELD = 'rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-3 shadow-sm';
const TH = 'py-2 pr-3 text-xs font-semibold uppercase tracking-wide text-slate-500';

const monthNow = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
};
const monthsBack = (n: number) => {
  const d = new Date();
  d.setMonth(d.getMonth() - n);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
};
const monthLabel = (m: string) => {
  const [y, mm] = m.split('-').map(Number);
  const txt = new Intl.DateTimeFormat('es-PE', { month: 'long', year: 'numeric' }).format(new Date(y, mm - 1, 1)).replace(' de ', ' ');
  return txt.charAt(0).toUpperCase() + txt.slice(1);
};

const KIND_TITLE: Record<ControlKind, string> = {
  atrasados: 'Atrasados',
  inactivos: 'Sin movimiento',
  abandonar: '¿Abandonar?',
  pausados: 'Esperando al cliente',
  por_convertir: 'Por pasar a cliente del estudio',
  sin_empresa: 'Con RUC y sin empresa creada',
};
const KIND_HINT: Record<ControlKind, string> = {
  atrasados: 'Pasaron el plazo total esperado, sin contar los días en que se esperó al cliente.',
  inactivos: 'No tuvieron ningún cambio en los últimos días y no están esperando al cliente.',
  abandonar: 'Llevan mucho tiempo abiertos: conviene terminarlos o abandonarlos.',
  pausados: 'El plazo del estudio está detenido hasta que el cliente responda.',
  por_convertir: 'Terminaron, pero su empresa sigue como cliente externo: falta firmar contabilidad y pasarla a cliente del estudio.',
  sin_empresa: 'Ya tienen RUC pero nadie creó la empresa en el ERP. Cree la empresa desde la ficha.',
};

function ThresholdsDialog({ initial, onCancel, onSaved }: { initial: Thresholds; onCancel: () => void; onSaved: (t: Thresholds) => void }) {
  const [v, setV] = useState({ target_days: String(initial.target_days), dormant_warn: String(initial.dormant_warn), dormant_alert: String(initial.dormant_alert), abandon_ask: String(initial.abandon_ask) });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    try {
      onSaved(await api.saveThresholds({ target_days: Number(v.target_days), dormant_warn: Number(v.dormant_warn), dormant_alert: Number(v.dormant_alert), abandon_ask: Number(v.abandon_ask) }));
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudieron guardar los plazos.'));
      setBusy(false);
    }
  };
  const row = (id: string, label: string, hint: string, key: keyof typeof v) => (
    <div>
      <label htmlFor={id} className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</label>
      <input id={id} inputMode="numeric" className={`${FIELD} w-full`} value={v[key]} onChange={(e) => setV({ ...v, [key]: e.target.value })} />
      <p className="mt-0.5 text-xs text-slate-500">{hint}</p>
    </div>
  );
  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !busy && onCancel()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Plazos y avisos" className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white p-5 shadow-2xl sm:rounded-2xl">
        <h2 className="text-lg font-semibold text-slate-900">Plazos y avisos</h2>
        <p className="mt-1 text-sm text-slate-600">Todos en días. Cambian los avisos de aquí y de la grilla de expedientes.</p>
        <div className="mt-3 space-y-3">
          {error ? <Alert variant="error">{error}</Alert> : null}
          {row('th-target', 'Plazo total esperado', 'Pasado este plazo (sin las esperas del cliente) el expediente se marca atrasado.', 'target_days')}
          {row('th-warn', 'Aviso por inactividad', 'Días sin ningún cambio para avisar en amarillo.', 'dormant_warn')}
          {row('th-alert', 'Alerta por inactividad', 'Días sin ningún cambio para alertar en rojo.', 'dormant_alert')}
          {row('th-ask', 'Preguntar «¿abandonar?»', 'Días abiertos a partir de los cuales conviene decidir.', 'abandon_ask')}
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancel} disabled={busy}>Cancelar</Button>
          <Button onClick={() => void submit()} disabled={busy}>{busy ? 'Guardando…' : 'Guardar'}</Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

/** Control de constitución de empresas: qué está atrasado o parado, quién rinde cuánto y cuánto deja cada plan. */
const IncorporationControlPage = () => {
  const canSupervise = auth.hasPermission(P.incorporationSupervise);
  const canFinance = auth.hasPermission(P.incorporationFinance);
  const canCatalog = auth.hasPermission(P.incorporationCatalog);

  const [plans, setPlans] = useState<IncorporationPlan[]>([]);
  const [plan, setPlan] = useState('');
  const [dash, setDash] = useState<ControlDashboard | null>(null);
  const [certs, setCerts] = useState<CertAlerts | null>(null);
  const [kind, setKind] = useState<ControlKind>('atrasados');
  const [rows, setRows] = useState<ControlRow[]>([]);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(25);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState('');
  const [thDlg, setThDlg] = useState(false);

  const [pMonth, setPMonth] = useState(monthNow());
  const [prod, setProd] = useState<Productivity | null>(null);
  const [rFrom, setRFrom] = useState(monthsBack(2));
  const [rTo, setRTo] = useState(monthNow());
  const [res, setRes] = useState<Results | null>(null);

  useEffect(() => {
    incorporationService.plans().then(setPlans).catch(() => undefined);
    incorporationCertService.alerts().then(setCerts).catch(() => undefined);
  }, []);

  const loadDash = useCallback(() => {
    api.dashboard(plan || undefined).then((d) => { setDash(d); setError(''); }).catch((err) => setError(extractApiErrorMessage(err, 'No se pudo cargar el tablero.')));
  }, [plan]);

  const loadList = useCallback(async () => {
    try {
      const r = await api.list({ kind, plan: plan || undefined, page, per_page: perPage });
      setRows(r.data);
      setTotal(r.total);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar la lista.'));
    }
  }, [kind, plan, page, perPage]);

  useEffect(() => { loadDash(); }, [loadDash]);
  useEffect(() => { void loadList(); }, [loadList]);

  useEffect(() => {
    if (!canSupervise) return;
    api.productivity(pMonth, plan || undefined).then(setProd).catch((err) => setError(extractApiErrorMessage(err, 'No se pudo cargar la productividad.')));
  }, [canSupervise, pMonth, plan]);

  useEffect(() => {
    if (!canFinance) return;
    api.results(rFrom, rTo, plan || undefined).then(setRes).catch(() => setRes(null));
  }, [canFinance, rFrom, rTo, plan]);

  const pick = (k: ControlKind) => { setKind(k); setPage(1); };

  const stat = (label: string, value: number | string | undefined, tone: string, k?: ControlKind) => {
    const body = (
      <>
        <span className="block text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</span>
        <span className={`mt-1 block text-2xl font-semibold tabular-nums ${tone}`}>{value ?? '—'}</span>
      </>
    );
    if (!k) return <div className={CARD}>{body}</div>;
    return (
      <button type="button" onClick={() => pick(k)} className={`${CARD} text-left hover:border-primary-300 ${kind === k ? 'border-primary-400 ring-2 ring-primary-200' : ''}`}>{body}</button>
    );
  };
  const warn = (n: number | undefined) => ((n ?? 0) > 0 ? 'text-amber-700' : 'text-slate-800');
  const danger = (n: number | undefined) => ((n ?? 0) > 0 ? 'text-red-700' : 'text-slate-800');

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Constitución de empresas</p>
          <PageHeading hint="Qué expedientes están atrasados, sin movimiento o esperando al cliente; cuánto rinde cada persona y cuánto deja cada plan. Los días en que se espera al cliente no cuentan contra el estudio.">
            Control
          </PageHeading>
        </div>
        <div className="flex flex-wrap gap-2">
          <select className={FIELD} value={plan} onChange={(e) => { setPlan(e.target.value); setPage(1); }} aria-label="Plan">
            <option value="">Todos los planes</option>
            {plans.map((p) => <option key={p.code} value={p.code}>{p.name}</option>)}
          </select>
          {canCatalog && dash ? <Button variant="secondary" onClick={() => setThDlg(true)}><i className="fas fa-sliders mr-1.5" aria-hidden />Plazos y avisos</Button> : null}
        </div>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {stat('En curso', dash?.in_progress, 'text-slate-800')}
        {stat(`Atrasados (> ${dash?.thresholds.target_days ?? 30} d)`, dash?.late, danger(dash?.late), 'atrasados')}
        {stat('Sin movimiento', dash?.dormant, warn(dash?.dormant), 'inactivos')}
        {stat('¿Abandonar?', dash?.ask_abandon, warn(dash?.ask_abandon), 'abandonar')}
        {stat('Esperando al cliente', dash?.paused, 'text-slate-800', 'pausados')}
        {stat('Por pasar a contabilidad', dash?.to_convert, warn(dash?.to_convert), 'por_convertir')}
        {stat('RUC sin empresa creada', dash?.no_company, warn(dash?.no_company), 'sin_empresa')}
        {dash?.income_month !== undefined ? stat('Cobrado en el mes', formatMoneyPen(dash.income_month), 'text-emerald-700') : stat('Terminados en el mes', dash?.finished_month, 'text-slate-800')}
      </div>

      {certs && (certs.expiring > 0 || certs.expired > 0 || certs.packages_expiring > 0) ? (
        <Alert variant="warning">
          Certificados digitales: {certs.expired > 0 ? `${certs.expired} vencido${certs.expired === 1 ? '' : 's'} sin descargar. ` : ''}
          {certs.expiring > 0 ? `${certs.expiring} por vencer. ` : ''}
          {certs.packages_expiring > 0 ? `${certs.packages_expiring} paquete${certs.packages_expiring === 1 ? '' : 's'} por vencer con cupo libre. ` : ''}
          <Link to="/administracion/constitucion-certificados" className="font-semibold underline">Ver certificados</Link>
        </Alert>
      ) : null}

      {dash && dash.by_plan.length > 0 ? (
        <section className={CARD} aria-label="En curso por plan">
          <h2 className="mb-2 text-sm font-semibold text-slate-800">En curso por plan</h2>
          <div className="flex flex-wrap gap-2">
            {dash.by_plan.map((p) => (
              <span key={p.plan_code} className="rounded-full bg-slate-100 px-3 py-1 text-xs text-slate-700">
                <span className="font-mono font-semibold">{p.plan_code}</span> {p.plan_name}: <strong>{p.in_progress}</strong>
                {p.late > 0 ? <span className="ml-1 font-semibold text-red-700">({p.late} atrasados)</span> : null}
              </span>
            ))}
          </div>
        </section>
      ) : null}

      {dash?.by_stage && dash.by_stage.length > 0 ? (
        <section className={CARD} aria-label="En curso por etapa">
          <h2 className="mb-1 text-sm font-semibold text-slate-800">En curso por etapa</h2>
          <p className="mb-2 text-xs text-slate-500">Cada expediente cuenta en la primera etapa que aún no está en OK: dónde se está atascando el trabajo.</p>
          <ul className="grid gap-x-6 gap-y-1 sm:grid-cols-2 lg:grid-cols-3">
            {dash.by_stage.map((st) => (
              <li key={st.key} className="flex items-center justify-between gap-2 border-b border-slate-100 py-1 text-sm">
                <span className={st.count > 0 ? 'text-slate-800' : 'text-slate-400'}>{st.name}</span>
                <strong className={st.count > 0 ? 'tabular-nums text-slate-900' : 'tabular-nums text-slate-300'}>{st.count}</strong>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {dash?.commercial && dash.commercial.length > 0 ? (
        <section className={CARD} aria-label="Resultado comercial">
          <h2 className="mb-1 text-sm font-semibold text-slate-800">Resultado comercial</h2>
          <p className="mb-2 text-xs text-slate-500">De los expedientes terminados de este plan, qué pasó con el contrato contable.</p>
          <div className="flex flex-wrap gap-2">
            {dash.commercial.map((c) => (
              <span key={c.key || 'sin_dato'} className="rounded-full bg-slate-100 px-3 py-1 text-xs text-slate-700">
                {c.name}: <strong>{c.count}</strong>
              </span>
            ))}
          </div>
        </section>
      ) : null}

      <section className={CARD} aria-label={KIND_TITLE[kind]}>
        <h2 className="text-sm font-semibold text-slate-800">{KIND_TITLE[kind]} <span className="font-normal text-slate-500">· {total}</span></h2>
        <p className="mb-2 text-xs text-slate-500">{KIND_HINT[kind]}</p>
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead>
              <tr className="border-b border-slate-200 text-left">
                <th className={TH}>Expediente</th>
                <th className={TH}>Responsable</th>
                <th className={TH}>Abierto</th>
                <th className={`${TH} text-right`}>Días</th>
                <th className={`${TH} text-right`}>Del estudio</th>
                <th className={TH}>Estado</th>
                <th className={TH}>Empresa</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.id} className="border-b border-slate-100 hover:bg-slate-50">
                  <td className="py-2 pr-3">
                    <Link to={`/administracion/constitucion-empresas/${r.id}`} className="font-mono font-semibold text-primary-700 hover:underline">{r.code}</Link>
                    <span className="block text-xs text-slate-500">{r.business_name}</span>
                  </td>
                  <td className="py-2 pr-3">{r.responsible_name}</td>
                  <td className="py-2 pr-3">{fmtDay(r.opened_at)}</td>
                  <td className="py-2 pr-3 text-right tabular-nums">{r.days_open}</td>
                  <td className={`py-2 pr-3 text-right tabular-nums ${r.control.late ? 'font-semibold text-red-700' : ''}`}>
                    {r.control.net_days}
                    {r.control.paused_days > 0 ? <span className="block text-[11px] font-normal text-slate-400">{r.control.paused_days} d esperando</span> : null}
                  </td>
                  <td className="py-2 pr-3 text-xs">
                    {r.control.paused_now ? <span className="rounded-full bg-sky-100 px-2 py-0.5 font-semibold text-sky-800">Espera: {r.control.paused_now}</span> : null}
                    {r.control.late ? <span className="mr-1 rounded-full bg-red-100 px-2 py-0.5 font-semibold text-red-700">Atrasado</span> : null}
                    {r.control.dormant ? <span className={`mr-1 rounded-full px-2 py-0.5 font-semibold ${r.control.dormant === 'rojo' ? 'bg-red-100 text-red-700' : 'bg-amber-100 text-amber-800'}`}>{r.control.idle_days} d sin movimiento</span> : null}
                    {r.control.ask_abandon ? <span className="rounded-full bg-slate-200 px-2 py-0.5 font-semibold text-slate-700">¿Abandonar?</span> : null}
                    {r.status === 'terminado' ? <span className="rounded-full bg-emerald-100 px-2 py-0.5 font-semibold text-emerald-800">Terminado</span> : null}
                  </td>
                  <td className="py-2 text-xs">
                    {r.company_id ? (
                      <>
                        <span className="block text-slate-700">{r.company_name}</span>
                        {kind === 'por_convertir' && auth.hasPermission(P.companiesConvertToStudio) ? (
                          <Link to={`/companies/external?q=${encodeURIComponent(r.ruc)}`} className="font-medium text-primary-700 hover:underline">Pasar a cliente del estudio</Link>
                        ) : null}
                      </>
                    ) : <span className="text-slate-400">{r.ruc ? `RUC ${r.ruc}` : '—'}</span>}
                  </td>
                </tr>
              ))}
              {rows.length === 0 ? <tr><td colSpan={7} className="py-6 text-center text-slate-500">Nada por atender en esta lista.</td></tr> : null}
            </tbody>
          </table>
        </div>
        <Pagination page={page} perPage={perPage} total={total} onPageChange={setPage} onPerPageChange={(n) => { setPerPage(n); setPage(1); }} perPageOptions={[25, 50, 100]} />
      </section>

      {canSupervise ? (
        <section className={CARD} aria-label="Productividad">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-slate-800">Productividad por persona</h2>
              <p className="text-xs text-slate-500">El tiempo del estudio no cuenta las esperas del cliente. Los expedientes con devolución no entran al promedio.</p>
            </div>
            <input type="month" className={FIELD} value={pMonth} max={monthNow()} onChange={(e) => e.target.value && setPMonth(e.target.value)} aria-label="Mes de productividad" />
          </div>
          <div className="overflow-x-auto">
            <table className="min-w-full text-sm">
              <thead>
                <tr className="border-b border-slate-200 text-left">
                  <th className={TH}>Persona</th>
                  <th className={`${TH} text-right`}>Abiertos</th>
                  <th className={`${TH} text-right`}>Terminados</th>
                  <th className={`${TH} text-right`}>Abandonados</th>
                  <th className={`${TH} text-right`}>Con devolución</th>
                  <th className={`${TH} text-right`}>Prom. estudio</th>
                  <th className={`${TH} text-right`}>Prom. corrido</th>
                  <th className={`${TH} text-right`}>En plazo{prod ? ` (≤ ${prod.target_days} d)` : ''}</th>
                </tr>
              </thead>
              <tbody>
                {(prod?.rows ?? []).map((r) => (
                  <tr key={r.user_id} className="border-b border-slate-100">
                    <td className="py-2 pr-3 font-medium text-slate-800">{r.user_name || `Usuario ${r.user_id}`}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{r.assigned}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{r.finished}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{r.abandoned}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{r.with_refund}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{r.finished ? `${r.avg_net} d` : '—'}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{r.finished ? `${r.avg_gross} d` : '—'}</td>
                    <td className="py-2 text-right tabular-nums">{r.finished ? `${r.on_time_pct}%` : '—'}</td>
                  </tr>
                ))}
                {prod && prod.rows.length === 0 ? <tr><td colSpan={8} className="py-6 text-center text-slate-500">No hubo expedientes en {monthLabel(pMonth)}.</td></tr> : null}
              </tbody>
              {prod && prod.rows.length > 1 ? (
                <tfoot>
                  <tr className="font-semibold text-slate-800">
                    <td className="py-2 pr-3">Total</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{prod.totals.assigned}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{prod.totals.finished}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{prod.totals.abandoned}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{prod.totals.with_refund}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{prod.totals.finished ? `${prod.totals.avg_net} d` : '—'}</td>
                    <td className="py-2 pr-3 text-right tabular-nums">{prod.totals.finished ? `${prod.totals.avg_gross} d` : '—'}</td>
                    <td className="py-2 text-right tabular-nums">{prod.totals.finished ? `${prod.totals.on_time_pct}%` : '—'}</td>
                  </tr>
                </tfoot>
              ) : null}
            </table>
          </div>
        </section>
      ) : null}

      {canFinance ? (
        <section className={CARD} aria-label="Estado de resultados">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-slate-800">Estado de resultados</h2>
              <p className="text-xs text-slate-500">Por mes de apertura: lo cobrado (menos devoluciones) contra los egresos que paga el estudio. Los anulados no entran.</p>
            </div>
            <div className="flex items-center gap-2 text-sm">
              <input type="month" className={FIELD} value={rFrom} max={rTo} onChange={(e) => e.target.value && setRFrom(e.target.value)} aria-label="Desde" />
              <span className="text-slate-500">a</span>
              <input type="month" className={FIELD} value={rTo} min={rFrom} max={monthNow()} onChange={(e) => e.target.value && setRTo(e.target.value)} aria-label="Hasta" />
            </div>
          </div>
          <div className="overflow-x-auto">
            <table className="min-w-full text-sm">
              <thead>
                <tr className="border-b border-slate-200 text-left">
                  <th className={TH}>Mes / plan</th>
                  <th className={`${TH} text-right`}>Exped.</th>
                  <th className={`${TH} text-right`}>Por cobrar</th>
                  <th className={`${TH} text-right`}>Cobrado</th>
                  <th className={`${TH} text-right`}>Costo</th>
                  <th className={`${TH} text-right`}>Utilidad</th>
                  <th className={`${TH} text-right`}>Margen</th>
                </tr>
              </thead>
              <tbody>
                {(res?.totals ?? []).map((t) => (
                  <ResultGroup key={t.month} total={t} rows={(res?.rows ?? []).filter((r) => r.month === t.month)} />
                ))}
                {res && res.totals.length === 0 ? <tr><td colSpan={7} className="py-6 text-center text-slate-500">No hubo expedientes en ese periodo.</td></tr> : null}
              </tbody>
            </table>
          </div>
          {res && res.totals.some((t) => t.unconfirmed > 0) ? (
            <p className="mt-2 text-xs text-amber-700">Hay expedientes cuyos egresos aún no se confirmaron: el costo y la utilidad de esos meses pueden estar incompletos.</p>
          ) : null}
        </section>
      ) : null}

      {thDlg && dash ? (
        <ThresholdsDialog
          initial={dash.thresholds}
          onCancel={() => setThDlg(false)}
          onSaved={() => {
            setThDlg(false);
            loadDash();
            void loadList();
            void notify.success('Plazos actualizados');
          }}
        />
      ) : null}
    </div>
  );
};

function ResultGroup({ total, rows }: { total: Results['totals'][number]; rows: Results['rows'] }) {
  const money = (n: number) => formatMoneyPen(n);
  const tone = (n: number) => (n < 0 ? 'text-red-700' : 'text-slate-800');
  return (
    <>
      <tr className="border-b border-slate-200 bg-slate-50 font-semibold text-slate-800">
        <td className="py-2 pr-3">{monthLabel(total.month)}</td>
        <td className="py-2 pr-3 text-right tabular-nums">{total.files}</td>
        <td className="py-2 pr-3 text-right tabular-nums">{money(total.balance)}</td>
        <td className="py-2 pr-3 text-right tabular-nums">{money(total.paid)}</td>
        <td className="py-2 pr-3 text-right tabular-nums">{money(total.cost)}</td>
        <td className={`py-2 pr-3 text-right tabular-nums ${tone(total.profit)}`}>{money(total.profit)}</td>
        <td className="py-2 text-right tabular-nums">{total.paid > 0 ? `${total.margin}%` : '—'}</td>
      </tr>
      {rows.map((r) => (
        <tr key={`${r.month}-${r.plan_code}`} className="border-b border-slate-100 text-slate-700">
          <td className="py-1.5 pl-4 pr-3"><span className="font-mono text-xs">{r.plan_code}</span> {r.plan_name}</td>
          <td className="py-1.5 pr-3 text-right tabular-nums">{r.files}</td>
          <td className="py-1.5 pr-3 text-right tabular-nums">{money(r.balance)}</td>
          <td className="py-1.5 pr-3 text-right tabular-nums">{money(r.paid)}</td>
          <td className="py-1.5 pr-3 text-right tabular-nums">{money(r.cost)}</td>
          <td className={`py-1.5 pr-3 text-right tabular-nums ${tone(r.profit)}`}>{money(r.profit)}</td>
          <td className="py-1.5 text-right tabular-nums">{r.paid > 0 ? `${r.margin}%` : '—'}</td>
        </tr>
      ))}
    </>
  );
}

export default IncorporationControlPage;

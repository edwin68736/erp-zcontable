import { useCallback, useEffect, useState, type ReactNode } from 'react';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import { Link } from 'react-router-dom';
import ReasonDialog from './ReasonDialog';
import {
  PAY_STATUS_LABEL,
  incorporationMoneyService as api,
  incorporationService,
  type MoneyCatalogs,
  type MoneyDetail,
  type PayStatus,
} from '../../services/incorporation';
import type { IncorporationFileDetail } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { formatMoneyPen } from '../../utils/format';
import { notify } from '../../utils/notify';
import { todayInLima } from '../../utils/birthdays';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30 disabled:bg-slate-50';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';
const SUB = 'mt-4 border-t border-slate-100 pt-3';

const PAY_BADGE: Record<PayStatus, string> = {
  sin_precio: 'bg-slate-100 text-slate-600',
  sin_cobro: 'bg-amber-100 text-amber-800',
  parcial: 'bg-amber-100 text-amber-800',
  cancelado: 'bg-emerald-100 text-emerald-800',
  no_cobrable: 'bg-slate-200 text-slate-700',
};

const KIND_LABEL: Record<string, string> = { adelanto: 'Adelanto', saldo: 'Saldo', otro: 'Otro' };
const REFUND_LABEL: Record<string, string> = { pendiente: 'Pendiente de aprobar', aprobada: 'Aprobada', rechazada: 'Rechazada' };

/** Número escrito por la persona («1,250.50» o «1250,5») → número, o NaN. */
function parseAmount(v: string): number {
  const t = v.trim().replace(/\s/g, '');
  if (!t) return NaN;
  const norm = t.includes(',') && !t.includes('.') ? t.replace(',', '.') : t.replace(/,/g, '');
  return Number(norm);
}

function Field({ label, children, className = '' }: { label: string; children: ReactNode; className?: string }) {
  return (
    <div className={className}>
      <span className={LABEL}>{label}</span>
      {children}
    </div>
  );
}

function Stat({ label, value, tone = '' }: { label: string; value: string; tone?: string }) {
  return (
    <div className="rounded-xl bg-slate-50 px-3 py-2">
      <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</div>
      <div className={`text-base font-semibold tabular-nums ${tone || 'text-slate-900'}`}>{value}</div>
    </div>
  );
}

type Form = null | 'payment' | 'charge' | 'expense' | 'refund';
type Voiding = null | { kind: 'payment' | 'charge' | 'expense' | 'refund'; id: number; text: string };

interface Props {
  file: IncorporationFileDetail;
  canManage: boolean;
  canSupervise: boolean;
  /** Avisa a la ficha que algo cambió (estado, historial, confirmación de egresos). */
  onChanged: () => void;
}

/** Dinero del expediente: costo, cargos adicionales, cobros, egresos, devoluciones y (con permiso de finanzas) el margen. */
const IncorporationMoneyPanel = ({ file, canManage, canSupervise, onChanged }: Props) => {
  const [money, setMoney] = useState<MoneyDetail | null>(null);
  const [cat, setCat] = useState<MoneyCatalogs | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState<Form>(null);
  const [voiding, setVoiding] = useState<Voiding>(null);
  const [priceEdit, setPriceEdit] = useState<string | null>(null);

  // Formularios (un solo estado plano; cada formulario usa sus campos).
  const [f, setF] = useState({ kind: 'adelanto', amount: '', date: '', method: 'yape', voucher_type: '', voucher_number: '', notes: '', concept: '', reason: '', paid_by: 'estudio' });
  const set = (k: keyof typeof f, v: string) => setF((p) => ({ ...p, [k]: v }));

  const load = useCallback(async () => {
    try {
      setMoney(await api.get(file.id));
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar el dinero del expediente.'));
    }
  }, [file.id]);

  useEffect(() => {
    void load();
  }, [load, file.row_version, file.status]);

  useEffect(() => {
    api.catalogs(file.plan_code).then(setCat).catch(() => undefined);
  }, [file.plan_code]);

  const open = file.status === 'en_curso' || file.status === 'terminado';
  const anulado = file.status === 'anulado';

  const exec = async (action: () => Promise<MoneyDetail>, okTitle: string) => {
    setBusy(true);
    try {
      setMoney(await action());
      setForm(null);
      setVoiding(null);
      onChanged();
      void notify.success(okTitle);
    } catch (err) {
      void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise los datos e intente de nuevo.'));
    } finally {
      setBusy(false);
    }
  };

  const openForm = (which: Exclude<Form, null>) => {
    if (!money) return;
    const base = { kind: 'adelanto', amount: '', date: todayInLima(), method: 'yape', voucher_type: '', voucher_number: '', notes: '', concept: '', reason: '', paid_by: 'estudio' };
    if (which === 'payment') {
      const hasPaid = money.payments.some((p) => !p.voided);
      base.kind = hasPaid ? 'saldo' : 'adelanto';
      const suggested = hasPaid ? money.balance : Math.round(money.total / 2);
      base.amount = suggested > 0 ? String(suggested) : '';
    }
    if (which === 'refund') base.amount = money.refund_suggestion && money.refund_suggestion.refund > 0 ? String(money.refund_suggestion.refund) : '';
    if (which === 'charge' && cat) {
      base.concept = cat.charge_concepts[0]?.key ?? '';
      base.amount = String(cat.charge_concepts[0]?.amount || '');
    }
    if (which === 'expense' && cat) base.concept = cat.expense_concepts[0]?.key ?? '';
    setF(base);
    setForm(which);
  };

  const submitForm = () => {
    const amount = parseAmount(f.amount);
    if (form === 'payment') {
      if (!(amount > 0)) return void notify.warning('Revise el cobro', 'Escriba un monto mayor que cero.');
      void exec(() => api.addPayment(file.id, { kind: f.kind, amount, paid_at: f.date, method: f.method, voucher_type: f.voucher_type, voucher_number: f.voucher_number, notes: f.notes }), 'Cobro registrado');
    } else if (form === 'charge') {
      if (!(amount > 0)) return void notify.warning('Revise el cargo', 'Escriba un monto mayor que cero.');
      void exec(() => api.addCharge(file.id, { concept: f.concept, amount, reason: f.reason }), 'Cargo adicional registrado');
    } else if (form === 'expense') {
      if (!(amount >= 0)) return void notify.warning('Revise el egreso', 'Escriba el monto (puede ser 0).');
      void exec(() => api.addExpense(file.id, { concept: f.concept, amount, paid_by: f.paid_by, paid_at: f.date, voucher: f.voucher_number, notes: f.notes }), 'Egreso registrado');
    } else if (form === 'refund') {
      if (!(amount > 0)) return void notify.warning('Revise la devolución', 'Escriba un monto mayor que cero.');
      void exec(() => api.requestRefund(file.id, { amount, method: f.method, reason: f.reason }), 'Devolución pedida: falta la aprobación de un supervisor');
    }
  };

  const savePrice = async (value: string | null) => {
    if (value === null) return;
    const n = parseAmount(value);
    if (!(n > 0)) return void notify.warning('Revise el costo', 'Escriba un monto mayor que cero.');
    setBusy(true);
    try {
      await incorporationService.update(file.id, { version: file.row_version, fields: { base_price: n } });
      setPriceEdit(null);
      onChanged();
      void notify.success('Costo base guardado');
    } catch (err) {
      void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise los datos e intente de nuevo.'));
    } finally {
      setBusy(false);
    }
  };

  const doVoid = async (reason: string) => {
    if (!voiding) return;
    const { kind, id } = voiding;
    const call = { payment: api.voidPayment, charge: api.voidCharge, expense: api.voidExpense, refund: null }[kind];
    if (kind === 'refund') {
      setMoney(await api.decideRefund(file.id, id, false, reason));
    } else if (call) {
      setMoney(await call(file.id, id, reason));
    }
    setVoiding(null);
    onChanged();
    void notify.success(kind === 'refund' ? 'Devolución rechazada' : 'Registro anulado');
  };

  if (anulado && !money) return null;
  if (error && !money) return <section className={CARD}><Alert variant="error">{error}</Alert></section>;
  if (!money) return <section className={CARD}><p className="text-sm text-slate-500">Cargando dinero…</p></section>;

  const priceShown = money.base_price != null ? formatMoneyPen(money.base_price) : 'Sin definir';
  const suggestionDiffers = money.suggested_price != null && money.suggested_price !== money.base_price;
  const payMethods = cat?.payment_methods ?? cat?.methods ?? [];
  const methodLabel = (k: string) => payMethods.find((m) => m.key === k)?.label ?? k;
  // «A cuenta de contabilidad» solo si la empresa enlazada ya es cliente del estudio (los externos no tienen cuenta).
  const canOnAccount = file.company_id != null && file.company_type === 'estudio';
  const voucherLabel = (k: string) => cat?.vouchers.find((m) => m.key === k)?.label ?? k;

  return (
    <section className={CARD} aria-label="Dinero del expediente">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-sm font-semibold text-slate-800">Dinero</h2>
        <span className={`rounded-full px-3 py-1 text-xs font-semibold ${PAY_BADGE[money.pay_status]}`}>{PAY_STATUS_LABEL[money.pay_status]}</span>
      </div>

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
        <div className="rounded-xl bg-slate-50 px-3 py-2">
          <div className="text-xs font-semibold uppercase tracking-wide text-slate-500">Costo base</div>
          {priceEdit !== null ? (
            <div className="mt-1 flex gap-1">
              <input className={FIELD} inputMode="decimal" value={priceEdit} onChange={(e) => setPriceEdit(e.target.value)} aria-label="Costo base" autoFocus />
              <Button disabled={busy} onClick={() => void savePrice(priceEdit)}>Ok</Button>
            </div>
          ) : (
            <div className="flex items-center gap-2">
              <span className="text-base font-semibold tabular-nums text-slate-900">{priceShown}</span>
              {canManage && !anulado ? (
                <button type="button" className="text-xs text-primary-700 hover:underline" onClick={() => setPriceEdit(money.base_price != null ? String(money.base_price) : '')}>
                  {money.base_price != null ? 'Cambiar' : 'Definir'}
                </button>
              ) : null}
            </div>
          )}
        </div>
        <Stat label="Cargos adicionales" value={formatMoneyPen(money.charges_total)} />
        <Stat label="Total" value={formatMoneyPen(money.total)} />
        <Stat label="Cobrado" value={formatMoneyPen(money.paid)} tone="text-emerald-700" />
        <Stat label="Por cobrar" value={formatMoneyPen(money.balance)} tone={money.balance > 0 ? 'text-amber-700' : ''} />
      </div>
      {money.on_account > 0 ? (
        <p className="mt-2 text-xs text-slate-600">
          De lo cobrado, {formatMoneyPen(money.on_account)} se cargó a cuenta de contabilidad
          {money.on_account_pending > 0 ? ` y Contabilidad todavía debe cobrar ${formatMoneyPen(money.on_account_pending)}.` : ' y ya está cobrado.'}
        </p>
      ) : null}
      {suggestionDiffers && canManage && !anulado ? (
        <p className="mt-2 text-xs text-slate-600">
          Según el tarifario y el capital ({file.capital != null ? formatMoneyPen(file.capital) : '—'}) corresponde {formatMoneyPen(money.suggested_price)}.{' '}
          <button type="button" className="text-primary-700 hover:underline" onClick={() => void savePrice(String(money.suggested_price))}>Usar ese costo</button>
        </p>
      ) : null}

      {/* Formulario en línea (uno a la vez) */}
      {form ? (
        <div className="mt-3 rounded-xl border border-primary-200 bg-primary-50/40 p-3">
          <h3 className="mb-2 text-sm font-semibold text-slate-800">
            {{ payment: 'Registrar cobro', charge: 'Agregar cargo adicional', expense: 'Agregar egreso', refund: 'Pedir devolución' }[form]}
          </h3>
          <div className="grid gap-3 sm:grid-cols-2">
            {form === 'payment' ? (
              <>
                <Field label="Tipo">
                  <select className={FIELD} value={f.kind} onChange={(e) => set('kind', e.target.value)}>
                    <option value="adelanto">Adelanto</option>
                    <option value="saldo">Saldo</option>
                    <option value="otro">Otro</option>
                  </select>
                </Field>
                <Field label="Monto (S/)"><input className={FIELD} inputMode="decimal" value={f.amount} onChange={(e) => set('amount', e.target.value)} aria-label="Monto" autoFocus /></Field>
                <Field label="Fecha del cobro"><input type="date" className={FIELD} value={f.date} max={todayInLima()} onChange={(e) => set('date', e.target.value)} /></Field>
                <Field label="Método">
                  <select className={FIELD} value={f.method} onChange={(e) => set('method', e.target.value)}>
                    {payMethods.map((m) => <option key={m.key} value={m.key} disabled={m.key === 'cuenta' && !canOnAccount}>{m.label}{m.key === 'cuenta' && !canOnAccount ? ' (requiere empresa cliente del estudio)' : ''}</option>)}
                  </select>
                </Field>
                {f.method === 'cuenta' ? (
                  <p className="text-xs text-slate-600 sm:col-span-2">
                    No entra dinero: se crea una deuda por este monto en la cuenta de la empresa, y Contabilidad la cobra y emite el comprobante.
                  </p>
                ) : null}
                {f.method !== 'cuenta' ? (
                <>
                <Field label="Comprobante">
                  <select className={FIELD} value={f.voucher_type} onChange={(e) => set('voucher_type', e.target.value)}>
                    <option value="">Sin comprobante</option>
                    {cat?.vouchers.map((m) => <option key={m.key} value={m.key}>{m.label}</option>)}
                  </select>
                </Field>
                <Field label="N.º de comprobante"><input className={FIELD} maxLength={30} value={f.voucher_number} onChange={(e) => set('voucher_number', e.target.value)} /></Field>
                </>
                ) : null}
                <Field label="Nota" className="sm:col-span-2"><input className={FIELD} maxLength={255} value={f.notes} onChange={(e) => set('notes', e.target.value)} /></Field>
              </>
            ) : null}
            {form === 'charge' ? (
              <>
                <Field label="Concepto">
                  <select className={FIELD} value={f.concept} onChange={(e) => { set('concept', e.target.value); const c = cat?.charge_concepts.find((x) => x.key === e.target.value); if (c?.amount) set('amount', String(c.amount)); }}>
                    {cat?.charge_concepts.map((m) => <option key={m.key} value={m.key}>{m.label}</option>)}
                  </select>
                </Field>
                <Field label="Monto (S/)"><input className={FIELD} inputMode="decimal" value={f.amount} onChange={(e) => set('amount', e.target.value)} aria-label="Monto" /></Field>
                <Field label="Motivo (obligatorio si es «Otro»)" className="sm:col-span-2"><input className={FIELD} maxLength={255} value={f.reason} onChange={(e) => set('reason', e.target.value)} /></Field>
              </>
            ) : null}
            {form === 'expense' ? (
              <>
                <Field label="Concepto">
                  <select className={FIELD} value={f.concept} onChange={(e) => set('concept', e.target.value)}>
                    {cat?.expense_concepts.map((m) => <option key={m.key} value={m.key}>{m.label}</option>)}
                  </select>
                </Field>
                <Field label="Monto (S/)"><input className={FIELD} inputMode="decimal" value={f.amount} onChange={(e) => set('amount', e.target.value)} aria-label="Monto" autoFocus /></Field>
                <Field label="Quién pagó">
                  <select className={FIELD} value={f.paid_by} onChange={(e) => set('paid_by', e.target.value)}>
                    <option value="estudio">El estudio (cuenta como costo)</option>
                    <option value="cliente">El cliente, directo (no cuenta)</option>
                  </select>
                </Field>
                <Field label="Fecha de pago"><input type="date" className={FIELD} value={f.date} max={todayInLima()} onChange={(e) => set('date', e.target.value)} /></Field>
                <Field label="Comprobante"><input className={FIELD} maxLength={60} value={f.voucher_number} onChange={(e) => set('voucher_number', e.target.value)} /></Field>
                <Field label="Nota"><input className={FIELD} maxLength={255} value={f.notes} onChange={(e) => set('notes', e.target.value)} /></Field>
              </>
            ) : null}
            {form === 'refund' ? (
              <>
                <Field label="Monto a devolver (S/)"><input className={FIELD} inputMode="decimal" value={f.amount} onChange={(e) => set('amount', e.target.value)} aria-label="Monto" autoFocus /></Field>
                <Field label="Cómo se devuelve">
                  <select className={FIELD} value={f.method} onChange={(e) => set('method', e.target.value)}>
                    {cat?.methods.map((m) => <option key={m.key} value={m.key}>{m.label}</option>)}
                  </select>
                </Field>
                <Field label="Motivo" className="sm:col-span-2"><input className={FIELD} maxLength={255} value={f.reason} onChange={(e) => set('reason', e.target.value)} placeholder="Ej. Cliente desiste; se retiene S/ 50 por reserva y avances" /></Field>
              </>
            ) : null}
          </div>
          <div className="mt-3 flex justify-end gap-2">
            <Button variant="secondary" disabled={busy} onClick={() => setForm(null)}>Cancelar</Button>
            <Button disabled={busy} onClick={submitForm}>{busy ? 'Guardando…' : 'Guardar'}</Button>
          </div>
        </div>
      ) : null}

      {/* Cobros */}
      <div className={SUB}>
        <div className="mb-2 flex items-center justify-between">
          <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">Cobros</h3>
          {canManage && open ? <Button variant="secondary" onClick={() => openForm('payment')}>Registrar cobro</Button> : null}
        </div>
        {money.payments.length === 0 ? <p className="text-sm text-slate-500">Todavía no hay cobros.</p> : (
          <ul className="divide-y divide-slate-100 text-sm">
            {money.payments.map((p) => (
              <li key={p.id} className={`flex flex-wrap items-center justify-between gap-2 py-1.5 ${p.voided ? 'text-slate-400 line-through' : ''}`}>
                <span>
                  <strong className="tabular-nums">{formatMoneyPen(p.amount)}</strong> · {KIND_LABEL[p.kind]} · {methodLabel(p.method)} · {fmtDay(p.paid_at)}
                  {p.method === 'cuenta' ? (
                    <>
                      {' · '}
                      {p.document_id ? (
                        <Link to={`/companies/${file.company_id}/statement`} className="text-primary-700 hover:underline">
                          deuda {p.document_number} · {p.document_status === 'pagado' ? 'cobrada' : p.document_status === 'anulado' ? 'anulada' : `pendiente ${formatMoneyPen(p.document_balance ?? p.amount)}`}
                        </Link>
                      ) : 'deuda en Contabilidad'}
                    </>
                  ) : p.voucher_type ? ` · ${voucherLabel(p.voucher_type)} ${p.voucher_number}${p.receipt_linked ? ' ✓ emitido por el ERP' : ''}` : ' · sin comprobante'}
                </span>
                <span className="flex items-center gap-2 text-xs text-slate-500">
                  {p.user_name}
                  {p.voided ? <em className="no-underline">Anulado: {p.void_reason}</em> : canSupervise ? (
                    <button type="button" className="text-red-700 hover:underline" onClick={() => setVoiding({ kind: 'payment', id: p.id, text: formatMoneyPen(p.amount) })}>Anular</button>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>

      {/* Cargos adicionales */}
      <div className={SUB}>
        <div className="mb-2 flex items-center justify-between">
          <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">Cargos adicionales</h3>
          {canManage && open ? <Button variant="secondary" onClick={() => openForm('charge')}>Agregar cargo</Button> : null}
        </div>
        {money.charges.length === 0 ? <p className="text-sm text-slate-500">Sin cargos adicionales.</p> : (
          <ul className="divide-y divide-slate-100 text-sm">
            {money.charges.map((c) => (
              <li key={c.id} className={`flex flex-wrap items-center justify-between gap-2 py-1.5 ${c.voided ? 'text-slate-400 line-through' : ''}`}>
                <span><strong className="tabular-nums">{formatMoneyPen(c.amount)}</strong> · {c.label}{c.reason ? ` · ${c.reason}` : ''} · {fmtDay(c.charged_at)}</span>
                <span className="flex items-center gap-2 text-xs text-slate-500">
                  {c.user_name}
                  {c.voided ? <em className="no-underline">Anulado: {c.void_reason}</em> : canSupervise ? (
                    <button type="button" className="text-red-700 hover:underline" onClick={() => setVoiding({ kind: 'charge', id: c.id, text: c.label })}>Anular</button>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>

      {/* Egresos */}
      <div className={SUB}>
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
          <h3 className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wide text-slate-500">
            Egresos
            <span className={`rounded-full px-2 py-0.5 text-[11px] normal-case ${money.expenses_confirmed ? 'bg-emerald-100 text-emerald-800' : 'bg-amber-100 text-amber-800'}`}>
              {money.expenses_confirmed ? 'Confirmados' : 'Sin confirmar'}
            </span>
          </h3>
          {canManage && !anulado ? (
            <div className="flex flex-wrap gap-2">
              {file.kind === 'modificacion' ? null : (
                <Button variant="secondary" disabled={busy} onClick={() => void exec(() => api.preloadExpenses(file.id), 'Costos estándar cargados: confírmelos o corríjalos')}>Cargar costos estándar</Button>
              )}
              <Button variant="secondary" onClick={() => openForm('expense')}>Agregar egreso</Button>
              {!money.expenses_confirmed ? <Button disabled={busy} onClick={() => void exec(() => api.confirmExpenses(file.id), 'Egresos confirmados')}>Confirmar egresos</Button> : null}
            </div>
          ) : null}
        </div>
        {money.expenses.length === 0 ? <p className="text-sm text-slate-500">Sin egresos. Si el trámite no tuvo costos, confirme igualmente los egresos para poder terminarlo.</p> : (
          <ul className="divide-y divide-slate-100 text-sm">
            {money.expenses.map((e) => (
              <li key={e.id} className={`flex flex-wrap items-center justify-between gap-2 py-1.5 ${e.voided ? 'text-slate-400 line-through' : ''}`}>
                <span>
                  <strong className="tabular-nums">{formatMoneyPen(e.amount)}</strong> · {e.label} · paga {e.paid_by === 'estudio' ? 'el estudio' : 'el cliente'}
                  {e.voucher ? ` · ${e.voucher}` : ''}{e.notes ? ` · ${e.notes}` : ''}
                </span>
                <span className="flex items-center gap-2 text-xs text-slate-500">
                  {e.user_name}
                  {e.voided ? <em className="no-underline">Anulado: {e.void_reason}</em> : canManage && !anulado ? (
                    <button type="button" className="text-red-700 hover:underline" onClick={() => setVoiding({ kind: 'expense', id: e.id, text: e.label })}>Anular</button>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        )}
        {money.expenses.length > 0 ? <p className="mt-1 text-xs text-slate-500">Costo para el estudio: {formatMoneyPen(money.third_party_cost)}</p> : null}
      </div>

      {/* Devoluciones (solo si el expediente se abandonó o ya tuvo alguna) */}
      {file.status === 'abandonado' || money.refunds.length > 0 ? (
        <div className={SUB}>
          <div className="mb-2 flex items-center justify-between">
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">Devoluciones</h3>
            {canManage && file.status === 'abandonado' && (money.refund_suggestion?.refund ?? 0) > 0 ? <Button variant="secondary" onClick={() => openForm('refund')}>Pedir devolución</Button> : null}
          </div>
          {money.refund_suggestion ? (
            <p className="mb-2 rounded-lg bg-slate-50 px-3 py-2 text-xs text-slate-600">
              Cobrado {formatMoneyPen(money.refund_suggestion.paid)}. El estudio retiene el mayor entre S/ 50 y lo gastado en terceros ({formatMoneyPen(money.refund_suggestion.spent)}):
              retención sugerida {formatMoneyPen(money.refund_suggestion.retention)}; se puede devolver {formatMoneyPen(money.refund_suggestion.refund)}.
            </p>
          ) : null}
          <ul className="divide-y divide-slate-100 text-sm">
            {money.refunds.map((r) => (
              <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 py-1.5">
                <span>
                  <strong className="tabular-nums">{formatMoneyPen(r.amount)}</strong> · {methodLabel(r.method)} · {r.reason} ·{' '}
                  <span className={r.status === 'aprobada' ? 'text-emerald-700' : r.status === 'rechazada' ? 'text-red-700' : 'text-amber-700'}>{REFUND_LABEL[r.status]}</span>
                  {r.decision_note ? ` (${r.decision_note})` : ''}
                </span>
                <span className="flex items-center gap-2 text-xs text-slate-500">
                  Pidió {r.requested_by}{r.decided_by ? ` · resolvió ${r.decided_by}` : ''}
                  {r.status === 'pendiente' && canSupervise ? (
                    <>
                      <button type="button" className="text-emerald-700 hover:underline" disabled={busy} onClick={() => void exec(() => api.decideRefund(file.id, r.id, true, ''), 'Devolución aprobada')}>Aprobar</button>
                      <button type="button" className="text-red-700 hover:underline" onClick={() => setVoiding({ kind: 'refund', id: r.id, text: formatMoneyPen(r.amount) })}>Rechazar</button>
                    </>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {/* Margen (solo con permiso de finanzas) */}
      {money.margin ? (
        <div className={SUB}>
          <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Margen</h3>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <Stat label="Ingreso (cobrado − devuelto)" value={formatMoneyPen(money.margin.income)} />
            <Stat label="Costo del estudio" value={formatMoneyPen(money.margin.cost)} />
            <Stat label="Margen" value={`${formatMoneyPen(money.margin.margin)}${money.margin.margin_pct != null ? ` (${money.margin.margin_pct}%)` : ''}`} tone={money.margin.margin < 0 ? 'text-red-700' : 'text-emerald-700'} />
            <Stat label="Margen esperado" value={formatMoneyPen(money.margin.expected_margin)} />
          </div>
        </div>
      ) : null}

      {voiding ? (
        <ReasonDialog
          title={voiding.kind === 'refund' ? `Rechazar devolución de ${voiding.text}` : `Anular ${voiding.text}`}
          hint={voiding.kind === 'refund' ? 'Quien pidió la devolución verá este motivo.' : 'El registro no se borra: queda tachado, con su motivo, en el historial del dinero.'}
          onCancel={() => setVoiding(null)}
          onConfirm={doVoid}
        />
      ) : null}
    </section>
  );
};

export default IncorporationMoneyPanel;

import { useCallback, useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link } from 'react-router-dom';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { incorporationMoneyService, incorporationVoucherService as api, type CatalogItem, type VoucherProblem, type VoucherRow } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { formatMoneyPen } from '../../utils/format';
import { notify } from '../../utils/notify';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';
const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';
const TH = 'py-2 pr-3 text-xs font-semibold uppercase tracking-wide text-slate-500';

const KINDS: { key: VoucherProblem; label: string; hint: string }[] = [
  { key: 'sin_comprobante', label: 'Sin comprobante', hint: 'Cobros que todavía no tienen tipo ni número de comprobante.' },
  { key: 'sin_vincular', label: 'Boleta o factura no emitida por el ERP', hint: 'Tienen boleta o factura, pero ese número no está entre los comprobantes que el ERP emitió para Administración.' },
];

function VoucherDialog({ row, vouchers, onCancel, onDone }: { row: VoucherRow; vouchers: CatalogItem[]; onCancel: () => void; onDone: () => void }) {
  const [type, setType] = useState('');
  const [number, setNumber] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const submit = async () => {
    if (!type) return setError('Elija el tipo de comprobante.');
    if (!number.trim()) return setError('Escriba el número del comprobante.');
    setBusy(true);
    try {
      await api.setVoucher(row.file_id, row.payment_id, { voucher_type: type, voucher_number: number.trim() });
      onDone();
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo guardar el comprobante.'));
      setBusy(false);
    }
  };
  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !busy && onCancel()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Completar comprobante" className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white p-5 shadow-2xl sm:rounded-2xl">
        <h2 className="text-lg font-semibold text-slate-900">Comprobante del cobro</h2>
        <p className="mt-1 text-sm text-slate-600">{row.file_code} · {formatMoneyPen(row.amount)} · {fmtDay(row.paid_at)}</p>
        <div className="mt-3 space-y-3">
          {error ? <Alert variant="error">{error}</Alert> : null}
          <div>
            <label htmlFor="vc-type" className={LABEL}>Tipo</label>
            <select id="vc-type" className={FIELD} value={type} onChange={(e) => setType(e.target.value)} autoFocus>
              <option value="">Elija…</option>
              {vouchers.map((v) => <option key={v.key} value={v.key}>{v.label}</option>)}
            </select>
          </div>
          <div>
            <label htmlFor="vc-number" className={LABEL}>Número</label>
            <input id="vc-number" className={FIELD} value={number} maxLength={30} onChange={(e) => setNumber(e.target.value)} placeholder="Ej. B001-123" />
            <p className="mt-1 text-xs text-slate-500">Si es una boleta o factura emitida por el ERP, queda enlazada sola.</p>
          </div>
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

/** Reporte de cobros a los que les falta el comprobante (D11). */
export default function IncorporationVouchersPage() {
  const canManage = auth.hasPermission(P.incorporationManage);
  const [kind, setKind] = useState<VoucherProblem>('sin_comprobante');
  const [rows, setRows] = useState<VoucherRow[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [vouchers, setVouchers] = useState<CatalogItem[]>([]);
  const [edit, setEdit] = useState<VoucherRow | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const r = await api.report({ kind, page, per_page: perPage });
      setRows(r.data);
      setTotal(r.total);
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar el reporte.'));
    } finally {
      setLoading(false);
    }
  }, [kind, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    incorporationMoneyService.catalogs('').then((c) => setVouchers(c.vouchers)).catch(() => undefined);
  }, []);

  const current = KINDS.find((k) => k.key === kind);

  return (
    <div className="space-y-4">
      <div>
        <Link to="/administracion/constitucion-empresas" className="text-xs font-semibold text-primary-700 hover:underline">
          ← Administración · Constitución de empresas
        </Link>
        <PageHeading hint="Cobros registrados a los que les falta el comprobante. Complételos aquí; la boleta o factura emitida por el ERP se enlaza sola por su número.">
          Comprobantes de cobros
        </PageHeading>
      </div>
      {error ? <Alert variant="error">{error}</Alert> : null}
      <div className="flex flex-wrap gap-2">
        {KINDS.map((k) => (
          <button key={k.key} type="button" onClick={() => { setKind(k.key); setPage(1); }}
            className={`rounded-full border px-3 py-1.5 text-sm font-semibold ${k.key === kind ? 'border-primary-600 bg-primary-600 text-white' : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'}`}>
            {k.label}
          </button>
        ))}
      </div>
      <section className={CARD}>
        <p className="text-xs text-slate-500">{current?.hint}</p>
        {loading ? <p className="mt-3 text-sm text-slate-500">Cargando…</p> : rows.length === 0 ? (
          <p className="mt-3 text-sm text-emerald-700">No hay cobros pendientes en esta lista.</p>
        ) : (
          <div className="mt-2 overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead>
                <tr className="border-b border-slate-200">
                  <th className={TH}>Expediente</th>
                  <th className={TH}>Fecha</th>
                  <th className={TH}>Monto</th>
                  <th className={TH}>Comprobante</th>
                  <th className={TH} />
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.payment_id} className="border-b border-slate-100">
                    <td className="py-2 pr-3">
                      <Link to={`/administracion/constitucion-empresas/${r.file_id}`} className="font-semibold text-primary-700 hover:underline">{r.file_code}</Link>
                      <div className="text-xs text-slate-500">{r.business_name}</div>
                    </td>
                    <td className="py-2 pr-3">{fmtDay(r.paid_at)}</td>
                    <td className="py-2 pr-3 tabular-nums">{formatMoneyPen(r.amount)}</td>
                    <td className="py-2 pr-3">{r.voucher || <span className="text-slate-400">—</span>}</td>
                    <td className="py-2 text-right">
                      {canManage ? <button type="button" className="text-xs font-semibold text-primary-700 hover:underline" onClick={() => setEdit(r)}>{r.voucher ? 'Corregir' : 'Completar'}</button> : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <Pagination page={page} perPage={perPage} total={total} onPageChange={setPage} onPerPageChange={(n) => { setPerPage(n); setPage(1); }} />
      </section>
      {edit ? (
        <VoucherDialog row={edit} vouchers={vouchers} onCancel={() => setEdit(null)} onDone={() => { setEdit(null); notify.success('Comprobante guardado'); void load(); }} />
      ) : null}
    </div>
  );
}

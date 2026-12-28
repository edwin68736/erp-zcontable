import { useMemo, useState } from 'react';
import { isCashPosMethod, POS_PAYMENT_METHODS, type PosPaymentMethod } from '../../constants/posPayments';
import { resolveBackendUrl } from '../../api/client';
import { formatAmount } from '../../utils/format';
import PaymentMethodIcon from './PaymentMethodIcon';

export type PosPaymentRow = {
  key: string;
  method: PosPaymentMethod;
  amount: string;
  operationNumber: string;
  proofUrl?: string;
  proofFile?: File | null;
  proofUploading?: boolean;
};

type Props = {
  rows: PosPaymentRow[];
  saleTotal: number;
  onChange: (rows: PosPaymentRow[]) => void;
  onUploadProof: (key: string, file: File) => Promise<void>;
};

const MAX_SLOTS = 4;
const PRIMARY_METHODS: PosPaymentMethod[] = ['efectivo', 'yape', 'plin', 'tarjeta'];
const FIELD =
  'w-full min-w-0 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-slate-800 placeholder:text-slate-400 focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

const methodLabel = (m: string) => POS_PAYMENT_METHODS.find((x) => x.value === m)?.label ?? m;
const round2 = (n: number) => Math.round(n * 100) / 100;
const newKey = () => `${Date.now()}-${Math.random().toString(36).slice(2)}`;

/**
 * Métodos de pago de la venta, dentro de la misma pantalla (no en un modal): de 1 a 4 pagos; cada método se elige
 * con su imagen. Con un solo pago se ven las tarjetas de método; con varios, cada pago lleva su fila de iconos.
 */
const PosPaymentSplit = ({ rows, saleTotal, onChange, onUploadProof }: Props) => {
  const [showMore, setShowMore] = useState(false);

  const paidSum = useMemo(() => {
    let s = 0;
    for (const r of rows) {
      const n = Number(String(r.amount).replace(',', '.'));
      if (Number.isFinite(n) && n > 0) s += round2(n);
    }
    return round2(s);
  }, [rows]);

  const diff = round2(saleTotal - paidSum);
  const paymentsMatch = saleTotal > 0 && Math.abs(diff) < 0.02;
  const isSimple = rows.length === 1;

  // Un método que ya está elegido siempre se ve, aunque «Más opciones» esté apagado.
  const usedMethods = new Set(rows.map((r) => r.method));
  // Los cuatro principales siempre en el mismo orden; los demás van después.
  const visibleMethods = [...POS_PAYMENT_METHODS]
    .filter((m) => showMore || PRIMARY_METHODS.includes(m.value) || usedMethods.has(m.value))
    .sort((x, y) => {
      const ix = PRIMARY_METHODS.indexOf(x.value);
      const iy = PRIMARY_METHODS.indexOf(y.value);
      return (ix < 0 ? 99 : ix) - (iy < 0 ? 99 : iy);
    });

  const updateRow = (key: string, patch: Partial<PosPaymentRow>) => onChange(rows.map((r) => (r.key === key ? { ...r, ...patch } : r)));

  const setMethod = (key: string, method: PosPaymentMethod) => updateRow(key, { method, operationNumber: '', proofUrl: undefined, proofFile: null });

  const setSlotCount = (n: number) => {
    const count = Math.min(Math.max(1, n), MAX_SLOTS);
    if (count === rows.length) return;
    const next = rows.slice(0, count);
    while (next.length < count) next.push({ key: newKey(), method: 'efectivo', amount: '', operationNumber: '' });
    if (count === 1) next[0] = { ...next[0], amount: saleTotal > 0 ? saleTotal.toFixed(2) : '' };
    onChange(next);
  };

  const fillRemainder = (key: string) => {
    const others = rows.reduce((acc, r) => {
      if (r.key === key) return acc;
      const n = Number(String(r.amount).replace(',', '.'));
      return acc + (Number.isFinite(n) && n > 0 ? n : 0);
    }, 0);
    const rest = round2(saleTotal - others);
    if (rest > 0) updateRow(key, { amount: rest.toFixed(2) });
  };

  const methodCard = (selected: boolean) =>
    `flex min-h-[56px] flex-col items-center justify-center gap-0.5 rounded-xl border p-1.5 transition focus:outline-none focus:ring-2 focus:ring-primary-500/40 ${
      selected ? 'border-primary-500 bg-primary-50 ring-1 ring-primary-500/50' : 'border-slate-200 bg-white hover:border-primary-300 hover:bg-slate-50'
    }`;

  const proofField = (row: PosPaymentRow) => (
    <div className="flex flex-wrap items-center gap-2">
      <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-full border border-slate-300 bg-white px-3 py-1 text-xs font-medium hover:bg-slate-50">
        <i className={`fas ${row.proofUploading ? 'fa-spinner fa-spin' : 'fa-paperclip'}`} aria-hidden />
        {row.proofUploading ? 'Subiendo…' : 'Adjuntar comprobante'}
        <input
          type="file"
          accept="image/*,.pdf"
          className="hidden"
          disabled={row.proofUploading}
          onChange={(ev) => {
            const f = ev.target.files?.[0];
            if (f) void onUploadProof(row.key, f);
            ev.currentTarget.value = '';
          }}
        />
      </label>
      {row.proofUrl ? (
        <a href={resolveBackendUrl(row.proofUrl)} target="_blank" rel="noopener noreferrer" className="text-xs font-medium text-primary-700">
          Ver adjunto
        </a>
      ) : (
        <span className="text-xs text-slate-400">Opcional</span>
      )}
    </div>
  );

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-slate-600">Métodos de pago</span>
        <label className="inline-flex cursor-pointer select-none items-center gap-1.5 text-[11px] font-medium text-slate-500">
          <input
            type="checkbox"
            checked={showMore}
            onChange={(e) => setShowMore(e.target.checked)}
            className="h-3.5 w-3.5 rounded border-slate-300 text-primary-600 focus:ring-primary-500/40"
          />
          Más opciones
        </label>
      </div>

      <div>
        <div className="flex gap-1.5" role="group" aria-label="Cantidad de pagos">
          {Array.from({ length: MAX_SLOTS }, (_, i) => i + 1).map((n) => (
            <button
              key={n}
              type="button"
              onClick={() => setSlotCount(n)}
              aria-pressed={rows.length === n}
              className={`min-w-[2.25rem] flex-1 rounded-lg border py-1.5 text-xs font-semibold transition-colors ${
                rows.length === n ? 'border-primary-600 bg-primary-600 text-white' : 'border-slate-200 bg-white text-slate-700 hover:border-primary-300 hover:bg-primary-50/50'
              }`}
            >
              {n}
            </button>
          ))}
        </div>
        <p className="mt-1 text-[11px] text-slate-400">{isSimple ? 'Un método' : `${rows.length} métodos`}</p>
      </div>

      {isSimple ? (
        <>
          <div className="grid grid-cols-2 gap-1.5">
            {visibleMethods.map((m) => (
              <button key={m.value} type="button" onClick={() => setMethod(rows[0].key, m.value)} aria-pressed={rows[0].method === m.value} className={methodCard(rows[0].method === m.value)}>
                <PaymentMethodIcon method={m.value} />
                <span className="text-[11px] font-medium leading-tight text-slate-800">{m.label}</span>
              </button>
            ))}
          </div>
          <div className="grid grid-cols-2 gap-2">
            <input
              type="number"
              min={0}
              step="0.01"
              inputMode="decimal"
              aria-label="Monto (S/)"
              className={`${FIELD} text-right tabular-nums`}
              placeholder="Monto"
              value={rows[0].amount}
              onChange={(e) => updateRow(rows[0].key, { amount: e.target.value })}
            />
            {!isCashPosMethod(rows[0].method) ? (
              <input
                aria-label="N.º de operación"
                className={FIELD}
                placeholder="N° operación (opcional)"
                value={rows[0].operationNumber}
                onChange={(e) => updateRow(rows[0].key, { operationNumber: e.target.value })}
              />
            ) : null}
          </div>
          {!isCashPosMethod(rows[0].method) ? proofField(rows[0]) : null}
        </>
      ) : (
        <div className="space-y-2">
          {rows.map((row, idx) => (
            <div key={row.key} className="space-y-2 rounded-lg border border-slate-200 bg-slate-50/60 p-2">
              <div className="flex items-center justify-between">
                <span className="text-[11px] font-semibold uppercase tracking-wide text-slate-500">
                  Pago {idx + 1} · {methodLabel(row.method)}
                </span>
                <button type="button" onClick={() => fillRemainder(row.key)} className="text-[11px] font-medium text-primary-700 hover:text-primary-800">
                  Completar el resto
                </button>
              </div>
              <div className="flex flex-wrap gap-1" role="group" aria-label={`Método del pago ${idx + 1}`}>
                {visibleMethods.map((m) => (
                  <button
                    key={m.value}
                    type="button"
                    title={m.label}
                    aria-label={m.label}
                    aria-pressed={row.method === m.value}
                    onClick={() => setMethod(row.key, m.value)}
                    className={`flex h-10 w-10 items-center justify-center rounded-lg border transition ${
                      row.method === m.value ? 'border-primary-500 bg-primary-50 ring-1 ring-primary-500/50' : 'border-slate-200 bg-white hover:border-primary-300'
                    }`}
                  >
                    <PaymentMethodIcon method={m.value} className="h-6 w-6 object-contain" />
                  </button>
                ))}
              </div>
              <div className="grid grid-cols-2 gap-2">
                <input
                  type="number"
                  min={0}
                  step="0.01"
                  inputMode="decimal"
                  aria-label={`Monto del pago ${idx + 1}`}
                  className={`${FIELD} py-1.5 text-right tabular-nums`}
                  placeholder="Monto"
                  value={row.amount}
                  onChange={(e) => updateRow(row.key, { amount: e.target.value })}
                />
                {!isCashPosMethod(row.method) ? (
                  <input
                    aria-label={`N.º de operación del pago ${idx + 1}`}
                    className={`${FIELD} py-1.5`}
                    placeholder="N° operación (opcional)"
                    value={row.operationNumber}
                    onChange={(e) => updateRow(row.key, { operationNumber: e.target.value })}
                  />
                ) : null}
              </div>
              {!isCashPosMethod(row.method) ? proofField(row) : null}
            </div>
          ))}
        </div>
      )}

      <div className="space-y-1 rounded-xl border border-slate-200 bg-slate-50/80 px-3 py-2.5">
        <div className="flex items-baseline justify-between">
          <span className="text-xs font-medium text-slate-600">Total a pagar</span>
          <span className="text-base font-bold tabular-nums text-primary-700">S/ {formatAmount(saleTotal)}</span>
        </div>
        <div className="flex justify-between text-xs text-slate-600">
          <span>Suma de pagos</span>
          <span className="font-semibold tabular-nums text-slate-800">S/ {formatAmount(paidSum)}</span>
        </div>
        {saleTotal > 0 && !paymentsMatch ? (
          <p className="pt-0.5 text-[11px] text-red-600">{diff > 0 ? `Falta S/ ${formatAmount(diff)}` : `Sobra S/ ${formatAmount(Math.abs(diff))}`}</p>
        ) : null}
        {paymentsMatch ? (
          <span className="inline-flex rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">Pago exacto</span>
        ) : null}
      </div>
    </div>
  );
};

export default PosPaymentSplit;

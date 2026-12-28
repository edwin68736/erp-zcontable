import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { resolveBackendUrl } from '../../api/client';
import type { PosSaleDetail } from '../../services/posSales';
import { docTypeLabel } from '../../pdf/fiscalReceiptPdf';
import { isSaleNoteCode } from '../../constants/posPayments';
import { formatAmount } from '../../utils/format';
import { useEInvoiceLive } from '../../hooks/useEInvoiceLive';
import EInvoiceStatusBar from '../EInvoiceStatusBar';

type Props = {
  open: boolean;
  receipt: PosSaleDetail | null;
  onClose: () => void;
  /** Abre el comprobante (PDF) para verlo, imprimirlo o compartirlo. */
  onViewReceipt?: () => void;
  /** Se llama cuando la venta cambió (por ejemplo, quedó anulada) para refrescar el listado. */
  onChanged?: () => void;
};

/**
 * Detalle de una venta: estado ante SUNAT, constancia (CDR), XML, anulación y todos los datos de la operación.
 * El modal del punto de venta solo confirma que la venta se registró; todo lo demás se consulta aquí.
 */
const SaleDetailModal = ({ open, receipt: receiptProp, onClose, onViewReceipt, onChanged }: Props) => {
  const live = useEInvoiceLive(receiptProp, open);
  const receipt = live.receipt;

  useEffect(() => {
    if (!open) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  if (!open || !receipt) return null;

  const lines = [...(receipt.lines ?? [])].sort((a, b) => (a.id ?? 0) - (b.id ?? 0));
  const payments = receipt.payments ?? [];
  const debt = receipt.debt_payment_context;
  const isSaleNote = isSaleNoteCode(receipt.document_type_id);
  const seller = receipt.issued_by_user?.name || receipt.issued_by_user?.username || '—';

  const refresh = async () => {
    await live.refresh();
    onChanged?.();
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="sale-detail-title"
        className="relative flex max-h-[min(92vh,900px)] w-full max-w-3xl flex-col rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl"
      >
        <div className="flex shrink-0 items-start justify-between gap-3 border-b border-slate-100 px-4 py-4 sm:px-5">
          <div className="min-w-0">
            <p className="text-xs font-medium uppercase tracking-wide text-primary-700">Detalle de venta</p>
            <h2 id="sale-detail-title" className="truncate text-lg font-semibold text-slate-900">
              {docTypeLabel(receipt.document_type_id ?? '')} {receipt.number}
            </h2>
            <p className="mt-0.5 text-sm text-slate-600">
              {receipt.customer_name} · S/ {formatAmount(Number(receipt.total))}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-slate-500 hover:bg-slate-100"
            aria-label="Cerrar modal"
          >
            <i className="fas fa-times" />
          </button>
        </div>

        <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-4 sm:px-5">
          {live.electronic ? (
            <EInvoiceStatusBar
              receipt={receipt}
              pdfReady={live.pdfReady}
              busy={live.busy}
              hasXml={live.state?.has_xml}
              hasCdr={live.state?.has_cdr}
              state={live.state}
              onRefresh={refresh}
              onRetry={live.retry}
            />
          ) : null}

          <dl className="grid grid-cols-2 gap-x-4 gap-y-2 text-sm sm:grid-cols-3">
            <div>
              <dt className="text-slate-500">Fecha</dt>
              <dd className="font-medium">{(receipt.issue_date ?? '').slice(0, 10)}</dd>
            </div>
            <div>
              <dt className="text-slate-500">Cliente</dt>
              <dd className="truncate font-medium" title={receipt.customer_name}>
                {receipt.customer_name}
              </dd>
            </div>
            <div>
              <dt className="text-slate-500">RUC/DNI</dt>
              <dd className="font-medium">{receipt.customer_number || '—'}</dd>
            </div>
            <div>
              <dt className="text-slate-500">Registrado por</dt>
              <dd className="font-medium">{seller}</dd>
            </div>
            {(receipt.period_label ?? '').trim() ? (
              <div>
                <dt className="text-slate-500">Periodo</dt>
                <dd className="font-medium">{receipt.period_label}</dd>
              </div>
            ) : null}
            {(receipt.notes ?? '').trim() ? (
              <div className="col-span-2 sm:col-span-3">
                <dt className="text-slate-500">Observaciones</dt>
                <dd className="font-medium">{receipt.notes}</dd>
              </div>
            ) : null}
          </dl>

          {debt ? (
            <div
              className={`overflow-hidden rounded-xl border ${
                debt.is_partial_payment ? 'border-sky-200 bg-sky-50' : 'border-primary-200 bg-primary-50'
              }`}
            >
              <div
                className={`px-3 py-2 text-xs font-semibold uppercase tracking-wide ${
                  debt.is_partial_payment ? 'text-sky-800' : 'text-primary-800'
                }`}
              >
                {debt.status_label || (debt.is_partial_payment ? 'PAGO PARCIAL' : 'DEUDA CANCELADA')}
              </div>
              <dl className="space-y-1.5 px-3 py-2 text-sm">
                {debt.document_number ? (
                  <div className="flex justify-between gap-3">
                    <dt className="text-slate-600">Documento</dt>
                    <dd className="font-mono text-xs font-medium">{debt.document_number}</dd>
                  </div>
                ) : null}
                {debt.paid_concept_label || (debt.paid_concepts?.length ?? 0) > 0 ? (
                  <div>
                    <dt className="mb-0.5 text-slate-600">Concepto(s) pagado(s)</dt>
                    <dd className="font-medium leading-snug text-slate-900">{debt.paid_concept_label || debt.paid_concepts?.join('; ')}</dd>
                  </div>
                ) : null}
                <div className="flex justify-between gap-3">
                  <dt className="text-slate-600">Monto total deuda</dt>
                  <dd className="tabular-nums font-medium">S/ {formatAmount(Number(debt.debt_total))}</dd>
                </div>
                <div className="flex justify-between gap-3">
                  <dt className="text-slate-600">Pagado (operación)</dt>
                  <dd className="tabular-nums font-medium">S/ {formatAmount(Number(debt.paid_this_operation))}</dd>
                </div>
                <div className="flex justify-between gap-3">
                  <dt className="text-slate-600">Saldo pendiente</dt>
                  <dd className="tabular-nums font-bold">S/ {formatAmount(Number(debt.balance_pending))}</dd>
                </div>
              </dl>
            </div>
          ) : null}

          {payments.length > 0 ? (
            <div className="overflow-hidden rounded-xl border border-slate-200">
              <div className="bg-slate-50 px-3 py-2 text-xs font-medium text-slate-600">Pagos</div>
              <ul className="divide-y divide-slate-100 text-sm">
                {payments.map((p) => (
                  <li key={p.id} className="flex flex-wrap justify-between gap-2 px-3 py-2">
                    <span>
                      {p.method}
                      {p.operation_number ? <span className="font-normal text-slate-500"> · Op. {p.operation_number}</span> : null}
                    </span>
                    <span className="tabular-nums font-medium">S/ {formatAmount(Number(p.amount))}</span>
                    {p.proof_url ? (
                      <a
                        href={resolveBackendUrl(p.proof_url)}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="w-full text-xs text-primary-700"
                      >
                        Ver comprobante adjunto
                      </a>
                    ) : null}
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <p className="text-sm text-slate-600">
              <span className="text-slate-500">Pago: </span>
              {receipt.payment_method || '—'}
            </p>
          )}

          <div className="overflow-hidden rounded-xl border border-slate-200">
            <table className="min-w-full text-sm">
              <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
                <tr>
                  <th className="px-3 py-2 text-left">Descripción</th>
                  <th className="px-3 py-2 text-right">Cant.</th>
                  <th className="px-3 py-2 text-right">Importe</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {lines.map((ln) => (
                  <tr key={ln.id}>
                    <td className="px-3 py-2">
                      {ln.description || ln.product_name}
                      {ln.item_note ? <span className="block text-xs italic text-slate-500">Nota: {ln.item_note}</span> : null}
                    </td>
                    <td className="px-3 py-2 text-right tabular-nums">{Number(ln.quantity).toFixed(2)}</td>
                    <td className="px-3 py-2 text-right tabular-nums">S/ {formatAmount(Number(ln.line_total))}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div className="flex flex-col items-end space-y-1 text-sm">
            {/* La nota de venta no discrimina IGV (sus precios ya lo incluyen): sin subtotal ni IGV. */}
            {!isSaleNote ? (
              <div className="flex w-44 justify-between gap-4">
                <span className="text-slate-500">Subtotal</span>
                <span className="tabular-nums">S/ {formatAmount(Number(receipt.subtotal ?? 0))}</span>
              </div>
            ) : null}
            {(receipt.total_discount ?? 0) > 0.005 ? (
              <div className="flex w-44 justify-between gap-4">
                <span className="text-slate-500">Descuento</span>
                <span className="tabular-nums text-amber-800">− S/ {formatAmount(Number(receipt.total_discount))}</span>
              </div>
            ) : null}
            {!isSaleNote ? (
              <div className="flex w-44 justify-between gap-4">
                <span className="text-slate-500">IGV</span>
                <span className="tabular-nums">S/ {formatAmount(Number(receipt.tax_amount ?? 0))}</span>
              </div>
            ) : null}
            <div className="flex w-44 justify-between gap-4 font-bold text-primary-800">
              <span>Total</span>
              <span className="tabular-nums">S/ {formatAmount(Number(receipt.total))}</span>
            </div>
          </div>
        </div>

        <div className="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-slate-100 bg-slate-50/80 px-4 py-3 sm:px-5">
          {onViewReceipt ? (
            <button
              type="button"
              onClick={onViewReceipt}
              className="inline-flex items-center gap-2 rounded-lg border border-primary-200 bg-primary-50 px-4 py-2 text-sm font-medium text-primary-800 hover:bg-primary-100"
            >
              <i className="fas fa-print text-xs" />
              Ver / imprimir comprobante
            </button>
          ) : null}
          <button
            type="button"
            onClick={onClose}
            className="inline-flex items-center rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            Cerrar
          </button>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default SaleDetailModal;

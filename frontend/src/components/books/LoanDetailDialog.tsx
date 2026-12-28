import { useCallback, useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import { resolveBackendUrl } from '../../api/client';
import { booksService, CONDITION_LABEL, RELATION_LABEL, type Loan, type PersonRelation } from '../../services/books';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay, openLoanCargo } from '../../utils/bookFormat';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';

interface LoanDetailDialogProps {
  loanId: number;
  canLoan: boolean;
  onClose: () => void;
  onChanged: () => void;
  onReturn: (loanId: number) => void;
}

const Row = ({ label, children }: { label: string; children: React.ReactNode }) => (
  <div className="flex gap-3 py-1 text-sm">
    <dt className="w-36 shrink-0 text-slate-500">{label}</dt>
    <dd className="min-w-0 flex-1 text-slate-800">{children || <span className="text-slate-400">—</span>}</dd>
  </div>
);

/** Detalle de una entrega: quién retiró, qué libros, devoluciones, firma y cargo imprimible. */
const LoanDetailDialog = ({ loanId, canLoan, onClose, onChanged, onReturn }: LoanDetailDialogProps) => {
  const [loan, setLoan] = useState<Loan | null>(null);
  const [error, setError] = useState('');
  const [voiding, setVoiding] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      setLoan(await booksService.getLoan(loanId));
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar la entrega.'));
    }
  }, [loanId]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const anyReturned = (loan?.items ?? []).some((i) => i.returned_at);

  const doVoid = async () => {
    if (!reason.trim()) {
      void notify.warning('Falta el motivo', 'Indique por qué se anula la entrega.');
      return;
    }
    setBusy(true);
    try {
      setLoan(await booksService.voidLoan(loanId, reason));
      void notify.success('Entrega anulada', 'Los libros volvieron a estar en el estudio.');
      setVoiding(false);
      onChanged();
    } catch (err) {
      void notify.error('No se pudo anular', extractApiErrorMessage(err, 'Intente de nuevo.'));
    } finally {
      setBusy(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Detalle de la entrega" className="relative flex max-h-[95dvh] w-full max-w-3xl flex-col rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="flex items-start justify-between gap-3 border-b border-slate-100 px-5 py-4">
          <div className="min-w-0">
            <h2 className="text-lg font-semibold text-slate-900">Entrega {loan?.code ?? ''}</h2>
            {loan ? (
              <p className="mt-0.5 truncate text-sm text-slate-600">
                {loan.company_name} · RUC {loan.company_ruc}
              </p>
            ) : null}
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-slate-400 hover:text-slate-600" aria-label="Cerrar">
            <i className="fas fa-xmark" aria-hidden />
          </button>
        </div>

        <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
          {error ? <Alert variant="error">{error}</Alert> : null}
          {!loan && !error ? <p className="text-sm text-slate-500">Cargando…</p> : null}
          {loan ? (
            <>
              {loan.voided ? <Alert variant="warning">Entrega anulada: {loan.void_reason}</Alert> : null}
              {loan.overdue ? (
                <Alert variant="error">
                  Vencida: debía volver el {fmtDay(loan.due_date)} y faltan {loan.items_pending} libro(s).
                </Alert>
              ) : null}
              <div className="grid grid-cols-1 gap-4 md:grid-cols-[1fr_auto]">
                <dl className="rounded-xl border border-slate-200 px-4 py-2">
                  <Row label="Retira">{loan.person_name}</Row>
                  <Row label="Documento">{loan.person_document}</Row>
                  <Row label="Relación">{RELATION_LABEL[loan.person_relation as PersonRelation] ?? loan.person_relation}</Row>
                  <Row label="Teléfono">{loan.person_phone}</Row>
                  <Row label="Motivo">{loan.purpose}</Row>
                  <Row label="Entregado">
                    {formatDateTime(loan.delivered_at)} · {loan.delivered_by_name}
                  </Row>
                  <Row label="Devolver el">{fmtDay(loan.due_date)}</Row>
                  <Row label="Observaciones">{loan.notes}</Row>
                </dl>
                {loan.signature_url ? (
                  <figure className="self-start rounded-xl border border-slate-200 p-2 text-center">
                    <img src={resolveBackendUrl(loan.signature_url)} alt="Firma de quien retiró los libros" className="mx-auto h-24 w-48 object-contain" />
                    <figcaption className="text-[11px] text-slate-500">Firma de {loan.person_name}</figcaption>
                  </figure>
                ) : null}
              </div>

              <div className="overflow-x-auto rounded-xl border border-slate-200">
                <table className="min-w-full text-xs">
                  <thead className="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
                    <tr>
                      <th className="px-3 py-2">Libro</th>
                      <th className="px-3 py-2">Código</th>
                      <th className="px-3 py-2">Folios</th>
                      <th className="px-3 py-2">Devolución</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {(loan.items ?? []).map((it) => (
                      <tr key={it.id}>
                        <td className="px-3 py-2">
                          {it.type_name}
                          {it.volume ? ` · ${it.volume}` : ''}
                          {it.period ? ` · ${it.period}` : ''}
                        </td>
                        <td className="px-3 py-2 font-mono">{it.barcode}</td>
                        <td className="px-3 py-2">
                          {it.folio_out}
                          {it.folio_in != null ? ` → ${it.folio_in}` : ''}
                        </td>
                        <td className="px-3 py-2">
                          {it.returned_at ? (
                            <>
                              {formatDateTime(it.returned_at)}
                              {it.condition && it.condition !== 'bueno' ? (
                                <span className="ml-1 text-red-600">
                                  ({CONDITION_LABEL[it.condition] ?? it.condition}
                                  {it.return_notes ? `: ${it.return_notes}` : ''})
                                </span>
                              ) : null}
                            </>
                          ) : loan.voided ? (
                            <span className="text-slate-400">—</span>
                          ) : (
                            <span className="font-medium text-amber-700">Pendiente</span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {canLoan && voiding ? (
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-3">
                  <label htmlFor="void-reason" className="mb-1 block text-sm font-medium text-slate-700">
                    Motivo de la anulación
                  </label>
                  <input id="void-reason" autoFocus value={reason} maxLength={255} onChange={(e) => setReason(e.target.value)} className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm" placeholder="Ej. Se registró por error" />
                  <div className="mt-2 flex justify-end gap-2">
                    <Button variant="secondary" onClick={() => setVoiding(false)} disabled={busy}>
                      Cancelar
                    </Button>
                    <Button variant="danger" onClick={() => void doVoid()} disabled={busy}>
                      {busy ? 'Anulando…' : 'Anular entrega'}
                    </Button>
                  </div>
                </div>
              ) : null}
            </>
          ) : null}
        </div>

        {loan ? (
          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
            {canLoan && !loan.voided && !anyReturned && !voiding ? (
              <Button variant="secondary" onClick={() => setVoiding(true)}>
                Anular
              </Button>
            ) : null}
            <Button variant="secondary" onClick={() => void openLoanCargo(loan.id, 'download')}>
              <i className="fas fa-download mr-1.5" aria-hidden />
              PDF
            </Button>
            <Button variant="secondary" onClick={() => void openLoanCargo(loan.id, 'print')}>
              <i className="fas fa-print mr-1.5" aria-hidden />
              Imprimir cargo
            </Button>
            {canLoan && !loan.voided && loan.items_pending > 0 ? (
              <Button onClick={() => onReturn(loan.id)}>
                <i className="fas fa-rotate-left mr-1.5" aria-hidden />
                Recibir devolución
              </Button>
            ) : null}
          </div>
        ) : null}
      </div>
    </div>,
    document.body,
  );
};

export default LoanDetailDialog;

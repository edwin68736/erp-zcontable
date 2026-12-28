import { useEffect, useState } from 'react';
import ConfirmDialog from './ConfirmDialog';
import Alert from './ui/Alert';
import { einvoiceService, type CreditNoteReason } from '../services/einvoice';
import { extractApiErrorMessage } from '../utils/apiError';
import { formatAmount } from '../utils/format';
import { notify } from '../utils/notify';

type Props = {
  open: boolean;
  receiptId: number;
  number: string;
  /** «01» factura, «03» boleta: el motivo 02 (error en el RUC) solo corresponde a facturas. */
  documentType: string;
  total: number;
  onClose: () => void;
  onIssued: () => void | Promise<void>;
};

/**
 * Anula una boleta o factura ya aceptada por SUNAT emitiendo una nota de crédito por su total. El motivo propuesto es
 * «01 Anulación de la operación»; la serie de la nota (BC01/FC01…) la elige el sistema según el tipo y el área.
 */
const CreditNoteDialog = ({ open, receiptId, number, documentType, total, onClose, onIssued }: Props) => {
  const [reasons, setReasons] = useState<CreditNoteReason[]>([]);
  const [code, setCode] = useState('01');
  const [detail, setDetail] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setError('');
    setDetail('');
    setCode('01');
    let cancelled = false;
    void einvoiceService
      .creditNoteReasons()
      .then((r) => {
        if (!cancelled) setReasons(r);
      })
      .catch((e) => {
        if (!cancelled) setError(extractApiErrorMessage(e, 'No se pudieron cargar los motivos.'));
      });
    return () => {
      cancelled = true;
    };
  }, [open]);

  const available = reasons.filter((r) => !r.factura_only || documentType === '01');

  const submit = async () => {
    setLoading(true);
    setError('');
    try {
      const note = await einvoiceService.issueCreditNote(receiptId, { reason_code: code, reason: detail.trim() });
      notify.success(`Nota de crédito ${note.number} emitida`, 'Se envía a SUNAT; el comprobante queda anulado cuando SUNAT la acepte.');
      onClose();
      await onIssued();
    } catch (e) {
      setError(extractApiErrorMessage(e, 'No se pudo emitir la nota de crédito.'));
    } finally {
      setLoading(false);
    }
  };

  return (
    <ConfirmDialog
      open={open}
      title="Anular con nota de crédito"
      message={`Se emitirá una nota de crédito por el total de ${number} (S/ ${formatAmount(total)}) y se enviará a SUNAT. Esto no se puede deshacer: el comprobante quedará sin efecto.`}
      onClose={onClose}
      onConfirm={() => void submit()}
      confirmLabel="Emitir nota de crédito"
      danger
      loading={loading}
      confirmDisabled={available.length === 0}
    >
      <div className="mt-3 space-y-3 text-left">
        <label className="block text-sm font-medium text-slate-700">
          Motivo (catálogo SUNAT)
          <select
            value={code}
            onChange={(e) => setCode(e.target.value)}
            disabled={loading}
            className="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5 text-sm outline-none focus:border-primary-500 focus:ring-2 focus:ring-primary-500"
          >
            {available.map((r) => (
              <option key={r.code} value={r.code}>
                {r.code} — {r.label}
              </option>
            ))}
          </select>
        </label>
        <label className="block text-sm font-medium text-slate-700">
          Detalle (opcional)
          <input
            value={detail}
            maxLength={250}
            onChange={(e) => setDetail(e.target.value)}
            disabled={loading}
            placeholder="Se imprime en la nota y viaja a SUNAT"
            className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 text-sm outline-none focus:border-primary-500 focus:ring-2 focus:ring-primary-500"
          />
        </label>
        {error ? <Alert variant="error">{error}</Alert> : null}
      </div>
    </ConfirmDialog>
  );
};

export default CreditNoteDialog;

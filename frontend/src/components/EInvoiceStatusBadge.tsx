import { EINVOICE_STATUS_LABEL } from '../services/einvoice';

const BADGE: Record<string, string> = {
  pending: 'border-sky-200 bg-sky-50 text-sky-800',
  signed: 'border-sky-200 bg-sky-50 text-sky-800',
  accepted: 'border-emerald-200 bg-emerald-50 text-emerald-800',
  observed: 'border-amber-200 bg-amber-50 text-amber-900',
  rejected: 'border-red-200 bg-red-50 text-red-800',
  error: 'border-red-200 bg-red-50 text-red-800',
};

type Props = {
  status?: string;
  annulledBy?: string;
  /** Texto de SUNAT o del error, como ayuda al pasar el cursor. */
  detail?: string;
};

/** Estado SUNAT de un comprobante electrónico; si fue anulado con nota de crédito, solo se muestra «Anulado». */
const EInvoiceStatusBadge = ({ status, annulledBy, detail }: Props) => {
  if (annulledBy) {
    return (
      <span
        className="inline-flex items-center whitespace-nowrap rounded-full border border-red-300 bg-red-50 px-2 py-0.5 text-xs font-medium text-red-700"
        title={`Anulado con la nota de crédito ${annulledBy}`}
      >
        Anulado · {annulledBy}
      </span>
    );
  }
  if (!status) {
    return <span className="text-xs text-slate-400">Interno</span>;
  }
  return (
    <span
      className={`inline-flex items-center whitespace-nowrap rounded-full border px-2 py-0.5 text-xs font-medium ${BADGE[status] ?? BADGE.pending}`}
      title={detail || undefined}
    >
      {EINVOICE_STATUS_LABEL[status] ?? status}
    </span>
  );
};

export default EInvoiceStatusBadge;

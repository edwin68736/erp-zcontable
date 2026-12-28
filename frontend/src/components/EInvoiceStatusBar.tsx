import { useState } from 'react';
import { saveAs } from 'file-saver';
import { auth } from '../services/auth';
import { permAreaOf, salesPerms } from '../rbac/areaPermissions';
import { EINVOICE_STATUS_LABEL, einvoiceService, type EInvoiceReceiptState } from '../services/einvoice';
import type { PosSaleDetail } from '../services/posSales';
import { extractApiErrorMessage } from '../utils/apiError';
import { notify } from '../utils/notify';
import Alert from './ui/Alert';
import CreditNoteDialog from './CreditNoteDialog';

type Props = {
  receipt: PosSaleDetail;
  pdfReady: boolean;
  busy: boolean;
  hasXml?: boolean;
  hasCdr?: boolean;
  /** Estado vivo del comprobante: trae la nota de crédito y si ya quedó anulado. */
  state?: EInvoiceReceiptState | null;
  onRefresh: () => void | Promise<void>;
  onRetry: () => void | Promise<void>;
};

/** Estado SUNAT de una boleta/factura electrónica dentro del visor del comprobante. */
const EInvoiceStatusBar = ({ receipt, pdfReady, busy, hasXml, hasCdr, state, onRefresh, onRetry }: Props) => {
  const [noteOpen, setNoteOpen] = useState(false);
  const status = receipt.einvoice_status ?? '';
  if (!status) return null;
  const docType = (receipt.document_type_id ?? '').trim();
  const isNote = docType === '07';
  const creditNote = state?.credit_note ?? null;
  const annulledBy = state?.annulled_by_number || receipt.annulled_by_number || '';
  // Una boleta o factura aceptada por SUNAT, sin nota encima, se anula con nota de crédito.
  const canAnnul =
    auth.hasPermission(salesPerms(permAreaOf(receipt.area)).annul) &&
    (docType === '01' || docType === '03') &&
    (status === 'accepted' || status === 'observed') &&
    !annulledBy &&
    !creditNote;
  const failedNote = !creditNote && !annulledBy ? (state?.failed_credit_note ?? null) : null;
  const canRetry = auth.hasPermission(salesPerms(permAreaOf(receipt.area)).retry);
  const label = EINVOICE_STATUS_LABEL[status] ?? status;

  const download = async (kind: 'xml' | 'cdr') => {
    try {
      saveAs(await einvoiceService.downloadFile(receipt.id, kind), kind === 'xml' ? `${receipt.number}.xml` : `R-${receipt.number}.zip`);
    } catch (e) {
      void notify.error('No se pudo descargar', extractApiErrorMessage(e, 'El archivo aún no está disponible.'));
    }
  };

  const retry = async () => {
    try {
      await onRetry();
    } catch (e) {
      void notify.error('No se pudo reintentar', extractApiErrorMessage(e, 'Intente de nuevo en unos minutos.'));
    }
  };

  const retryNote = async (noteId: number) => {
    try {
      await einvoiceService.retry(noteId);
      await onRefresh();
    } catch (e) {
      void notify.error('No se pudo reintentar la nota', extractApiErrorMessage(e, 'Intente de nuevo en unos minutos.'));
    }
  };

  let body;
  if (status === 'pending') {
    body = (
      <Alert variant="info">
        <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
        Firmando el comprobante… el PDF estará listo en unos segundos.
        {receipt.einvoice_last_error ? (
          <span className="block text-xs text-slate-600">Aviso del facturador: {receipt.einvoice_last_error}</span>
        ) : null}
      </Alert>
    );
  } else if (status === 'rejected') {
    body = (
      <Alert variant="error">
        <strong>SUNAT rechazó este comprobante.</strong> No lo entregue al cliente.
        {receipt.sunat_message ? <span className="block">{receipt.sunat_message}</span> : null}
      </Alert>
    );
  } else if (status === 'error') {
    body = (
      <Alert variant="error">
        No se pudo enviar el comprobante. {receipt.einvoice_last_error || 'Revise la configuración de facturación electrónica.'}
      </Alert>
    );
  } else if (status === 'observed') {
    body = (
      <Alert variant="warning">
        {label}. {receipt.sunat_message}
      </Alert>
    );
  } else if (status === 'accepted') {
    body = <Alert variant="success">{label}.</Alert>;
  } else {
    body = (
      <Alert variant="info">
        {label}. {pdfReady ? 'El PDF ya es el definitivo: no cambiará cuando SUNAT responda.' : ''}
      </Alert>
    );
  }

  return (
    <div className="space-y-2">
      {body}
      {isNote && receipt.affected_number ? (
        <Alert variant="info">
          Nota de crédito que corrige <strong>{receipt.affected_number}</strong>
          {receipt.note_reason_code ? ` — motivo ${receipt.note_reason_code}: ${receipt.note_reason || ''}` : ''}.
        </Alert>
      ) : null}
      {annulledBy ? (
        <Alert variant="warning">
          <strong>Comprobante anulado</strong> con la nota de crédito {annulledBy}. No tiene efecto tributario.
        </Alert>
      ) : creditNote ? (
        <Alert variant={creditNote.einvoice_status === 'error' ? 'error' : 'info'}>
          {creditNote.einvoice_status === 'error'
            ? `La nota de crédito ${creditNote.number} no se pudo enviar. ${creditNote.last_error || ''} Use «Reintentar envío de la nota» o actualice el estado.`
            : `Nota de crédito ${creditNote.number}: ${EINVOICE_STATUS_LABEL[creditNote.einvoice_status] ?? creditNote.einvoice_status}. El comprobante queda anulado cuando SUNAT la acepte.`}
        </Alert>
      ) : failedNote ? (
        <Alert variant="warning">
          <strong>La nota de crédito {failedNote.number} no se aceptó</strong>
          {failedNote.sunat_code ? ` (SUNAT ${failedNote.sunat_code})` : ''}.{' '}
          {failedNote.message ? `${failedNote.message} ` : ''}
          El comprobante sigue vigente: puede emitir otra nota con «Anular con nota de crédito».
        </Alert>
      ) : null}
      <div className="flex flex-wrap items-center gap-2 text-xs">
        <button
          type="button"
          disabled={busy}
          onClick={() => void onRefresh()}
          className="rounded-md border border-slate-300 bg-white px-2 py-1 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
        >
          <i className={`fas fa-rotate mr-1 ${busy ? 'fa-spin' : ''}`} aria-hidden />
          Actualizar estado
        </button>
        {canRetry && status === 'error' ? (
          <button
            type="button"
            disabled={busy}
            onClick={() => void retry()}
            className="rounded-md border border-slate-300 bg-white px-2 py-1 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          >
            Reintentar envío
          </button>
        ) : null}
        {canRetry && creditNote?.einvoice_status === 'error' ? (
          <button
            type="button"
            disabled={busy}
            onClick={() => void retryNote(creditNote.id)}
            className="rounded-md border border-slate-300 bg-white px-2 py-1 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          >
            Reintentar envío de la nota
          </button>
        ) : null}
        {hasXml ? (
          <button type="button" onClick={() => void download('xml')} className="font-medium text-primary-700 hover:underline">
            XML firmado
          </button>
        ) : null}
        {hasCdr ? (
          <button type="button" onClick={() => void download('cdr')} className="font-medium text-primary-700 hover:underline">
            Constancia (CDR)
          </button>
        ) : null}
        {canAnnul ? (
          <button
            type="button"
            disabled={busy}
            onClick={() => setNoteOpen(true)}
            className="ml-auto rounded-md border border-red-300 bg-white px-2 py-1 font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
          >
            <i className="fas fa-ban mr-1" aria-hidden />
            Anular con nota de crédito
          </button>
        ) : null}
      </div>
      <CreditNoteDialog
        open={noteOpen}
        receiptId={receipt.id}
        number={receipt.number}
        documentType={docType}
        total={receipt.total}
        onClose={() => setNoteOpen(false)}
        onIssued={onRefresh}
      />
    </div>
  );
};

export default EInvoiceStatusBar;

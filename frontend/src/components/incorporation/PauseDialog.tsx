import { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import { incorporationControlService as api, type CatalogItem } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';

/** Pone el expediente «esperando al cliente»: el plazo del estudio se detiene hasta reanudarlo. */
const PauseDialog = ({ fileId, onCancel, onDone }: { fileId: number; onCancel: () => void; onDone: () => void }) => {
  const [reasons, setReasons] = useState<CatalogItem[]>([]);
  const [reason, setReason] = useState('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    api.pauseReasons().then(setReasons).catch(() => undefined);
  }, []);

  const submit = async () => {
    if (!reason) return setError('Elija qué se espera del cliente.');
    if (reason === 'otro' && !note.trim()) return setError('Explique qué se espera del cliente.');
    setBusy(true);
    try {
      await api.startPause(fileId, { reason, note: note.trim() });
      onDone();
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo registrar la espera.'));
      setBusy(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !busy && onCancel()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Esperando al cliente" className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white p-5 shadow-2xl sm:rounded-2xl">
        <h2 className="text-lg font-semibold text-slate-900">Esperando al cliente</h2>
        <p className="mt-1 text-sm text-slate-600">Mientras espera, los días no cuentan contra el estudio ni lo marcan como atrasado. Reanude cuando el cliente responda.</p>
        <div className="mt-3 space-y-3">
          {error ? <Alert variant="error">{error}</Alert> : null}
          <div>
            <label htmlFor="ps-reason" className={LABEL}>¿Qué falta?</label>
            <select id="ps-reason" className={FIELD} value={reason} onChange={(e) => setReason(e.target.value)} autoFocus>
              <option value="">Elija…</option>
              {reasons.map((r) => <option key={r.key} value={r.key}>{r.label}</option>)}
            </select>
          </div>
          <div>
            <label htmlFor="ps-note" className={LABEL}>Detalle{reason === 'otro' ? '' : ' (opcional)'}</label>
            <input id="ps-note" className={FIELD} value={note} maxLength={255} onChange={(e) => setNote(e.target.value)} placeholder="Ej. DNI del socio 2" />
          </div>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancel} disabled={busy}>Cancelar</Button>
          <Button onClick={() => void submit()} disabled={busy}>{busy ? 'Guardando…' : 'Esperar al cliente'}</Button>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default PauseDialog;

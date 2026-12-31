import { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import {
  incorporationPlanChangeService as api,
  incorporationService,
  type IncorporationFile,
  type IncorporationPlan,
  type PlanChangePreview,
} from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { formatMoneyPen } from '../../utils/format';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';

/** Cambia el expediente a otro plan de constitución: muestra antes el nuevo número, el precio y las etapas que pasan. */
const PlanChangeDialog = ({ file, onCancel, onDone }: { file: IncorporationFile; onCancel: () => void; onDone: () => void }) => {
  const [plans, setPlans] = useState<IncorporationPlan[]>([]);
  const [plan, setPlan] = useState('');
  const [preview, setPreview] = useState<PlanChangePreview | null>(null);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    incorporationService
      .plans(true)
      .then((ps) => setPlans(ps.filter((p) => p.kind !== 'modificacion' && p.code !== file.plan_code)))
      .catch(() => undefined);
  }, [file.plan_code]);

  useEffect(() => {
    setPreview(null);
    if (!plan) return;
    api
      .preview(file.id, plan)
      .then((p) => {
        setPreview(p);
        setError('');
      })
      .catch((err) => setError(extractApiErrorMessage(err, 'No se pudo calcular el cambio.')));
  }, [plan, file.id]);

  const submit = async () => {
    if (!plan) return setError('Elija el plan al que cambia.');
    if (!reason.trim()) return setError('Escriba el motivo del cambio de plan.');
    setBusy(true);
    try {
      await api.change(file.id, { version: file.row_version, plan_code: plan, reason: reason.trim() });
      onDone();
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cambiar de plan.'));
      setBusy(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !busy && onCancel()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Cambiar de plan" className="relative max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-t-2xl border border-slate-200 bg-white p-5 shadow-2xl sm:rounded-2xl">
        <h2 className="text-lg font-semibold text-slate-900">Cambiar de plan</h2>
        <p className="mt-1 text-sm text-slate-600">
          El expediente {file.code} toma el siguiente número del plan nuevo y conserva todo su historial.
        </p>
        <div className="mt-3 space-y-3">
          {error ? <Alert variant="error">{error}</Alert> : null}
          <div>
            <label htmlFor="pc-plan" className={LABEL}>Plan nuevo</label>
            <select id="pc-plan" className={FIELD} value={plan} onChange={(e) => setPlan(e.target.value)} autoFocus>
              <option value="">Elija…</option>
              {plans.map((p) => <option key={p.code} value={p.code}>{p.code} · {p.name}</option>)}
            </select>
          </div>
          {preview ? (
            <div className="space-y-2 rounded-xl bg-slate-50 p-3 text-sm text-slate-700">
              <p>Pasará a ser <strong>{preview.new_code}</strong>.</p>
              <p>
                Costo: {preview.old_price != null ? formatMoneyPen(preview.old_price) : 'sin definir'}
                {preview.new_price != null ? <> → <strong>{formatMoneyPen(preview.new_price)}</strong></> : null}
                . <span className="text-slate-600">{preview.price_note}</span>
              </p>
              {preview.kept.length > 0 ? <p><span className="font-semibold">Pasan:</span> {preview.kept.join(', ')}.</p> : null}
              {preview.dropped.length > 0 ? (
                <p className="text-amber-800"><span className="font-semibold">No pasan (quedan anotadas en el historial):</span> {preview.dropped.join('; ')}.</p>
              ) : null}
            </div>
          ) : null}
          <div>
            <label htmlFor="pc-reason" className={LABEL}>Motivo</label>
            <input id="pc-reason" className={FIELD} value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} placeholder="Ej. El cliente no firma contabilidad" />
          </div>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancel} disabled={busy}>Cancelar</Button>
          <Button onClick={() => void submit()} disabled={busy || !plan}>{busy ? 'Guardando…' : 'Cambiar de plan'}</Button>
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default PlanChangeDialog;

import { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import { incorporationCertService as api, incorporationService, type Certificate, type FileCerts, type IncorporationFile } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { todayInLima } from '../../utils/birthdays';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30 disabled:bg-slate-50';
const LABEL = 'mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500';

interface Props {
  /** Expediente del certificado; si no viene, la persona lo busca (solo expedientes SAC-S). */
  fileId?: number;
  initial: Certificate | null;
  onCancel: () => void;
  onSaved: (fileId: number, certs: FileCerts) => void;
}

/** Registrar o corregir un certificado digital: de qué paquete sale, de qué socio, su pedido y su validación. */
const CertificateDialog = ({ fileId, initial, onCancel, onSaved }: Props) => {
  const [file, setFile] = useState<{ id: number; label: string } | null>(fileId ? { id: fileId, label: '' } : null);
  const [q, setQ] = useState('');
  const [found, setFound] = useState<IncorporationFile[]>([]);
  const [fc, setFc] = useState<FileCerts | null>(null);
  const [packageId, setPackageId] = useState(initial ? String(initial.package_id) : '');
  const [partnerId, setPartnerId] = useState(initial?.partner_id ? String(initial.partner_id) : '');
  const [order, setOrder] = useState(initial?.order_number ?? '');
  const [requestedAt, setRequestedAt] = useState(initial?.requested_at ?? todayInLima());
  const [status, setStatus] = useState<string>(initial?.status ?? 'pendiente');
  const [validatedAt, setValidatedAt] = useState(initial?.validated_at ?? '');
  const [downloaded, setDownloaded] = useState(initial?.downloaded ?? false);
  const [extra, setExtra] = useState(initial?.extra ?? false);
  const [notes, setNotes] = useState(initial?.notes ?? '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !busy) onCancel();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onCancel, busy]);

  // Búsqueda del expediente (solo SAC-S virtual, que es el plan que usa certificados).
  useEffect(() => {
    if (file || q.trim().length < 2) {
      setFound([]);
      return undefined;
    }
    const t = window.setTimeout(() => {
      incorporationService.list({ plan: 'ZA', q: q.trim(), page: 1, per_page: 8 }).then((r) => setFound(r.data)).catch(() => setFound([]));
    }, 300);
    return () => window.clearTimeout(t);
  }, [q, file]);

  useEffect(() => {
    if (!file) return;
    api.fileCerts(file.id).then(setFc).catch((err) => setError(extractApiErrorMessage(err, 'No se pudo cargar el expediente.')));
  }, [file]);

  const submit = async () => {
    if (!file) return setError('Elija el expediente.');
    if (!packageId) return setError('Elija el paquete del que sale el certificado.');
    if (status === 'ok' && !validatedAt) return setError('Indique la fecha de validación.');
    setBusy(true);
    try {
      const saved = await api.save(file.id, initial?.id ?? null, {
        package_id: Number(packageId), partner_id: partnerId ? Number(partnerId) : null, order_number: order.trim(), requested_at: requestedAt,
        status, validated_at: status === 'ok' ? validatedAt : '', downloaded: status === 'ok' && downloaded, extra, notes: notes.trim(),
      });
      onSaved(file.id, saved);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo guardar el certificado.'));
      setBusy(false);
    }
  };

  const pkgs = fc?.packages ?? [];
  const pkgOptions = initial && !pkgs.some((p) => p.id === initial.package_id) ? [{ id: initial.package_id, label: `Paquete ${initial.package_number}` }, ...pkgs.map((p) => ({ id: p.id, label: `Paquete ${p.number} · quedan ${p.remaining}` }))] : pkgs.map((p) => ({ id: p.id, label: `Paquete ${p.number} · quedan ${p.remaining} · vence ${fmtDay(p.ends_at)}` }));

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !busy && onCancel()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label={initial ? 'Editar certificado' : 'Agregar certificado'} className="relative max-h-[92vh] w-full max-w-xl overflow-y-auto rounded-t-2xl border border-slate-200 bg-white p-5 shadow-2xl sm:rounded-2xl">
        <h2 className="text-lg font-semibold text-slate-900">{initial ? 'Editar certificado' : 'Agregar certificado'}</h2>
        <p className="mt-1 text-sm text-slate-600">Cada socio de una SAC-S necesita su certificado digital. Un certificado validado vence a los 15 días si no se descarga.</p>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          {error ? <div className="sm:col-span-2"><Alert variant="error">{error}</Alert></div> : null}
          {!fileId ? (
            <div className="sm:col-span-2">
              <label htmlFor="ct-file" className={LABEL}>Expediente (SAC-S virtual)</label>
              {file ? (
                <p className="flex items-center justify-between rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-sm">
                  <span className="font-medium text-slate-800">{file.label}</span>
                  {!initial ? <button type="button" className="text-xs font-medium text-primary-700 hover:underline" onClick={() => { setFile(null); setFc(null); setPackageId(''); setPartnerId(''); }}>Cambiar</button> : null}
                </p>
              ) : (
                <>
                  <input id="ct-file" className={FIELD} value={q} onChange={(e) => setQ(e.target.value)} placeholder="Buscar por razón social, RUC o N.º" autoComplete="off" autoFocus />
                  {found.length > 0 ? (
                    <ul className="mt-1 divide-y divide-slate-100 rounded-lg border border-primary-200 bg-primary-50/40 text-sm">
                      {found.map((f) => (
                        <li key={f.id}>
                          <button type="button" className="flex w-full items-center justify-between gap-2 px-3 py-1.5 text-left hover:bg-primary-50" onClick={() => setFile({ id: f.id, label: `${f.code} · ${f.business_name}` })}>
                            <span className="font-medium text-slate-800"><span className="font-mono">{f.code}</span> · {f.business_name}</span>
                          </button>
                        </li>
                      ))}
                    </ul>
                  ) : null}
                </>
              )}
            </div>
          ) : null}
          <div className="sm:col-span-2">
            <label htmlFor="ct-pkg" className={LABEL}>Paquete</label>
            <select id="ct-pkg" className={FIELD} value={packageId} onChange={(e) => setPackageId(e.target.value)} disabled={!fc}>
              <option value="">{fc ? 'Elija…' : 'Primero elija el expediente'}</option>
              {pkgOptions.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
            </select>
            {fc && pkgOptions.length === 0 ? <p className="mt-1 text-xs text-amber-700">No hay paquetes vigentes con cupo: registre la compra de un paquete nuevo.</p> : null}
          </div>
          <div>
            <label htmlFor="ct-partner" className={LABEL}>Socio</label>
            <select id="ct-partner" className={FIELD} value={partnerId} onChange={(e) => setPartnerId(e.target.value)} disabled={!fc}>
              <option value="">Sin indicar</option>
              {(fc?.partners ?? []).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </div>
          <div>
            <label htmlFor="ct-order" className={LABEL}>N.º de pedido</label>
            <input id="ct-order" className={`${FIELD} font-mono`} value={order} maxLength={30} onChange={(e) => setOrder(e.target.value)} placeholder="PD2026…" />
          </div>
          <div>
            <label htmlFor="ct-req" className={LABEL}>Fecha de solicitud</label>
            <input id="ct-req" type="date" max={todayInLima()} className={FIELD} value={requestedAt} onChange={(e) => setRequestedAt(e.target.value)} />
          </div>
          <div>
            <label htmlFor="ct-status" className={LABEL}>Validación</label>
            <select id="ct-status" className={FIELD} value={status} onChange={(e) => setStatus(e.target.value)}>
              {(fc?.statuses ?? [{ key: 'pendiente', label: 'Pendiente' }, { key: 'ok', label: 'Validado' }, { key: 'no_realizado', label: 'No realizado' }]).map((s) => <option key={s.key} value={s.key}>{s.label}</option>)}
            </select>
          </div>
          {status === 'ok' ? (
            <>
              <div>
                <label htmlFor="ct-val" className={LABEL}>Fecha de validación</label>
                <input id="ct-val" type="date" max={todayInLima()} className={FIELD} value={validatedAt} onChange={(e) => setValidatedAt(e.target.value)} />
              </div>
              <label className="flex items-center gap-2 self-end pb-2 text-sm text-slate-700">
                <input type="checkbox" checked={downloaded} onChange={(e) => setDownloaded(e.target.checked)} />
                Ya se descargó
              </label>
            </>
          ) : null}
          <label className="flex items-center gap-2 text-sm text-slate-700 sm:col-span-2">
            <input type="checkbox" checked={extra} onChange={(e) => setExtra(e.target.checked)} />
            Certificado adicional (se le carga solo S/ 50 al cliente)
          </label>
          <div className="sm:col-span-2">
            <label htmlFor="ct-notes" className={LABEL}>Nota (opcional)</label>
            <input id="ct-notes" className={FIELD} value={notes} maxLength={255} onChange={(e) => setNotes(e.target.value)} />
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
};

export default CertificateDialog;

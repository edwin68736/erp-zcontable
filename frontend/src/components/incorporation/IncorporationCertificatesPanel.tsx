import { useCallback, useEffect, useState } from 'react';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import CertificateDialog from './CertificateDialog';
import ReasonDialog from './ReasonDialog';
import { certExpiryText } from './certUi';
import { CERT_STATE_BADGE, incorporationCertService as api, type Certificate, type FileCerts } from '../../services/incorporation';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { notify } from '../../utils/notify';

const CARD = 'rounded-2xl border border-slate-200 bg-white p-4 shadow-sm';

/** Certificados digitales del expediente SAC-S: uno por socio, tomados de un paquete, con alerta de vencimiento. */
const IncorporationCertificatesPanel = ({ fileId, canManage, onChanged }: { fileId: number; canManage: boolean; onChanged: () => void }) => {
  const [fc, setFc] = useState<FileCerts | null>(null);
  const [error, setError] = useState('');
  const [dlg, setDlg] = useState<{ cert: Certificate | null } | null>(null);
  const [voidDlg, setVoidDlg] = useState<Certificate | null>(null);

  const load = useCallback(async () => {
    try {
      setFc(await api.fileCerts(fileId));
      setError('');
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudieron cargar los certificados.'));
    }
  }, [fileId]);

  useEffect(() => {
    void load();
  }, [load]);

  if (error && !fc) return <Alert variant="error">{error}</Alert>;
  if (!fc || !fc.enabled) return null;
  const live = fc.certificates.filter((c) => c.state !== 'anulado');
  const needed = fc.partners.length;

  return (
    <section className={CARD} aria-label="Certificados digitales">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-slate-800">Certificados digitales</h2>
          <p className="text-xs text-slate-500">
            {live.length} {live.length === 1 ? 'certificado' : 'certificados'} para {needed} {needed === 1 ? 'socio' : 'socios'}
            {needed > live.length ? ` · faltan ${needed - live.length}` : ''}
          </p>
        </div>
        {canManage ? <Button variant="secondary" onClick={() => setDlg({ cert: null })}><i className="fas fa-id-card mr-1.5" aria-hidden />Agregar certificado</Button> : null}
      </div>
      {fc.certificates.length === 0 ? (
        <p className="text-sm text-slate-500">Todavía no se pidió ningún certificado para este expediente.</p>
      ) : (
        <ul className="divide-y divide-slate-100 text-sm">
          {fc.certificates.map((c) => (
            <li key={c.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
              <span className={c.state === 'anulado' ? 'text-slate-400 line-through' : ''}>
                <span className="font-medium text-slate-800">{c.partner_name || 'Socio sin indicar'}</span>
                <span className="ml-2 font-mono text-xs text-slate-500">{c.order_number || 'sin pedido'}</span>
                <span className="block text-xs text-slate-500">Paquete {c.package_number} · solicitado el {fmtDay(c.requested_at)}{c.extra ? ' · adicional' : ''}</span>
              </span>
              <span className="flex flex-wrap items-center gap-2 text-xs">
                <span className={`rounded-full px-2 py-0.5 font-semibold ${CERT_STATE_BADGE[c.state]}`}>{c.state_label}</span>
                <span className={c.state === 'vencido' || c.state === 'por_vencer' ? 'font-medium text-red-700' : 'text-slate-500'}>{certExpiryText(c)}</span>
                {c.state === 'anulado' ? <span className="italic text-red-700">Anulado: {c.void_reason}</span> : null}
                {canManage && c.state !== 'anulado' ? (
                  <>
                    <button type="button" className="font-medium text-primary-700 hover:underline" onClick={() => setDlg({ cert: c })}>Editar</button>
                    <button type="button" className="font-medium text-red-700 hover:underline" onClick={() => setVoidDlg(c)}>Anular</button>
                  </>
                ) : null}
              </span>
            </li>
          ))}
        </ul>
      )}
      {dlg ? (
        <CertificateDialog
          fileId={fileId}
          initial={dlg.cert}
          onCancel={() => setDlg(null)}
          onSaved={(_, certs) => {
            setFc(certs);
            setDlg(null);
            onChanged();
            void notify.success(dlg.cert ? 'Certificado actualizado' : 'Certificado registrado');
          }}
        />
      ) : null}
      {voidDlg ? (
        <ReasonDialog
          title={`Anular el certificado ${voidDlg.order_number || ''}`.trim()}
          hint="Úselo si el pedido está duplicado, se revocó o salió observado. Libera el cupo del paquete y queda en el historial."
          onCancel={() => setVoidDlg(null)}
          onConfirm={async (reason) => {
            setFc(await api.void(fileId, voidDlg.id, reason));
            setVoidDlg(null);
            onChanged();
            void notify.success('Certificado anulado');
          }}
        />
      ) : null}
    </section>
  );
};

export default IncorporationCertificatesPanel;

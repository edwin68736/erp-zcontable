import { useCallback, useEffect, useState } from 'react';
import { clientAccessService, type ClientAccessAccount, type ClientDevice } from '../../services/clientAccess';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';
import { clientApiErrorMessage, deviceName, deviceSoftware, deviceStatus } from '../../utils/clientAccess';
import Alert from '../ui/Alert';
import DialogShell from './DialogShell';

const TONE: Record<'slate' | 'red' | 'emerald', string> = {
  slate: 'border-slate-200 bg-slate-100 text-slate-600',
  red: 'border-red-200 bg-red-50 text-red-700',
  emerald: 'border-emerald-200 bg-emerald-50 text-emerald-700',
};

type Props = {
  account: ClientAccessAccount;
  onClose: () => void;
  /** Se revocó un dispositivo: el padre recarga su lista (cambia el número de sesiones abiertas). */
  onChanged: () => void;
};

/**
 * Teléfonos que han ingresado con una cuenta (plataforma, versión de la app y de Android, primer y último uso) y la acción
 * «Revocar dispositivo», que cierra las sesiones abiertas desde ese teléfono sin afectar a los demás.
 */
const DevicesDialog = ({ account, onClose, onChanged }: Props) => {
  const [rows, setRows] = useState<ClientDevice[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [busyId, setBusyId] = useState<number | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      setRows(await clientAccessService.listDevices(account.id));
    } catch (e) {
      setLoadError(clientApiErrorMessage(e, 'No se pudieron cargar los dispositivos de esta cuenta.'));
    } finally {
      setLoading(false);
    }
  }, [account.id]);

  useEffect(() => {
    void load();
  }, [load]);

  const revoke = async (d: ClientDevice) => {
    const ok = await notify.confirm({
      title: '¿Revocar el dispositivo?',
      message: `Se cerrarán las sesiones de ${account.name} en «${deviceName(d)}». Sus otros teléfonos no se tocan. Si ese teléfono vuelve a iniciar sesión con la contraseña, quedará habilitado de nuevo: para cortar el acceso del todo, desactive la cuenta o restablezca su contraseña.`,
      confirmLabel: 'Revocar dispositivo',
      danger: true,
    });
    if (!ok) return;
    setBusyId(d.id);
    try {
      await clientAccessService.revokeDevice(account.id, d.id);
      void notify.success('Dispositivo revocado');
      onChanged();
      await load();
    } catch (e) {
      void notify.error('No se pudo revocar el dispositivo', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setBusyId(null);
    }
  };

  return (
    <DialogShell title={`Dispositivos de ${account.name}`} onClose={onClose} busy={busyId !== null} size="lg">
      <p className="m-0 text-sm text-slate-600">
        Teléfonos desde los que <strong>{account.username}</strong> ha ingresado a la app. El nombre y las versiones los informa la propia app.
      </p>

      {loadError ? (
        <Alert variant="error" className="m-0">
          {loadError}{' '}
          <button type="button" onClick={() => void load()} className="font-medium underline">
            Reintentar
          </button>
        </Alert>
      ) : null}

      <div className="overflow-x-auto rounded-lg border border-slate-200">
        <table className="min-w-full text-left text-sm">
          <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
            <tr>
              <th className="px-3 py-2">Dispositivo</th>
              <th className="px-3 py-2">Primer uso</th>
              <th className="px-3 py-2">Último uso</th>
              <th className="px-3 py-2">Estado</th>
              <th className="px-3 py-2 text-right">Acción</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {loading ? (
              <tr>
                <td colSpan={5} className="px-3 py-5 text-center text-sm text-slate-500">
                  <i className="fas fa-spinner fa-spin mr-2" /> Cargando dispositivos…
                </td>
              </tr>
            ) : rows.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-3 py-5 text-center text-sm text-slate-500">
                  {loadError ? 'No se pudo cargar la lista.' : 'Esta cuenta aún no ha ingresado desde ningún teléfono.'}
                </td>
              </tr>
            ) : (
              rows.map((d) => {
                const st = deviceStatus(d);
                return (
                  <tr key={d.id}>
                    <td className="px-3 py-2">
                      <div className="font-medium text-slate-800">{deviceName(d)}</div>
                      <div className="text-xs text-slate-500">{deviceSoftware(d)}</div>
                    </td>
                    <td className="px-3 py-2 text-slate-700">{formatDateTime(d.first_seen_at)}</td>
                    <td className="px-3 py-2 text-slate-700">{formatDateTime(d.last_seen_at)}</td>
                    <td className="px-3 py-2">
                      <span
                        title={d.revoked && d.revoked_at ? `Revocado el ${formatDateTime(d.revoked_at)}` : undefined}
                        className={`inline-flex items-center rounded-full border px-2 py-0.5 text-xs font-medium ${TONE[st.tone]}`}
                      >
                        {st.label}
                      </span>
                    </td>
                    <td className="px-3 py-2 text-right">
                      <button
                        type="button"
                        disabled={!st.canRevoke || busyId !== null}
                        onClick={() => void revoke(d)}
                        className="inline-flex items-center gap-1 rounded-lg border border-red-200 px-3 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:pointer-events-none disabled:opacity-50"
                      >
                        <i className={busyId === d.id ? 'fas fa-spinner fa-spin' : 'fas fa-ban'} /> Revocar dispositivo
                      </button>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      <div className="flex justify-end pt-1">
        <button type="button" onClick={onClose} disabled={busyId !== null} className="rounded-lg border border-slate-200 px-4 py-2 text-sm text-slate-700 hover:bg-slate-50 disabled:opacity-50">
          Cerrar
        </button>
      </div>
    </DialogShell>
  );
};

export default DevicesDialog;

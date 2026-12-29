import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { clientAccessService, type ClientAccessAccount } from '../../services/clientAccess';
import Alert from '../ui/Alert';
import TableRowMoreMenu, { type TableRowMoreMenuItem } from '../TableRowMoreMenu';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';
import {
  accessStatus,
  clientApiErrorCode,
  clientApiErrorMessage,
  normalizeUsername,
  validateCreateAccess,
} from '../../utils/clientAccess';
import CompanyPicker, { type PickedCompany } from './CompanyPicker';
import DevicesDialog from './DevicesDialog';
import DialogShell from './DialogShell';
import LinkExistingDialog from './LinkExistingDialog';
import TempPasswordDialog, { type TempPasswordInfo } from './TempPasswordDialog';

const TONE: Record<'slate' | 'red' | 'amber' | 'sky' | 'emerald', string> = {
  slate: 'border-slate-200 bg-slate-100 text-slate-600',
  red: 'border-red-200 bg-red-50 text-red-700',
  amber: 'border-amber-200 bg-amber-50 text-amber-800',
  sky: 'border-sky-200 bg-sky-50 text-sky-800',
  emerald: 'border-emerald-200 bg-emerald-50 text-emerald-700',
};

type Props = {
  companyId: number;
  companyName: string;
};

/**
 * Accesos de clientes de UNA empresa (ficha de la empresa → «Accesos de clientes», decisión D-13). Lista los usuarios de la
 * app vinculados a la empresa y permite crear el acceso, restablecer la contraseña y el resto de acciones. Requiere el
 * permiso `estudio.client_access.manage` (la ruta y la pestaña ya lo exigen; el servidor lo valida de todos modos).
 */
const ClientAccessPanel = ({ companyId, companyName }: Props) => {
  const [rows, setRows] = useState<ClientAccessAccount[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [busyId, setBusyId] = useState<number | null>(null);
  const [creating, setCreating] = useState(false);
  const [linking, setLinking] = useState<ClientAccessAccount | null>(null);
  /** Búsqueda «Vincular usuario existente»: null = cerrada; el texto es con lo que se abre. */
  const [linkingExisting, setLinkingExisting] = useState<string | null>(null);
  const [devicesOf, setDevicesOf] = useState<ClientAccessAccount | null>(null);
  const [credentials, setCredentials] = useState<TempPasswordInfo | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      setRows(await clientAccessService.listByCompany(companyId));
    } catch (e) {
      setLoadError(clientApiErrorMessage(e, 'No se pudieron cargar los accesos de esta empresa.'));
    } finally {
      setLoading(false);
    }
  }, [companyId]);

  useEffect(() => {
    void load();
  }, [load]);

  /** Ejecuta una acción sobre una cuenta: avisa el resultado y recarga la lista. */
  const act = async (a: ClientAccessAccount, run: () => Promise<void>, ok: string, fail: string) => {
    setBusyId(a.id);
    try {
      await run();
      void notify.success(ok);
      await load();
    } catch (e) {
      void notify.error(fail, clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setBusyId(null);
    }
  };

  const showCredentials = (kind: TempPasswordInfo['kind'], account: ClientAccessAccount, password: string, expiresAt: string) =>
    setCredentials({ kind, username: account.username, name: account.name, password, expiresAt });

  const resetPassword = async (a: ClientAccessAccount) => {
    const ok = await notify.confirm({
      title: '¿Restablecer la contraseña?',
      message: `Se generará una clave temporal nueva para ${a.name}, se cerrarán sus sesiones abiertas y se desbloqueará la cuenta. La clave anterior dejará de servir.`,
      confirmLabel: 'Restablecer',
    });
    if (!ok) return;
    setBusyId(a.id);
    try {
      const c = await clientAccessService.resetPassword(a.id);
      showCredentials('reset', c.account, c.temporary_password, c.temp_password_expires_at);
      await load();
    } catch (e) {
      void notify.error('No se pudo restablecer la contraseña', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setBusyId(null);
    }
  };

  const unlock = (a: ClientAccessAccount) =>
    act(a, () => clientAccessService.unlock(a.id), 'Cuenta desbloqueada', 'No se pudo desbloquear la cuenta');

  const revokeSessions = async (a: ClientAccessAccount) => {
    const ok = await notify.confirm({
      title: '¿Cerrar las sesiones?',
      message: `Se cerrarán todas las sesiones abiertas de ${a.name} en sus teléfonos. Podrá volver a ingresar con su contraseña. Una sesión ya abierta puede tardar hasta 15 minutos en dejar de funcionar.`,
      confirmLabel: 'Cerrar sesiones',
      danger: true,
    });
    if (ok) await act(a, () => clientAccessService.revokeSessions(a.id), 'Sesiones cerradas', 'No se pudieron cerrar las sesiones');
  };

  const deactivate = async (a: ClientAccessAccount) => {
    const ok = await notify.confirm({
      title: '¿Desactivar la cuenta?',
      message: `${a.name} dejará de poder ingresar a la app en TODAS sus empresas y se cerrarán sus sesiones. Podrá reactivarla después.`,
      confirmLabel: 'Desactivar',
      danger: true,
    });
    if (ok) await act(a, () => clientAccessService.setActive(a.id, false), 'Cuenta desactivada', 'No se pudo desactivar la cuenta');
  };

  /** Reactiva la cuenta y su vínculo con esta empresa (el listado no distingue cuál de los dos está apagado). */
  const reactivate = (a: ClientAccessAccount) =>
    act(
      a,
      async () => {
        await clientAccessService.setActive(a.id, true);
        await clientAccessService.linkCompany(a.id, companyId);
      },
      'Acceso reactivado',
      'No se pudo reactivar el acceso',
    );

  const unlink = async (a: ClientAccessAccount) => {
    const ok = await notify.confirm({
      title: '¿Quitar de esta empresa?',
      message: `${a.name} dejará de ver los datos de ${companyName} en la app. Si tiene otras empresas, las conserva. El historial del vínculo se mantiene.`,
      confirmLabel: 'Quitar',
      danger: true,
    });
    if (ok) await act(a, () => clientAccessService.unlinkCompany(a.id, companyId), 'Acceso quitado de la empresa', 'No se pudo quitar el acceso');
  };

  const menuItems = (a: ClientAccessAccount): TableRowMoreMenuItem[] => {
    const items: TableRowMoreMenuItem[] = [];
    if (a.locked) items.push({ type: 'button', label: 'Desbloquear', icon: 'fas fa-lock-open w-4', onClick: () => void unlock(a) });
    items.push({ type: 'button', label: 'Vincular a otra empresa', icon: 'fas fa-link w-4', onClick: () => setLinking(a) });
    items.push({ type: 'button', label: 'Dispositivos', icon: 'fas fa-mobile-screen w-4', onClick: () => setDevicesOf(a) });
    if (a.active_sessions > 0) items.push({ type: 'button', label: 'Cerrar sesiones', icon: 'fas fa-right-from-bracket w-4', onClick: () => void revokeSessions(a) });
    if (a.active) items.push({ type: 'button', label: 'Desactivar cuenta', icon: 'fas fa-user-slash w-4', danger: true, onClick: () => void deactivate(a) });
    else items.push({ type: 'button', label: 'Activar', icon: 'fas fa-user-check w-4', onClick: () => void reactivate(a) });
    items.push({ type: 'button', label: 'Quitar de esta empresa', icon: 'fas fa-link-slash w-4', danger: true, onClick: () => void unlink(a) });
    return items;
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <p className="m-0 max-w-2xl text-sm text-slate-600">
          Personas de <strong>{companyName}</strong> que ingresan a la app «ZContable Clientes». El estudio les entrega un usuario y una clave temporal por
          WhatsApp; al ingresar, la app les pide crear su propia contraseña. Un mismo usuario puede tener varias empresas: si la persona ya usa la app en otra, use «Vincular usuario existente» en lugar de crear otro usuario.
        </p>
        <div className="flex w-full shrink-0 flex-col gap-2 sm:w-auto sm:flex-row">
          <button
            type="button"
            onClick={() => setLinkingExisting('')}
            className="inline-flex w-full items-center justify-center gap-2 rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-700 shadow-sm transition hover:bg-slate-50 sm:w-auto"
          >
            <i className="fas fa-link text-xs" /> Vincular usuario existente
          </button>
          <button
            type="button"
            onClick={() => setCreating(true)}
            className="inline-flex w-full items-center justify-center gap-2 rounded-lg bg-primary-600 px-4 py-2 text-sm font-medium text-white shadow-sm transition hover:bg-primary-700 sm:w-auto"
          >
            <i className="fas fa-user-plus text-xs" /> Crear acceso
          </button>
        </div>
      </div>

      {loadError ? (
        <Alert variant="error">
          {loadError}{' '}
          <button type="button" onClick={() => void load()} className="font-medium underline">
            Reintentar
          </button>
        </Alert>
      ) : null}

      <div className="rounded-xl border border-slate-200 bg-white shadow-sm">
        <div className="overflow-x-auto">
          <table className="min-w-full text-left text-sm">
            <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
              <tr>
                <th className="px-4 py-3">Usuario</th>
                <th className="px-4 py-3">Nombre</th>
                <th className="px-4 py-3">Teléfono</th>
                <th className="px-4 py-3">Estado</th>
                <th className="px-4 py-3">Último acceso</th>
                <th className="px-4 py-3 text-center" title="Sesiones abiertas ahora en teléfonos">Sesiones</th>
                <th className="px-4 py-3 text-right">Acciones</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={7} className="px-4 py-6 text-center text-sm text-slate-500">
                    <i className="fas fa-spinner fa-spin mr-2" /> Cargando accesos…
                  </td>
                </tr>
              ) : rows.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-6 text-center text-sm text-slate-500">
                    {loadError ? 'No se pudo cargar la lista.' : 'Esta empresa aún no tiene accesos a la app. Use «Crear acceso».'}
                  </td>
                </tr>
              ) : (
                rows.map((a) => {
                  const st = accessStatus(a);
                  const busy = busyId === a.id;
                  return (
                    <tr key={a.id} className="hover:bg-slate-50">
                      <td className="px-4 py-3 font-mono text-xs font-medium text-slate-800">{a.username}</td>
                      <td className="px-4 py-3 text-slate-800">{a.name}</td>
                      <td className="px-4 py-3 text-slate-700">{a.phone || '—'}</td>
                      <td className="px-4 py-3">
                        <span title={st.hint} className={`inline-flex items-center rounded-full border px-2 py-0.5 text-xs font-medium ${TONE[st.tone]}`}>
                          {st.label}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-slate-700">{a.last_login_at ? formatDateTime(a.last_login_at) : 'Nunca'}</td>
                      <td className="px-4 py-3 text-center text-slate-700">{a.active_sessions}</td>
                      <td className="px-4 py-3">
                        <div className="flex items-center justify-end gap-2">
                          <button
                            type="button"
                            disabled={busy || !a.active}
                            onClick={() => void resetPassword(a)}
                            title={a.active ? 'Genera una clave temporal nueva' : 'Active la cuenta para restablecer su contraseña'}
                            className="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:pointer-events-none disabled:opacity-50"
                          >
                            <i className={busy ? 'fas fa-spinner fa-spin' : 'fas fa-key'} /> Restablecer contraseña
                          </button>
                          {busy ? null : <TableRowMoreMenu items={menuItems(a)} />}
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </div>

      {creating ? (
        <CreateAccessDialog
          companyId={companyId}
          companyName={companyName}
          onClose={() => setCreating(false)}
          onFindExisting={(username) => {
            setCreating(false);
            setLinkingExisting(username);
          }}
          onCreated={(c) => {
            setCreating(false);
            showCredentials('created', c.account, c.temporary_password, c.temp_password_expires_at);
            void load();
          }}
        />
      ) : null}

      {linking ? (
        <LinkCompanyDialog
          account={linking}
          currentCompanyId={companyId}
          onClose={() => setLinking(null)}
          onLinked={() => {
            setLinking(null);
            void load();
          }}
        />
      ) : null}

      {linkingExisting !== null ? (
        <LinkExistingDialog
          companyId={companyId}
          companyName={companyName}
          initialQuery={linkingExisting}
          onClose={() => setLinkingExisting(null)}
          onLinked={() => {
            setLinkingExisting(null);
            void load();
          }}
        />
      ) : null}

      {devicesOf ? <DevicesDialog account={devicesOf} onClose={() => setDevicesOf(null)} onChanged={() => void load()} /> : null}

      {credentials ? <TempPasswordDialog info={credentials} onClose={() => setCredentials(null)} /> : null}
    </div>
  );
};

// ───────────────────────────── Crear acceso ─────────────────────────────

const CreateAccessDialog = ({
  companyId,
  companyName,
  onClose,
  onFindExisting,
  onCreated,
}: {
  companyId: number;
  companyName: string;
  onClose: () => void;
  /** El usuario ya existe: abre la búsqueda para vincularlo con ese texto. */
  onFindExisting: (username: string) => void;

  onCreated: (c: Awaited<ReturnType<typeof clientAccessService.create>>) => void;
}) => {
  const [username, setUsername] = useState('');
  const [name, setName] = useState('');
  const [phone, setPhone] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [taken, setTaken] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    e.stopPropagation(); // este diálogo puede estar dentro del formulario de la ficha de empresa
    const problem = validateCreateAccess({ username, name, phone });
    if (problem) {
      setError(problem);
      setTaken(false);
      return;
    }
    setSaving(true);
    setError('');
    setTaken(false);
    try {
      const c = await clientAccessService.create({
        username: normalizeUsername(username),
        name: name.trim(),
        phone: phone.trim() || undefined,
        company_ids: [companyId],
      });
      onCreated(c);
    } catch (err) {
      setTaken(clientApiErrorCode(err) === 'username_taken');
      setError(clientApiErrorMessage(err, 'No se pudo crear el acceso. Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <DialogShell title="Crear acceso" onClose={onClose} busy={saving}>
      <form onSubmit={(e) => void submit(e)} className="space-y-3" noValidate>
        <p className="m-0 text-sm text-slate-600">
          Se vinculará a <strong>{companyName}</strong>. Al crearlo verá una clave temporal que solo se muestra una vez.
        </p>
        <label className="block text-sm">
          <span className="mb-1 block text-xs font-medium text-slate-500">Usuario (para ingresar a la app)</span>
          <input
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoFocus
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            maxLength={60}
            placeholder="juan.perez"
            className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-sm outline-none focus:ring-2 focus:ring-primary-500"
          />
          <span className="mt-1 block text-xs text-slate-500">De 3 a 60 caracteres: letras, números, punto, guion o guion bajo. Se guarda en minúsculas.</span>
        </label>
        <label className="block text-sm">
          <span className="mb-1 block text-xs font-medium text-slate-500">Nombre de la persona</span>
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            autoComplete="off"
            maxLength={255}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-primary-500"
          />
        </label>
        <label className="block text-sm">
          <span className="mb-1 block text-xs font-medium text-slate-500">Teléfono / WhatsApp (opcional)</span>
          <input
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            autoComplete="off"
            inputMode="tel"
            maxLength={50}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-primary-500"
          />
        </label>

        {error ? (
          <Alert variant="error" className="m-0">
            {error}
            {taken ? (
              <span className="mt-1 block">
                Si es la misma persona que ya usa la app en otra empresa, no cree otro usuario:{' '}
                <button type="button" onClick={() => onFindExisting(normalizeUsername(username))} className="font-medium underline">
                  búsquela y vincúlela a esta empresa
                </button>
                .
              </span>
            ) : null}
          </Alert>
        ) : null}

        <div className="flex justify-end gap-2 pt-1">
          <button type="button" onClick={onClose} disabled={saving} className="rounded-lg border border-slate-200 px-4 py-2 text-sm text-slate-700 hover:bg-slate-50 disabled:opacity-50">
            Cancelar
          </button>
          <button type="submit" disabled={saving} className="rounded-lg bg-primary-600 px-4 py-2 text-sm font-medium text-white hover:bg-primary-700 disabled:opacity-50">
            {saving ? 'Creando…' : 'Crear acceso'}
          </button>
        </div>
      </form>
    </DialogShell>
  );
};

// ───────────────────────────── Vincular a otra empresa ─────────────────────────────

const LinkCompanyDialog = ({
  account,
  currentCompanyId,
  onClose,
  onLinked,
}: {
  account: ClientAccessAccount;
  currentCompanyId: number;
  onClose: () => void;
  onLinked: () => void;
}) => {
  const [picked, setPicked] = useState<PickedCompany[]>([]);
  const [saving, setSaving] = useState(false);

  const link = async () => {
    const target = picked[0];
    if (!target) {
      void notify.warning('Revise los datos', 'Elija la empresa a la que desea vincular a la persona.');
      return;
    }
    const ok = await notify.confirm({
      title: '¿Vincular a otra empresa?',
      message: `${account.name} (${account.username}) podrá ver también los datos de ${target.business_name} con el mismo usuario. Elegirá la empresa con un selector en la app.`,
      confirmLabel: 'Vincular',
    });
    if (!ok) return;
    setSaving(true);
    try {
      await clientAccessService.linkCompany(account.id, target.id);
      void notify.success('Empresa vinculada');
      onLinked();
    } catch (e) {
      void notify.error('No se pudo vincular la empresa', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <DialogShell title="Vincular a otra empresa" onClose={onClose} busy={saving} size="lg">
      <p className="m-0 text-sm text-slate-600">
        <strong>{account.name}</strong> ({account.username}) ya existe. Elija otra empresa del estudio para que entre a ella con el mismo usuario; no se crea una cuenta
        nueva ni cambia su contraseña.
      </p>
      <CompanyPicker selected={picked} onChange={setPicked} max={1} excludeIds={[currentCompanyId]} disabled={saving} />
      <div className="flex justify-end gap-2 pt-1">
        <button type="button" onClick={onClose} disabled={saving} className="rounded-lg border border-slate-200 px-4 py-2 text-sm text-slate-700 hover:bg-slate-50 disabled:opacity-50">
          Cancelar
        </button>
        <button type="button" onClick={() => void link()} disabled={saving || picked.length === 0} className="rounded-lg bg-primary-600 px-4 py-2 text-sm font-medium text-white hover:bg-primary-700 disabled:opacity-50">
          {saving ? 'Vinculando…' : 'Vincular'}
        </button>
      </div>
    </DialogShell>
  );
};

export default ClientAccessPanel;

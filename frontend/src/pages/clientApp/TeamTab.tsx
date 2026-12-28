import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import Alert from '../../components/ui/Alert';
import DialogShell from '../../components/clientAccess/DialogShell';
import { useObjectUrl } from '../../hooks/useObjectUrl';
import { clientAppAdminService, type ClientEligibleStaff, type ClientTeamProfile } from '../../services/clientAccess';
import { formatDate } from '../../utils/format';
import { notify } from '../../utils/notify';
import { clientApiErrorMessage, eligibleStaffLabel, validateImageFile, validateProfile } from '../../utils/clientAccess';
import AppNote from './AppNote';

/** Foto del perfil (se pide con el JWT del personal y se muestra como blob). */
const ProfilePhoto = ({ userId, version, size = 'h-10 w-10' }: { userId: number; version: string; size?: string }) => {
  const [blob, setBlob] = useState<Blob | null>(null);
  useEffect(() => {
    let cancelled = false;
    setBlob(null);
    clientAppAdminService
      .getPhoto(userId)
      .then((b) => {
        if (!cancelled) setBlob(b);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [userId, version]);
  const url = useObjectUrl(blob);
  return url ? (
    <img src={url} alt="" className={`${size} rounded-full object-cover`} />
  ) : (
    <span className={`${size} inline-flex items-center justify-center rounded-full bg-slate-100 text-slate-400`}>
      <i className="fas fa-user" />
    </span>
  );
};

/** Equipo público: quién aparece en «Mi equipo» de la app, con su cargo, teléfono de trabajo y foto. */
const TeamTab = () => {
  const [rows, setRows] = useState<ClientTeamProfile[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [editing, setEditing] = useState<ClientTeamProfile | 'new' | null>(null);
  const [busyId, setBusyId] = useState<number | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      setRows(await clientAppAdminService.listProfiles());
    } catch (e) {
      setLoadError(clientApiErrorMessage(e, 'No se pudo cargar el equipo público.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const remove = async (p: ClientTeamProfile) => {
    const ok = await notify.confirm({
      title: '¿Quitar de la app?',
      message: `${p.display_name} dejará de verse en la app y se borrará su foto. Puede volver a agregarla después.`,
      confirmLabel: 'Quitar',
      danger: true,
    });
    if (!ok) return;
    setBusyId(p.user_id);
    try {
      await clientAppAdminService.deleteProfile(p.user_id);
      void notify.success('Perfil eliminado');
      await load();
    } catch (e) {
      void notify.error('No se pudo eliminar el perfil', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setBusyId(null);
    }
  };

  const toggleVisible = async (p: ClientTeamProfile) => {
    if (!p.visible) {
      const ok = await notify.confirm({
        title: '¿Mostrar en la app?',
        message: `${p.display_name} aparecerá ante los clientes${p.has_photo ? ', con su foto' : ''}. Confirme que la persona dio su permiso.`,
        confirmLabel: 'Mostrar',
      });
      if (!ok) return;
    }
    setBusyId(p.user_id);
    try {
      await clientAppAdminService.saveProfile(p.user_id, {
        display_name: p.display_name,
        role_label: p.role_label,
        work_phone: p.work_phone,
        work_email: p.work_email,
        visible: !p.visible,
      });
      void notify.success(p.visible ? 'Perfil oculto en la app' : 'Perfil visible en la app');
      await load();
    } catch (e) {
      void notify.error('No se pudo cambiar la visibilidad', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <AppNote>
          en «Mi equipo», la contadora y la asistente asignadas a la empresa del cliente: nombre público, cargo, teléfono y correo de trabajo y, si la persona lo
          autoriza, su foto. Solo aparece quien tiene un perfil marcado como visible.
        </AppNote>
        <button
          type="button"
          onClick={() => setEditing('new')}
          className="inline-flex w-full shrink-0 items-center justify-center gap-2 rounded-lg bg-primary-600 px-4 py-2 text-sm font-medium text-white shadow-sm hover:bg-primary-700 sm:w-auto"
        >
          <i className="fas fa-plus text-xs" /> Agregar persona
        </button>
      </div>

      {loadError ? (
        <Alert variant="error">
          {loadError} <button type="button" onClick={() => void load()} className="font-medium underline">Reintentar</button>
        </Alert>
      ) : null}

      <div className="rounded-xl border border-slate-200 bg-white shadow-sm">
        <div className="overflow-x-auto">
          <table className="min-w-full text-left text-sm">
            <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
              <tr>
                <th className="px-4 py-3">Persona</th>
                <th className="px-4 py-3">Cargo</th>
                <th className="px-4 py-3">Teléfono</th>
                <th className="px-4 py-3">Correo</th>
                <th className="px-4 py-3">Visible en la app</th>
                <th className="px-4 py-3">Actualizado</th>
                <th className="px-4 py-3 text-right">Acciones</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr><td colSpan={7} className="px-4 py-6 text-center text-sm text-slate-500"><i className="fas fa-spinner fa-spin mr-2" /> Cargando…</td></tr>
              ) : rows.length === 0 ? (
                <tr><td colSpan={7} className="px-4 py-6 text-center text-sm text-slate-500">Aún no hay personas en el equipo público. Use «Agregar persona».</td></tr>
              ) : (
                rows.map((p) => (
                  <tr key={p.user_id} className="hover:bg-slate-50">
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-3">
                        {p.has_photo ? <ProfilePhoto userId={p.user_id} version={p.updated_at} /> : (
                          <span className="inline-flex h-10 w-10 items-center justify-center rounded-full bg-slate-100 text-slate-400"><i className="fas fa-user" /></span>
                        )}
                        <div>
                          <div className="font-medium text-slate-800">{p.display_name}</div>
                          {p.user_name && p.user_name !== p.display_name ? <div className="text-xs text-slate-500">Usuario del ERP: {p.user_name}</div> : null}
                        </div>
                      </div>
                    </td>
                    <td className="px-4 py-3 text-slate-700">{p.role_label || '—'}</td>
                    <td className="px-4 py-3 text-slate-700">{p.work_phone || '—'}</td>
                    <td className="px-4 py-3 text-slate-700">{p.work_email || '—'}</td>
                    <td className="px-4 py-3">
                      <button
                        type="button"
                        disabled={busyId === p.user_id}
                        onClick={() => void toggleVisible(p)}
                        title={p.visible ? 'Clic para ocultar' : 'Clic para mostrar (confirma que la persona lo autorizó)'}
                        className={`inline-flex items-center rounded-full border px-2 py-0.5 text-xs font-medium disabled:opacity-60 ${p.visible ? 'border-emerald-200 bg-emerald-50 text-emerald-700' : 'border-slate-200 bg-slate-100 text-slate-600'}`}
                      >
                        {p.visible ? 'Visible' : 'Oculto'}
                      </button>
                    </td>
                    <td className="px-4 py-3 text-slate-700">{formatDate(p.updated_at)}</td>
                    <td className="px-4 py-3">
                      <div className="flex items-center justify-end gap-2">
                        <button type="button" disabled={busyId === p.user_id} onClick={() => setEditing(p)} className="inline-flex items-center rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50">
                          <i className="fas fa-pen mr-1" /> Editar
                        </button>
                        <button type="button" disabled={busyId === p.user_id} onClick={() => void remove(p)} className="inline-flex items-center rounded-lg border border-red-200 px-3 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-50">
                          <i className="fas fa-trash mr-1" /> Quitar
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {editing ? (
        <ProfileDialog
          profile={editing === 'new' ? null : editing}
          takenUserIds={rows.map((r) => r.user_id)}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            void load();
          }}
        />
      ) : null}
    </div>
  );
};

// ───────────────────────────── Crear / editar perfil ─────────────────────────────

const ProfileDialog = ({
  profile,
  takenUserIds,
  onClose,
  onSaved,
}: {
  profile: ClientTeamProfile | null;
  takenUserIds: number[];
  onClose: () => void;
  onSaved: () => void;
}) => {
  const isNew = profile === null;
  const [users, setUsers] = useState<ClientEligibleStaff[]>([]);
  const [usersLoading, setUsersLoading] = useState(profile === null);
  const [usersError, setUsersError] = useState('');
  const [userId, setUserId] = useState<number | null>(profile?.user_id ?? null);
  const [displayName, setDisplayName] = useState(profile?.display_name ?? '');
  const [roleLabel, setRoleLabel] = useState(profile?.role_label ?? '');
  const [workPhone, setWorkPhone] = useState(profile?.work_phone ?? '');
  const [workEmail, setWorkEmail] = useState(profile?.work_email ?? '');
  const [visible, setVisible] = useState(profile?.visible ?? false);
  const [photoFile, setPhotoFile] = useState<File | null>(null);
  const [removePhoto, setRemovePhoto] = useState(false);
  const [photoError, setPhotoError] = useState('');
  const [saving, setSaving] = useState(false);
  const [currentBlob, setCurrentBlob] = useState<Blob | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const takenKey = takenUserIds.join(',');

  // Solo se pide la lista al agregar una persona. Sale del mismo permiso de esta pantalla (no pide ver Usuarios) y trae solo a
  // quienes pueden figurar como contadora o asistente: id, nombre y rol.
  useEffect(() => {
    if (!isNew) return;
    const taken = new Set(takenKey ? takenKey.split(',').map(Number) : []);
    let cancelled = false;
    setUsersLoading(true);
    setUsersError('');
    clientAppAdminService
      .listEligibleStaff()
      .then((list) => {
        if (!cancelled) setUsers(list.filter((u) => !taken.has(u.id)));
      })
      .catch((e) => {
        if (!cancelled) setUsersError(clientApiErrorMessage(e, 'No se pudo cargar la lista de personas del equipo.'));
      })
      .finally(() => {
        if (!cancelled) setUsersLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [isNew, takenKey]);

  // Foto actual (vista previa) al editar.
  useEffect(() => {
    if (!profile?.has_photo) return;
    let cancelled = false;
    clientAppAdminService
      .getPhoto(profile.user_id)
      .then((b) => {
        if (!cancelled) setCurrentBlob(b);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [profile]);

  const newUrl = useObjectUrl(photoFile);
  const currentUrl = useObjectUrl(currentBlob);
  const previewUrl = newUrl ?? (removePhoto ? null : currentUrl);
  const willHavePhoto = Boolean(photoFile) || (Boolean(profile?.has_photo) && !removePhoto);

  const pickUser = (id: number) => {
    setUserId(id || null);
    const u = users.find((x) => x.id === id);
    if (u) {
      setDisplayName((v) => v || u.name);
    }
  };

  const onFile = (e: ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    e.target.value = '';
    if (!f) return;
    const problem = validateImageFile(f);
    if (problem) {
      setPhotoError(problem);
      return;
    }
    setPhotoError('');
    setPhotoFile(f);
    setRemovePhoto(false);
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (userId === null) {
      void notify.warning('Revise los datos', 'Elija a la persona del equipo.');
      return;
    }
    const problem = validateProfile({ display_name: displayName, role_label: roleLabel, work_phone: workPhone, work_email: workEmail });
    if (problem) {
      void notify.warning('Revise los datos', problem);
      return;
    }
    setSaving(true);
    try {
      await clientAppAdminService.saveProfile(userId, {
        display_name: displayName.trim(),
        role_label: roleLabel.trim(),
        work_phone: workPhone.trim(),
        work_email: workEmail.trim(),
        visible,
      });
    } catch (err) {
      setSaving(false);
      void notify.error('No se pudo guardar el perfil', clientApiErrorMessage(err, 'Revise su conexión y vuelva a intentarlo.'));
      return;
    }
    // El perfil ya está guardado: lo que falle con la foto se avisa aparte.
    try {
      if (photoFile) await clientAppAdminService.putPhoto(userId, photoFile);
      else if (removePhoto && profile?.has_photo) await clientAppAdminService.deletePhoto(userId);
    } catch (err) {
      setSaving(false);
      void notify.warning('Perfil guardado, pero la foto no', clientApiErrorMessage(err, 'No se pudo actualizar la foto. Edite el perfil para intentarlo de nuevo.'));
      onSaved();
      return;
    }
    setSaving(false);
    void notify.success(isNew ? 'Perfil creado' : 'Perfil guardado');
    onSaved();
  };

  const fieldClass = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-primary-500 disabled:opacity-60';

  return (
    <DialogShell title={isNew ? 'Agregar persona al equipo' : 'Editar perfil público'} onClose={onClose} busy={saving} size="lg">
      <form onSubmit={(e) => void submit(e)} className="space-y-3" noValidate>
        {isNew ? (
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">Persona (usuario del ERP)</span>
            <select value={userId ?? ''} onChange={(e) => pickUser(Number(e.target.value))} disabled={saving} className={fieldClass}>
              <option value="">{usersLoading ? 'Cargando…' : 'Elija…'}</option>
              {users.map((u) => (
                <option key={u.id} value={u.id}>{eligibleStaffLabel(u)}</option>
              ))}
            </select>
            <span className="mt-1 block text-xs text-slate-500">Solo aparecen usuarios activos que pueden figurar como contador o asistente de una empresa.</span>
            {usersError ? <Alert variant="warning" className="mt-2">{usersError}</Alert> : null}
            {!usersLoading && !usersError && users.length === 0 ? (
              <Alert variant="info" className="mt-2">No hay más personas disponibles: todas las que pueden figurar en un equipo ya tienen perfil.</Alert>
            ) : null}
          </label>
        ) : null}

        <div className="grid gap-3 md:grid-cols-2">
          <label className="block text-sm md:col-span-2">
            <span className="mb-1 block text-xs font-medium text-slate-500">Nombre público</span>
            <input value={displayName} onChange={(e) => setDisplayName(e.target.value)} maxLength={150} disabled={saving} className={fieldClass} />
          </label>
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">Cargo (se muestra al cliente)</span>
            <input value={roleLabel} onChange={(e) => setRoleLabel(e.target.value)} maxLength={100} placeholder="Contadora" disabled={saving} className={fieldClass} />
          </label>
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">Teléfono de trabajo</span>
            <input value={workPhone} onChange={(e) => setWorkPhone(e.target.value)} maxLength={50} inputMode="tel" disabled={saving} className={fieldClass} />
          </label>
          <label className="block text-sm md:col-span-2">
            <span className="mb-1 block text-xs font-medium text-slate-500">Correo de trabajo</span>
            <input value={workEmail} onChange={(e) => setWorkEmail(e.target.value)} maxLength={255} type="email" disabled={saving} className={fieldClass} />
          </label>
        </div>

        <div className="rounded-lg border border-slate-200 p-3">
          <div className="flex items-start gap-4">
            <div className="shrink-0">
              {previewUrl ? (
                <img src={previewUrl} alt="Vista previa de la foto" className="h-24 w-24 rounded-full border border-slate-200 object-cover" />
              ) : (
                <span className="inline-flex h-24 w-24 items-center justify-center rounded-full bg-slate-100 text-3xl text-slate-400"><i className="fas fa-user" /></span>
              )}
            </div>
            <div className="min-w-0 space-y-2 text-sm">
              <div className="font-medium text-slate-800">Foto (opcional)</div>
              <p className="m-0 text-xs text-slate-500">JPG o PNG, hasta 2 MB. Se recomienda una foto cuadrada del rostro.</p>
              <div className="flex flex-wrap gap-2">
                <input ref={fileInput} type="file" accept="image/jpeg,image/png" onChange={onFile} className="hidden" />
                <button type="button" disabled={saving} onClick={() => fileInput.current?.click()} className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50">
                  <i className="fas fa-upload mr-1" /> {willHavePhoto ? 'Cambiar foto' : 'Elegir foto'}
                </button>
                {willHavePhoto ? (
                  <button
                    type="button"
                    disabled={saving}
                    onClick={() => {
                      setPhotoFile(null);
                      setRemovePhoto(true);
                    }}
                    className="rounded-lg border border-red-200 px-3 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
                  >
                    <i className="fas fa-trash mr-1" /> Quitar foto
                  </button>
                ) : null}
              </div>
              {photoFile ? <p className="m-0 text-xs text-slate-500">Se subirá al guardar: {photoFile.name}</p> : null}
              {removePhoto && profile?.has_photo && !photoFile ? <p className="m-0 text-xs text-amber-700">La foto se quitará al guardar.</p> : null}
              {photoError ? <p className="m-0 text-xs text-red-600">{photoError}</p> : null}
            </div>
          </div>
        </div>

        <label className="flex cursor-pointer items-start gap-3 rounded-lg border border-slate-200 p-3 hover:bg-slate-50">
          <input type="checkbox" checked={visible} onChange={(e) => setVisible(e.target.checked)} disabled={saving} className="mt-1 h-4 w-4" />
          <span className="text-sm">
            <span className="block font-medium text-slate-800">Visible en la app</span>
            <span className="block text-xs text-slate-500">
              Marque esta casilla solo si la persona dio su permiso para que sus datos y su foto se muestren a los clientes. Sin marcar, no aparece en la app.
            </span>
          </span>
        </label>
        {willHavePhoto && !visible ? <Alert variant="info" className="m-0">La foto no se mostrará mientras el perfil no esté visible.</Alert> : null}

        <div className="flex justify-end gap-2 pt-1">
          <button type="button" onClick={onClose} disabled={saving} className="rounded-lg border border-slate-200 px-4 py-2 text-sm text-slate-700 hover:bg-slate-50 disabled:opacity-50">
            Cancelar
          </button>
          <button type="submit" disabled={saving} className="rounded-lg bg-primary-600 px-4 py-2 text-sm font-medium text-white hover:bg-primary-700 disabled:opacity-50">
            {saving ? 'Guardando…' : 'Guardar'}
          </button>
        </div>
      </form>
    </DialogShell>
  );
};

export default TeamTab;

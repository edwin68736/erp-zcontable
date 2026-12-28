import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import Alert from '../../components/ui/Alert';
import DialogShell from '../../components/clientAccess/DialogShell';
import { useObjectUrl } from '../../hooks/useObjectUrl';
import { clientAppAdminService, type ClientPaymentAccount } from '../../services/clientAccess';
import { notify } from '../../utils/notify';
import {
  clientApiErrorMessage,
  DOCUMENT_TYPE_LABEL,
  groupDigits,
  validateImageFile,
  validatePaymentAccount,
  type PaymentDocumentType,
} from '../../utils/clientAccess';
import AppNote from './AppNote';

const GROUPS: PaymentDocumentType[] = ['rh', 'factura'];

/** Cuentas de pago del estudio que el cliente ve al pagar, en dos juegos: RH y Factura. */
const PaymentAccountsTab = () => {
  const [rows, setRows] = useState<ClientPaymentAccount[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [editing, setEditing] = useState<ClientPaymentAccount | { document_type: PaymentDocumentType } | null>(null);
  const [busyId, setBusyId] = useState<number | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      const list = await clientAppAdminService.listPaymentAccounts();
      setRows([...list].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id));
    } catch (e) {
      setLoadError(clientApiErrorMessage(e, 'No se pudieron cargar las cuentas de pago.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const remove = async (a: ClientPaymentAccount) => {
    const ok = await notify.confirm({
      title: '¿Eliminar la cuenta?',
      message: `La cuenta de ${a.bank}${a.account_number ? ` (${groupDigits(a.account_number)})` : ''} y su QR dejarán de verse en la app. Si solo quiere ocultarla por un tiempo, desactívela.`,
      confirmLabel: 'Eliminar',
      danger: true,
    });
    if (!ok) return;
    setBusyId(a.id);
    try {
      await clientAppAdminService.deletePaymentAccount(a.id);
      void notify.success('Cuenta eliminada');
      await load();
    } catch (e) {
      void notify.error('No se pudo eliminar la cuenta', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setBusyId(null);
    }
  };

  const toggleActive = async (a: ClientPaymentAccount) => {
    setBusyId(a.id);
    try {
      await clientAppAdminService.updatePaymentAccount(a.id, {
        document_type: a.document_type,
        bank: a.bank,
        holder: a.holder,
        account_type: a.account_type,
        account_number: a.account_number,
        cci: a.cci,
        sort_order: a.sort_order,
        active: !a.active,
      });
      void notify.success(a.active ? 'Cuenta desactivada' : 'Cuenta activada');
      await load();
    } catch (e) {
      void notify.error('No se pudo cambiar el estado', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="space-y-4">
      <AppNote>
        en «Pagar», los datos para transferir (banco, titular, número de cuenta y CCI, con botón de copiar) y el QR si lo hay. Cada empresa ve el juego que le corresponde:
        <strong> RH</strong> si el estudio le cobra con recibo por honorarios, <strong>Factura</strong> si le cobra con factura (según la liquidación que está
        pagando o, si no hay una, el tipo de cobro por defecto de la empresa). Dentro de cada juego, las cuentas se ordenan de menor a mayor «Orden»; las desactivadas no se muestran.
      </AppNote>

      {loadError ? (
        <Alert variant="error">
          {loadError} <button type="button" onClick={() => void load()} className="font-medium underline">Reintentar</button>
        </Alert>
      ) : null}

      {GROUPS.map((g) => {
        const list = rows.filter((r) => r.document_type === g);
        return (
          <section key={g} className="rounded-xl border border-slate-200 bg-white shadow-sm">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 px-4 py-3">
              <h2 className="m-0 text-sm font-semibold text-slate-800">Juego «{DOCUMENT_TYPE_LABEL[g]}»</h2>
              <button type="button" onClick={() => setEditing({ document_type: g })} className="inline-flex items-center gap-2 rounded-lg bg-primary-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-primary-700">
                <i className="fas fa-plus text-2xs" /> Agregar cuenta
              </button>
            </div>
            <div className="overflow-x-auto">
              <table className="min-w-full text-left text-sm">
                <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
                  <tr>
                    <th className="px-4 py-3">Orden</th>
                    <th className="px-4 py-3">Banco</th>
                    <th className="px-4 py-3">Titular</th>
                    <th className="px-4 py-3">Tipo</th>
                    <th className="px-4 py-3">N.º de cuenta</th>
                    <th className="px-4 py-3">CCI</th>
                    <th className="px-4 py-3">QR</th>
                    <th className="px-4 py-3">Estado</th>
                    <th className="px-4 py-3 text-right">Acciones</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {loading ? (
                    <tr><td colSpan={9} className="px-4 py-5 text-center text-sm text-slate-500"><i className="fas fa-spinner fa-spin mr-2" /> Cargando…</td></tr>
                  ) : list.length === 0 ? (
                    <tr><td colSpan={9} className="px-4 py-5 text-center text-sm text-slate-500">Sin cuentas en este juego: los clientes no verán datos de pago.</td></tr>
                  ) : (
                    list.map((a) => (
                      <tr key={a.id} className={`hover:bg-slate-50 ${a.active ? '' : 'text-slate-400'}`}>
                        <td className="px-4 py-3">{a.sort_order}</td>
                        <td className="px-4 py-3 font-medium">{a.bank}</td>
                        <td className="px-4 py-3">{a.holder || '—'}</td>
                        <td className="px-4 py-3">{a.account_type || '—'}</td>
                        <td className="px-4 py-3 font-mono text-xs">{a.account_number || '—'}</td>
                        <td className="px-4 py-3 font-mono text-xs">{a.cci ? groupDigits(a.cci) : '—'}</td>
                        <td className="px-4 py-3">{a.has_qr ? <i className="fas fa-qrcode text-slate-700" title="Tiene QR" /> : '—'}</td>
                        <td className="px-4 py-3">
                          <button
                            type="button"
                            disabled={busyId === a.id}
                            onClick={() => void toggleActive(a)}
                            title={a.active ? 'Clic para desactivar' : 'Clic para activar'}
                            className={`inline-flex items-center rounded-full border px-2 py-0.5 text-xs font-medium disabled:opacity-60 ${a.active ? 'border-emerald-200 bg-emerald-50 text-emerald-700' : 'border-slate-200 bg-slate-100 text-slate-600'}`}
                          >
                            {a.active ? 'Activa' : 'Inactiva'}
                          </button>
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex items-center justify-end gap-2">
                            <button type="button" disabled={busyId === a.id} onClick={() => setEditing(a)} className="inline-flex items-center rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50">
                              <i className="fas fa-pen mr-1" /> Editar
                            </button>
                            <button type="button" disabled={busyId === a.id} onClick={() => void remove(a)} className="inline-flex items-center rounded-lg border border-red-200 px-3 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-50">
                              <i className="fas fa-trash mr-1" /> Eliminar
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </section>
        );
      })}

      {editing ? (
        <AccountDialog
          account={'id' in editing ? editing : null}
          initialType={editing.document_type}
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

// ───────────────────────────── Crear / editar cuenta ─────────────────────────────

const AccountDialog = ({
  account,
  initialType,
  onClose,
  onSaved,
}: {
  account: ClientPaymentAccount | null;
  initialType: PaymentDocumentType;
  onClose: () => void;
  onSaved: () => void;
}) => {
  const isNew = account === null;
  const [documentType, setDocumentType] = useState<string>(account?.document_type ?? initialType);
  const [bank, setBank] = useState(account?.bank ?? '');
  const [holder, setHolder] = useState(account?.holder ?? '');
  const [accountType, setAccountType] = useState(account?.account_type ?? '');
  const [accountNumber, setAccountNumber] = useState(account?.account_number ?? '');
  const [cci, setCci] = useState(account?.cci ?? '');
  const [sortOrder, setSortOrder] = useState(String(account?.sort_order ?? 0));
  const [active, setActive] = useState(account?.active ?? true);
  const [qrFile, setQrFile] = useState<File | null>(null);
  const [removeQr, setRemoveQr] = useState(false);
  const [qrError, setQrError] = useState('');
  const [saving, setSaving] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const [savedQr, setSavedQr] = useState<Blob | null>(null);
  const [savedQrError, setSavedQrError] = useState(false);
  const newQrUrl = useObjectUrl(qrFile);
  const savedQrUrl = useObjectUrl(savedQr);
  const hadQr = Boolean(account?.has_qr);
  const accountId = account?.id;

  // QR ya guardado: se pide con el JWT del personal (por eso va como blob) para mostrarlo al editar.
  useEffect(() => {
    if (!accountId || !hadQr) return;
    let cancelled = false;
    setSavedQrError(false);
    clientAppAdminService
      .getPaymentQR(accountId)
      .then((b) => {
        if (!cancelled) setSavedQr(b);
      })
      .catch(() => {
        if (!cancelled) setSavedQrError(true);
      });
    return () => {
      cancelled = true;
    };
  }, [accountId, hadQr]);

  // Lo que se ve: el archivo recién elegido, o el guardado si no se pidió quitarlo.
  const qrUrl = newQrUrl ?? (removeQr ? null : savedQrUrl);

  const onFile = (e: ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    e.target.value = '';
    if (!f) return;
    const problem = validateImageFile(f);
    if (problem) {
      setQrError(problem);
      return;
    }
    setQrError('');
    setQrFile(f);
    setRemoveQr(false);
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    e.stopPropagation();
    const problem = validatePaymentAccount({
      document_type: documentType,
      bank,
      holder,
      account_type: accountType,
      account_number: accountNumber,
      cci,
      sort_order: sortOrder,
    });
    if (problem) {
      void notify.warning('Revise los datos', problem);
      return;
    }
    const input = {
      document_type: documentType as PaymentDocumentType,
      bank: bank.trim(),
      holder: holder.trim(),
      account_type: accountType.trim(),
      account_number: accountNumber.trim(),
      cci: cci.trim(),
      sort_order: Number(sortOrder === '' ? 0 : sortOrder),
      active,
    };
    setSaving(true);
    let id = account?.id ?? 0;
    try {
      if (isNew) id = (await clientAppAdminService.createPaymentAccount(input)).id;
      else await clientAppAdminService.updatePaymentAccount(id, input);
    } catch (err) {
      setSaving(false);
      void notify.error('No se pudo guardar la cuenta', clientApiErrorMessage(err, 'Revise su conexión y vuelva a intentarlo.'));
      return;
    }
    try {
      if (qrFile) await clientAppAdminService.putPaymentQR(id, qrFile);
      else if (removeQr && hadQr) await clientAppAdminService.deletePaymentQR(id);
    } catch (err) {
      setSaving(false);
      void notify.warning('Cuenta guardada, pero el QR no', clientApiErrorMessage(err, 'No se pudo actualizar el QR. Edite la cuenta para intentarlo de nuevo.'));
      onSaved();
      return;
    }
    setSaving(false);
    void notify.success(isNew ? 'Cuenta creada' : 'Cuenta guardada');
    onSaved();
  };

  const field = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-primary-500 disabled:opacity-60';

  return (
    <DialogShell title={isNew ? 'Agregar cuenta de pago' : 'Editar cuenta de pago'} onClose={onClose} busy={saving} size="lg">
      <form onSubmit={(e) => void submit(e)} className="space-y-3" noValidate>
        <div className="grid gap-3 md:grid-cols-2">
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">Juego de datos</span>
            <select value={documentType} onChange={(e) => setDocumentType(e.target.value)} disabled={saving} className={field}>
              <option value="rh">{DOCUMENT_TYPE_LABEL.rh}</option>
              <option value="factura">{DOCUMENT_TYPE_LABEL.factura}</option>
            </select>
          </label>
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">Orden en la app (0 a 1000)</span>
            <input value={sortOrder} onChange={(e) => setSortOrder(e.target.value)} inputMode="numeric" disabled={saving} className={field} />
          </label>
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">Banco</span>
            <input value={bank} onChange={(e) => setBank(e.target.value)} maxLength={100} placeholder="BCP" disabled={saving} className={field} />
          </label>
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">Tipo de cuenta</span>
            <input value={accountType} onChange={(e) => setAccountType(e.target.value)} maxLength={40} placeholder="Corriente / Ahorros" disabled={saving} className={field} />
          </label>
          <label className="block text-sm md:col-span-2">
            <span className="mb-1 block text-xs font-medium text-slate-500">Titular</span>
            <input value={holder} onChange={(e) => setHolder(e.target.value)} maxLength={150} disabled={saving} className={field} />
          </label>
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">Número de cuenta</span>
            <input value={accountNumber} onChange={(e) => setAccountNumber(e.target.value)} maxLength={40} inputMode="numeric" disabled={saving} className={`${field} font-mono`} />
          </label>
          <label className="block text-sm">
            <span className="mb-1 block text-xs font-medium text-slate-500">CCI</span>
            <input value={cci} onChange={(e) => setCci(e.target.value)} maxLength={40} inputMode="numeric" disabled={saving} className={`${field} font-mono`} />
          </label>
        </div>
        <p className="m-0 text-xs text-slate-500">Indique el número de cuenta o el CCI (o ambos). Solo números, espacios o guiones.</p>

        <div className="rounded-lg border border-slate-200 p-3">
          <div className="flex items-start gap-4">
            <div className="shrink-0">
              {qrUrl ? (
                <img src={qrUrl} alt="Vista previa del QR" className="h-24 w-24 rounded border border-slate-200 object-contain" />
              ) : (
                <span className="inline-flex h-24 w-24 flex-col items-center justify-center gap-1 rounded border border-dashed border-slate-300 bg-slate-50 px-1 text-center text-2xs text-slate-500">
                  <i className={`fas ${hadQr && !removeQr && !savedQrError ? 'fa-spinner fa-spin' : 'fa-qrcode'} text-2xl text-slate-400`} />
                  {hadQr && !removeQr ? (savedQrError ? 'No se pudo mostrar' : 'Cargando…') : 'Sin QR'}
                </span>
              )}
            </div>
            <div className="min-w-0 space-y-2 text-sm">
              <div className="font-medium text-slate-800">QR (opcional)</div>
              <p className="m-0 text-xs text-slate-500">
                Yape, Plin o el del banco. JPG o PNG, hasta 2 MB. Si ya hay un QR cargado, al elegir otro se reemplaza.
              </p>
              <div className="flex flex-wrap gap-2">
                <input ref={fileInput} type="file" accept="image/jpeg,image/png" onChange={onFile} className="hidden" />
                <button type="button" disabled={saving} onClick={() => fileInput.current?.click()} className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50">
                  <i className="fas fa-upload mr-1" /> {qrFile || (hadQr && !removeQr) ? 'Cambiar QR' : 'Elegir QR'}
                </button>
                {qrFile || (hadQr && !removeQr) ? (
                  <button
                    type="button"
                    disabled={saving}
                    onClick={() => {
                      setQrFile(null);
                      setRemoveQr(true);
                    }}
                    className="rounded-lg border border-red-200 px-3 py-1.5 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
                  >
                    <i className="fas fa-trash mr-1" /> Quitar QR
                  </button>
                ) : null}
              </div>
              {qrFile ? <p className="m-0 text-xs text-slate-500">Se subirá al guardar: {qrFile.name}</p> : null}
              {removeQr && hadQr && !qrFile ? <p className="m-0 text-xs text-amber-700">El QR se quitará al guardar.</p> : null}
              {qrError ? <p className="m-0 text-xs text-red-600">{qrError}</p> : null}
            </div>
          </div>
        </div>

        <label className="flex cursor-pointer items-center gap-2 text-sm text-slate-700">
          <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} disabled={saving} className="h-4 w-4" />
          Cuenta activa (se muestra en la app)
        </label>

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

export default PaymentAccountsTab;

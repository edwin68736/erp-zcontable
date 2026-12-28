import { useState } from 'react';
import Alert from '../ui/Alert';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';
import { whatsappCredentialsText, whatsappShareUrl } from '../../utils/clientAccess';
import DialogShell from './DialogShell';

export interface TempPasswordInfo {
  /** `created` = acaba de crearse el acceso; `reset` = se restableció la contraseña. */
  kind: 'created' | 'reset';
  username: string;
  name: string;
  password: string;
  expiresAt: string;
}

async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

/**
 * Muestra la clave temporal UNA sola vez (el servidor solo guarda su hash). La ventana no se cierra con Esc ni haciendo clic
 * fuera: solo con «Cerrar», que avisa si la clave no se copió ni se envió. Al cerrarse, la clave deja de estar en memoria.
 */
const TempPasswordDialog = ({ info, onClose }: { info: TempPasswordInfo; onClose: () => void }) => {
  const [delivered, setDelivered] = useState(false);
  const [copyFailed, setCopyFailed] = useState(false);
  const expires = formatDateTime(info.expiresAt);
  const text = whatsappCredentialsText(info.username, info.password, expires);

  const copy = async (what: 'password' | 'all') => {
    const ok = await copyText(what === 'password' ? info.password : text);
    if (ok) {
      setDelivered(true);
      setCopyFailed(false);
      void notify.success(what === 'password' ? 'Clave copiada' : 'Usuario y clave copiados');
    } else {
      setCopyFailed(true);
    }
  };

  const close = async () => {
    if (!delivered) {
      const ok = await notify.confirm({
        title: '¿Cerrar sin copiar la clave?',
        message: 'La clave no se volverá a mostrar. Si la pierde, tendrá que restablecer la contraseña.',
        confirmLabel: 'Cerrar de todos modos',
        danger: true,
      });
      if (!ok) return;
    }
    onClose();
  };

  return (
    <DialogShell title={info.kind === 'created' ? 'Acceso creado' : 'Contraseña restablecida'} onClose={() => void close()} busy>
      <p className="m-0 text-sm text-slate-600">
        {info.kind === 'created' ? 'Se creó el acceso de ' : 'Nueva clave temporal de '}
        <strong>{info.name}</strong>. Envíela por WhatsApp; no se volverá a mostrar.
      </p>

      <dl className="m-0 grid grid-cols-[7rem_1fr] items-center gap-x-3 gap-y-2 rounded-lg border border-slate-200 bg-slate-50 p-3 text-sm">
        <dt className="text-slate-500">Usuario</dt>
        <dd className="m-0 break-all font-mono font-medium text-slate-800">{info.username}</dd>
        <dt className="text-slate-500">Clave temporal</dt>
        <dd className="m-0">
          <input
            readOnly
            value={info.password}
            aria-label="Clave temporal"
            onFocus={(e) => e.currentTarget.select()}
            className="w-full rounded-lg border border-slate-300 bg-white px-2 py-1.5 font-mono text-base font-semibold tracking-wider text-slate-900"
          />
        </dd>
        <dt className="text-slate-500">Vence</dt>
        <dd className="m-0 text-slate-800">{expires}</dd>
      </dl>

      <Alert variant="warning" className="m-0">
        Envíela por WhatsApp; no se volverá a mostrar. Al ingresar por primera vez, la app le pedirá a la persona crear su propia contraseña.
      </Alert>
      {copyFailed ? <Alert variant="error" className="m-0">No se pudo copiar automáticamente. Seleccione la clave y cópiela a mano.</Alert> : null}

      <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => void copy('password')}
            className="inline-flex items-center gap-2 rounded-lg border border-slate-300 px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            <i className="fas fa-copy text-xs" /> Copiar clave
          </button>
          <button
            type="button"
            onClick={() => void copy('all')}
            className="inline-flex items-center gap-2 rounded-lg border border-slate-300 px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            <i className="fas fa-copy text-xs" /> Copiar usuario y clave
          </button>
          <a
            href={whatsappShareUrl(text)}
            target="_blank"
            rel="noopener noreferrer"
            onClick={() => setDelivered(true)}
            className="inline-flex items-center gap-2 rounded-lg bg-emerald-600 px-3 py-2 text-sm font-medium text-white hover:bg-emerald-700"
          >
            <i className="fab fa-whatsapp text-sm" /> Enviar por WhatsApp
          </a>
        </div>
        <button
          type="button"
          onClick={() => void close()}
          className="rounded-lg bg-primary-600 px-4 py-2 text-sm font-medium text-white hover:bg-primary-700"
        >
          Cerrar
        </button>
      </div>
    </DialogShell>
  );
};

export default TempPasswordDialog;

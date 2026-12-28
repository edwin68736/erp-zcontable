import { useEffect, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import { companyAccessCredentialsService } from '../../services/companyAccessCredentials';
import { extractApiErrorMessage } from '../../utils/apiError';
import { todayInLima } from '../../utils/birthdays';
import { notify } from '../../utils/notify';

interface ManagerBirthdayDialogProps {
  open: boolean;
  companyId: number;
  businessName: string;
  managerName: string;
  managerBirthDate: string;
  onClose: () => void;
  /** Valores ya guardados, para refrescar la fila sin recargar la lista. */
  onSaved: (values: { manager_name: string; manager_birth_date: string }) => void;
}

/**
 * Registra el gerente de la empresa y su fecha de nacimiento (Asistente → Empresas). Con esa fecha el área
 * Administración arma el control de cumpleaños (Recursos → Cumpleaños).
 */
const ManagerBirthdayDialog = ({ open, companyId, businessName, managerName, managerBirthDate, onClose, onSaved }: ManagerBirthdayDialogProps) => {
  const [name, setName] = useState('');
  const [birth, setBirth] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setName(managerName ?? '');
    setBirth(managerBirthDate ?? '');
    setError('');
  }, [open, managerName, managerBirthDate]);

  if (!open) return null;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError('');
    try {
      const saved = await companyAccessCredentialsService.updateManager(companyId, {
        manager_name: name.trim(),
        manager_birth_date: birth,
      });
      onSaved(saved);
      onClose();
      void notify.success('Gerente guardado', saved.manager_birth_date ? 'Ya figura en el control de cumpleaños.' : undefined);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo guardar el gerente.'));
    } finally {
      setSaving(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !saving && onClose()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Gerente de la empresa" className="relative w-full max-w-md rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Gerente y cumpleaños</h2>
          <p className="mt-1 truncate text-sm text-slate-600">{businessName}</p>
        </div>
        <form onSubmit={(e) => void submit(e)} className="space-y-3 px-5 py-4">
          {error ? <Alert variant="error">{error}</Alert> : null}
          <div>
            <label htmlFor="mgr-name" className="mb-1 block text-sm font-medium text-slate-700">Nombre del gerente</label>
            <input
              id="mgr-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={255}
              autoFocus
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
              placeholder="Nombres y apellidos"
            />
          </div>
          <div>
            <label htmlFor="mgr-birth" className="mb-1 block text-sm font-medium text-slate-700">Fecha de nacimiento</label>
            <input
              id="mgr-birth"
              type="date"
              value={birth}
              max={todayInLima()}
              min="1900-01-01"
              onChange={(e) => setBirth(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
            />
            <p className="mt-1 text-xs text-slate-500">Déjela vacía para quitar la fecha registrada.</p>
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <Button variant="secondary" onClick={onClose} disabled={saving}>
              Cancelar
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? 'Guardando…' : 'Guardar'}
            </Button>
          </div>
        </form>
      </div>
    </div>,
    document.body,
  );
};

export default ManagerBirthdayDialog;

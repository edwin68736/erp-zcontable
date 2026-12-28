import { useCallback, useEffect, useState } from 'react';
import { clientAccessService, type ClientAccountSearchRow, type ClientApiPagination } from '../../services/clientAccess';
import { notify } from '../../utils/notify';
import { clientApiErrorMessage, linkAvailability, linkedCompaniesText, normalizeSearchQuery } from '../../utils/clientAccess';
import Pagination from '../Pagination';
import Alert from '../ui/Alert';
import DialogShell from './DialogShell';

type Props = {
  companyId: number;
  companyName: string;
  /** Texto con el que se abre la búsqueda (p. ej. el usuario que ya existía al crear). */
  initialQuery?: string;
  onClose: () => void;
  onLinked: () => void;
};

const PER_PAGE_OPTIONS = [10, 20, 50];

/**
 * «Vincular usuario existente»: busca cuentas de la app ya creadas (por usuario o nombre) y las vincula a ESTA empresa, sin crear
 * otro usuario ni cambiar su contraseña. La búsqueda y la paginación son del servidor; el servidor marca las que ya tienen acceso.
 */
const LinkExistingDialog = ({ companyId, companyName, initialQuery = '', onClose, onLinked }: Props) => {
  const [q, setQ] = useState(initialQuery);
  const [debounced, setDebounced] = useState(normalizeSearchQuery(initialQuery));
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(10);
  const [rows, setRows] = useState<ClientAccountSearchRow[]>([]);
  const [pagination, setPagination] = useState<ClientApiPagination | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [busyId, setBusyId] = useState<number | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setDebounced(normalizeSearchQuery(q));
      setPage(1);
    }, 350);
    return () => window.clearTimeout(t);
  }, [q]);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      const r = await clientAccessService.searchAccounts({ q: debounced, companyId, page, perPage });
      setRows(r.rows);
      setPagination(r.pagination);
    } catch (e) {
      setLoadError(clientApiErrorMessage(e, 'No se pudo buscar entre los usuarios de la app.'));
    } finally {
      setLoading(false);
    }
  }, [debounced, companyId, page, perPage]);

  useEffect(() => {
    void load();
  }, [load]);

  const link = async (a: ClientAccountSearchRow) => {
    const ok = await notify.confirm({
      title: '¿Vincular a esta empresa?',
      message: `${a.name} (${a.username}) podrá ver también los datos de ${companyName} con el mismo usuario. No se crea otra cuenta ni cambia su contraseña. Hoy tiene: ${linkedCompaniesText(a.companies, 3)}.`,
      confirmLabel: 'Vincular',
    });
    if (!ok) return;
    setBusyId(a.id);
    try {
      await clientAccessService.linkCompany(a.id, companyId);
      void notify.success('Usuario vinculado a la empresa');
      onLinked();
    } catch (e) {
      void notify.error('No se pudo vincular el usuario', clientApiErrorMessage(e, 'Revise su conexión y vuelva a intentarlo.'));
      setBusyId(null);
    }
  };

  return (
    <DialogShell title="Vincular usuario existente" onClose={onClose} busy={busyId !== null} size="lg">
      <p className="m-0 text-sm text-slate-600">
        Busque a la persona por su usuario o nombre y vincúlela a <strong>{companyName}</strong>. Ingresará con el mismo usuario y contraseña, y elegirá la empresa con un selector en la app.
      </p>
      <label className="block text-sm">
        <span className="mb-1 block text-xs font-medium text-slate-500">Usuario o nombre</span>
        <input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          autoFocus
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          maxLength={100}
          placeholder="juan.perez"
          disabled={busyId !== null}
          className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:ring-2 focus:ring-primary-500 disabled:opacity-60"
        />
      </label>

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
              <th className="px-3 py-2">Usuario</th>
              <th className="px-3 py-2">Nombre</th>
              <th className="px-3 py-2">Empresas</th>
              <th className="px-3 py-2 text-right">Acción</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {loading ? (
              <tr>
                <td colSpan={4} className="px-3 py-5 text-center text-sm text-slate-500">
                  <i className="fas fa-spinner fa-spin mr-2" /> Buscando…
                </td>
              </tr>
            ) : rows.length === 0 ? (
              <tr>
                <td colSpan={4} className="px-3 py-5 text-center text-sm text-slate-500">
                  {loadError ? 'No se pudo cargar la lista.' : debounced ? 'No hay usuarios que coincidan con la búsqueda.' : 'Aún no hay usuarios de la app.'}
                </td>
              </tr>
            ) : (
              rows.map((a) => {
                const av = linkAvailability(a);
                return (
                  <tr key={a.id}>
                    <td className="px-3 py-2 font-mono text-xs font-medium text-slate-800">{a.username}</td>
                    <td className="px-3 py-2 text-slate-800">
                      {a.name}
                      {!a.active ? <span className="ml-2 rounded-full border border-slate-200 bg-slate-100 px-2 py-0.5 text-2xs text-slate-600">Desactivada</span> : null}
                    </td>
                    <td className="px-3 py-2 text-xs text-slate-600" title={a.companies.map((c) => `${c.business_name} (${c.ruc})`).join('\n')}>
                      {linkedCompaniesText(a.companies)}
                    </td>
                    <td className="px-3 py-2 text-right">
                      {av.canLink ? (
                        <button
                          type="button"
                          disabled={busyId !== null}
                          onClick={() => void link(a)}
                          title={av.reason || undefined}
                          className="inline-flex items-center gap-1 rounded-lg bg-primary-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-primary-700 disabled:opacity-50"
                        >
                          <i className={busyId === a.id ? 'fas fa-spinner fa-spin' : 'fas fa-link'} /> Vincular
                        </button>
                      ) : (
                        <span className="text-xs text-slate-500">{av.reason}</span>
                      )}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {pagination && pagination.total > 0 ? (
        <Pagination
          page={pagination.page}
          perPage={pagination.per_page}
          total={pagination.total}
          perPageOptions={PER_PAGE_OPTIONS}
          onPageChange={setPage}
          onPerPageChange={(n) => {
            setPerPage(n);
            setPage(1);
          }}
        />
      ) : null}

      <div className="flex justify-end pt-1">
        <button type="button" onClick={onClose} disabled={busyId !== null} className="rounded-lg border border-slate-200 px-4 py-2 text-sm text-slate-700 hover:bg-slate-50 disabled:opacity-50">
          Cerrar
        </button>
      </div>
    </DialogShell>
  );
};

export default LinkExistingDialog;

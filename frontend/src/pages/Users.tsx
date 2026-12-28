import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { auth } from '../services/auth';
import { usersService } from '../services/users';
import type { User } from '../types/dashboard';
import { P } from '../rbac/codes';
import { AREAS } from '../navigation/areas';
import PageHeading from '../components/ui/PageHeading';
import { confirmDialog } from '../utils/confirmDialog';
import Alert from '../components/ui/Alert';
import { notify } from '../utils/notify';

const Users = () => {
  const canView = useMemo(() => auth.hasPermission(P.usersView), []);
  const canCreate = useMemo(() => auth.hasPermission(P.usersCreate), []);
  const canUpdate = useMemo(() => auth.hasPermission(P.usersUpdate), []);
  const canDelete = useMemo(() => auth.hasPermission(P.usersDelete), []);

  const [users, setUsers] = useState<User[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const fetchUsers = async () => {
    try {
      setLoading(true);
      setError('');
      const list = await usersService.list();
      setUsers(list);
    } catch (e) {
      console.error(e);
      setError('Error cargando usuarios');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!canView) {
      setLoading(false);
      return;
    }
    void fetchUsers();
  }, [canView]);

  const handleDelete = async (id: number) => {
    if (!canDelete) return;
    if (!(await confirmDialog({ message: '¿Eliminar este usuario?', confirmLabel: 'Eliminar', danger: true }))) return;
    try {
      setError('');
      await usersService.delete(id);
      await fetchUsers();
      notify.success('Usuario eliminado');
    } catch (e) {
      console.error(e);
      const msg =
        e && typeof e === 'object' && 'response' in e
          ? ((e as { response?: { data?: unknown } }).response?.data as { error?: unknown } | undefined)?.error
          : undefined;
      notify.fromMessage('error', typeof msg === 'string' && msg.trim() ? msg : 'No se pudo eliminar usuario');
    }
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div>
          <PageHeading hint="Gestión de usuarios y roles del sistema.">Usuarios</PageHeading>
        </div>
        <Link
          to="/users/new"
          className="inline-flex w-full sm:w-auto items-center justify-center gap-2 px-4 py-2 rounded-lg bg-primary-600 text-white text-sm font-medium shadow-sm hover:bg-primary-700 transition disabled:opacity-60"
          aria-disabled={!canCreate}
          onClick={(e) => {
            if (!canCreate) e.preventDefault();
          }}
        >
          <i className="fas fa-plus text-xs"></i>
          <span>Nuevo usuario</span>
        </Link>
      </div>

      {error ? (
        <Alert variant="error">{error}</Alert>
      ) : null}

      {!canView ? (
        <Alert variant="error">
          No tienes permisos para acceder a esta pantalla
        </Alert>
      ) : null}

      <div className="bg-white rounded-xl border border-slate-200 shadow-sm">
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm text-left">
            <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
              <tr>
                <th className="px-4 py-3">ID</th>
                <th className="px-4 py-3">Nombre</th>
                <th className="px-4 py-3">Usuario</th>
                <th className="px-4 py-3">Email</th>
                <th className="px-4 py-3">Roles</th>
                <th className="px-4 py-3">Estado</th>
                <th className="px-4 py-3">DNI</th>
                <th className="px-4 py-3">Teléfono</th>
                <th className="px-4 py-3">Dirección</th>
                <th className="px-4 py-3 text-right">Acciones</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={10} className="px-4 py-6 text-center text-slate-500 text-sm">
                    <i className="fas fa-spinner fa-spin mr-2"></i> Cargando...
                  </td>
                </tr>
              ) : !canView ? (
                <tr>
                  <td colSpan={10} className="px-4 py-6 text-center text-slate-500 text-sm">
                    No hay usuarios registrados.
                  </td>
                </tr>
              ) : users.length > 0 ? (
                users.map((user) => (
                  <tr key={user.id} className="hover:bg-slate-50">
                    <td className="px-4 py-3 text-slate-600 text-xs">#{user.id}</td>
                    <td className="px-4 py-3 text-slate-800 font-medium">{user.name}</td>
                    <td className="px-4 py-3 text-slate-700 font-mono text-xs">{user.username}</td>
                    <td className="px-4 py-3 text-slate-700">{user.email?.trim() ? user.email : '—'}</td>
                    <td className="px-4 py-3 text-slate-700">
                      {(user.roles ?? []).length === 0 ? (
                        '—'
                      ) : (
                        <div className="flex flex-col items-start gap-1">
                          {(user.roles ?? []).map((r) => (
                            <span
                              key={r.id}
                              className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs font-medium bg-slate-100 text-slate-700 border border-slate-200"
                            >
                              {AREAS.find((a) => a.id === r.area) ? (
                                <span className="text-slate-400">{AREAS.find((a) => a.id === r.area)?.label} ·</span>
                              ) : null}
                              {r.name}
                            </span>
                          ))}
                        </div>
                      )}
                    </td>
                    <td className="px-4 py-3 text-slate-700">
                      {user.active === false ? (
                        <span className="inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium bg-slate-100 text-slate-600 border border-slate-200">
                          Inactivo
                        </span>
                      ) : (
                        <span className="inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium bg-primary-50 text-primary-700 border border-primary-200">
                          Activo
                        </span>
                      )}
                    </td>
                    <td className="px-4 py-3 text-slate-700">{user.dni?.trim() ? user.dni : '-'}</td>
                    <td className="px-4 py-3 text-slate-700">{user.phone?.trim() ? user.phone : '-'}</td>
                    <td className="px-4 py-3 text-slate-700 max-w-[260px] truncate" title={user.address ?? ''}>
                      {user.address?.trim() ? user.address : '-'}
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex items-center justify-end gap-2">
                        {canUpdate ? (
                          <Link
                            to={`/users/${user.id}/edit`}
                            className="inline-flex items-center px-3 py-1.5 rounded-lg border border-slate-300 text-xs font-medium text-slate-700 hover:bg-slate-100"
                          >
                            <i className="fas fa-pen mr-1"></i> Editar
                          </Link>
                        ) : null}
                        <button
                          type="button"
                          onClick={() => handleDelete(user.id)}
                          disabled={!canDelete}
                          className="inline-flex items-center px-3 py-1.5 rounded-lg border border-red-200 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
                        >
                          <i className="fas fa-trash mr-1"></i> Eliminar
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              ) : (
                <tr>
                  <td colSpan={10} className="px-4 py-6 text-center text-slate-500 text-sm">
                    No hay usuarios registrados.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};

export default Users;

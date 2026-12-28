import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { auth } from '../services/auth';
import { usersService, type UserUpsertInput } from '../services/users';
import { rolesService, type RoleRow } from '../services/roles';
import SearchableSelect from '../components/SearchableSelect';
import { AREAS } from '../navigation/areas';
import { P } from '../rbac/codes';
import PageHeading from '../components/ui/PageHeading';
import Input from '../components/ui/Input';
import Alert from '../components/ui/Alert';
import { notify } from '../utils/notify';

function getErrorMessage(e: unknown): string {
  if (!e || typeof e !== 'object') return 'Error al guardar el usuario';
  if (!('response' in e)) return 'Error al guardar el usuario';
  const maybe = e as { response?: { data?: unknown } };
  const data = maybe.response?.data;
  if (data && typeof data === 'object' && 'error' in data) {
    const msg = (data as { error?: unknown }).error;
    if (typeof msg === 'string' && msg.trim()) return msg;
  }
  return 'Error al guardar el usuario';
}

/** Misma lógica que el backend (12 caracteres por defecto). */
function generateRandomPassword(length = 12): string {
  const chars = 'abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789';
  const arr = new Uint8Array(length);
  crypto.getRandomValues(arr);
  return Array.from(arr, (x) => chars[x % chars.length]).join('');
}

const UserForm = () => {
  const navigate = useNavigate();
  const params = useParams();
  const userId = params.id ? Number(params.id) : null;
  const isEdit = Boolean(userId);

  const canManageUsers = useMemo(
    () => auth.hasPermission(P.usersCreate) || auth.hasPermission(P.usersUpdate),
    [],
  );

  const [roleOptions, setRoleOptions] = useState<RoleRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const [username, setUsername] = useState('');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  // Un rol por área (0 = sin acceso a esa área). El Super usuario no se combina con otros roles.
  const [roleByArea, setRoleByArea] = useState<Record<string, number>>({});
  const [isSuper, setIsSuper] = useState(false);
  const [active, setActive] = useState(true);
  const [dni, setDni] = useState('');
  const [phone, setPhone] = useState('');
  const [address, setAddress] = useState('');

  const passwordAutoManaged = useRef(true);
  const usernameHadContentRef = useRef(false);

  useEffect(() => {
    const run = async () => {
      try {
        setLoading(true);
        setError('');

        const roles = await rolesService.list();
        setRoleOptions(roles);
        if (isEdit && userId) {
          const u = await usersService.get(userId);
          setUsername(u.username ?? '');
          setName(u.name ?? '');
          setEmail(u.email ?? '');
          const byArea: Record<string, number> = {};
          let superUser = false;
          for (const r of u.roles ?? []) {
            if (r.area === 'todas') superUser = true;
            else if (r.area && !byArea[r.area]) byArea[r.area] = r.id;
          }
          setRoleByArea(byArea);
          setIsSuper(superUser);
          setActive(Boolean(u.active ?? true));
          setDni(u.dni ?? '');
          setPhone(u.phone ?? '');
          setAddress(u.address ?? '');
          setPassword('');
          passwordAutoManaged.current = false;
          usernameHadContentRef.current = true;
        } else {
          let def: RoleRow | undefined = roles.find((r) => r.is_default);
          if (!def) {
            try {
              def = await rolesService.getDefault();
            } catch {
              setError('No hay rol predeterminado. Configure uno en Roles y permisos.');
            }
          }
          if (def?.area && def.area !== 'todas') setRoleByArea({ [def.area]: def.id });
          else if (def?.area === 'todas') setIsSuper(true);
          setPassword('');
          passwordAutoManaged.current = true;
          usernameHadContentRef.current = false;
        }
      } catch (e) {
        console.error(e);
        setError('Error al cargar el usuario');
      } finally {
        setLoading(false);
      }
    };
    run();
  }, [isEdit, userId]);

  const handleUsernameChange = (value: string) => {
    setUsername(value);
    if (isEdit) return;
    const t = value.trim();
    if (t.length === 0) {
      usernameHadContentRef.current = false;
      if (passwordAutoManaged.current) setPassword('');
      return;
    }
    if (!usernameHadContentRef.current && passwordAutoManaged.current) {
      setPassword(generateRandomPassword(12));
    }
    usernameHadContentRef.current = true;
  };

  const handleGenerarPassword = () => {
    setPassword(generateRandomPassword(12));
    passwordAutoManaged.current = true;
    if (!isEdit) usernameHadContentRef.current = true;
  };

  const handlePasswordChange = (value: string) => {
    passwordAutoManaged.current = false;
    setPassword(value);
  };

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!canManageUsers) {
      setError('No tienes permisos para realizar esta acción');
      return;
    }
    const superRole = roleOptions.find((r) => r.area === 'todas');
    const roleIds = isSuper && superRole ? [superRole.id] : AREAS.map((a) => roleByArea[a.id] ?? 0).filter((id) => id > 0);
    if (roleIds.length === 0) {
      setError('Elija al menos un rol (uno por cada área a la que el usuario tendrá acceso)');
      return;
    }
    if (!username.trim()) {
      setError('El usuario es requerido');
      return;
    }
    if (!name.trim()) {
      setError('El nombre es requerido');
      return;
    }
    if (!isEdit) {
      if (password.trim().length < 6) {
        setError('La contraseña debe tener al menos 6 caracteres (use Generar o escriba una)');
        return;
      }
    }

    const payload: UserUpsertInput = {
      username: username.trim(),
      name: name.trim(),
      email: email.trim() || undefined,
      role_ids: roleIds,
      password: isEdit ? (password.trim() ? password : undefined) : password.trim(),
      active,
      dni: dni.trim(),
      phone: phone.trim(),
      address: address.trim(),
    };

    try {
      setSaving(true);
      setError('');
      if (isEdit && userId) {
        await usersService.update(userId, payload);
        notify.success('Usuario actualizado');
      } else {
        await usersService.create(payload);
        notify.success('Usuario creado');
      }
      navigate('/users', { replace: true });
    } catch (e2) {
      console.error(e2);
      setError(getErrorMessage(e2));
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div className="max-w-5xl mx-auto w-full space-y-6">
        <div className="rounded-lg border border-slate-200 bg-white px-4 py-6 text-sm text-slate-600">
          <i className="fas fa-spinner fa-spin mr-2"></i> Cargando...
        </div>
      </div>
    );
  }

  if (!canManageUsers) {
    return (
      <div className="max-w-5xl mx-auto w-full space-y-6">
        <Alert variant="error">
          No tienes permisos para acceder a esta pantalla
        </Alert>
        <Link
          to="/users"
          className="inline-flex items-center gap-2 px-3 py-1.5 rounded-lg border border-slate-300 text-xs font-medium text-slate-700 hover:bg-slate-50"
        >
          <i className="fas fa-arrow-left text-xs"></i> Volver al listado
        </Link>
      </div>
    );
  }

  return (
    <div className="max-w-5xl mx-auto w-full space-y-3">
      <div className="flex items-center justify-between gap-3">
        <div>
          <PageHeading hint="Define los datos de acceso y el rol del usuario.">{isEdit ? 'Editar usuario' : 'Nuevo usuario'}</PageHeading>
        </div>
        <Link
          to="/users"
          className="inline-flex items-center gap-2 px-3 py-1.5 rounded-lg border border-slate-300 text-xs font-medium text-slate-700 hover:bg-slate-50"
        >
          <i className="fas fa-arrow-left text-xs"></i> Volver al listado
        </Link>
      </div>

      {error ? (
        <Alert variant="error">{error}</Alert>
      ) : null}

      <form onSubmit={handleSubmit} className="space-y-5">
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          <div>
            <Input
              type="text"
              id="username"
              name="username"
              label="Usuario"
              required
              autoComplete="username"
              value={username}
              onChange={(ev) => handleUsernameChange(ev.target.value)}
              placeholder="3-32 caracteres: letras, números, . _ -"
            />
          </div>
          <div>
            <Input
              type="text"
              id="name"
              name="name"
              label="Nombre completo"
              required
              value={name}
              onChange={(ev) => setName(ev.target.value)}
            />
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label htmlFor="password" className="block text-sm font-medium text-slate-700 mb-1">
              Contraseña
            </label>
            <div className="flex rounded-lg border border-slate-300 overflow-hidden focus-within:ring-2 focus-within:ring-primary-500 focus-within:border-primary-500">
              <input
                type="text"
                id="password"
                name="password"
                autoComplete="new-password"
                value={password}
                onChange={(ev) => handlePasswordChange(ev.target.value)}
                placeholder={isEdit ? 'Vacío = no cambiar' : 'Se genera al escribir el usuario o con Generar'}
                className="flex-1 min-w-0 px-3 py-2.5 border-0 text-sm outline-none bg-white font-mono"
              />
              <button
                type="button"
                onClick={handleGenerarPassword}
                className="shrink-0 px-3 py-2 text-sm font-medium text-primary-700 bg-primary-50 hover:bg-primary-100 border-l border-slate-200"
              >
                Generar
              </button>
            </div>
          </div>
          <div className="md:col-span-2 xl:col-span-3 space-y-3">
            <div>
              <span className="block text-sm font-medium text-slate-700">Roles por área</span>
              <p className="text-xs text-slate-500">
                El usuario tiene a lo sumo un rol por área. Sin rol en un área, no entra a ella.
              </p>
            </div>
            {roleOptions.some((r) => r.area === 'todas') ? (
              <label className="flex items-center gap-2 text-sm text-slate-700">
                <input type="checkbox" checked={isSuper} onChange={(e) => setIsSuper(e.target.checked)} />
                Acceso total (Super usuario): todas las áreas y todos los permisos
              </label>
            ) : null}
            <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
              {AREAS.map((a) => (
                <div key={a.id}>
                  <label htmlFor={`role-${a.id}`} className="block text-sm font-medium text-slate-700 mb-1">
                    {a.label}
                  </label>
                  <SearchableSelect
                    id={`role-${a.id}`}
                    name={`role-${a.id}`}
                    value={roleByArea[a.id] ? String(roleByArea[a.id]) : ''}
                    disabled={isSuper}
                    placeholder="Sin acceso a esta área"
                    onChange={(v) => setRoleByArea((prev) => ({ ...prev, [a.id]: Number(v) || 0 }))}
                    options={[
                      { value: '', label: 'Sin acceso a esta área' },
                      ...roleOptions.filter((r) => r.area === a.id).map((r) => ({ value: String(r.id), label: r.name })),
                    ]}
                  />
                </div>
              ))}
            </div>
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          <div>
            <label htmlFor="active" className="block text-sm font-medium text-slate-700 mb-1">
              Estado
            </label>
            <select
              id="active"
              name="active"
              value={active ? '1' : '0'}
              onChange={(ev) => setActive(ev.target.value === '1')}
              className="w-full px-3 py-2.5 rounded-lg border border-slate-300 text-sm focus:ring-2 focus:ring-primary-500 focus:border-primary-500 outline-none bg-white"
            >
              <option value="1">Activo</option>
              <option value="0">Inactivo</option>
            </select>
          </div>

          <div>
            <Input
              type="text"
              id="dni"
              name="dni"
              label="DNI"
              value={dni}
              onChange={(ev) => setDni(ev.target.value)}
            />
          </div>

          <div>
            <Input
              type="text"
              id="phone"
              name="phone"
              label="Teléfono"
              value={phone}
              onChange={(ev) => setPhone(ev.target.value)}
            />
          </div>
        </div>

        <div>
          <Input
            type="text"
            id="address"
            name="address"
            label="Dirección"
            value={address}
            onChange={(ev) => setAddress(ev.target.value)}
          />
        </div>

        <div className="border-t border-slate-200 pt-5">
          <label htmlFor="email" className="block text-sm font-medium text-slate-700 mb-1">
            Correo electrónico <span className="text-slate-400 font-normal">(opcional)</span>
          </label>
          <input
            type="email"
            id="email"
            name="email"
            autoComplete="email"
            value={email}
            onChange={(ev) => setEmail(ev.target.value)}
            className="w-full max-w-xl px-3 py-2.5 rounded-lg border border-slate-300 text-sm focus:ring-2 focus:ring-primary-500 focus:border-primary-500 outline-none"
          />
        </div>

        <div className="pt-2">
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center justify-center px-5 py-2.5 rounded-lg bg-primary-600 text-white text-sm font-medium shadow-sm hover:bg-primary-700 focus:outline-none focus:ring-2 focus:ring-offset-1 focus:ring-primary-500 disabled:opacity-60"
          >
            <i className="fas fa-save mr-2 text-xs"></i>
            {saving ? 'Guardando…' : isEdit ? 'Guardar cambios' : 'Crear usuario'}
          </button>
        </div>
      </form>
    </div>
  );
};

export default UserForm;

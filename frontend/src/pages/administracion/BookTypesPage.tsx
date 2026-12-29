import { useCallback, useEffect, useState, type FormEvent } from 'react';
import Alert from '../../components/ui/Alert';
import Button from '../../components/ui/Button';
import PageHeading from '../../components/ui/PageHeading';
import { booksService, type BookType } from '../../services/books';
import { extractApiErrorMessage } from '../../utils/apiError';
import { notify } from '../../utils/notify';

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

/** Archivos contables → Tipos de libro: catálogo con el código corto que abre el código de barras de cada libro. */
const BookTypesPage = () => {
  const [types, setTypes] = useState<BookType[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [code, setCode] = useState('');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [saving, setSaving] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [editName, setEditName] = useState('');
  const [editDesc, setEditDesc] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setTypes(await booksService.listTypes());
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar el catálogo.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const create = async (e: FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await booksService.createType({ code, name, description });
      void notify.success('Tipo de libro creado');
      setCode('');
      setName('');
      setDescription('');
      await load();
    } catch (err) {
      void notify.error('No se pudo crear', extractApiErrorMessage(err, 'Revise los datos.'));
    } finally {
      setSaving(false);
    }
  };

  const saveEdit = async (t: BookType) => {
    try {
      await booksService.updateType(t.id, { name: editName, description: editDesc, active: t.active });
      void notify.success('Tipo de libro actualizado');
      setEditId(null);
      await load();
    } catch (err) {
      void notify.error('No se pudo guardar', extractApiErrorMessage(err, 'Revise los datos.'));
    }
  };

  const toggleActive = async (t: BookType) => {
    if (t.active) {
      const ok = await notify.confirm({
        message: `¿Desactivar «${t.name}»? No se podrán registrar libros nuevos de este tipo; los que ya existen se mantienen.`,
        confirmLabel: 'Desactivar',
        danger: true,
      });
      if (!ok) return;
    }
    try {
      await booksService.updateType(t.id, { name: t.name, description: t.description, active: !t.active });
      await load();
    } catch (err) {
      void notify.error('No se pudo cambiar el estado', extractApiErrorMessage(err, 'Intente de nuevo.'));
    }
  };

  return (
    <div className="space-y-3">
      <div>
        <p className="text-xs font-semibold uppercase tracking-wider text-primary-700/90">Administración · Archivos contables</p>
        <PageHeading hint="El código de 2 a 4 letras abre el código de barras de cada libro (por ejemplo LA-20610043098-01) y no se puede cambiar después, porque ya estaría impreso en las etiquetas.">
          Tipos de libro
        </PageHeading>
      </div>
      {error ? <Alert variant="error">{error}</Alert> : null}

      <form onSubmit={(e) => void create(e)} className="grid grid-cols-1 gap-3 rounded-2xl border border-slate-200 bg-white p-4 shadow-sm sm:grid-cols-[6rem_1fr_1.4fr_auto] sm:items-end">
        <div>
          <label htmlFor="bt-code" className="mb-1 block text-xs font-medium text-slate-600">Código</label>
          <input id="bt-code" className={`${FIELD} font-mono uppercase`} value={code} maxLength={4} onChange={(e) => setCode(e.target.value.toUpperCase())} placeholder="LA" />
        </div>
        <div>
          <label htmlFor="bt-name" className="mb-1 block text-xs font-medium text-slate-600">Nombre del libro</label>
          <input id="bt-name" className={FIELD} value={name} maxLength={120} onChange={(e) => setName(e.target.value)} placeholder="Libro de actas" />
        </div>
        <div>
          <label htmlFor="bt-desc" className="mb-1 block text-xs font-medium text-slate-600">Descripción (opcional)</label>
          <input id="bt-desc" className={FIELD} value={description} maxLength={255} onChange={(e) => setDescription(e.target.value)} />
        </div>
        <Button type="submit" disabled={saving || !code.trim() || !name.trim()}>
          <i className="fas fa-plus mr-1.5" aria-hidden />
          Agregar
        </Button>
      </form>

      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div className="overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="w-24 px-3 py-2.5">Código</th>
                <th className="px-3 py-2.5">Nombre</th>
                <th className="px-3 py-2.5">Descripción</th>
                <th className="px-3 py-2.5">Estado</th>
                <th className="px-3 py-2.5 text-right">Acciones</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={5} className="px-3 py-8 text-center text-slate-500">
                    <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
                    Cargando…
                  </td>
                </tr>
              ) : types.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-3 py-8 text-center text-slate-500">
                    No hay tipos de libro. Agregue el primero arriba.
                  </td>
                </tr>
              ) : (
                types.map((t) => (
                  <tr key={t.id} className={t.active ? undefined : 'opacity-60'}>
                    <td className="px-3 py-2 font-mono text-sm font-semibold text-slate-800">{t.code}</td>
                    {editId === t.id ? (
                      <>
                        <td className="px-3 py-2">
                          <input className={FIELD} value={editName} maxLength={120} onChange={(e) => setEditName(e.target.value)} aria-label="Nombre" />
                        </td>
                        <td className="px-3 py-2">
                          <input className={FIELD} value={editDesc} maxLength={255} onChange={(e) => setEditDesc(e.target.value)} aria-label="Descripción" />
                        </td>
                      </>
                    ) : (
                      <>
                        <td className="px-3 py-2 font-medium text-slate-800">{t.name}</td>
                        <td className="px-3 py-2 text-slate-600">{t.description || <span className="text-slate-400">—</span>}</td>
                      </>
                    )}
                    <td className="px-3 py-2">
                      <span className={`rounded-full border px-2 py-0.5 text-xs font-medium ${t.active ? 'border-emerald-200 bg-emerald-50 text-emerald-700' : 'border-slate-200 bg-slate-100 text-slate-600'}`}>
                        {t.active ? 'Activo' : 'Inactivo'}
                      </span>
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 text-right">
                      {editId === t.id ? (
                        <>
                          <button type="button" onClick={() => void saveEdit(t)} className="rounded-full border border-primary-600 bg-primary-600 px-2.5 py-1 text-xs font-medium text-white hover:bg-primary-700">
                            Guardar
                          </button>
                          <button type="button" onClick={() => setEditId(null)} className="ml-1 rounded-full border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50">
                            Cancelar
                          </button>
                        </>
                      ) : (
                        <>
                          <button
                            type="button"
                            onClick={() => {
                              setEditId(t.id);
                              setEditName(t.name);
                              setEditDesc(t.description);
                            }}
                            className="rounded-full border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50"
                          >
                            Editar
                          </button>
                          <button type="button" onClick={() => void toggleActive(t)} className="ml-1 rounded-full border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50">
                            {t.active ? 'Desactivar' : 'Activar'}
                          </button>
                        </>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};

export default BookTypesPage;

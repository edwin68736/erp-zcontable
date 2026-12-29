import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  fiscalDocumentSeriesService,
  type FiscalSeriesInput,
  type FiscalSeriesItem,
} from '../services/fiscalDocumentSeries';
import { auth } from '../services/auth';
import { permAreaOf, seriesPerms } from '../rbac/areaPermissions';
import PageHeading from '../components/ui/PageHeading';
import Button from '../components/ui/Button';
import { notify } from '../utils/notify';
import { clearTukifacSeriesSessionCache } from '../constants/tukifacSeriesSessionKeys';

const SUNAT_LABELS: Record<string, string> = {
  '00': 'Nota de venta (no SUNAT)',
  '01': 'Factura',
  '03': 'Boleta',
  '07': 'Nota de crédito',
};

const emptyForm = (): FiscalSeriesInput => ({
  name: '',
  sunat_code: '03',
  series: '',
  current_number: 0,
  active: true,
  description: '',
  area: 'contabilidad',
  is_default: false,
  sends_to_sunat: false,
});

const AREA_LABELS: Record<string, string> = {
  contabilidad: 'Contabilidad',
  administracion: 'Administración',
};

const FiscalDocumentSeries = () => {
  // Cada área tiene sus propios permisos de series: se ve y se gestiona solo lo de las áreas permitidas.
  const canManageArea = (a?: string) => auth.hasPermission(seriesPerms(permAreaOf(a)).manage);
  const manageableAreas = (['contabilidad', 'administracion'] as const).filter((a) => canManageArea(a));
  const canView = auth.hasAnyPermission(seriesPerms('contabilidad').view, seriesPerms('administracion').view);
  const canManage = manageableAreas.length > 0;
  const [list, setList] = useState<FiscalSeriesItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [q, setQ] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<FiscalSeriesItem | null>(null);
  const [form, setForm] = useState<FiscalSeriesInput>(emptyForm());
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    try {
      setLoading(true);
      setList(await fiscalDocumentSeriesService.list());
    } catch (e) {
      console.error(e);
      setError('No se pudieron cargar las series');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!canView) return;
    void load();
  }, [canView, load]);

  const filtered = useMemo(() => {
    const t = q.trim().toLowerCase();
    if (!t) return list;
    return list.filter(
      (r) =>
        r.name.toLowerCase().includes(t) ||
        r.series.toLowerCase().includes(t) ||
        r.sunat_code.includes(t),
    );
  }, [list, q]);

  const openCreate = () => {
    setEditing(null);
    setForm({ ...emptyForm(), area: manageableAreas[0] ?? 'contabilidad' });
    setModalOpen(true);
    setError('');
  };

  const openEdit = (row: FiscalSeriesItem) => {
    setEditing(row);
    setForm({
      name: row.name,
      sunat_code: row.sunat_code,
      series: row.series,
      current_number: row.current_number,
      active: row.active,
      description: row.description ?? '',
      area: row.area ?? 'contabilidad',
      is_default: row.is_default ?? false,
      sends_to_sunat: row.sends_to_sunat ?? false,
    });
    setModalOpen(true);
    setError('');
  };

  const duplicateInForm = useMemo(() => {
    const serie = form.series.trim().toUpperCase();
    const sunat = form.sunat_code.trim();
    if (!serie || !sunat) return false;
    return list.some(
      (r) =>
        r.sunat_code === sunat &&
        r.series.toUpperCase() === serie &&
        (!editing || r.id !== editing.id),
    );
  }, [list, form.series, form.sunat_code, editing]);

  const submit = async () => {
    if (!canManageArea(form.area) || (editing && !canManageArea(editing.area))) return;
    if (duplicateInForm) {
      setError(`Ya existe la serie ${form.series.trim().toUpperCase()} para este tipo de comprobante.`);
      return;
    }
    try {
      setSaving(true);
      setError('');
      if (editing) {
        await fiscalDocumentSeriesService.update(editing.id, form);
      } else {
        await fiscalDocumentSeriesService.create(form);
      }
      setModalOpen(false);
      clearTukifacSeriesSessionCache();
      await load();
      notify.success('Serie guardada');
    } catch (e: unknown) {
      const err = e as { response?: { data?: { error?: string } } };
      const msg =
        err.response?.data?.error ??
        (e instanceof Error ? e.message : 'Error al guardar');
      notify.fromMessage('error', msg);
    } finally {
      setSaving(false);
    }
  };

  const toggleActive = async (row: FiscalSeriesItem) => {
    if (!canManageArea(row.area)) return;
    try {
      await fiscalDocumentSeriesService.update(row.id, { active: !row.active });
      clearTukifacSeriesSessionCache();
      void notify.success(row.active ? 'Serie desactivada' : 'Serie activada');
      await load();
    } catch (e) {
      console.error(e);
    }
  };

  if (!canView) {
    return <p className="text-sm text-slate-600">No tienes permiso para ver series y correlativos.</p>;
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div>
          <PageHeading hint="Control local de numeración. El siguiente comprobante usará el correlativo indicado como próximo.">Series y correlativos</PageHeading>
        </div>
        {canManage ? (
          <Button onClick={openCreate} className="inline-flex items-center gap-2">
            <i className="fas fa-plus text-xs" aria-hidden />
            Nueva serie
          </Button>
        ) : null}
      </div>

      <div className="flex gap-2">
        <input
          type="search"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Buscar por nombre o serie…"
          className="flex-1 max-w-md px-3 py-2 rounded-lg border border-slate-300 text-sm"
        />
      </div>

      {loading ? (
        <p className="text-sm text-slate-500">Cargando…</p>
      ) : (
        <div className="rounded-xl border border-slate-200 bg-white shadow-sm overflow-x-auto">
          <table className="min-w-full text-sm">
            <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
              <tr>
                <th className="text-left px-4 py-3">Tipo</th>
                <th className="text-left px-4 py-3">SUNAT</th>
                <th className="text-left px-4 py-3">Área</th>
                <th className="text-left px-4 py-3">Serie</th>
                <th className="text-center px-4 py-3">Envío</th>
                <th className="text-right px-4 py-3 whitespace-nowrap">Último nº</th>
                <th className="text-right px-4 py-3">Próximo</th>
                <th className="text-center px-4 py-3">Estado</th>
                <th className="text-right px-4 py-3">Acciones</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {filtered.map((r) => (
                <tr key={r.id} className={!r.active ? 'opacity-60' : undefined}>
                  <td className="px-4 py-3 font-medium">{r.name}</td>
                  <td className="px-4 py-3 font-mono text-xs">{SUNAT_LABELS[r.sunat_code] ?? r.sunat_code}</td>
                  <td className="px-4 py-3 text-xs">{AREA_LABELS[r.area ?? 'contabilidad']}</td>
                  <td className="px-4 py-3 font-mono">
                    {r.series}
                    {r.is_default ? (
                      <span className="ml-2 whitespace-nowrap rounded-full border border-primary-200 bg-primary-50 px-2 py-0.5 text-[10px] font-sans text-primary-800">
                        Por defecto
                      </span>
                    ) : null}
                  </td>
                  <td className="px-4 py-3 text-center text-xs">
                    {r.sunat_code === '00' ? (
                      <span className="text-slate-400">Interna</span>
                    ) : r.sends_to_sunat ? (
                      <span className="font-medium text-emerald-700">A SUNAT</span>
                    ) : (
                      <span className="text-slate-500">Interna</span>
                    )}
                  </td>
                  <td className="px-4 py-3 text-right tabular-nums">{r.current_number}</td>
                  <td className="px-4 py-3 text-right font-mono text-xs text-primary-700">{r.next_number}</td>
                  <td className="px-4 py-3 text-center">
                    <span
                      className={`inline-block px-2 py-0.5 rounded-full text-xs border ${
                        r.active ? 'bg-primary-50 text-primary-800 border-primary-200' : 'bg-slate-100 text-slate-600'
                      }`}
                    >
                      {r.active ? 'Activo' : 'Inactivo'}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-right space-x-2">
                    {canManageArea(r.area) ? (
                      <>
                        <button type="button" className="text-primary-700 text-xs font-medium" onClick={() => openEdit(r)}>
                          Editar
                        </button>
                        <button
                          type="button"
                          className="text-slate-600 text-xs font-medium"
                          onClick={() => void toggleActive(r)}
                        >
                          {r.active ? 'Desactivar' : 'Activar'}
                        </button>
                      </>
                    ) : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {filtered.length === 0 ? (
            <p className="px-4 py-6 text-sm text-slate-500 text-center">Sin resultados.</p>
          ) : null}
        </div>
      )}

      {modalOpen ? (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="bg-white rounded-2xl shadow-xl max-w-lg w-full p-5 space-y-4">
            <h3 className="text-lg font-semibold text-slate-800">
              {editing ? 'Editar serie' : 'Nueva serie'}
            </h3>
            {error ? <p className="text-sm text-red-600">{error}</p> : null}
            <div className="grid gap-3">
              <label className="block text-sm">
                <span className="text-slate-700">Nombre</span>
                <input
                  className="mt-1 w-full border rounded-lg px-3 py-2"
                  value={form.name}
                  onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                />
              </label>
              <label className="block text-sm">
                <span className="text-slate-700">Código SUNAT</span>
                <select
                  className="mt-1 w-full border rounded-lg px-3 py-2"
                  value={form.sunat_code}
                  onChange={(e) => setForm((f) => ({ ...f, sunat_code: e.target.value }))}
                >
                  <option value="00">00 — Nota de venta</option>
                  <option value="03">03 — Boleta</option>
                  <option value="01">01 — Factura</option>
                  <option value="07">07 — Nota de crédito (BC01 boletas · FC01 facturas)</option>
                </select>
              </label>
              <label className="block text-sm">
                <span className="text-slate-700">Área</span>
                <select
                  className="mt-1 w-full border rounded-lg px-3 py-2"
                  value={form.area ?? 'contabilidad'}
                  onChange={(e) => setForm((f) => ({ ...f, area: e.target.value as 'contabilidad' | 'administracion' }))}
                >
                  {manageableAreas.map((a) => (
                    <option key={a} value={a}>
                      {AREA_LABELS[a]}
                    </option>
                  ))}
                </select>
              </label>
              <label className="block text-sm">
                <span className="text-slate-700">Serie (ej. B001)</span>
                <input
                  className="mt-1 w-full border rounded-lg px-3 py-2 font-mono uppercase"
                  value={form.series}
                  onChange={(e) => setForm((f) => ({ ...f, series: e.target.value.toUpperCase() }))}
                />
                {duplicateInForm ? (
                  <p className="text-xs text-red-600 mt-1">
                    Esta serie ya está registrada para el mismo tipo de comprobante.
                  </p>
                ) : (
                  <p className="text-xs text-slate-500 mt-1">
                    La combinación tipo SUNAT + serie debe ser única (p. ej. dos boletas no pueden usar B001).
                  </p>
                )}
              </label>
              <label className="block text-sm">
                <span className="text-slate-700">Número actual (último emitido)</span>
                {/* Subirlo es libre; bajarlo solo hasta el último realmente emitido (lo valida el servidor). */}
                <input
                  type="number"
                  min={0}
                  className="mt-1 w-full border rounded-lg px-3 py-2"
                  value={form.current_number ?? 0}
                  onChange={(e) => setForm((f) => ({ ...f, current_number: Number(e.target.value) }))}
                />
              </label>
              {form.sunat_code !== '00' ? (
                <label className="flex items-start gap-2 text-sm">
                  <input
                    type="checkbox"
                    className="mt-1"
                    checked={form.sends_to_sunat ?? false}
                    onChange={(e) => setForm((f) => ({ ...f, sends_to_sunat: e.target.checked }))}
                  />
                  <span>
                    Enviar a SUNAT (comprobante electrónico)
                    <span className="block text-xs text-slate-500">
                      Debe ser una serie autorizada en SUNAT: F… para facturas y B… para boletas, 4 caracteres. Una serie
                      que ya emitió comprobantes internos no se puede pasar a SUNAT: cree una nueva.
                    </span>
                  </span>
                </label>
              ) : (
                <p className="text-xs text-slate-500">Las notas de venta son internas: nunca se envían a SUNAT.</p>
              )}
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={form.is_default ?? false}
                  onChange={(e) => setForm((f) => ({ ...f, is_default: e.target.checked }))}
                />
                Serie por defecto de su área y tipo
              </label>
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={form.active ?? true}
                  onChange={(e) => setForm((f) => ({ ...f, active: e.target.checked }))}
                />
                Activo
              </label>
              <label className="block text-sm">
                <span className="text-slate-700">Descripción (opcional)</span>
                <textarea
                  className="mt-1 w-full border rounded-lg px-3 py-2"
                  rows={2}
                  value={form.description ?? ''}
                  onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
                />
              </label>
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" className="px-4 py-2 text-sm rounded-lg border" onClick={() => setModalOpen(false)}>
                Cancelar
              </button>
              <button
                type="button"
                disabled={saving || duplicateInForm}
                className="px-4 py-2 text-sm rounded-lg bg-primary-600 text-white disabled:opacity-50"
                onClick={() => void submit()}
              >
                {saving ? 'Guardando…' : 'Guardar'}
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
};

export default FiscalDocumentSeries;

import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import SearchableSelect from '../SearchableSelect';
import { booksService, type Book, type BookCompany, type BookType } from '../../services/books';
import { extractApiErrorMessage } from '../../utils/apiError';

interface BookFormDialogProps {
  /** Libro a editar; sin él, se registra uno nuevo. */
  book?: Book | null;
  types: BookType[];
  companies: BookCompany[];
  initialCompanyId?: number;
  onClose: () => void;
  onSaved: (book: Book, created: boolean) => void;
}

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

/** Registrar un libro de una empresa (el sistema le asigna el código de barras) o editar sus datos. */
const BookFormDialog = ({ book, types, companies, initialCompanyId, onClose, onSaved }: BookFormDialogProps) => {
  const editing = Boolean(book);
  const [companyId, setCompanyId] = useState(String(book?.company_id ?? initialCompanyId ?? ''));
  const [typeId, setTypeId] = useState(String(book?.book_type_id ?? ''));
  const [volume, setVolume] = useState(book?.volume ?? '');
  const [period, setPeriod] = useState(book?.period ?? '');
  const [total, setTotal] = useState(String(book?.total_folios || ''));
  const [last, setLast] = useState(String(book?.last_folio || ''));
  const [legalized, setLegalized] = useState(book?.legalized_at ?? '');
  const [notary, setNotary] = useState(book?.notary ?? '');
  const [location, setLocation] = useState(book?.location ?? '');
  const [notes, setNotes] = useState(book?.notes ?? '');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !saving) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose, saving]);

  const companyOptions = useMemo(
    () => companies.map((c) => ({ value: String(c.id), label: `${c.business_name} · ${c.ruc}`, searchText: `${c.business_name} ${c.ruc} ${c.code}` })),
    [companies],
  );
  const activeTypes = useMemo(() => types.filter((t) => t.active || t.id === book?.book_type_id), [types, book]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    if (!editing && (!companyId || !typeId)) {
      setError('Seleccione la empresa y el tipo de libro.');
      return;
    }
    const body = {
      company_id: Number(companyId),
      book_type_id: Number(typeId),
      volume,
      period,
      total_folios: Number(total) || 0,
      last_folio: Number(last) || 0,
      legalized_at: legalized,
      notary,
      location,
      notes,
    };
    setSaving(true);
    try {
      const saved = book ? await booksService.updateBook(book.id, body) : await booksService.createBook(body);
      onSaved(saved, !editing);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo guardar el libro.'));
    } finally {
      setSaving(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !saving && onClose()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label={editing ? 'Editar libro' : 'Nuevo libro'} className="relative flex max-h-[95dvh] w-full max-w-2xl flex-col rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">{editing ? 'Editar libro' : 'Nuevo libro'}</h2>
          <p className="mt-1 text-sm text-slate-600">{editing ? book!.barcode : 'El código de barras se asigna solo al guardar: TIPO-RUC-N°.'}</p>
        </div>
        <form onSubmit={(e) => void submit(e)} className="flex min-h-0 flex-1 flex-col">
          <div className="grid flex-1 grid-cols-1 gap-3 overflow-y-auto px-5 py-4 sm:grid-cols-2">
            {error ? (
              <div className="sm:col-span-2">
                <Alert variant="error">{error}</Alert>
              </div>
            ) : null}
            <div className="sm:col-span-2">
              <label htmlFor="bk-company" className="mb-1 block text-sm font-medium text-slate-700">Empresa</label>
              {editing ? (
                <p className="rounded-lg bg-slate-50 px-3 py-2 text-sm text-slate-700">{book!.company_name} · {book!.company_ruc}</p>
              ) : (
                <SearchableSelect id="bk-company" value={companyId} onChange={setCompanyId} options={companyOptions} placeholder="Seleccione la empresa…" searchPlaceholder="Buscar por nombre o RUC…" />
              )}
            </div>
            <div>
              <label htmlFor="bk-type" className="mb-1 block text-sm font-medium text-slate-700">Tipo de libro</label>
              {editing ? (
                <p className="rounded-lg bg-slate-50 px-3 py-2 text-sm text-slate-700">{book!.type_name}</p>
              ) : (
                <select id="bk-type" value={typeId} onChange={(e) => setTypeId(e.target.value)} className={FIELD}>
                  <option value="">Seleccione…</option>
                  {activeTypes.map((t) => (
                    <option key={t.id} value={t.id}>{t.name} ({t.code})</option>
                  ))}
                </select>
              )}
            </div>
            <div>
              <label htmlFor="bk-volume" className="mb-1 block text-sm font-medium text-slate-700">Tomo o número</label>
              <input id="bk-volume" className={FIELD} value={volume} maxLength={60} onChange={(e) => setVolume(e.target.value)} placeholder="Ej. Tomo I" />
            </div>
            <div>
              <label htmlFor="bk-period" className="mb-1 block text-sm font-medium text-slate-700">Periodo o ejercicio</label>
              <input id="bk-period" className={FIELD} value={period} maxLength={30} onChange={(e) => setPeriod(e.target.value)} placeholder="Ej. 2025" />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label htmlFor="bk-total" className="mb-1 block text-sm font-medium text-slate-700">Total de folios</label>
                <input id="bk-total" type="number" min={0} className={FIELD} value={total} onChange={(e) => setTotal(e.target.value)} />
              </div>
              <div>
                <label htmlFor="bk-last" className="mb-1 block text-sm font-medium text-slate-700">Último folio usado</label>
                <input id="bk-last" type="number" min={0} className={FIELD} value={last} onChange={(e) => setLast(e.target.value)} />
              </div>
            </div>
            <div>
              <label htmlFor="bk-legal" className="mb-1 block text-sm font-medium text-slate-700">Fecha de legalización</label>
              <input id="bk-legal" type="date" className={FIELD} value={legalized} onChange={(e) => setLegalized(e.target.value)} />
            </div>
            <div>
              <label htmlFor="bk-notary" className="mb-1 block text-sm font-medium text-slate-700">Notaría</label>
              <input id="bk-notary" className={FIELD} value={notary} maxLength={150} onChange={(e) => setNotary(e.target.value)} />
            </div>
            <div className="sm:col-span-2">
              <label htmlFor="bk-loc" className="mb-1 block text-sm font-medium text-slate-700">Ubicación en el estudio</label>
              <input id="bk-loc" className={FIELD} value={location} maxLength={100} onChange={(e) => setLocation(e.target.value)} placeholder="Ej. Estante 3, caja 12" />
            </div>
            <div className="sm:col-span-2">
              <label htmlFor="bk-notes" className="mb-1 block text-sm font-medium text-slate-700">Observaciones</label>
              <textarea id="bk-notes" rows={2} className={FIELD} value={notes} onChange={(e) => setNotes(e.target.value)} />
            </div>
          </div>
          <div className="flex justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
            <Button variant="secondary" onClick={onClose} disabled={saving}>Cancelar</Button>
            <Button type="submit" disabled={saving}>{saving ? 'Guardando…' : editing ? 'Guardar cambios' : 'Registrar libro'}</Button>
          </div>
        </form>
      </div>
    </div>,
    document.body,
  );
};

export default BookFormDialog;

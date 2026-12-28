import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import SearchableSelect from '../SearchableSelect';
import SignaturePad from './SignaturePad';
import { booksService, RELATION_LABEL, type Book, type BookCompany, type Loan, type PersonRelation } from '../../services/books';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay, openLoanCargo } from '../../utils/bookFormat';
import { todayInLima } from '../../utils/birthdays';

interface BookLoanDialogProps {
  companies: BookCompany[];
  initialCompanyId?: number;
  initialBookIds?: number[];
  onClose: () => void;
  /** La entrega ya se guardó (la lista debe refrescarse). */
  onCreated: (loan: Loan) => void;
}

const FIELD = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30';

function addDays(ymd: string, days: number): string {
  const d = new Date(`${ymd}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** Entrega de libros a un cliente: quién los retira, para cuándo vuelven y su firma en pantalla. */
const BookLoanDialog = ({ companies, initialCompanyId, initialBookIds, onClose, onCreated }: BookLoanDialogProps) => {
  const today = useMemo(() => todayInLima(), []);
  const [companyId, setCompanyId] = useState(String(initialCompanyId ?? ''));
  const [available, setAvailable] = useState<Book[]>([]);
  const [loadingBooks, setLoadingBooks] = useState(false);
  const [selected, setSelected] = useState<Set<number>>(new Set(initialBookIds ?? []));
  const [name, setName] = useState('');
  const [docNumber, setDocNumber] = useState('');
  const [relation, setRelation] = useState<PersonRelation>('gerente');
  const [phone, setPhone] = useState('');
  const [purpose, setPurpose] = useState('');
  const [due, setDue] = useState(addDays(today, 7));
  const [notes, setNotes] = useState('');
  const [signature, setSignature] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [done, setDone] = useState<Loan | null>(null);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !saving) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose, saving]);

  // Al elegir la empresa se cargan sus libros que están en el estudio (los únicos que se pueden entregar).
  useEffect(() => {
    if (!companyId) {
      setAvailable([]);
      return;
    }
    let cancelled = false;
    setLoadingBooks(true);
    booksService
      .inCustody(Number(companyId))
      .then((rows) => {
        if (cancelled) return;
        setAvailable(rows);
        setSelected((prev) => new Set([...prev].filter((id) => rows.some((r) => r.id === id))));
      })
      .catch((err) => !cancelled && setError(extractApiErrorMessage(err, 'No se pudieron cargar los libros de la empresa.')))
      .finally(() => !cancelled && setLoadingBooks(false));
    return () => {
      cancelled = true;
    };
  }, [companyId]);

  const companyOptions = useMemo(
    () => companies.map((c) => ({ value: String(c.id), label: `${c.business_name} · ${c.ruc}`, searchText: `${c.business_name} ${c.ruc} ${c.code}` })),
    [companies],
  );

  const toggle = (id: number) =>
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    if (!companyId) return setError('Seleccione la empresa.');
    if (selected.size === 0) return setError('Seleccione al menos un libro.');
    if (!name.trim()) return setError('Escriba el nombre de quien retira los libros.');
    if (!due) return setError('Indique la fecha de devolución.');
    if (due < today) return setError('La fecha de devolución no puede ser anterior a hoy.');
    if (!signature) return setError('Falta la firma de quien retira los libros.');
    setSaving(true);
    try {
      const loan = await booksService.createLoan({
        company_id: Number(companyId),
        book_ids: [...selected],
        person_name: name,
        person_document: docNumber,
        person_relation: relation,
        person_phone: phone,
        purpose,
        due_date: due,
        notes,
        signature,
      });
      setDone(loan);
      onCreated(loan);
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo registrar la entrega.'));
    } finally {
      setSaving(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !saving && onClose()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Entregar libros" className="relative flex max-h-[95dvh] w-full max-w-3xl flex-col rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">{done ? 'Entrega registrada' : 'Entregar libros a un cliente'}</h2>
          <p className="mt-1 text-sm text-slate-600">{done ? `N° ${done.code} · ${done.company_name}` : 'Registre quién los retira, cuándo deben volver y la firma.'}</p>
        </div>

        {done ? (
          <>
            <div className="space-y-3 px-5 py-6 text-center">
              <span className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-emerald-100 text-xl text-emerald-700">
                <i className="fas fa-check" aria-hidden />
              </span>
              <p className="text-sm text-slate-700">
                Se entregaron {done.items_total} {done.items_total === 1 ? 'libro' : 'libros'} a <strong>{done.person_name}</strong>. Debe devolverlos el{' '}
                <strong>{fmtDay(done.due_date)}</strong>.
              </p>
              <p className="text-xs text-slate-500">Imprima el cargo y entréguele una copia.</p>
            </div>
            <div className="flex justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
              <Button variant="secondary" onClick={onClose}>
                Cerrar
              </Button>
              <Button variant="secondary" onClick={() => void openLoanCargo(done.id, 'download')}>
                <i className="fas fa-download mr-1.5" aria-hidden />
                PDF
              </Button>
              <Button onClick={() => void openLoanCargo(done.id, 'print')}>
                <i className="fas fa-print mr-1.5" aria-hidden />
                Imprimir cargo
              </Button>
            </div>
          </>
        ) : (
          <form onSubmit={(e) => void submit(e)} className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
              {error ? <Alert variant="error">{error}</Alert> : null}

              <div>
                <label htmlFor="ln-company" className="mb-1 block text-sm font-medium text-slate-700">
                  Empresa
                </label>
                <SearchableSelect id="ln-company" value={companyId} onChange={setCompanyId} options={companyOptions} placeholder="Seleccione la empresa…" searchPlaceholder="Buscar por nombre o RUC…" />
              </div>

              <div>
                <p className="mb-1 text-sm font-medium text-slate-700">Libros que se lleva</p>
                {!companyId ? (
                  <p className="text-sm text-slate-400">Primero seleccione la empresa.</p>
                ) : loadingBooks ? (
                  <p className="text-sm text-slate-500">Cargando…</p>
                ) : available.length === 0 ? (
                  <p className="rounded-lg bg-slate-50 p-3 text-sm text-slate-500">Esta empresa no tiene libros en el estudio para entregar.</p>
                ) : (
                  <ul className="divide-y divide-slate-100 rounded-xl border border-slate-200">
                    {available.map((b) => (
                      <li key={b.id}>
                        <label className="flex cursor-pointer items-center gap-3 px-3 py-2 hover:bg-slate-50">
                          <input type="checkbox" className="h-4 w-4 rounded border-slate-300 text-primary-600" checked={selected.has(b.id)} onChange={() => toggle(b.id)} />
                          <span className="min-w-0 flex-1 text-sm">
                            <span className="font-medium text-slate-800">{b.type_name}</span>
                            <span className="text-slate-600">
                              {[b.volume, b.period && `Periodo ${b.period}`]
                                .filter(Boolean)
                                .map((t) => ` · ${t}`)
                                .join('')}
                            </span>
                            <span className="block font-mono text-xs text-slate-500">
                              {b.barcode} · folio {b.last_folio}
                              {b.total_folios ? ` de ${b.total_folios}` : ''}
                            </span>
                          </span>
                        </label>
                      </li>
                    ))}
                  </ul>
                )}
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div className="sm:col-span-2">
                  <label htmlFor="ln-name" className="mb-1 block text-sm font-medium text-slate-700">
                    Quién retira (nombre completo)
                  </label>
                  <input id="ln-name" className={FIELD} value={name} maxLength={150} onChange={(e) => setName(e.target.value)} />
                </div>
                <div>
                  <label htmlFor="ln-doc" className="mb-1 block text-sm font-medium text-slate-700">
                    DNI o documento
                  </label>
                  <input id="ln-doc" className={FIELD} value={docNumber} maxLength={20} onChange={(e) => setDocNumber(e.target.value)} />
                </div>
                <div>
                  <label htmlFor="ln-rel" className="mb-1 block text-sm font-medium text-slate-700">
                    Relación con la empresa
                  </label>
                  <select id="ln-rel" className={FIELD} value={relation} onChange={(e) => setRelation(e.target.value as PersonRelation)}>
                    {(Object.keys(RELATION_LABEL) as PersonRelation[]).map((r) => (
                      <option key={r} value={r}>
                        {RELATION_LABEL[r]}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label htmlFor="ln-phone" className="mb-1 block text-sm font-medium text-slate-700">
                    Teléfono
                  </label>
                  <input id="ln-phone" className={FIELD} value={phone} maxLength={30} onChange={(e) => setPhone(e.target.value)} />
                </div>
                <div>
                  <label htmlFor="ln-due" className="mb-1 block text-sm font-medium text-slate-700">
                    Fecha de devolución <span className="text-red-600">*</span>
                  </label>
                  <input id="ln-due" type="date" className={FIELD} value={due} min={today} onChange={(e) => setDue(e.target.value)} />
                </div>
                <div className="sm:col-span-2">
                  <label htmlFor="ln-purpose" className="mb-1 block text-sm font-medium text-slate-700">
                    Motivo
                  </label>
                  <input id="ln-purpose" className={FIELD} value={purpose} maxLength={255} onChange={(e) => setPurpose(e.target.value)} placeholder="Ej. Fiscalización SUNAT, legalización, llenado de actas…" />
                </div>
                <div className="sm:col-span-2">
                  <label htmlFor="ln-notes" className="mb-1 block text-sm font-medium text-slate-700">
                    Observaciones
                  </label>
                  <textarea id="ln-notes" rows={2} className={FIELD} value={notes} onChange={(e) => setNotes(e.target.value)} />
                </div>
              </div>

              <div>
                <p className="mb-1 text-sm font-medium text-slate-700">
                  Firma de quien retira <span className="text-red-600">*</span>
                </p>
                <SignaturePad onChange={setSignature} />
              </div>
            </div>
            <div className="flex justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
              <Button variant="secondary" onClick={onClose} disabled={saving}>
                Cancelar
              </Button>
              <Button type="submit" disabled={saving}>
                {saving ? 'Registrando…' : `Registrar entrega${selected.size ? ` (${selected.size})` : ''}`}
              </Button>
            </div>
          </form>
        )}
      </div>
    </div>,
    document.body,
  );
};

export default BookLoanDialog;

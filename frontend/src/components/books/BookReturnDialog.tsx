import { useEffect, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import { booksService, type BookCondition, type Loan } from '../../services/books';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { notify } from '../../utils/notify';

interface BookReturnDialogProps {
  loanId: number;
  onClose: () => void;
  onDone: () => void;
}

interface Line {
  checked: boolean;
  folio: string;
  condition: BookCondition;
  notes: string;
}

const FIELD = 'rounded-lg border border-slate-300 px-2 py-1.5 text-sm focus:border-primary-400 focus:outline-none';

/** Recibe la devolución de uno, varios o todos los libros de una entrega, con el folio con el que vuelven. */
const BookReturnDialog = ({ loanId, onClose, onDone }: BookReturnDialogProps) => {
  const [loan, setLoan] = useState<Loan | null>(null);
  const [lines, setLines] = useState<Record<number, Line>>({});
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    booksService
      .getLoan(loanId)
      .then((l) => {
        setLoan(l);
        const init: Record<number, Line> = {};
        for (const it of l.items ?? []) {
          if (!it.returned_at) init[it.id] = { checked: true, folio: String(it.folio_out), condition: 'bueno', notes: '' };
        }
        setLines(init);
      })
      .catch((err) => setError(extractApiErrorMessage(err, 'No se pudo cargar la entrega.')));
  }, [loanId]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !saving) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose, saving]);

  const pending = (loan?.items ?? []).filter((i) => !i.returned_at);
  const set = (id: number, patch: Partial<Line>) => setLines((prev) => ({ ...prev, [id]: { ...prev[id], ...patch } }));

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    const chosen = pending.filter((i) => lines[i.id]?.checked);
    if (chosen.length === 0) return setError('Marque los libros que devuelven.');
    for (const it of chosen) {
      const l = lines[it.id];
      if (l.condition !== 'bueno' && !l.notes.trim()) return setError(`Explique en qué estado volvió ${it.barcode}.`);
    }
    setSaving(true);
    try {
      const res = await booksService.returnItems(
        loanId,
        chosen.map((it) => ({ item_id: it.id, folio_in: Number(lines[it.id].folio) || 0, condition: lines[it.id].condition, notes: lines[it.id].notes })),
      );
      if (res.suggest_archive.length > 0) {
        void notify.warning('Libros con todos los folios usados', `${res.suggest_archive.join(', ')}. Puede archivarlos desde su ficha.`);
      } else {
        void notify.success('Devolución registrada');
      }
      onDone();
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo registrar la devolución.'));
    } finally {
      setSaving(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={() => !saving && onClose()} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Recibir devolución" className="relative flex max-h-[95dvh] w-full max-w-3xl flex-col rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-lg font-semibold text-slate-900">Recibir devolución</h2>
          {loan ? (
            <p className="mt-1 text-sm text-slate-600">
              {loan.code} · {loan.company_name} · retiró {loan.person_name} · debía volver el {fmtDay(loan.due_date)}
            </p>
          ) : null}
        </div>
        <form onSubmit={(e) => void submit(e)} className="flex min-h-0 flex-1 flex-col">
          <div className="min-h-0 flex-1 space-y-3 overflow-y-auto px-5 py-4">
            {error ? <Alert variant="error">{error}</Alert> : null}
            {!loan && !error ? <p className="text-sm text-slate-500">Cargando…</p> : null}
            {loan && pending.length === 0 ? <Alert variant="info">Todos los libros de esta entrega ya fueron devueltos.</Alert> : null}
            {pending.map((it) => {
              const l = lines[it.id];
              if (!l) return null;
              return (
                <div key={it.id} className={`rounded-xl border p-3 ${l.checked ? 'border-primary-300 bg-primary-50/30' : 'border-slate-200'}`}>
                  <label className="flex cursor-pointer items-start gap-3">
                    <input type="checkbox" className="mt-1 h-4 w-4 rounded border-slate-300 text-primary-600" checked={l.checked} onChange={(e) => set(it.id, { checked: e.target.checked })} />
                    <span className="min-w-0 flex-1 text-sm">
                      <span className="font-medium text-slate-800">
                        {it.type_name}
                        {it.volume ? ` · ${it.volume}` : ''}
                        {it.period ? ` · ${it.period}` : ''}
                      </span>
                      <span className="block font-mono text-xs text-slate-500">
                        {it.barcode} · salió con el folio {it.folio_out}
                        {it.total_folios ? ` · ${it.total_folios} folios` : ''}
                      </span>
                    </span>
                  </label>
                  {l.checked ? (
                    <div className="mt-2 grid grid-cols-1 gap-2 pl-7 sm:grid-cols-3">
                      <label className="text-xs font-medium text-slate-600">
                        Folio con el que vuelve
                        <input type="number" min={it.folio_out} max={it.total_folios || undefined} value={l.folio} onChange={(e) => set(it.id, { folio: e.target.value })} className={`${FIELD} mt-1 w-full`} />
                      </label>
                      <label className="text-xs font-medium text-slate-600">
                        Estado del libro
                        <select value={l.condition} onChange={(e) => set(it.id, { condition: e.target.value as BookCondition })} className={`${FIELD} mt-1 w-full`}>
                          <option value="bueno">Bueno</option>
                          <option value="observado">Con observaciones</option>
                          <option value="danado">Dañado</option>
                        </select>
                      </label>
                      <label className="text-xs font-medium text-slate-600">
                        {l.condition === 'bueno' ? 'Observación (opcional)' : 'Explique el estado'}
                        <input value={l.notes} maxLength={255} onChange={(e) => set(it.id, { notes: e.target.value })} className={`${FIELD} mt-1 w-full`} />
                      </label>
                    </div>
                  ) : null}
                </div>
              );
            })}
          </div>
          <div className="flex justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
            <Button variant="secondary" onClick={onClose} disabled={saving}>
              Cancelar
            </Button>
            <Button type="submit" disabled={saving || pending.length === 0}>
              {saving ? 'Registrando…' : 'Registrar devolución'}
            </Button>
          </div>
        </form>
      </div>
    </div>,
    document.body,
  );
};

export default BookReturnDialog;

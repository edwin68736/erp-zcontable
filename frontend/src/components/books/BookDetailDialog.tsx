import { useCallback, useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import Alert from '../ui/Alert';
import Button from '../ui/Button';
import BookStatusBadge from './BookStatusBadge';
import { booksService, CONDITION_LABEL, type Book } from '../../services/books';
import { extractApiErrorMessage } from '../../utils/apiError';
import { fmtDay } from '../../utils/bookFormat';
import { formatDateTime } from '../../utils/format';
import { notify } from '../../utils/notify';

interface BookDetailDialogProps {
  bookId: number;
  canManage: boolean;
  canLoan: boolean;
  onClose: () => void;
  /** El libro cambió (estado, datos): la lista debe refrescarse. */
  onChanged: () => void;
  onEdit: (book: Book) => void;
  onLabel: (book: Book) => void;
  onLoan: (book: Book) => void;
  onReturn: (loanId: number) => void;
}

type StatusAction = 'archive' | 'unarchive' | 'observe' | 'unobserve';

const ACTION_LABEL: Record<StatusAction, { button: string; ask: string; required: boolean }> = {
  archive: { button: 'Archivar', ask: 'Motivo (opcional), p. ej. hojas llenas', required: false },
  unarchive: { button: 'Sacar del archivo', ask: 'Motivo para sacarlo del archivo', required: true },
  observe: { button: 'Marcar como observado', ask: 'Motivo: perdido, dañado, por revisar…', required: true },
  unobserve: { button: 'Quitar observación', ask: 'Comentario (opcional)', required: false },
};

const Row = ({ label, children }: { label: string; children: React.ReactNode }) => (
  <div className="flex gap-3 py-1 text-sm">
    <dt className="w-36 shrink-0 text-slate-500">{label}</dt>
    <dd className="min-w-0 flex-1 text-slate-800">{children || <span className="text-slate-400">—</span>}</dd>
  </div>
);

/** Ficha del libro: datos, estado, historial de entregas y acciones. */
const BookDetailDialog = ({ bookId, canManage, canLoan, onClose, onChanged, onEdit, onLabel, onLoan, onReturn }: BookDetailDialogProps) => {
  const [book, setBook] = useState<Book | null>(null);
  const [error, setError] = useState('');
  const [action, setAction] = useState<StatusAction | null>(null);
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      setBook(await booksService.getBook(bookId));
    } catch (err) {
      setError(extractApiErrorMessage(err, 'No se pudo cargar el libro.'));
    }
  }, [bookId]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const runStatus = async () => {
    if (!book || !action) return;
    if (ACTION_LABEL[action].required && !note.trim()) {
      void notify.warning('Falta el motivo', ACTION_LABEL[action].ask);
      return;
    }
    setBusy(true);
    try {
      setBook(await booksService.setStatus(book.id, action, note));
      void notify.success('Libro actualizado');
      setAction(null);
      setNote('');
      onChanged();
    } catch (err) {
      void notify.error('No se pudo actualizar', extractApiErrorMessage(err, 'Intente de nuevo.'));
    } finally {
      setBusy(false);
    }
  };

  const available: StatusAction[] = !book
    ? []
    : book.status === 'custodia'
      ? ['archive', 'observe']
      : book.status === 'archivado'
        ? ['unarchive']
        : book.status === 'observado'
          ? ['unobserve', 'archive']
          : [];

  const folios = book && book.total_folios > 0 ? Math.min(100, Math.round((book.last_folio / book.total_folios) * 100)) : null;

  return createPortal(
    <div className="fixed inset-0 z-dialog flex items-end justify-center p-0 sm:items-center sm:p-4">
      <button type="button" className="absolute inset-0 bg-slate-900/50 backdrop-blur-sm" onClick={onClose} aria-label="Cerrar" />
      <div role="dialog" aria-modal="true" aria-label="Ficha del libro" className="relative flex max-h-[95dvh] w-full max-w-3xl flex-col rounded-t-2xl border border-slate-200 bg-white shadow-2xl sm:rounded-2xl">
        <div className="flex items-start justify-between gap-3 border-b border-slate-100 px-5 py-4">
          <div className="min-w-0">
            <h2 className="text-lg font-semibold text-slate-900">{book ? `${book.type_name}${book.volume ? ` · ${book.volume}` : ''}` : 'Libro'}</h2>
            {book ? <p className="mt-0.5 truncate text-sm text-slate-600">{book.company_name} · RUC {book.company_ruc}</p> : null}
          </div>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-slate-400 hover:text-slate-600" aria-label="Cerrar">
            <i className="fas fa-xmark" aria-hidden />
          </button>
        </div>

        <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
          {error ? <Alert variant="error">{error}</Alert> : null}
          {!book && !error ? (
            <p className="text-sm text-slate-500">
              <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
              Cargando…
            </p>
          ) : null}
          {book ? (
            <>
              <div className="flex flex-wrap items-center gap-3">
                <BookStatusBadge status={book.status} />
                <span className="font-mono text-sm font-semibold text-slate-800">{book.barcode}</span>
                {book.holder ? (
                  <span className={`text-sm ${book.holder.overdue ? 'font-semibold text-red-700' : 'text-amber-800'}`}>
                    Lo tiene {book.holder.person_name} · debe volver el {fmtDay(book.holder.due_date)}
                    {book.holder.overdue ? ' (vencido)' : ''}
                  </span>
                ) : null}
              </div>
              {book.status_note && (book.status === 'observado' || book.status === 'archivado') ? (
                <Alert variant={book.status === 'observado' ? 'warning' : 'info'}>{book.status_note}</Alert>
              ) : null}

              <dl className="rounded-xl border border-slate-200 px-4 py-2">
                <Row label="Periodo">{book.period}</Row>
                <Row label="Folios">
                  {book.total_folios > 0 ? (
                    <span className="flex items-center gap-2">
                      {book.last_folio} de {book.total_folios}
                      <span className="h-1.5 w-24 overflow-hidden rounded-full bg-slate-200">
                        <span className="block h-full bg-primary-500" style={{ width: `${folios}%` }} />
                      </span>
                    </span>
                  ) : (
                    `Último folio usado: ${book.last_folio}`
                  )}
                </Row>
                <Row label="Legalización">{[fmtDay(book.legalized_at), book.notary].filter(Boolean).join(' · ')}</Row>
                <Row label="Ubicación">{book.location}</Row>
                <Row label="Archivado el">{fmtDay(book.archived_at)}</Row>
                <Row label="Observaciones">{book.notes}</Row>
              </dl>

              <div>
                <h3 className="mb-1.5 text-sm font-semibold text-slate-800">Historial de entregas</h3>
                {book.history && book.history.length > 0 ? (
                  <div className="overflow-x-auto rounded-xl border border-slate-200">
                    <table className="min-w-full text-xs">
                      <thead className="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
                        <tr>
                          <th className="px-3 py-2">Entrega</th>
                          <th className="px-3 py-2">Retiró</th>
                          <th className="px-3 py-2">Salió</th>
                          <th className="px-3 py-2">Volvió</th>
                          <th className="px-3 py-2">Folios</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-100">
                        {book.history.map((h) => (
                          <tr key={h.id}>
                            <td className="px-3 py-2 font-mono">{h.loan_code}</td>
                            <td className="px-3 py-2">{h.person_name}</td>
                            <td className="px-3 py-2">{h.delivered_at ? formatDateTime(h.delivered_at) : ''}</td>
                            <td className="px-3 py-2">
                              {h.returned_at ? (
                                <>
                                  {formatDateTime(h.returned_at)}
                                  {h.condition && h.condition !== 'bueno' ? <span className="ml-1 text-red-600">({CONDITION_LABEL[h.condition] ?? h.condition})</span> : null}
                                </>
                              ) : (
                                <span className="font-medium text-amber-700">Pendiente</span>
                              )}
                            </td>
                            <td className="px-3 py-2">{h.folio_out}{h.folio_in != null ? ` → ${h.folio_in}` : ''}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                ) : (
                  <p className="text-sm text-slate-500">Este libro nunca salió del estudio.</p>
                )}
              </div>

              {canManage && action ? (
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-3">
                  <label htmlFor="bk-note" className="mb-1 block text-sm font-medium text-slate-700">{ACTION_LABEL[action].button}: {ACTION_LABEL[action].ask}</label>
                  <input id="bk-note" autoFocus value={note} maxLength={255} onChange={(e) => setNote(e.target.value)} className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm" />
                  <div className="mt-2 flex justify-end gap-2">
                    <Button variant="secondary" onClick={() => { setAction(null); setNote(''); }} disabled={busy}>Cancelar</Button>
                    <Button onClick={() => void runStatus()} disabled={busy}>{busy ? 'Guardando…' : 'Confirmar'}</Button>
                  </div>
                </div>
              ) : null}
            </>
          ) : null}
        </div>

        {book ? (
          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3">
            <Button variant="secondary" onClick={() => onLabel(book)}>
              <i className="fas fa-barcode mr-1.5" aria-hidden />
              Etiqueta
            </Button>
            {canManage ? (
              <Button variant="secondary" onClick={() => onEdit(book)}>
                <i className="fas fa-pen mr-1.5" aria-hidden />
                Editar
              </Button>
            ) : null}
            {canManage && !action
              ? available.map((a) => (
                  <Button key={a} variant="secondary" onClick={() => setAction(a)}>
                    {ACTION_LABEL[a].button}
                  </Button>
                ))
              : null}
            {canLoan && book.status === 'custodia' ? (
              <Button onClick={() => onLoan(book)}>
                <i className="fas fa-hand-holding mr-1.5" aria-hidden />
                Entregar
              </Button>
            ) : null}
            {canLoan && book.status === 'entregado' && book.holder ? (
              <Button onClick={() => onReturn(book.holder!.loan_id)}>
                <i className="fas fa-rotate-left mr-1.5" aria-hidden />
                Recibir devolución
              </Button>
            ) : null}
          </div>
        ) : null}
      </div>
    </div>,
    document.body,
  );
};

export default BookDetailDialog;

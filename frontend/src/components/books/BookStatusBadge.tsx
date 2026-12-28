import { BOOK_STATUS_LABEL, type BookStatus } from '../../services/books';

const STYLE: Record<BookStatus, string> = {
  custodia: 'bg-emerald-50 text-emerald-700 border-emerald-200',
  entregado: 'bg-amber-50 text-amber-800 border-amber-200',
  archivado: 'bg-slate-100 text-slate-600 border-slate-200',
  observado: 'bg-red-50 text-red-700 border-red-200',
};

const BookStatusBadge = ({ status }: { status: BookStatus }) => (
  <span className={`inline-flex items-center whitespace-nowrap rounded-full border px-2 py-0.5 text-xs font-medium ${STYLE[status]}`}>{BOOK_STATUS_LABEL[status]}</span>
);

export default BookStatusBadge;

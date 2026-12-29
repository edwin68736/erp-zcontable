import client from '../api/client';

/** Archivos contables (Administración): libros físicos de las empresas, entregas con firma y devoluciones. */

export type BookStatus = 'custodia' | 'entregado' | 'archivado' | 'observado';
export type BookListStatus = BookStatus | 'overdue';
export type BookCondition = 'bueno' | 'observado' | 'danado';
export type LoanListStatus = 'pending' | 'overdue' | 'closed' | 'voided';
export type PersonRelation = 'gerente' | 'contador' | 'representante' | 'mensajero' | 'otro';

export interface BookType {
  id: number;
  code: string;
  name: string;
  description: string;
  active: boolean;
}

export interface BookCompany {
  id: number;
  ruc: string;
  business_name: string;
  code: string;
}

export interface BookHolder {
  loan_id: number;
  loan_code: string;
  person_name: string;
  due_date: string;
  overdue: boolean;
}

export interface LoanItem {
  id: number;
  loan_id: number;
  loan_code?: string;
  person_name?: string;
  delivered_at?: string;
  book_id: number;
  barcode: string;
  type_name: string;
  volume: string;
  period: string;
  total_folios: number;
  folio_out: number;
  returned_at: string;
  folio_in: number | null;
  condition: string;
  return_notes: string;
  returned_by_name: string;
}

export interface Book {
  id: number;
  company_id: number;
  company_name: string;
  company_ruc: string;
  book_type_id: number;
  type_code: string;
  type_name: string;
  sequence: number;
  barcode: string;
  volume: string;
  period: string;
  total_folios: number;
  last_folio: number;
  legalized_at: string;
  notary: string;
  location: string;
  notes: string;
  status: BookStatus;
  status_note: string;
  archived_at: string;
  holder?: BookHolder;
  history?: LoanItem[];
}

export interface BookInput {
  company_id: number;
  book_type_id: number;
  volume: string;
  period: string;
  total_folios: number;
  last_folio: number;
  legalized_at: string;
  notary: string;
  location: string;
  notes: string;
}

export interface BookList {
  data: Book[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
  counts: { all: number; custodia: number; entregado: number; archivado: number; observado: number; overdue: number };
}

export interface Loan {
  id: number;
  code: string;
  company_id: number;
  company_name: string;
  company_ruc: string;
  person_name: string;
  person_document: string;
  person_relation: string;
  person_phone: string;
  purpose: string;
  delivered_at: string;
  due_date: string;
  delivered_by_name: string;
  signature_url: string;
  notes: string;
  voided: boolean;
  void_reason: string;
  items_total: number;
  items_pending: number;
  overdue: boolean;
  items?: LoanItem[];
}

export interface LoanList {
  data: Loan[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
  counts: { pending: number; overdue: number; closed: number; voided: number };
}

export interface LoanInput {
  company_id: number;
  book_ids: number[];
  person_name: string;
  person_document: string;
  person_relation: PersonRelation;
  person_phone: string;
  purpose: string;
  due_date: string;
  notes: string;
  /** PNG de la firma como data URL. */
  signature: string;
}

export interface ReturnItemInput {
  item_id: number;
  folio_in: number;
  condition: BookCondition;
  notes: string;
}

export interface BookFirm {
  name: string;
  logo_url: string;
  ruc: string;
}

const BASE = '/admin';

export const booksService = {
  async listTypes(onlyActive = false): Promise<BookType[]> {
    const res = await client.get<{ data: BookType[] }>(`${BASE}/book-types`, { params: onlyActive ? { active: 1 } : {} });
    return res.data.data ?? [];
  },
  async createType(body: { code: string; name: string; description: string }): Promise<BookType> {
    return (await client.post<{ data: BookType }>(`${BASE}/book-types`, body)).data.data;
  },
  async updateType(id: number, body: { name: string; description: string; active: boolean }): Promise<BookType> {
    return (await client.put<{ data: BookType }>(`${BASE}/book-types/${id}`, body)).data.data;
  },
  async companies(): Promise<BookCompany[]> {
    return (await client.get<{ data: BookCompany[] }>(`${BASE}/book-companies`)).data.data ?? [];
  },
  async firm(): Promise<BookFirm> {
    return (await client.get<{ data: BookFirm }>(`${BASE}/book-firm`)).data.data;
  },

  /** `today` (AAAA-MM-DD, hora de Lima) lo manda la pantalla para que «vencido» coincida con lo que ve el usuario. */
  async listBooks(params: { q?: string; company_id?: number; type_id?: number; status?: BookListStatus; today: string; page: number; per_page: number }): Promise<BookList> {
    const res = await client.get<BookList>(`${BASE}/books`, { params });
    return { ...res.data, data: res.data.data ?? [] };
  },
  async inCustody(companyId: number): Promise<Book[]> {
    return (await client.get<{ data: Book[] }>(`${BASE}/books/custody`, { params: { company_id: companyId } })).data.data ?? [];
  },
  async getBook(id: number): Promise<Book> {
    return (await client.get<{ data: Book }>(`${BASE}/books/${id}`)).data.data;
  },
  async getByCode(code: string): Promise<Book> {
    return (await client.get<{ data: Book }>(`${BASE}/books/by-code/${encodeURIComponent(code.trim())}`)).data.data;
  },
  async createBook(body: BookInput): Promise<Book> {
    return (await client.post<{ data: Book }>(`${BASE}/books`, body)).data.data;
  },
  async updateBook(id: number, body: BookInput): Promise<Book> {
    return (await client.put<{ data: Book }>(`${BASE}/books/${id}`, body)).data.data;
  },
  async setStatus(id: number, action: 'archive' | 'unarchive' | 'observe' | 'unobserve', note: string): Promise<Book> {
    return (await client.post<{ data: Book }>(`${BASE}/books/${id}/status`, { action, note })).data.data;
  },

  async listLoans(params: { q?: string; company_id?: number; status?: LoanListStatus; today: string; page: number; per_page: number }): Promise<LoanList> {
    const res = await client.get<LoanList>(`${BASE}/book-loans`, { params });
    return { ...res.data, data: res.data.data ?? [] };
  },
  async getLoan(id: number): Promise<Loan> {
    return (await client.get<{ data: Loan }>(`${BASE}/book-loans/${id}`)).data.data;
  },
  async createLoan(body: LoanInput): Promise<Loan> {
    return (await client.post<{ data: Loan }>(`${BASE}/book-loans`, body)).data.data;
  },
  async returnItems(loanId: number, items: ReturnItemInput[]): Promise<{ loan: Loan; suggest_archive: string[] }> {
    const res = await client.post<{ data: { loan: Loan; suggest_archive: string[] | null } }>(`${BASE}/book-loans/${loanId}/return`, { items });
    return { loan: res.data.data.loan, suggest_archive: res.data.data.suggest_archive ?? [] };
  },
  async voidLoan(id: number, reason: string): Promise<Loan> {
    return (await client.post<{ data: Loan }>(`${BASE}/book-loans/${id}/void`, { reason })).data.data;
  },
};

export const BOOK_STATUS_LABEL: Record<BookStatus, string> = {
  custodia: 'En el estudio',
  entregado: 'Entregado',
  archivado: 'Archivado',
  observado: 'Observado',
};

export const RELATION_LABEL: Record<PersonRelation, string> = {
  gerente: 'Gerente',
  contador: 'Contador de la empresa',
  representante: 'Representante',
  mensajero: 'Mensajero',
  otro: 'Otro',
};

export const CONDITION_LABEL: Record<string, string> = { bueno: 'Bueno', observado: 'Con observaciones', danado: 'Dañado' };

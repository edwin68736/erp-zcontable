import client from '../api/client';

/** Constitución de empresas (Administración): expedientes por plan, etapas definidas como datos y solicitantes. */

export type IncorporationStatus = 'en_curso' | 'terminado' | 'abandonado' | 'anulado';
export type StageKind = 'status' | 'text' | 'number' | 'date';

export interface StageDef {
  id: number;
  plan_id: number;
  key: string;
  name: string;
  kind: StageKind;
  options: string[];
  /** Si viene, la celda edita ese campo del expediente (capital, ruc, finished_at) y no una etapa. */
  field: string;
  required: boolean;
  sort: number;
}

export interface IncorporationPlan {
  id: number;
  code: string;
  name: string;
  scope: string;
  society_type: string;
  /** constitucion | modificacion: una modificación es sobre una empresa ya existente (el ERP la enlaza desde el inicio). */
  kind: 'constitucion' | 'modificacion';
  next_number: number;
  active: boolean;
  stages: StageDef[];
}

export interface Applicant {
  id: number;
  name: string;
  document: string;
  phone: string;
  email: string;
}

export interface IncorporationFile {
  id: number;
  plan_id: number;
  plan_code: string;
  number: number;
  code: string;
  kind: string;
  business_name: string;
  opened_at: string;
  finished_at: string;
  days: number | null;
  days_open: number;
  society_type: string;
  capital: number | null;
  province: string;
  notary_id: number | null;
  notary_name: string;
  ruc: string;
  status: IncorporationStatus;
  status_stage: string;
  status_reason: string;
  notes: string;
  row_version: number;
  responsible_id: number;
  responsible_name: string;
  applicant: Applicant;
  company_id: number | null;
  company_name: string;
  company_type: string;
  other_files: number;
  stages: Record<string, string>;
  money: MoneyTotals;
  control: FileControl;
}

/** Estado de cobro calculado: nunca se escribe a mano. */
export type PayStatus = 'sin_precio' | 'sin_cobro' | 'parcial' | 'cancelado' | 'no_cobrable';

export interface MoneyTotals {
  base_price: number | null;
  charges_total: number;
  total: number;
  paid: number;
  refunded: number;
  balance: number;
  pay_status: PayStatus;
  expenses_confirmed: boolean;
}

export interface HistoryEntry {
  field: string;
  label: string;
  old_value: string;
  new_value: string;
  user_name: string;
  created_at: string;
}

export interface RelatedFile {
  id: number;
  code: string;
  plan_name: string;
  kind: string;
  business_name: string;
  status: IncorporationStatus;
  opened_at: string;
}

export interface IncorporationFileDetail extends IncorporationFile {
  plan: IncorporationPlan;
  history: HistoryEntry[];
  related: RelatedFile[];
}

export interface IncorporationList {
  data: IncorporationFile[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
  counts: Record<'todos' | IncorporationStatus, number>;
}

export interface Responsible {
  id: number;
  name: string;
}

export interface CreateFileInput {
  plan_code: string;
  business_name: string;
  opened_at: string;
  responsible_id: number;
  province: string;
  capital: number | null;
  base_price?: number | null;
  applicant: { id?: number; name: string; document: string; phone: string; email: string };
  /** Solo planes de modificación: la empresa del ERP y el trámite. */
  company_id?: number;
  procedure?: string;
}

export interface UpdateFileInput {
  version: number;
  fields?: Record<string, string | number | null>;
  stages?: Record<string, string>;
}

/** El expediente cambió mientras se editaba (409): trae la fila vigente. */
export class IncorporationConflict extends Error {
  current: IncorporationFile;
  constructor(message: string, current: IncorporationFile) {
    super(message);
    this.name = 'IncorporationConflict';
    this.current = current;
  }
}

const BASE = '/admin/incorporation';

function asConflict(err: unknown): never {
  const res = (err as { response?: { status?: number; data?: { error?: string; current?: IncorporationFile } } })?.response;
  if (res?.status === 409 && res.data?.current) throw new IncorporationConflict(res.data.error ?? 'El expediente cambió.', res.data.current);
  throw err;
}

export const incorporationService = {
  async plans(onlyActive = true): Promise<IncorporationPlan[]> {
    const res = await client.get<{ data: IncorporationPlan[] }>(`${BASE}/plans`, { params: onlyActive ? { active: 1 } : {} });
    return res.data.data ?? [];
  },
  async responsibles(): Promise<Responsible[]> {
    return (await client.get<{ data: Responsible[] }>(`${BASE}/responsibles`)).data.data ?? [];
  },
  async searchApplicants(q: string): Promise<Applicant[]> {
    return (await client.get<{ data: Applicant[] }>(`${BASE}/applicants`, { params: { q } })).data.data ?? [];
  },
  async list(params: { plan: string; q?: string; status?: string; responsible_id?: number; order?: 'asc' | 'desc'; page: number; per_page: number }): Promise<IncorporationList> {
    const res = await client.get<IncorporationList>(`${BASE}/files`, { params });
    return { ...res.data, data: res.data.data ?? [] };
  },
  async get(id: number): Promise<IncorporationFileDetail> {
    return (await client.get<{ data: IncorporationFileDetail }>(`${BASE}/files/${id}`)).data.data;
  },
  async create(body: CreateFileInput): Promise<IncorporationFile> {
    return (await client.post<{ data: IncorporationFile }>(`${BASE}/files`, body)).data.data;
  },
  async update(id: number, body: UpdateFileInput): Promise<IncorporationFile> {
    try {
      return (await client.patch<{ data: IncorporationFile }>(`${BASE}/files/${id}`, body)).data.data;
    } catch (err) {
      return asConflict(err);
    }
  },
  async changeStatus(id: number, body: { version: number; status: IncorporationStatus; stage?: string; reason?: string }): Promise<IncorporationFile> {
    try {
      return (await client.post<{ data: IncorporationFile }>(`${BASE}/files/${id}/status`, body)).data.data;
    } catch (err) {
      return asConflict(err);
    }
  },
  async linkCompany(id: number, companyId: number): Promise<IncorporationFile> {
    return (await client.put<{ data: IncorporationFile }>(`${BASE}/files/${id}/company`, { company_id: companyId })).data.data;
  },
  async createCompany(id: number): Promise<IncorporationFile> {
    return (await client.post<{ data: IncorporationFile }>(`${BASE}/files/${id}/company`)).data.data;
  },
};

export const STATUS_LABEL: Record<IncorporationStatus, string> = {
  en_curso: 'En curso',
  terminado: 'Terminado',
  abandonado: 'Abandonado',
  anulado: 'Anulado',
};

// ─────────────────────────────── Dinero (fase 2) ───────────────────────────────

export interface CatalogItem {
  key: string;
  label: string;
  amount: number;
}

export interface MoneyCatalogs {
  methods: CatalogItem[];
  /** Formas de cobro: las de dinero y «A cuenta de contabilidad». */
  payment_methods: CatalogItem[];
  vouchers: CatalogItem[];
  charge_concepts: CatalogItem[];
  expense_concepts: CatalogItem[];
  standard_costs: CatalogItem[];
}

export interface Payment {
  id: number;
  kind: 'adelanto' | 'saldo' | 'otro';
  amount: number;
  paid_at: string;
  method: string;
  voucher_type: string;
  voucher_number: string;
  notes: string;
  user_name: string;
  voided: boolean;
  void_reason: string;
  /** El comprobante coincide con uno emitido por el ERP. */
  receipt_linked?: boolean;
  /** Cobro «a cuenta de contabilidad»: la deuda que se creó en la empresa y cómo va. */
  document_id?: number;
  document_number?: string;
  document_status?: string;
  document_balance?: number;
}

export interface Charge {
  id: number;
  concept: string;
  label: string;
  amount: number;
  reason: string;
  charged_at: string;
  user_name: string;
  voided: boolean;
  void_reason: string;
}

export interface Expense {
  id: number;
  concept: string;
  label: string;
  amount: number;
  paid_at: string;
  paid_by: 'estudio' | 'cliente';
  voucher: string;
  notes: string;
  user_name: string;
  voided: boolean;
  void_reason: string;
}

export interface Refund {
  id: number;
  amount: number;
  method: string;
  reason: string;
  status: 'pendiente' | 'aprobada' | 'rechazada';
  requested_by: string;
  decided_by: string;
  decision_note: string;
  created_at: string;
}

export interface RefundSuggestion {
  paid: number;
  spent: number;
  retention: number;
  refund: number;
}

export interface Margin {
  income: number;
  cost: number;
  margin: number;
  margin_pct: number | null;
  expected_margin: number;
}

export interface MoneyDetail extends MoneyTotals {
  suggested_price: number | null;
  third_party_cost: number;
  on_account: number;
  on_account_pending: number;
  payments: Payment[];
  charges: Charge[];
  expenses: Expense[];
  refunds: Refund[];
  refund_suggestion?: RefundSuggestion;
  margin?: Margin;
}

export interface Quote {
  plan_code: string;
  lines: { label: string; amount: number }[];
  total: number;
  advance: number;
}

export interface CollectionsList {
  data: IncorporationFile[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
  total_balance: number;
}

const money = (id: number, path = '') => `${BASE}/files/${id}/${path}`;

export const incorporationMoneyService = {
  async catalogs(plan: string): Promise<MoneyCatalogs> {
    return (await client.get<{ data: MoneyCatalogs }>(`${BASE}/catalogs`, { params: { plan } })).data.data;
  },
  async quote(params: { plan: string; capital: number; partners?: number; clauses?: boolean }): Promise<Quote | null> {
    const res = await client.get<{ data: Quote | null }>(`${BASE}/quote`, { params: { ...params, clauses: params.clauses ? 1 : 0 } });
    return res.data.data ?? null;
  },
  async get(id: number): Promise<MoneyDetail> {
    return (await client.get<{ data: MoneyDetail }>(money(id, 'money'))).data.data;
  },
  async addPayment(id: number, body: { kind: string; amount: number; paid_at?: string; method: string; voucher_type?: string; voucher_number?: string; notes?: string }): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, 'payments'), body)).data.data;
  },
  async voidPayment(id: number, paymentId: number, reason: string): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, `payments/${paymentId}/void`), { reason })).data.data;
  },
  async addCharge(id: number, body: { concept: string; amount: number; reason?: string }): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, 'charges'), body)).data.data;
  },
  async voidCharge(id: number, chargeId: number, reason: string): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, `charges/${chargeId}/void`), { reason })).data.data;
  },
  async addExpense(id: number, body: { concept: string; amount: number; paid_by: string; paid_at?: string; voucher?: string; notes?: string }): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, 'expenses'), body)).data.data;
  },
  async voidExpense(id: number, expenseId: number, reason: string): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, `expenses/${expenseId}/void`), { reason })).data.data;
  },
  async preloadExpenses(id: number): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, 'expenses/preload'))).data.data;
  },
  async confirmExpenses(id: number): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, 'expenses/confirm'))).data.data;
  },
  async requestRefund(id: number, body: { amount: number; method: string; reason: string }): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, 'refunds'), body)).data.data;
  },
  async decideRefund(id: number, refundId: number, approve: boolean, note: string): Promise<MoneyDetail> {
    return (await client.post<{ data: MoneyDetail }>(money(id, `refunds/${refundId}/decide`), { approve, note })).data.data;
  },
  async collections(params: { plan?: string; q?: string; responsible_id?: number; page: number; per_page: number }): Promise<CollectionsList> {
    const res = await client.get<CollectionsList>(`${BASE}/collections`, { params });
    return { ...res.data, data: res.data.data ?? [] };
  },
};

export const PAY_STATUS_LABEL: Record<PayStatus, string> = {
  sin_precio: 'Sin costo',
  sin_cobro: 'Sin cobrar',
  parcial: 'Cobro parcial',
  cancelado: 'Cancelado',
  no_cobrable: 'No cobrable',
};

/* ───────────── Fase 3: socios, checklist, carpeta de adjuntos, plantillas Word y SUNARP ───────────── */

export interface CatalogItem {
  key: string;
  label: string;
}

export interface Partner {
  id: number;
  name: string;
  document: string;
  nationality: string;
  occupation: string;
  address: string;
  civil_status: string;
  property_regime: string;
  spouse_name: string;
  spouse_document: string;
  share_percent: number;
  contribution_kind: string;
  contribution_amount: number;
  is_manager: boolean;
}

export type PartnerInput = Omit<Partner, 'id'>;

export interface ChecklistItem {
  key: string;
  group: 'inicio' | 'notaria' | 'registros';
  title: string;
  description: string;
  checked: boolean;
  checked_by?: string;
  checked_at?: string;
  note: string;
}

export interface Attachment {
  id: number;
  kind: string;
  kind_label: string;
  name: string;
  size: number;
  uploaded_by: string;
  created_at: string;
  voided_at?: string;
  void_reason?: string;
}

export interface GeneratedDoc {
  id: number;
  doc_key: string;
  label: string;
  name: string;
  version: number;
  forced: boolean;
  generated_by: string;
  created_at: string;
}

export interface DocType {
  key: string;
  number: number;
  label: string;
}

export interface AvailableDoc extends DocType {
  available: boolean;
  version: number;
}

export interface DocsDetail {
  corporate_purpose: string;
  purpose_words: number;
  partners: Partner[];
  checklist: ChecklistItem[];
  attachments: Attachment[];
  generated: GeneratedDoc[];
  available: AvailableDoc[];
  civil_statuses: CatalogItem[];
  regimes: CatalogItem[];
  contribution_kinds: CatalogItem[];
  attachment_kinds: CatalogItem[];
  /** El servidor puede entregar los documentos generados en PDF (tiene LibreOffice). */
  pdf_available?: boolean;
}

export interface TemplateVersion {
  id: number;
  version: number;
  file_name: string;
  size: number;
  variables: string[];
  notes: string;
  uploaded_by: string;
  created_at: string;
}

export interface TemplateRow {
  id: number;
  doc_key: string;
  society_type: string;
  versions: TemplateVersion[];
}

export interface VarInfo {
  key: string;
  label: string;
  group: 'expediente' | 'solicitante' | 'socio' | 'aportes';
  example: string;
}

export interface TemplatesDetail {
  docs: DocType[];
  society_types: CatalogItem[];
  variables: VarInfo[];
  templates: TemplateRow[];
}

export interface SunarpResult {
  key: string;
  label: string;
  stage: string;
}

export interface SunarpQuery {
  id: number;
  title_number: string;
  result: string;
  result_label: string;
  note: string;
  queried_by: string;
  queried_at: string;
}

export interface SunarpDetail {
  enabled: boolean;
  title_number: string;
  status: string;
  observations: number;
  reentries: number;
  queries: SunarpQuery[];
  results: SunarpResult[];
  siguelo_url: string;
}

export interface SunarpPendingRow {
  file_id: number;
  code: string;
  business_name: string;
  title_number: string;
  status: string;
  last_at?: string;
  last_result?: string;
  last_by?: string;
  queried_today: boolean;
  observations: number;
  reentries: number;
}

export interface SunarpPendingList {
  data: SunarpPendingRow[];
  total: number;
  to_query_now: number;
  page: number;
  per_page: number;
  total_pages: number;
}

/** El servidor pide datos antes de generar el documento (422): la persona decide si corrige o genera igual. */
export class DocProblemsError extends Error {
  problems: string[];
  constructor(problems: string[]) {
    super('Faltan datos para generar el documento');
    this.problems = problems;
  }
}

const docsUrl = (id: number, path = '') => `${BASE}/files/${id}/${path}`;
const blobOf = async (url: string): Promise<Blob> => (await client.get<Blob>(url, { responseType: 'blob' })).data;

export const incorporationDocsService = {
  async get(id: number): Promise<DocsDetail> {
    return (await client.get<{ data: DocsDetail }>(docsUrl(id, 'docs'))).data.data;
  },
  async savePartner(id: number, partnerId: number | null, body: PartnerInput): Promise<DocsDetail> {
    const res = partnerId
      ? await client.put<{ data: DocsDetail }>(docsUrl(id, `partners/${partnerId}`), body)
      : await client.post<{ data: DocsDetail }>(docsUrl(id, 'partners'), body);
    return res.data.data;
  },
  async removePartner(id: number, partnerId: number): Promise<DocsDetail> {
    return (await client.delete<{ data: DocsDetail }>(docsUrl(id, `partners/${partnerId}`))).data.data;
  },
  async setCheck(id: number, key: string, checked: boolean, note = ''): Promise<DocsDetail> {
    return (await client.put<{ data: DocsDetail }>(docsUrl(id, `checklist/${key}`), { checked, note })).data.data;
  },
  async addAttachment(id: number, kind: string, file: File): Promise<DocsDetail> {
    const form = new FormData();
    form.append('kind', kind);
    form.append('file', file);
    return (await client.post<{ data: DocsDetail }>(docsUrl(id, 'attachments'), form)).data.data;
  },
  async voidAttachment(id: number, attachmentId: number, reason: string): Promise<DocsDetail> {
    return (await client.post<{ data: DocsDetail }>(docsUrl(id, `attachments/${attachmentId}/void`), { reason })).data.data;
  },
  attachmentBlob: (id: number, attachmentId: number) => blobOf(docsUrl(id, `attachments/${attachmentId}/download`)),
  generatedBlob: (id: number, generatedId: number) => blobOf(docsUrl(id, `generated/${generatedId}/download`)),
  generatedPdfBlob: (id: number, generatedId: number) => blobOf(docsUrl(id, `generated/${generatedId}/download?format=pdf`)),
  async generate(id: number, docKey: string, force: boolean): Promise<number> {
    try {
      return (await client.post<{ data: { id: number } }>(docsUrl(id, 'documents'), { doc_key: docKey, force })).data.data.id;
    } catch (err) {
      const r = (err as { response?: { status?: number; data?: { code?: string; problems?: string[] } } }).response;
      if (r?.status === 422 && r.data?.code === 'DOC_PROBLEMS') throw new DocProblemsError(r.data.problems ?? []);
      throw err;
    }
  },
  async templates(): Promise<TemplatesDetail> {
    return (await client.get<{ data: TemplatesDetail }>(`${BASE}/templates`)).data.data;
  },
  async uploadTemplate(body: { doc_key: string; society_type: string; notes: string; file: File }): Promise<string[]> {
    const form = new FormData();
    form.append('doc_key', body.doc_key);
    form.append('society_type', body.society_type);
    form.append('notes', body.notes);
    form.append('file', body.file);
    return (await client.post<{ data: { warnings: string[] } }>(`${BASE}/templates`, form)).data.data.warnings ?? [];
  },
  templateBlob: (versionId: number) => blobOf(`${BASE}/templates/versions/${versionId}/download`),
  sampleBlob: (docKey: string) => blobOf(`${BASE}/templates/sample/${docKey}`),
  async sunarp(id: number): Promise<SunarpDetail> {
    return (await client.get<{ data: SunarpDetail }>(docsUrl(id, 'sunarp'))).data.data;
  },
  async addSunarpQuery(id: number, body: { result: string; note: string; update_stage: boolean }): Promise<SunarpDetail> {
    return (await client.post<{ data: SunarpDetail }>(docsUrl(id, 'sunarp'), body)).data.data;
  },
  async sunarpPending(params: { q?: string; only_today?: boolean; page: number; per_page: number }): Promise<SunarpPendingList> {
    const res = await client.get<SunarpPendingList>(`${BASE}/sunarp/pending`, { params: { ...params, only_today: params.only_today ? 1 : 0 } });
    return { ...res.data, data: res.data.data ?? [] };
  },
};

/* ───────────── Fase 4: certificados digitales ───────────── */

export type CertState = 'pendiente' | 'no_realizado' | 'vigente' | 'por_vencer' | 'vencido' | 'descargado' | 'anulado';
export type CertPackageState = 'vigente' | 'por_vencer' | 'agotado' | 'vencido';

export interface CertPackage {
  id: number;
  number: number;
  started_at: string;
  ends_at: string;
  valid_days: number;
  total: number;
  used: number;
  remaining: number;
  days_left: number;
  state: CertPackageState;
  notes: string;
}

export interface Certificate {
  id: number;
  package_id: number;
  package_number: number;
  file_id: number;
  file_code: string;
  business_name: string;
  partner_id?: number;
  partner_name?: string;
  order_number: string;
  requested_at: string;
  status: 'pendiente' | 'ok' | 'no_realizado';
  validated_at?: string;
  expires_at?: string;
  days_left?: number;
  downloaded: boolean;
  extra: boolean;
  notes: string;
  state: CertState;
  state_label: string;
  created_by: string;
  voided_at?: string;
  void_reason?: string;
}

export interface FileCerts {
  enabled: boolean;
  certificates: Certificate[];
  partners: { id: number; name: string }[];
  packages: CertPackage[];
  statuses: CatalogItem[];
}

export interface CertInput {
  package_id: number;
  partner_id: number | null;
  order_number: string;
  requested_at: string;
  status: string;
  validated_at: string;
  downloaded: boolean;
  extra: boolean;
  notes: string;
}

export interface CertAlerts {
  expiring: number;
  expired: number;
  pending: number;
  packages_expiring: number;
  available: number;
}

export interface Paged<T> {
  data: T[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}

export const CERT_STATE_BADGE: Record<CertState, string> = {
  pendiente: 'bg-slate-100 text-slate-700',
  no_realizado: 'bg-red-100 text-red-700',
  vigente: 'bg-sky-100 text-sky-800',
  por_vencer: 'bg-amber-100 text-amber-800',
  vencido: 'bg-red-100 text-red-700',
  descargado: 'bg-emerald-100 text-emerald-800',
  anulado: 'bg-slate-200 text-slate-500',
};

export const incorporationCertService = {
  async fileCerts(id: number): Promise<FileCerts> {
    return (await client.get<{ data: FileCerts }>(`${BASE}/files/${id}/certificates`)).data.data;
  },
  async save(id: number, certId: number | null, body: CertInput): Promise<FileCerts> {
    const res = certId
      ? await client.put<{ data: FileCerts }>(`${BASE}/files/${id}/certificates/${certId}`, body)
      : await client.post<{ data: FileCerts }>(`${BASE}/files/${id}/certificates`, body);
    return res.data.data;
  },
  async void(id: number, certId: number, reason: string): Promise<FileCerts> {
    return (await client.post<{ data: FileCerts }>(`${BASE}/files/${id}/certificates/${certId}/void`, { reason })).data.data;
  },
  async alerts(): Promise<CertAlerts> {
    return (await client.get<{ data: CertAlerts }>(`${BASE}/certificates/alerts`)).data.data;
  },
  async packages(params: { page: number; per_page: number }): Promise<Paged<CertPackage>> {
    const res = await client.get<Paged<CertPackage>>(`${BASE}/certificates/packages`, { params });
    return { ...res.data, data: res.data.data ?? [] };
  },
  async savePackage(id: number | null, body: { number: number; started_at: string; valid_days: number; total: number; notes: string }): Promise<CertPackage> {
    const res = id
      ? await client.put<{ data: CertPackage }>(`${BASE}/certificates/packages/${id}`, body)
      : await client.post<{ data: CertPackage }>(`${BASE}/certificates/packages`, body);
    return res.data.data;
  },
  async list(params: { package_id?: number; state?: string; q?: string; page: number; per_page: number }): Promise<Paged<Certificate>> {
    const res = await client.get<Paged<Certificate>>(`${BASE}/certificates`, { params });
    return { ...res.data, data: res.data.data ?? [] };
  },
};

export interface CompanyLookup {
  id: number;
  ruc: string;
  business_name: string;
  client_type: string;
}

/** Buscador de empresas del módulo: no exige el permiso del listado de empresas de Contabilidad. */
export async function searchIncorporationCompanies(q: string): Promise<CompanyLookup[]> {
  return (await client.get<{ data: CompanyLookup[] }>(`${BASE}/companies`, { params: { q } })).data.data ?? [];
}

// ─────────────────────────────── Control (fase 5) ───────────────────────────────

/** Plazos de un expediente: días sin contar las esperas del cliente, inactividad y avisos. */
export interface FileControl {
  paused_days: number;
  net_days: number;
  paused_now: string;
  paused_since: string;
  idle_days: number;
  late: boolean;
  dormant: '' | 'amarillo' | 'rojo';
  ask_abandon: boolean;
}

export interface Thresholds {
  target_days: number;
  dormant_warn: number;
  dormant_alert: number;
  abandon_ask: number;
}

export interface ControlDashboard {
  thresholds: Thresholds;
  in_progress: number;
  late: number;
  dormant: number;
  ask_abandon: number;
  paused: number;
  to_convert: number;
  no_company: number;
  by_plan: { plan_code: string; plan_name: string; in_progress: number; late: number }[];
  /** En curso por etapa actual (solo con un plan elegido). */
  by_stage?: { key: string; name: string; count: number }[];
  /** Terminados según el contrato contable (solo con un plan elegido que lo tenga). */
  commercial?: { key: string; name: string; count: number }[];
  income_month?: number;
  finished_month: number;
}

export type ControlKind = 'atrasados' | 'inactivos' | 'abandonar' | 'pausados' | 'por_convertir' | 'sin_empresa';

export interface ControlRow extends IncorporationFile {
  control: FileControl;
}

export interface ProductivityRow {
  user_id: number;
  user_name: string;
  assigned: number;
  finished: number;
  abandoned: number;
  with_refund: number;
  avg_net: number;
  avg_gross: number;
  on_time: number;
  on_time_pct: number;
}

export interface Productivity {
  month: string;
  target_days: number;
  rows: ProductivityRow[];
  totals: ProductivityRow;
}

export interface ResultRow {
  month: string;
  plan_code: string;
  plan_name: string;
  files: number;
  total: number;
  paid: number;
  balance: number;
  cost: number;
  profit: number;
  margin: number;
  unconfirmed: number;
}

export interface Results {
  from: string;
  to: string;
  rows: ResultRow[];
  totals: ResultRow[];
}

export interface PauseEntry {
  id: number;
  reason: string;
  label: string;
  note: string;
  started_at: string;
  ended_at: string;
  days: number;
  open: boolean;
  user_name: string;
}

export const incorporationControlService = {
  async dashboard(plan?: string): Promise<ControlDashboard> {
    return (await client.get<{ data: ControlDashboard }>(`${BASE}/control`, { params: plan ? { plan } : {} })).data.data;
  },
  async list(params: { kind: ControlKind; plan?: string; responsible_id?: number; page: number; per_page: number }): Promise<Paged<ControlRow>> {
    const res = await client.get<Paged<ControlRow>>(`${BASE}/control/list`, { params });
    return { ...res.data, data: res.data.data ?? [] };
  },
  async productivity(month: string, plan?: string): Promise<Productivity> {
    return (await client.get<{ data: Productivity }>(`${BASE}/control/productivity`, { params: { month, ...(plan ? { plan } : {}) } })).data.data;
  },
  async results(from: string, to: string, plan?: string): Promise<Results> {
    return (await client.get<{ data: Results }>(`${BASE}/control/results`, { params: { from, to, ...(plan ? { plan } : {}) } })).data.data;
  },
  async saveThresholds(body: Thresholds): Promise<Thresholds> {
    return (await client.put<{ data: Thresholds }>(`${BASE}/control/settings`, body)).data.data;
  },
  async pauseReasons(): Promise<CatalogItem[]> {
    return (await client.get<{ data: CatalogItem[] }>(`${BASE}/pause-reasons`)).data.data ?? [];
  },
  async pauses(fileId: number): Promise<PauseEntry[]> {
    return (await client.get<{ data: PauseEntry[] }>(`${BASE}/files/${fileId}/pauses`)).data.data ?? [];
  },
  async startPause(fileId: number, body: { reason: string; note: string }): Promise<IncorporationFile> {
    return (await client.post<{ data: IncorporationFile }>(`${BASE}/files/${fileId}/pause`, body)).data.data;
  },
  async resume(fileId: number): Promise<IncorporationFile> {
    return (await client.post<{ data: IncorporationFile }>(`${BASE}/files/${fileId}/resume`)).data.data;
  },
};

// ── Carga inicial del corte (fase 6) ──
export type ImportColumn = { key: string; name: string; kind: string; options?: string[]; fixed: boolean; hint?: string };
export type ImportRow = { line: number; label: string; errors: string[]; created?: string; file_id?: number };
export type ImportResult = { total: number; valid: number; created: number; rows: ImportRow[] };

export const incorporationImportService = {
  async columns(plan: string): Promise<ImportColumn[]> {
    return (await client.get<{ data: ImportColumn[] }>(`${BASE}/import/columns`, { params: { plan } })).data.data ?? [];
  },
  async run(body: { plan_code: string; responsible_id: number; validate_only: boolean; rows: string[][] }): Promise<ImportResult> {
    return (await client.post<{ data: ImportResult }>(`${BASE}/import`, body)).data.data;
  },
};

// ── Cambio de plan (D9) ──
export interface PlanChangePreview {
  from_code: string;
  to_code: string;
  to_name: string;
  old_price: number | null;
  new_price: number | null;
  difference: number | null;
  price_note: string;
  kept: string[];
  dropped: string[];
  next_number: number;
  new_code: string;
}

export const incorporationPlanChangeService = {
  async preview(id: number, plan: string): Promise<PlanChangePreview> {
    return (await client.get<{ data: PlanChangePreview }>(`${BASE}/files/${id}/plan-change`, { params: { plan } })).data.data;
  },
  async change(id: number, body: { version: number; plan_code: string; reason: string }): Promise<IncorporationFile> {
    try {
      return (await client.post<{ data: IncorporationFile }>(`${BASE}/files/${id}/plan-change`, body)).data.data;
    } catch (err) {
      return asConflict(err);
    }
  },
};

// ── Tarifario editable ──
export interface TariffTier { capital_to: number; price: number; clauses_price: number | null }
export interface TariffCost { key: string; label: string; amount: number }
export interface PlanTariff { plan_code: string; plan_name: string; tiers: TariffTier[]; costs: TariffCost[] }
export interface Tariff { plans: PlanTariff[]; charges: CatalogItem[] }

export const incorporationTariffService = {
  async get(): Promise<Tariff> {
    return (await client.get<{ data: Tariff }>(`${BASE}/tariff`)).data.data;
  },
  async saveTiers(plan: string, tiers: TariffTier[]): Promise<Tariff> {
    return (await client.put<{ data: Tariff }>(`${BASE}/tariff/tiers/${plan}`, { tiers })).data.data;
  },
  async savePrices(scope: string, amounts: Record<string, number>): Promise<Tariff> {
    return (await client.put<{ data: Tariff }>(`${BASE}/tariff/prices`, { scope, amounts })).data.data;
  },
};

// ── Comprobantes de los cobros (D11) ──
export type VoucherProblem = 'sin_comprobante' | 'sin_vincular';
export interface VoucherRow {
  payment_id: number;
  file_id: number;
  file_code: string;
  business_name: string;
  amount: number;
  paid_at: string;
  method: string;
  voucher: string;
  problem: VoucherProblem;
}

export const incorporationVoucherService = {
  async report(params: { kind: VoucherProblem; page: number; per_page: number }): Promise<Paged<VoucherRow>> {
    const res = await client.get<Paged<VoucherRow>>(`${BASE}/vouchers`, { params });
    return { ...res.data, data: res.data.data ?? [] };
  },
  async setVoucher(fileId: number, paymentId: number, body: { voucher_type: string; voucher_number: string }): Promise<void> {
    await client.put(`${BASE}/files/${fileId}/payments/${paymentId}/voucher`, body);
  },
};

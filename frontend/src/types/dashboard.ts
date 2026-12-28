export interface MonthlyPaymentStat {
  Label: string;
  Amount: number;
  Level: string;
  Height: number;
}

export type CompanyClientType = 'estudio' | 'externo';

export interface Company {
  id: number;
  client_type?: CompanyClientType;
  ruc: string;
  business_name: string;
  code: string; // Mapeado desde InternalCode con json:"code"
  trade_name: string;
  igv_rate?: string;
  tax_regime?: string;
  status: string;
  balance?: number;
  address?: string;
  phone?: string;
  email?: string;
  service_start_at?: string;
  accountant_user_id?: number | null;
  supervisor_user_id?: number | null;
  assistant_user_id?: number | null;
  accountant?: User;
  supervisor?: User;
  assistant?: User;
  contacts?: Contact[];
  subscription_plan_id?: number | null;
  billing_cycle?: string;
  subscription_started_at?: string;
  subscription_ended_at?: string;
  subscription_active?: boolean;
  declared_billing_amount?: number | null;
  subscription_plan?: SubscriptionPlan;
  /** rh (defecto) | factura — precarga "Tipo de documento de cobro" al crear una liquidación nueva. */
  default_payment_document_type?: 'rh' | 'factura';
}

export interface PlanCategory {
  id: number;
  code: string;
  name: string;
  description?: string;
  sort_order: number;
  active: boolean;
}

export interface PlanTier {
  id?: number;
  subscription_plan_id?: number;
  min_billing: number;
  max_billing?: number | null;
  monthly_price: number;
  sort_order: number;
}

export interface SubscriptionPlan {
  id: number;
  plan_category_id: number;
  name: string;
  description?: string;
  billing_basis: string;
  active: boolean;
  plan_category?: PlanCategory;
  tiers?: PlanTier[];
}

export interface Contact {
  id: number;
  company_id: number;
  full_name: string;
  position: string;
  phone: string;
  email: string;
  notes: string;
  priority: string;
}

export interface CompanyDebtCard {
  Company: Company;
  TotalDocuments: number;
  TotalPayments: number;
  Balance: number;
  /** Meses de atraso respecto al periodo contable del cargo con saldo (misma regla que reporte financiero). */
  MaxOverdueMonths?: number;
  HasOverdue?: boolean;
  /** Periodo YYYY-MM más antiguo entre documentos pendiente/parcial con saldo. */
  OldestOpenDebtPeriod?: string;
}

export interface DocumentItem {
  id: number;
  document_id: number;
  product_id?: number | null;
  description: string;
  quantity: number;
  unit_price: number;
  amount: number;
  sort_order: number;
}

export interface Document {
  id: number;
  company_id: number;
  company?: Company;
  external_id?: string;
  type: string;
  number: string;
  /** Número legible (p. ej. DEU-LI-202603 para deudas de liquidación); si falta, usar `number`. */
  display_number?: string;
  issue_date: string;
  due_date?: string;
  total_amount: number;
  status: string;
  source?: string;
  description?: string;
  service_month?: string;
  /** Periodo contable YYYY-MM (independiente de issue_date). */
  accounting_period?: string;
  has_period?: boolean;
  period_month?: number;
  period_year?: number;
  tax_settlement_id?: number;
  /** Liquidación vinculada (precargada en listados). */
  tax_settlement?: {
    id: number;
    number?: string;
    liquidation_period?: string;
    status?: string;
  };
  items?: DocumentItem[];
  /** Presente en API de listado/detalle: si existen filas en `document_items`. */
  has_items?: boolean;
  paid_amount?: number;
  balance_amount?: number;
  is_overdue?: boolean;
  payment_history?: DocumentPaymentHistoryEntry[];
  /**
   * Write-off (exoneración/anulación con motivo, Fase 6) — presentes cuando `status` es 'exonerado'
   * o 'anulado' por esta vía. Fase 7: se muestran en el detalle de deuda
   * (docs/diseno-fase7-paso2-ui-reportes-2026-09-15.md E.2).
   */
  writeoff_reason?: string;
  writeoff_by?: number | null;
  writeoff_at?: string | null;
  writeoff_by_user?: { id: number; name: string };
}

export interface DocumentPaymentHistoryEntry {
  payment_id: number;
  date: string;
  amount: number;
  method?: string;
  reference?: string;
  notes?: string;
  description?: string;
}

export interface DebtPaymentContext {
  is_partial_payment: boolean;
  status_label: string;
  document_number?: string;
  paid_concept_label?: string;
  paid_concepts?: string[];
  debt_total: number;
  paid_this_operation: number;
  paid_accumulated: number;
  balance_pending: number;
}

export interface PaymentAllocation {
  id: number;
  payment_id: number;
  document_id: number;
  amount: number;
  document?: Document;
}

export interface Payment {
  id: number;
  company_id: number;
  document_id?: number;
  tax_settlement_id?: number | null;
  type?: string;
  /**
   * Propósito del dinero recibido: 'deuda' (destinado a cancelar una cuenta por cobrar) o
   * 'servicio' (ingreso independiente). Distinto de `type` (mecánico: aplicado/a cuenta) — nunca se
   * infiere uno del otro (Fase 7, docs/diseno-fase7-paso2-ui-reportes-2026-09-15.md E.1).
   */
  purpose?: 'deuda' | 'servicio' | null;
  date: string;
  amount: number;
  discount_amount?: number;
  method: string;
  reference: string;
  attachment: string;
  /** Detalle visible en estado de cuenta (ej. servicio o concepto cobrado). */
  description?: string;
  notes: string;
  fiscal_status?: string;
  /** Momento en que se registró el pago en el sistema (distinto de `date`). */
  created_at?: string;
  company?: Company;
  document?: Document;
  allocations?: PaymentAllocation[];
  tax_settlement?: { id: number; number: string; status: string };
  /** Comprobante fiscal vinculado al pago (`linked_payment_id`). */
  tukifac_fiscal_receipt?: {
    id: number;
    number: string;
    external_id: string;
    issue_date: string;
    origin?: string;
    print_ticket_url?: string;
    pdf_url?: string;
  };
  /**
   * Presentes SOLO cuando el pago fue anulado (Fase 6/7) — nunca aparecen en `GET /payments` ni
   * `GET /payments/:id` (el backend excluye anulados de esas rutas); solo los devuelve
   * `GET /payments/voided`, la vía de auditoría dedicada. Ver `VoidedPayment` abajo.
   */
  voided_at?: string | null;
  voided_by?: number | null;
  void_reason?: string;
}

/**
 * Payment devuelto exclusivamente por `GET /payments/voided` (Fase 7, vía de auditoría — nunca se
 * mezcla con `Payment` del listado activo). Los campos de anulación están siempre presentes aquí, a
 * diferencia de `Payment` donde son opcionales/ausentes.
 */
export interface VoidedPayment extends Omit<Payment, 'voided_at' | 'voided_by' | 'void_reason'> {
  voided_at: string;
  voided_by: number;
  voided_by_user?: { id: number; name: string };
  void_reason: string;
}

export interface TukifacFiscalReceipt {
  id: number;
  /** Área del comprobante (contabilidad | administracion); define qué permisos aplican sobre él. */
  area?: string;
  external_id: string;
  company_id: number;
  document_type_id?: string;
  number: string;
  total: number;
  subtotal?: number;
  tax_amount?: number;
  total_discount?: number;
  issue_date: string;
  customer_number?: string;
  customer_name?: string;
  /** Método/referencia de pago capturados al emitir el comprobante (p. ej. desde POS). */
  payment_method?: string;
  payment_reference?: string;
  reconciliation_status: string;
  linked_payment_id?: number | null;
  tax_settlement_id?: number | null;
  tax_settlement?: { id: number; number: string; status: string };
  state_type_description?: string;
  /** tukifac_sync | issued_local | pos_sale */
  origin?: string;
  /** URL ticket legacy (sincronización externa). */
  print_ticket_url?: string;
  /** URL PDF legacy (sincronización externa). */
  pdf_url?: string;
  /** Periodo contable / liquidación (detalle PDF). */
  period_label?: string;
  /** Facturación electrónica: vacío = comprobante interno; pending | signed | accepted | observed | rejected | error. */
  einvoice_status?: string;
  /** Valor resumen (hash del XML firmado) y texto del QR: se fijan al firmar y no cambian. */
  sunat_hash?: string;
  qr_data?: string;
  sunat_code?: string;
  sunat_message?: string;
  einvoice_last_error?: string;
  /** Nota de crédito (tipo 07): motivo SUNAT, texto del motivo y comprobante que corrige. */
  note_reason_code?: string;
  note_reason?: string;
  affected_doc_type?: string;
  affected_number?: string;
  /** Comprobante anulado: la nota de crédito aceptada por SUNAT que lo dejó sin efecto. */
  annulled_by_receipt_id?: number | null;
  annulled_by_number?: string;
  annulled_at?: string | null;
  /** Nota de venta de la que se generó esta boleta/factura. */
  issued_from_receipt_id?: number | null;
  debt_payment_context?: DebtPaymentContext;
  company?: Company;
  linked_payment?: {
    id: number;
    date?: string;
    created_at?: string;
    tax_settlement_id?: number | null;
    tax_settlement?: { id: number; number: string; status: string };
  };
  /** Listados enriquecidos (API) */
  document_kind_label?: string;
  origin_label?: string;
  reconciliation_label?: string;
  effective_tax_settlement_id?: number | null;
  settlement_number?: string;
  settlement_link_status?: string;
  settlement_link_message?: string;
}

export interface SettlementPreviewLine {
  document_id: number;
  concept: string;
  amount: number;
  issue_date: string;
  status: string;
  /** YYYY-MM sugerido para líneas de liquidación. */
  accounting_period?: string;
}

export interface TaxSettlementLine {
  id?: number;
  tax_settlement_id?: number;
  line_type: string;
  document_id?: number | null;
  product_id?: number | null;
  concept: string;
  amount: number;
  sort_order: number;
  /** Periodo contable YYYY-MM (preferido). */
  period_ym?: string | null;
  /** Primer día del mes de period_ym (API legado). */
  period_date?: string | null;
}

export interface TaxSettlement {
  id: number;
  company_id: number;
  number: string;
  issue_date: string;
  /** Periodo de la liquidación YYYY-MM (una por empresa y periodo). */
  liquidation_period?: string;
  period_label?: string;
  period_from?: string | null;
  period_to?: string | null;
  status: string;
  /** "rh" (Recibo por Honorarios, por defecto) o "factura" (Factura/Boleta) — decide qué datos
   * de pago (banco/QR) de FirmConfig se usan en el PDF v2. Editable solo en borrador. */
  payment_document_type?: 'rh' | 'factura';
  closed_at?: string | null;
  notes?: string;
  pdt621_json?: string;
  total_honorarios: number;
  total_impuestos: number;
  total_general: number;
  /** Indica si aún hay saldo pendiente en deudas vinculadas (API; misma lógica que payment-suggestions). */
  can_register_payment?: boolean;
  company?: Company;
  lines?: TaxSettlementLine[];
}

export interface FirmConfig {
  id: number;
  name: string;
  ruc: string;
  address: string;
  phone?: string;
  email?: string;
  logo_url?: string;
  tukifac_api_url?: string;
  tukifac_api_token?: string;
  /** Base ApiPeru.dev, p. ej. https://apiperu.dev (POST /api/ruc) */
  apiperu_base_url?: string;
  apiperu_token?: string;
  /** Línea superior del pie (WhatsApp / contacto) en estado de cuenta */
  statement_whatsapp_notice?: string;
  /** Datos bancarios (cuenta, CCI, titular, Yape, etc.) */
  statement_bank_info?: string;
  /** Observaciones para constancias / recibo (pie de página) */
  statement_payment_observations?: string;
  statement_bank_logo_url?: string;
  statement_payment_qr_url?: string;
  /** Texto bajo el QR; por defecto en PDF «Paga aquí con Yape» */
  statement_payment_qr_caption?: string;
  /** Mismos 5 campos de arriba, pero para liquidaciones con payment_document_type = "factura"
   * (Factura/Boleta) en vez de RH — ver TaxSettlement.payment_document_type. */
  statement_whatsapp_notice_factura?: string;
  statement_bank_info_factura?: string;
  statement_payment_observations_factura?: string;
  statement_bank_logo_url_factura?: string;
  statement_payment_qr_url_factura?: string;
  statement_payment_qr_caption_factura?: string;
  /** true si ya hay clave de operaciones registrada (el hash no se expone). */
  operations_key_configured?: boolean;
  /** JSON colores pastel por dígito 0–9 para claves SOL (p. ej. {"0":"cyan","1":"sky"}). */
  claves_sol_dig_colors_json?: string;
  /** Capturas de buzón SUNAT/SUNAFIL por semana (1–7). */
  mailbox_captures_per_week?: number;
  created_at?: string;
  updated_at?: string;
}

export interface UserRoleBrief {
  id: number;
  code: string;
  name: string;
  /** Área del rol (contabilidad | administracion | estudio); «todas» = Super usuario. */
  area?: string;
}

export interface User {
  id: number;
  name: string;
  username: string;
  email?: string;
  /** Roles RBAC asignados (API). */
  roles?: UserRoleBrief[];
  /** Permisos efectivos (API list/get usuario). */
  permission_codes?: string[];
  active?: boolean;
  dni?: string;
  phone?: string;
  address?: string;
  created_at?: string;
  updated_at?: string;
}

export interface DocumentStatement {
  Document: Document;
  Paid: number;
  Balance: number;
}

export interface AccountLedgerMovement {
  operation_date: string;
  process_date: string;
  type_code: string;
  document_number: string;
  detail: string;
  payment_method: string;
  operation_code: string;
  cargo: number;
  abono: number;
  balance: number;
  /** Solo abonos: id del pago en sistema. */
  payment_id?: number;
  /** Notas internas del pago; no se muestran en la columna Detalle (modal). */
  payment_notes?: string;
}

export interface AccountLedger {
  period_year: number;
  period_month: number;
  period_label: string;
  /** "month" | "date_range"; ausente se trata como mes (compatibilidad). */
  ledger_kind?: 'month' | 'date_range';
  /** yyyy-MM-dd (Lima), solo rango. */
  range_date_from?: string;
  range_date_to?: string;
  saldo_anterior: number;
  total_abonos: number;
  total_cargos: number;
  saldo_final: number;
  movements: AccountLedgerMovement[];
}

export interface CompanyStatement {
  Company: Company;
  Documents: DocumentStatement[];
  Payments: Payment[];
  TotalDocuments: number;
  TotalPayments: number;
  Balance: number;
  ledger?: AccountLedger;
}

export interface DashboardData {
  UsersCount: number;
  CompaniesCount: number;
  DocumentsCount: number;
  PaymentsCount: number;
  TotalDocs: number;
  TotalPays: number;
  GlobalBalance: number;
  MonthlyPayments: MonthlyPaymentStat[];
  TopDebtors: CompanyDebtCard[];
  RecentDocuments: Document[];
  MonthlyPaymentsYear: number;
  YearCollectionPercent: number;
  YearCollectionPercentStr: string;
  YearCollectionDocs: number;
  YearCollectionPayments: number;
  YearCollectionDocsStr: string;
  YearCollectionPaysStr: string;
  DebtCompaniesCount: number;
  TotalDebtAmount: number;
  PendingDocsCount: number;
  OverdueDocsCount: number;
}

/** Panel de cobranza (GET /dashboard/overview). */
export interface FinanceMonthStat {
  month: number;
  label: string;
  billed: number;
  collected: number;
  studio_pct?: number;
}
export interface FinanceAgingBucket {
  key: 'current' | 'lag1' | 'lag2' | 'lag3plus';
  label: string;
  amount: number;
  companies: number;
}
export interface FinanceDebtor {
  company_id: number;
  code: string;
  ruc: string;
  business_name: string;
  trade_name?: string;
  balance: number;
  max_overdue_months: number;
  oldest_open_debt_period?: string;
}
export interface FinanceDueSoon {
  document_id: number;
  company_id: number;
  company: string;
  document_type: string;
  number: string;
  due_date: string;
  days_left: number;
  balance: number;
}
export interface FinanceMovement {
  kind: 'pago' | 'deuda';
  company: string;
  what: string;
  date: string;
  amount: number;
}
export interface FinanceOwnerRow {
  user_id: number;
  name: string;
  balance: number;
  overdue: number;
}
export interface FinanceOverview {
  year: number;
  studio: boolean;
  companies: number;
  documents_count: number;
  payments_count: number;
  year_billed: number;
  year_collected: number;
  year_collection_pct: number;
  prev_year_collection_pct: number;
  studio_year_pct?: number;
  months: FinanceMonthStat[];
  balance: number;
  total_docs: number;
  total_pays: number;
  overdue: number;
  overdue_docs: number;
  due_next_30: number;
  due_next_30_docs: number;
  companies_with_debt: number;
  companies_lag_3_plus: number;
  lag_3_plus_amount: number;
  collected_this_month: number;
  collected_prev_month_to_day: number;
  collected_prev_month_full: number;
  current_day: number;
  days_in_month: number;
  aging: FinanceAgingBucket[];
  debtors: FinanceDebtor[];
  due_soon: FinanceDueSoon[];
  due_soon_total: number;
  movements: FinanceMovement[];
  owners: FinanceOwnerRow[];
}

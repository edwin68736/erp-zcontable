import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { formatInTimeZone } from 'date-fns-tz';
import { dateInputToRFC3339MidnightPeru, peruDateInputFromApiDate } from '../utils/peruDates';
import { companiesService } from '../services/companies';
import { documentsService } from '../services/documents';
import { paymentsService, type PaymentUpsertInput } from '../services/payments';
import { taxSettlementsService, type SettlementPaymentSuggestion } from '../services/taxSettlements';
import { auth } from '../services/auth';
import { P } from '../rbac/codes';
import {
  ensureTukifacSeriesCached,
  getCachedDocumentSeries,
  getCachedSaleNoteSeries,
  pickDefaultSeries,
  seriesOptionLabel,
} from '../services/tukifacSeriesCache';
import type { Company, Document } from '../types/dashboard';
import SearchableSelect from '../components/SearchableSelect';
import TukifacIssueLinksDialog from '../components/TukifacIssueLinksDialog';
import PosReceiptModal from '../components/pos/PosReceiptModal';
import ProductPickerModal from '../components/ProductPickerModal';
import { productLabel, productUnitPrice } from '../components/productPickerUtils';
import PageHeading from '../components/ui/PageHeading';
import Input from '../components/ui/Input';
import { configService } from '../services/config';
import { fiscalReceiptsService } from '../services/fiscalReceipts';
import type { PosSaleDetail } from '../services/posSales';
import { resolveBackendUrl } from '../api/client';
import { parseTukifacReceiptViewLinks, type TukifacReceiptViewLinks } from '../utils/tukifacReceiptLinks';
import { isLocalFiscalReceipt } from '../utils/fiscalReceiptLocal';
import {
  documentBalanceAmount,
  stripLegacyMigrationNotes,
} from '../utils/documentDebtUi';
import { formatAmount } from '../utils/format';
import Alert from '../components/ui/Alert';
import { notify } from '../utils/notify';

function getErrorMessage(e: unknown): string {
  if (!e || typeof e !== 'object') return 'Error al guardar el pago';
  if (!('response' in e)) return 'Error al guardar el pago';
  const maybe = e as { response?: { data?: unknown } };
  const data = maybe.response?.data;
  if (data && typeof data === 'object' && 'error' in data) {
    const msg = (data as { error?: unknown }).error;
    if (typeof msg === 'string' && msg.trim()) return msg;
  }
  return 'Error al guardar el pago';
}

function getComprobanteErrorMessage(e: unknown): string {
  if (!e || typeof e !== 'object') return 'Error al emitir el comprobante';
  if (!('response' in e)) return 'Error al emitir el comprobante';
  const maybe = e as { response?: { data?: unknown } };
  const data = maybe.response?.data;
  if (data && typeof data === 'object' && 'error' in data) {
    const msg = (data as { error?: unknown }).error;
    if (typeof msg === 'string' && msg.trim()) return msg;
  }
  return 'Error al emitir el comprobante';
}

function newManualAllocKey(): string {
  return `alloc-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
}

function truncateText(s: string, max: number): string {
  const t = s.trim();
  if (t.length <= max) return t;
  return `${t.slice(0, max - 1)}…`;
}

/** Periodo contable / servicio YYYY-MM para mostrar en selects de deuda. */
function debtPeriodLabel(d: Document): string {
  return ((d.accounting_period ?? '').trim() || (d.service_month ?? '').trim()) || '';
}

/**
 * Quita sufijos de cantidad duplicados en el texto del concepto (si el monto va aparte en la UI).
 */
function stripConceptQuantityNoise(s: string): string {
  let t = stripLegacyMigrationNotes(s);
  t = t.replace(/\s*[·•]\s*[Cc]ant\.?\s*:?\s*\d+([.,]\d+)?\s*$/u, '');
  t = t.replace(/\s*\(\s*[Cc]ant\.?\s*:?\s*\d+([.,]\d+)?\s*\)\s*$/u, '');
  t = t.replace(/\s*[×x]\s*\d+([.,]\d+)?\s*$/u, '');
  return t.trim();
}

/** Descripción + periodo YYYY-MM solo separados por " - " (sin la palabra «periodo»). */
function joinDebtDescAndPeriod(description: string, periodYm: string): string {
  const d = description.trim();
  const p = periodYm.trim();
  if (d && p) return `${d} - ${p}`;
  if (d) return d;
  if (p) return p;
  return 'Sin descripción';
}

/**
 * Etiqueta en selects de deuda: «descripción - YYYY-MM»; en modo una sola deuda añade « · S/ …» (sin estado ni vencimiento).
 * Número / external_id siguen en searchText para buscar.
 */
function debtSelectLabel(d: Document, opts?: { omitAmount?: boolean }): string {
  const omitAmount = opts?.omitAmount ?? false;
  const descRaw = stripConceptQuantityNoise((d.description ?? '').trim());
  const desc = descRaw ? truncateText(descRaw, 80) : '';
  const period = debtPeriodLabel(d);
  let label = joinDebtDescAndPeriod(desc || 'Sin descripción', period);
  if (!omitAmount) {
    const bal = documentBalanceAmount(d);
    label = `${label} · S/ ${formatAmount(bal)}`;
  }
  return label;
}

function debtSelectSearchText(d: Document): string {
  return [
    d.number,
    d.external_id,
    d.description,
    d.accounting_period,
    d.service_month,
    d.type,
    d.status,
    d.due_date,
  ]
    .filter(Boolean)
    .join(' ');
}

/** Sugerencia desde liquidación: misma regla «concepto - YYYY-MM»; el monto va en el campo numérico. */
function debtSelectLabelFromSuggestion(l: SettlementPaymentSuggestion): string {
  const descRaw = stripConceptQuantityNoise((l.concept ?? '').trim());
  const desc = descRaw ? truncateText(descRaw, 80) : '';
  const py = (l.period_ym ?? '').trim();
  return joinDebtDescAndPeriod(desc || 'Sin descripción', py);
}

function debtSelectSearchTextFromSuggestion(l: SettlementPaymentSuggestion): string {
  return [l.document_number, l.concept, l.period_ym, String(l.document_id)].filter(Boolean).join(' ');
}

/** Línea de imputación manual: una deuda existente (`doc`) o, con `newDebt`, una deuda nueva que se crea al guardar el pago. */
type ManualAllocRow = {
  key: string;
  doc: string;
  amt: string;
  /** Con `productId` la deuda nueva viene del catálogo: su monto es cantidad × precio unitario. */
  newDebt?: { description: string; period: string; productId?: number; qty?: string; unit?: string };
};

/** Monto de una línea de catálogo: cantidad × precio unitario, a 2 decimales (vacío si falta alguno). */
const catalogLineAmount = (qty: string, unit: string): string => {
  const q = Number(qty);
  const u = Number(unit);
  return Number.isFinite(q) && q > 0 && Number.isFinite(u) && u > 0 ? (Math.round(q * u * 100) / 100).toFixed(2) : '';
};

/** ¿La línea tiene deuda (existente o nueva) y monto? */
const isFilledAllocRow = (l: ManualAllocRow): boolean => (l.newDebt ? l.newDebt.description.trim() !== '' : l.doc.trim() !== '') && Number(l.amt) > 0;

/** Tipo de pago inferido en altas: según FIFO, deuda única o líneas manuales con monto. */
function derivePaymentType(
  applyMode: 'single' | 'fifo' | 'manual',
  documentId: string,
  manualAlloc: ManualAllocRow[],
): 'applied' | 'on_account' {
  if (applyMode === 'fifo') return 'applied';
  if (applyMode === 'single') {
    const n = Number(documentId);
    return Number.isFinite(n) && n > 0 ? 'applied' : 'on_account';
  }
  const lines = manualAlloc.filter(isFilledAllocRow);
  return lines.length > 0 ? 'applied' : 'on_account';
}

const PaymentForm = () => {
  const navigate = useNavigate();
  const params = useParams();
  const [searchParams] = useSearchParams();
  const paymentId = params.id ? Number(params.id) : null;
  const isEdit = Boolean(paymentId);
  const taxSettlementIdFromUrl = searchParams.get('tax_settlement_id');

  const canCreate = useMemo(() => auth.hasPermission(P.paymentsCreate), []);
  const canEdit = useMemo(() => auth.hasPermission(P.paymentsUpdate), []);
  // Crear una deuda nueva dentro del pago exige además el permiso de crear deudas.
  const canCreateDebts = useMemo(() => auth.hasPermission(P.documentsCreate), []);
  const canUpsert = isEdit ? canEdit : canCreate;
  const canIssueComprobante = useMemo(
    () => auth.hasPermission(P.paymentsIssueComprobante) || auth.hasPermission(P.paymentsIssueTukifac),
    [],
  );

  const peruvianToday = useMemo(() => formatInTimeZone(new Date(), 'America/Lima', 'yyyy-MM-dd'), []);

  const [companies, setCompanies] = useState<Company[]>([]);
  const [documents, setDocuments] = useState<Document[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState('');
  const [editLocked, setEditLocked] = useState(false);

  const [companyId, setCompanyId] = useState(searchParams.get('company_id') ?? '');
  const [documentId, setDocumentId] = useState(searchParams.get('document_id') ?? '');
  /** Solo edición: tipo guardado en servidor (en altas se usa derivePaymentType). */
  const [loadedPaymentType, setLoadedPaymentType] = useState<'applied' | 'on_account' | null>(null);
  const [loadedCreatedAt, setLoadedCreatedAt] = useState('');
  const [date, setDate] = useState(() => (isEdit ? '' : peruvianToday));
  const [amount, setAmount] = useState('');
  const [discountAmount, setDiscountAmount] = useState('');
  const [method, setMethod] = useState('');
  const [reference, setReference] = useState('');
  const [attachment, setAttachment] = useState('');
  const [description, setDescription] = useState('');
  const [notes, setNotes] = useState('');
  const [applyMode, setApplyMode] = useState<'single' | 'fifo' | 'manual'>('single');
  const [catalogOpen, setCatalogOpen] = useState(false);
  const [manualAlloc, setManualAlloc] = useState<ManualAllocRow[]>([{ key: newManualAllocKey(), doc: '', amt: '' }]);
  /** Pago vinculado a liquidación emitida (precarga imputaciones; se anula si cambia la empresa). */
  const [settlementLink, setSettlementLink] = useState<{ id: number; companyId: number; number: string } | null>(null);
  const [settlementLoadError, setSettlementLoadError] = useState('');
  /** Opciones extra para selects de deuda (id → etiqueta) cuando el listado aún no incluye ese document_id. */
  const [allocDocHints, setAllocDocHints] = useState<Array<{ id: number; label: string; searchText: string }>>([]);
  const settlementLoadedRef = useRef(false);
  const settlementAllowedDocIdsRef = useRef<Set<number>>(new Set());
  const lastSettlementParamRef = useRef<string | null>(null);

  const [tukifacKind, setTukifacKind] = useState<'boleta' | 'factura' | 'sale_note'>('sale_note');
  const [comprobanteSeriesId, setComprobanteSeriesId] = useState('');
  const [seriesRefresh, setSeriesRefresh] = useState(0);
  /** Tras emitir comprobante legacy con URLs externas, enlaces antes de ir al listado. */
  const [tukifacPostSaveLinks, setTukifacPostSaveLinks] = useState<TukifacReceiptViewLinks | null>(null);
  const [issuedReceipt, setIssuedReceipt] = useState<PosSaleDetail | null>(null);
  const [firmBranding, setFirmBranding] = useState<{
    name?: string;
    ruc?: string;
    address?: string;
    phone?: string;
    email?: string;
    logo_url?: string;
    statement_bank_info?: string;
  }>({});

  const effectivePaymentType: 'applied' | 'on_account' = isEdit
    ? (loadedPaymentType ?? 'on_account')
    : derivePaymentType(applyMode, documentId, manualAlloc);

  /**
   * Todo pago nuevo aplicado a deudas emite su comprobante local tras guardarse, venga o no de una liquidación: un pago
   * «libre» (por ejemplo de una deuda liberada al cerrar una liquidación) también debe poder facturarse. Los pagos «a cuenta»
   * no se facturan hasta aplicarse a una deuda.
   */
  const showComprobanteEmision = !isEdit && effectivePaymentType === 'applied' && canIssueComprobante;

  const isFromTaxSettlement = Boolean((taxSettlementIdFromUrl ?? '').trim());
  const hideCompanyField = isFromTaxSettlement && !isEdit;

  const settlementCompanyDisplay = useMemo(() => {
    const id = Number(companyId);
    if (!Number.isFinite(id) || id <= 0) return '—';
    const c = companies.find((x) => x.id === id);
    return c?.business_name?.trim() || `ID ${id}`;
  }, [companies, companyId]);

  const singleDebtSelectOptions = useMemo(() => {
    const fromDocs = documents.map((d) => ({
      value: String(d.id),
      label: debtSelectLabel(d),
      searchText: debtSelectSearchText(d),
    }));
    const seen = new Set(fromDocs.map((o) => o.value));
    const fromHints = allocDocHints
      .filter((h) => !seen.has(String(h.id)))
      .map((h) => ({
        value: String(h.id),
        label: h.label,
        searchText: h.searchText,
      }));
    return [{ value: '', label: 'Selecciona una deuda…' }, ...fromDocs, ...fromHints];
  }, [documents, allocDocHints]);

  const manualDebtSelectOptions = useMemo(() => {
    const fromDocs = documents.map((d) => ({
      value: String(d.id),
      label: debtSelectLabel(d, { omitAmount: true }),
      searchText: debtSelectSearchText(d),
    }));
    const seen = new Set(fromDocs.map((o) => o.value));
    const fromHints = allocDocHints
      .filter((h) => !seen.has(String(h.id)))
      .map((h) => ({
        value: String(h.id),
        label: h.label,
        searchText: h.searchText,
      }));
    return [{ value: '', label: '—' }, ...fromDocs, ...fromHints];
  }, [documents, allocDocHints]);

  const methodOptions = useMemo(() => {
    const base = [
      { value: 'Efectivo', label: 'Efectivo' },
      { value: 'Yape', label: 'Yape' },
      { value: 'Plin', label: 'Plin' },
      { value: 'Transferencia', label: 'Transferencia' },
    ];

    const hasCurrent = method.trim() && base.some((o) => o.value === method.trim());
    return [
      { value: '', label: 'Selecciona…' },
      ...(hasCurrent ? [] : method.trim() ? [{ value: method.trim(), label: method.trim() }] : []),
      ...base,
    ];
  }, [method]);

  const resolveDebtBalance = (docId: string): number => {
    const d = documents.find((x) => String(x.id) === docId);
    if (d) return documentBalanceAmount(d);
    return 0;
  };

  const manualImputationSum = useMemo(
    () =>
      manualAlloc.reduce((s, l) => {
        const a = Number(l.amt);
        return s + (Number.isFinite(a) && a > 0 ? a : 0);
      }, 0),
    [manualAlloc],
  );

  const amountNumForSummary = useMemo(() => {
    const n = Number(amount);
    return Number.isFinite(n) ? n : 0;
  }, [amount]);

  const discountNumForSummary = useMemo(() => {
    const n = Number(discountAmount);
    return Number.isFinite(n) && n > 0 ? n : 0;
  }, [discountAmount]);

  const isLineFullyImputed = (docId: string, amtStr: string): boolean => {
    if (!docId) return false;
    const bal = resolveDebtBalance(docId);
    const amt = Number(amtStr);
    return bal > 0.005 && Number.isFinite(amt) && Math.abs(amt - bal) < 0.02;
  };

  // Una deuda nueva se cobra completa por definición (su monto es el de la deuda).
  const isRowFullyImputed = (l: ManualAllocRow): boolean => (l.newDebt ? Number(l.amt) > 0 : isLineFullyImputed(l.doc, l.amt));

  const canUseDiscount = useMemo(() => {
    if (isEdit || effectivePaymentType !== 'applied' || applyMode === 'fifo') return false;
    if (applyMode === 'manual') {
      const lines = manualAlloc.filter(isFilledAllocRow);
      return lines.length > 0 && lines.every(isRowFullyImputed);
    }
    if (applyMode === 'single' && documentId) {
      const bal = resolveDebtBalance(documentId);
      return bal > 0.005 && Math.abs(amountNumForSummary + discountNumForSummary - bal) < 0.02;
    }
    return false;
  }, [
    isEdit,
    effectivePaymentType,
    applyMode,
    manualAlloc,
    documentId,
    amountNumForSummary,
    discountNumForSummary,
    documents,
    allocDocHints,
  ]);

  const imputationTotalForDiscount = useMemo(() => {
    if (applyMode === 'manual') return manualImputationSum;
    if (applyMode === 'single' && documentId) return resolveDebtBalance(documentId);
    return 0;
  }, [applyMode, manualImputationSum, documentId, documents, allocDocHints]);

  const selectedDebtTotal = useMemo(() => {
    if (applyMode !== 'single' || !documentId) return null;
    const d = documents.find((x) => String(x.id) === documentId);
    if (!d) return null;
    return documentBalanceAmount(d);
  }, [applyMode, documentId, documents]);

  const handleAttachmentFileChange = async (file: File | null) => {
    if (!file) return;
    if (!canUpsert) {
      setError('No tienes permisos para realizar esta acción');
      return;
    }
    try {
      setUploading(true);
      setError('');
      const url = await paymentsService.uploadAttachment(file);
      setAttachment(url);
    } catch (e) {
      console.error(e);
      setError(getErrorMessage(e));
    } finally {
      setUploading(false);
    }
  };

  useEffect(() => {
    void configService.getFirmBranding().then(setFirmBranding).catch(() => undefined);
  }, []);

  useEffect(() => {
    const run = async () => {
      try {
        setLoading(true);
        setError('');

        const [comps, pay] = await Promise.all([
          // Alta: solo empresas activas. Al editar un pago existente se incluyen las inactivas.
          companiesService.list(isEdit ? { status: 'todos' } : {}),
          isEdit && paymentId ? paymentsService.get(paymentId) : Promise.resolve(null),
        ]);

        setCompanies(comps);

        if (pay) {
          const normalizedType = (pay.type ?? '').toLowerCase().trim();
          const hasAlloc = Array.isArray(pay.allocations) && pay.allocations.length > 0;
          if (pay.document_id || normalizedType === 'applied' || hasAlloc) {
            setEditLocked(true);
            setError('No se puede editar un pago aplicado a deudas o con imputaciones');
            return;
          }
          setCompanyId(String(pay.company_id ?? ''));
          setDocumentId(pay.document_id ? String(pay.document_id) : '');
          setLoadedPaymentType(
            pay.type === 'applied' || pay.type === 'on_account' ? pay.type : pay.document_id ? 'applied' : 'on_account',
          );
          setDate(peruDateInputFromApiDate(pay.date));
          setLoadedCreatedAt(pay.created_at ?? '');
          setAmount(Number.isFinite(pay.amount) ? pay.amount.toFixed(2) : '');
          setMethod(pay.method ?? '');
          setReference(pay.reference ?? '');
          setAttachment(pay.attachment ?? '');
          setDescription(pay.description ?? '');
          setNotes(pay.notes ?? '');
        }
      } catch (e) {
        console.error(e);
        setError(isEdit ? 'Error al cargar el pago' : 'Error al cargar datos');
      } finally {
        setLoading(false);
      }
    };

    run();
  }, [isEdit, paymentId]);

  useEffect(() => {
    if (!isEdit) setLoadedPaymentType(null);
    if (!isEdit) setLoadedCreatedAt('');
  }, [isEdit]);

  useEffect(() => {
    const companyIdNum = Number(companyId);
    if (!Number.isFinite(companyIdNum) || companyIdNum <= 0) {
      setDocuments([]);
      return;
    }

    const run = async () => {
      try {
        const list = await documentsService.list({ company_id: String(companyIdNum) });
        setDocuments(list.filter((d) => d.status !== 'pagado' && d.status !== 'anulado'));
      } catch (e) {
        console.error(e);
        setDocuments([]);
      }
    };

    run();
  }, [companyId]);

  useEffect(() => {
    if (isEdit) return;
    const param = taxSettlementIdFromUrl?.trim() ?? '';
    if (lastSettlementParamRef.current !== param) {
      settlementLoadedRef.current = false;
      lastSettlementParamRef.current = param || null;
    }
    if (!param) {
      setAllocDocHints([]);
      setSettlementLoadError('');
      settlementLoadedRef.current = false;
      return;
    }
    if (settlementLoadedRef.current) return;
    const sid = Number(param);
    if (!Number.isFinite(sid) || sid <= 0) return;
    let cancelled = false;
    void (async () => {
      try {
        setSettlementLoadError('');
        const st = await taxSettlementsService.get(sid);
        if (cancelled) return;
        if (st.status !== 'emitida') {
          settlementLoadedRef.current = true;
          notify.warning('Revise los datos', 'No se pueden registrar pagos vinculados a una liquidación en borrador. Emítala primero; puede registrar un pago para la empresa sin ese vínculo.');
          navigate(`/payments/new?company_id=${st.company_id}`, { replace: true });
          return;
        }
        const sug = await taxSettlementsService.paymentSuggestions(sid);
        if (cancelled) return;
        settlementLoadedRef.current = true;
        setCompanyId(String(sug.company_id));
        setApplyMode('manual');
        setSettlementLink({
          id: sid,
          companyId: sug.company_id,
          number: sug.settlement_number?.trim() ?? '',
        });
        if (sug.lines.length > 0) {
          const hintMap = new Map<number, { id: number; label: string; searchText: string }>();
          settlementAllowedDocIdsRef.current = new Set(sug.lines.map((l) => l.document_id));
          for (const l of sug.lines) {
            hintMap.set(l.document_id, {
              id: l.document_id,
              label: debtSelectLabelFromSuggestion(l),
              searchText: debtSelectSearchTextFromSuggestion(l),
            });
          }
          setAllocDocHints([...hintMap.values()]);
          setManualAlloc(
            sug.lines.map((l) => ({
              key: newManualAllocKey(),
              doc: String(l.document_id),
              amt: l.amount.toFixed(2),
            })),
          );
          setAmount(sug.suggested_total.toFixed(2));
          setSettlementLoadError('');
        } else {
          settlementAllowedDocIdsRef.current = new Set();
          setAllocDocHints([]);
          setManualAlloc([{ key: newManualAllocKey(), doc: '', amt: '' }]);
          setAmount('');
          setSettlementLoadError(
            'No hay saldo pendiente en las deudas de esta liquidación. Agregue imputaciones manualmente si corresponde.',
          );
        }
        const refLabel = sug.settlement_number?.trim() ? `Liquidación ${sug.settlement_number.trim()}` : `Liquidación #${sid}`;
        setDescription((d) => (d.trim() ? d : refLabel));
      } catch {
        if (!cancelled) {
          setAllocDocHints([]);
          setSettlementLoadError('No se pudieron cargar las imputaciones desde la liquidación.');
          settlementLoadedRef.current = true;
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [isEdit, taxSettlementIdFromUrl, navigate]);

  useEffect(() => {
    if (!settlementLink) return;
    const cid = Number(companyId);
    // No limpiar si aún no hay empresa en el formulario (evita carrera tras precarga desde liquidación).
    if (!Number.isFinite(cid) || cid <= 0) return;
    if (cid !== settlementLink.companyId) {
      setSettlementLink(null);
      setAllocDocHints([]);
    }
  }, [companyId, settlementLink]);

  useEffect(() => {
    if (!canIssueComprobante || isEdit) return;
    let cancelled = false;
    void ensureTukifacSeriesCached()
      .then(() => {
        if (!cancelled) setSeriesRefresh((n) => n + 1);
      })
      .catch(() => {
        if (!cancelled) setSeriesRefresh((n) => n + 1);
      });
    return () => {
      cancelled = true;
    };
  }, [canIssueComprobante, isEdit]);

  useEffect(() => {
    if (isEdit || !canIssueComprobante || effectivePaymentType !== 'applied') return;
    const rows =
      tukifacKind === 'sale_note' ? getCachedSaleNoteSeries() : getCachedDocumentSeries().filter((r) => {
          const sunat = tukifacKind === 'factura' ? '01' : '03';
          return (r.document_type_id ?? '').trim() === sunat;
        });
    const d = pickDefaultSeries(rows, 'contabilidad');
    setComprobanteSeriesId((prev) => {
      if (prev && rows.some((r) => String(r.id) === prev)) return prev;
      return d ? String(d.id) : '';
    });
  }, [isEdit, canIssueComprobante, tukifacKind, seriesRefresh, effectivePaymentType]);

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (isEdit && editLocked) {
      setError('No se puede editar un pago aplicado a una deuda');
      return;
    }
    if (!canUpsert) {
      setError('No tienes permisos para realizar esta acción');
      return;
    }

    const companyIdNum = Number(companyId);
    const documentIdNum = Number(documentId);
    const amountNum = Number(amount);

    if (!companyIdNum) {
      setError('La empresa es requerida');
      return;
    }

    if (!Number.isFinite(amountNum) || amountNum <= 0) {
      setError('El monto debe ser mayor a 0');
      return;
    }

    if (
      settlementLink &&
      Number(companyId) === settlementLink.companyId &&
      effectivePaymentType === 'on_account'
    ) {
      setError('Este pago está vinculado a una liquidación: debe imputar montos a las deudas (una deuda, FIFO o manual).');
      return;
    }

    if (effectivePaymentType === 'applied') {
      if (applyMode === 'single') {
        if (!documentId || !Number.isFinite(documentIdNum) || documentIdNum <= 0) {
          setError('Seleccione la deuda o use FIFO / manual');
          return;
        }
      }
      const discountNum = Number(discountAmount);
      const hasDiscount = Number.isFinite(discountNum) && discountNum > 0.005;
      if (hasDiscount && !canUseDiscount) {
        setError('El descuento solo puede aplicarse cuando cada imputación cubre el saldo completo de la deuda');
        return;
      }
      if (applyMode === 'manual') {
        const badNew = manualAlloc.find((l) => l.newDebt && Number(l.amt) > 0 && !l.newDebt.description.trim());
        if (badNew || manualAlloc.some((l) => l.newDebt && l.newDebt.description.trim() && !(Number(l.amt) > 0))) {
          setError('Cada deuda nueva requiere descripción y monto mayor a 0');
          return;
        }
        const lines = manualAlloc.filter(isFilledAllocRow).map((l) => ({ amount: Number(l.amt) }));
        if (lines.length === 0) {
          setError('Indique al menos una línea de imputación manual');
          return;
        }
        const sum = lines.reduce((a, l) => a + l.amount, 0);
        if (hasDiscount) {
          if (Math.abs(amountNum + discountNum - sum) > 0.02) {
            setError('El monto pagado más el descuento debe igualar la suma de imputaciones');
            return;
          }
        } else if (Math.abs(sum - amountNum) > 0.02) {
          setError('La suma de imputaciones debe coincidir con el monto del pago');
          return;
        }
      }
      if (applyMode === 'single' && hasDiscount) {
        const bal = resolveDebtBalance(documentId);
        if (Math.abs(amountNum + discountNum - bal) > 0.02) {
          setError('El monto pagado más el descuento debe igualar el saldo de la deuda');
          return;
        }
      }
    }

    const tryIssueAfterCreate = showComprobanteEmision;
    if (tryIssueAfterCreate) {
      const sid = Number(comprobanteSeriesId);
      if (!Number.isFinite(sid) || sid <= 0) {
        setError('Seleccione la serie del comprobante.');
        return;
      }
    }

    const payload: PaymentUpsertInput = {
      company_id: companyIdNum,
      amount: amountNum,
      type: effectivePaymentType,
      date: dateInputToRFC3339MidnightPeru(date),
      method: method.trim() ? method.trim() : undefined,
      reference: reference.trim() ? reference.trim() : undefined,
      attachment: attachment.trim() ? attachment.trim() : undefined,
      description: description.trim() ? description.trim() : undefined,
      notes: notes.trim() ? notes.trim() : undefined,
    };
    const discountNum = Number(discountAmount);
    if (Number.isFinite(discountNum) && discountNum > 0.005) {
      payload.discount_amount = discountNum;
    }

    if (effectivePaymentType === 'applied') {
      if (applyMode === 'fifo') {
        payload.allocation_mode = 'fifo';
      } else if (applyMode === 'manual') {
        payload.allocation_mode = 'manual';
        payload.allocations = manualAlloc.filter(isFilledAllocRow).map((l) =>
          l.newDebt
            ? {
                new_debt: {
                  description: l.newDebt.description.trim(),
                  amount: Number(l.amt),
                  ...(l.newDebt.period.trim() ? { accounting_period: l.newDebt.period.trim() } : {}),
                  ...(l.newDebt.productId ? { product_id: l.newDebt.productId, quantity: Number(l.newDebt.qty) || 1 } : {}),
                },
              }
            : { document_id: Number(l.doc), amount: Number(l.amt) },
        );
      } else if (documentId && Number.isFinite(documentIdNum) && documentIdNum > 0) {
        payload.document_id = documentIdNum;
      }
      if (settlementLink && Number(companyId) === settlementLink.companyId) {
        payload.tax_settlement_id = settlementLink.id;
      }
    }

    try {
      setSaving(true);
      setError('');
      if (isEdit && paymentId) {
        await paymentsService.update(paymentId, payload);
        notify.success('Pago actualizado');
      } else {
        const created = await paymentsService.create(payload);
        notify.success('Pago registrado');
        if (tryIssueAfterCreate) {
          try {
            const issueOut = await paymentsService.issueComprobanteFromPayment(created.id, {
              kind: tukifacKind,
              series_id: Number(comprobanteSeriesId),
              payment_method_type_id: '01',
              payment_destination_id: 'cash',
              payment_reference: method.trim() || reference.trim() || 'Caja',
            });
            notify.success(`Comprobante ${issueOut.receipt.number} emitido`);
            if (isLocalFiscalReceipt(issueOut.receipt.origin)) {
              const detail = await fiscalReceiptsService.getDetail(issueOut.receipt.id);
              setIssuedReceipt(detail);
              return;
            }
            const viewLinks = parseTukifacReceiptViewLinks(issueOut.receipt);
            if (viewLinks) {
              setTukifacPostSaveLinks(viewLinks);
              return;
            }
          } catch (te) {
            console.error(te);
            notify.warning(
              'Pago guardado, sin comprobante',
              `${getComprobanteErrorMessage(te)}. Puede emitirlo desde el listado de pagos con «Emitir comprobante».`,
            );
          }
        }
      }
      navigate('/payments', { replace: true });
    } catch (e2) {
      console.error(e2);
      setError(getErrorMessage(e2));
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div className="space-y-4 w-full min-w-0 max-w-full">
        <div className="rounded-lg border border-slate-200 bg-white px-4 py-6 text-sm text-slate-600">
          <i className="fas fa-spinner fa-spin mr-2"></i> Cargando...
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-3 sm:space-y-4 w-full min-w-0 max-w-full">
      <TukifacIssueLinksDialog
        open={Boolean(tukifacPostSaveLinks)}
        links={tukifacPostSaveLinks}
        onContinue={() => {
          setTukifacPostSaveLinks(null);
          navigate('/payments', { replace: true });
        }}
        continueLabel="Ir al listado de pagos"
      />
      <PosReceiptModal
        open={Boolean(issuedReceipt)}
        receipt={issuedReceipt}
        firm={firmBranding}
        variant="payment"
        onClose={() => {
          setIssuedReceipt(null);
          navigate('/payments', { replace: true });
        }}
      />
      <div className="flex flex-col gap-2.5 sm:flex-row sm:items-start sm:justify-between sm:gap-3">
        <div className="min-w-0 pr-1">
          <PageHeading>{isEdit ? 'Editar pago' : 'Nuevo pago'}</PageHeading>
          {hideCompanyField ? (
            <p className="text-sm font-medium text-slate-800 mt-2">{settlementCompanyDisplay}</p>
          ) : null}
        </div>
        <Link
          to="/payments"
          className="shrink-0 self-start sm:self-auto inline-flex items-center gap-2 px-3 py-2 sm:py-1.5 rounded-lg border border-slate-300 text-xs sm:text-sm font-medium text-slate-700 hover:bg-slate-50 min-h-[44px] sm:min-h-0"
        >
          <i className="fas fa-arrow-left text-xs"></i> Volver al listado
        </Link>
      </div>

      {error ? (
        <Alert variant="error">{error}</Alert>
      ) : null}

      {settlementLoadError ? (
        <div className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-950">{settlementLoadError}</div>
      ) : null}

      {isEdit && editLocked ? (
        <div className="rounded-lg border border-slate-200 bg-white px-4 py-4 text-sm text-slate-600">
          Este pago está aplicado a una deuda. Puedes eliminarlo desde el listado de pagos.
        </div>
      ) : (
      <form onSubmit={handleSubmit} className="flex flex-col gap-4 sm:gap-5">
        {showComprobanteEmision ? (
          <section className="rounded-xl border border-slate-200 bg-white shadow-sm overflow-hidden">
            <div className="px-3 py-4 sm:p-5">
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-y-3 gap-x-3 sm:gap-x-4 items-start">
                <div className="min-w-0">
                  <label htmlFor="tukifac_kind" className="block text-sm font-medium text-slate-700 mb-1">
                    Tipo de comprobante
                  </label>
                  <select
                    id="tukifac_kind"
                    value={tukifacKind}
                    onChange={(ev) => setTukifacKind(ev.target.value as 'boleta' | 'factura' | 'sale_note')}
                    className="w-full px-3 py-2.5 rounded-lg border border-slate-300 text-sm bg-white focus:ring-2 focus:ring-primary-500 focus:border-primary-500 outline-none"
                  >
                    <option value="sale_note">Nota de venta</option>
                    <option value="boleta">Boleta</option>
                    <option value="factura">Factura</option>
                  </select>
                </div>
                <div className="min-w-0">
                  <label htmlFor="comprobante_series" className="block text-sm font-medium text-slate-700 mb-1">
                    Serie
                  </label>
                  <select
                    id="comprobante_series"
                    value={comprobanteSeriesId}
                    onChange={(ev) => setComprobanteSeriesId(ev.target.value)}
                    className="w-full px-3 py-2.5 rounded-lg border border-slate-300 text-sm bg-white focus:ring-2 focus:ring-primary-500 focus:border-primary-500 outline-none"
                  >
                    <option value="">Seleccione…</option>
                    {(tukifacKind === 'sale_note'
                      ? getCachedSaleNoteSeries()
                      : getCachedDocumentSeries().filter(
                          (r) => (r.document_type_id ?? '').trim() === (tukifacKind === 'factura' ? '01' : '03'),
                        )
                    ).map((r) => (
                      <option key={r.id} value={String(r.id)}>
                        {seriesOptionLabel(r)}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
              {showComprobanteEmision ? (
                <p className="text-xs text-slate-500 mt-2">
                  La fecha del pago (más abajo) también se usará como fecha de emisión del comprobante.
                </p>
              ) : null}
            </div>
          </section>
        ) : null}

        {!hideCompanyField ? (
          <section className="rounded-xl border border-slate-200 bg-white shadow-sm overflow-hidden">
            <div className="px-3 py-4 sm:p-5 max-w-xl">
              <SearchableSelect
                id="company_id"
                name="company_id"
                required
                value={companyId}
                onChange={setCompanyId}
                placeholder="Selecciona una empresa…"
                searchPlaceholder="Buscar empresa…"
                options={companies.map((c) => ({ value: String(c.id), label: c.business_name }))}
              />
            </div>
          </section>
        ) : null}

        <div className="flex flex-col gap-3 sm:gap-4 lg:grid lg:grid-cols-12 lg:gap-6 lg:items-stretch">
          <section className="lg:col-span-6 rounded-xl border border-slate-200 bg-white shadow-sm overflow-visible flex flex-col min-w-0">
            <div className="px-3 py-4 sm:p-5 space-y-3 sm:space-y-4 flex-1 flex flex-col">
              <div className="flex flex-wrap gap-x-3 gap-y-2 text-sm">
                <label className="inline-flex items-center gap-2 cursor-pointer">
                  <input type="radio" className="text-primary-600" checked={applyMode === 'single'} onChange={() => setApplyMode('single')} />
                  Una deuda
                </label>
                <label className="inline-flex items-center gap-2 cursor-pointer">
                  <input
                    type="radio"
                    className="text-primary-600"
                    checked={applyMode === 'fifo'}
                    onChange={() => setApplyMode('fifo')}
                  />
                  FIFO
                </label>
                <label className="inline-flex items-center gap-2 cursor-pointer">
                  <input type="radio" className="text-primary-600" checked={applyMode === 'manual'} onChange={() => setApplyMode('manual')} />
                  Manual
                </label>
              </div>
              {settlementLink ? (
                <p className="text-xs text-slate-600 bg-primary-50/60 border border-primary-100 rounded-lg px-3 py-2">
                  Pago vinculado a liquidación {settlementLink.number ? `«${settlementLink.number}»` : `#${settlementLink.id}`}.
                  <span className="block mt-1">
                    <strong>FIFO:</strong> solo deudas ya vinculadas a esta liquidación (más antiguas primero).
                    <strong className="font-semibold"> Una deuda / Manual:</strong> también puede incluir deudas independientes; al guardar se vinculan a la liquidación.
                  </span>
                </p>
              ) : null}
              {applyMode === 'fifo' ? (
                <p className="text-xs text-slate-600 bg-slate-50 border border-slate-100 rounded-lg px-3 py-2">
                  {settlementLink
                    ? 'Se aplicará el monto a las deudas vinculadas a esta liquidación, de la más antigua a la más reciente.'
                    : 'Se aplicará el monto pagado a las deudas abiertas de la empresa, de la más antigua a la más reciente.'}
                </p>
              ) : null}
              {applyMode === 'single' ? (
                <div className="min-w-0">
                  <label htmlFor="document_id" className="block text-sm font-medium text-slate-700 mb-1">
                    Deuda
                  </label>
                  <SearchableSelect
                    id="document_id"
                    name="document_id"
                    value={documentId}
                    disabled={!companyId}
                    onChange={(v) => {
                      setDocumentId(v);
                      const bal = resolveDebtBalance(v);
                      if (bal > 0 && (!amount.trim() || Number(amount) <= 0)) {
                        setAmount(bal.toFixed(2));
                      }
                    }}
                    placeholder="Selecciona una deuda…"
                    searchPlaceholder="Buscar deuda…"
                    options={singleDebtSelectOptions}
                  />
                </div>
              ) : null}
              {applyMode === 'manual' ? (
                <div className="space-y-2">
                  {manualAlloc.map((row, idx) => (
                    <div
                      key={row.key}
                      className={`grid grid-cols-[1fr_2.75rem] gap-x-2 gap-y-2 items-end ${
                        row.newDebt ? '!grid-cols-[minmax(0,1fr)_7rem_2.75rem] rounded-lg border border-primary-200 bg-primary-50/40 p-2' : 'md:grid-cols-[minmax(0,1fr)_7.5rem_auto]'
                      }`}
                    >
                      {row.newDebt ? (
                        <>
                          <div className="col-span-3 min-w-0">
                            <span className="mb-1 inline-flex items-center gap-1 rounded-full bg-primary-100 px-2 py-0.5 text-2xs font-semibold uppercase tracking-wide text-primary-800">
                              <i className="fas fa-plus" aria-hidden /> Nueva deuda
                            </span>
                            <input
                              type="text"
                              maxLength={500}
                              placeholder="Descripción (p. ej. Reposición de clave SOL)"
                              aria-label="Descripción de la nueva deuda"
                              value={row.newDebt.description}
                              onChange={(ev) => {
                                const n = [...manualAlloc];
                                n[idx] = { ...n[idx], newDebt: { ...(n[idx].newDebt as { description: string; period: string }), description: ev.target.value } };
                                setManualAlloc(n);
                              }}
                              className="w-full min-w-0 px-3 py-2.5 md:py-2 rounded-lg border border-slate-300 text-sm"
                            />
                          </div>
                          {row.newDebt.productId ? (
                            <div className="col-span-3 flex flex-wrap items-end gap-3">
                              <label className="text-xs font-medium text-slate-600">
                                Cantidad
                                <input
                                  type="number"
                                  min="0"
                                  step="1"
                                  aria-label="Cantidad del producto"
                                  value={row.newDebt.qty ?? '1'}
                                  onChange={(ev) => {
                                    const n = [...manualAlloc];
                                    const nd = n[idx].newDebt as NonNullable<ManualAllocRow['newDebt']>;
                                    n[idx] = { ...n[idx], newDebt: { ...nd, qty: ev.target.value }, amt: catalogLineAmount(ev.target.value, nd.unit ?? '') };
                                    setManualAlloc(n);
                                  }}
                                  className="mt-1 block w-24 px-2 py-2 rounded-lg border border-slate-300 text-sm text-right tabular-nums"
                                />
                              </label>
                              <label className="text-xs font-medium text-slate-600">
                                Precio unitario
                                <input
                                  type="number"
                                  min="0"
                                  step="0.01"
                                  aria-label="Precio unitario del producto"
                                  value={row.newDebt.unit ?? ''}
                                  onChange={(ev) => {
                                    const n = [...manualAlloc];
                                    const nd = n[idx].newDebt as NonNullable<ManualAllocRow['newDebt']>;
                                    n[idx] = { ...n[idx], newDebt: { ...nd, unit: ev.target.value }, amt: catalogLineAmount(nd.qty ?? '1', ev.target.value) };
                                    setManualAlloc(n);
                                  }}
                                  className="mt-1 block w-32 px-2 py-2 rounded-lg border border-slate-300 text-sm text-right tabular-nums"
                                />
                              </label>
                              <span className="pb-2 text-xs text-slate-500">
                                <i className="fas fa-book mr-1" aria-hidden />
                                Del catálogo · el monto es cantidad × precio
                              </span>
                            </div>
                          ) : null}
                          <input
                            type="month"
                            aria-label="Periodo de la nueva deuda"
                            title="Periodo contable de la deuda (si lo deja vacío se usa el de la liquidación o el mes del pago)"
                            value={row.newDebt.period}
                            onChange={(ev) => {
                              const n = [...manualAlloc];
                              n[idx] = { ...n[idx], newDebt: { ...(n[idx].newDebt as { description: string; period: string }), period: ev.target.value } };
                              setManualAlloc(n);
                            }}
                            className="w-full min-w-0 px-2 py-2.5 md:py-2 rounded-lg border border-slate-300 text-sm"
                          />
                        </>
                      ) : (
                      <div className="col-span-2 min-w-0 md:col-span-1">
                      <SearchableSelect
                        value={row.doc}
                        onChange={(v) => {
                          const n = [...manualAlloc];
                          const bal = resolveDebtBalance(v);
                          n[idx] = {
                            ...n[idx],
                            doc: v,
                            amt: v && bal > 0 ? bal.toFixed(2) : n[idx].amt,
                          };
                          setManualAlloc(n);
                        }}
                        placeholder="Deuda"
                        options={manualDebtSelectOptions}
                      />
                      </div>
                      )}
                      <input
                        type="number"
                        step="0.01"
                        placeholder={row.newDebt ? 'Monto de la deuda' : 'Monto a imputar'}
                        readOnly={!!row.newDebt?.productId}
                        title={row.newDebt?.productId ? 'Se calcula con la cantidad y el precio unitario' : undefined}
                        value={row.amt}
                        onChange={(ev) => {
                          const n = [...manualAlloc];
                          n[idx] = { ...n[idx], amt: ev.target.value };
                          setManualAlloc(n);
                          if (discountAmount && !isRowFullyImputed(n[idx])) {
                            setDiscountAmount('');
                            const sum = n.reduce((s, l) => {
                              const a = Number(l.amt);
                              return s + (Number.isFinite(a) && a > 0 ? a : 0);
                            }, 0);
                            if (sum > 0) setAmount(sum.toFixed(2));
                          }
                        }}
                        className="w-full min-w-0 px-2 py-2.5 md:py-2 rounded-lg border border-slate-300 text-sm text-right tabular-nums"
                      />
                      <button
                        type="button"
                        title="Quitar línea"
                        aria-label="Quitar línea de imputación"
                        disabled={manualAlloc.length <= 1}
                        onClick={() => {
                          if (manualAlloc.length <= 1) return;
                          setManualAlloc(manualAlloc.filter((_, i) => i !== idx));
                        }}
                        className="inline-flex h-11 w-11 md:h-10 md:w-10 shrink-0 items-center justify-center rounded-lg border border-red-200 text-red-600 hover:bg-red-50 hover:border-red-300 disabled:cursor-not-allowed disabled:opacity-35 disabled:hover:bg-transparent"
                      >
                        <i className="fas fa-times text-sm" aria-hidden />
                      </button>
                    </div>
                  ))}
                  <button
                    type="button"
                    className="text-xs font-medium text-primary-700 hover:text-primary-800"
                    onClick={() => setManualAlloc([...manualAlloc, { key: newManualAllocKey(), doc: '', amt: '' }])}
                  >
                    + Añadir línea
                  </button>
                  {canCreateDebts && !isEdit ? (
                    <>
                      {' · '}
                      <button
                        type="button"
                        disabled={!companyId}
                        title={
                          settlementLink
                            ? 'Crea una deuda nueva que se agrega a la liquidación (suma a su total) y se cobra con este pago'
                            : 'Crea una deuda nueva de la empresa y la cobra con este pago'
                        }
                        className="text-xs font-medium text-primary-700 hover:text-primary-800 disabled:cursor-not-allowed disabled:text-slate-400"
                        onClick={() => setManualAlloc([...manualAlloc, { key: newManualAllocKey(), doc: '', amt: '', newDebt: { description: '', period: '' } }])}
                      >
                        + Nueva deuda
                      </button>
                      {' · '}
                      <button
                        type="button"
                        disabled={!companyId}
                        title="Elige un producto o servicio del catálogo: se crea como deuda nueva y se cobra con este pago"
                        className="text-xs font-medium text-primary-700 hover:text-primary-800 disabled:cursor-not-allowed disabled:text-slate-400"
                        onClick={() => setCatalogOpen(true)}
                      >
                        + Producto del catálogo
                      </button>
                    </>
                  ) : null}
                  {manualAlloc.some((l) => l.newDebt) ? (
                    <p className="mt-1 text-xs text-slate-500">
                      {settlementLink
                        ? 'Las deudas nuevas se agregan a la liquidación (su total sube) y quedan cobradas con este pago.'
                        : 'Las deudas nuevas se crean para la empresa y quedan cobradas con este pago. Si anula el pago, la deuda queda pendiente.'}
                    </p>
                  ) : null}
                </div>
              ) : null}

              {!isEdit && effectivePaymentType === 'applied' ? (
                <div className="mt-auto pt-3 border-t border-slate-200">
                  <dl className="space-y-2 text-sm">
                    {applyMode === 'manual' ? (
                      <>
                        <div className="flex flex-wrap justify-between gap-2 py-1.5 border-b border-slate-100">
                          <dt className="text-slate-600">Suma de líneas</dt>
                          <dd className="font-semibold tabular-nums text-slate-900">S/ {formatAmount(manualImputationSum)}</dd>
                        </div>
                        {discountNumForSummary > 0 ? (
                          <div className="flex flex-wrap justify-between gap-2 py-1.5 border-b border-slate-100">
                            <dt className="text-slate-600">Descuento</dt>
                            <dd className="font-semibold tabular-nums text-amber-800">− S/ {formatAmount(discountNumForSummary)}</dd>
                          </div>
                        ) : null}
                        <div className="flex flex-wrap justify-between gap-2 py-1.5 border-b border-slate-100">
                          <dt className="text-slate-600">Monto del pago</dt>
                          <dd className="font-semibold tabular-nums text-slate-900">S/ {formatAmount(amountNumForSummary)}</dd>
                        </div>
                        {discountNumForSummary > 0 ? (
                          Math.abs(manualImputationSum - discountNumForSummary - amountNumForSummary) <= 0.02 ? (
                            <p className="text-xs text-primary-800">Importes alineados (deudas saldadas con descuento).</p>
                          ) : (
                            <p className="text-xs text-amber-900 bg-amber-50 border border-amber-200/80 rounded-lg px-3 py-2">
                              Ajuste el descuento o el monto pagado para que cuadren con la suma de líneas.
                            </p>
                          )
                        ) : Math.abs(manualImputationSum - amountNumForSummary) > 0.02 ? (
                          <p className="text-xs text-amber-900 bg-amber-50 border border-amber-200/80 rounded-lg px-3 py-2">
                            Ajuste las líneas o el monto del pago para que ambos importes coincidan antes de guardar.
                          </p>
                        ) : manualImputationSum > 0 ? (
                          <p className="text-xs text-primary-800">Importes alineados.</p>
                        ) : null}
                      </>
                    ) : null}
                    {applyMode === 'single' && selectedDebtTotal != null ? (
                      <div className="flex flex-wrap justify-between gap-2 py-1.5 border-b border-slate-100">
                        <dt className="text-slate-600">Saldo deuda seleccionada</dt>
                        <dd className="font-semibold tabular-nums text-slate-900">S/ {formatAmount(selectedDebtTotal)}</dd>
                      </div>
                    ) : null}
                    {applyMode === 'single' ? (
                      <div className="flex flex-wrap justify-between gap-2 py-1.5 border-b border-slate-100">
                        <dt className="text-slate-600">Este pago</dt>
                        <dd className="font-semibold tabular-nums text-slate-900">S/ {formatAmount(amountNumForSummary)}</dd>
                      </div>
                    ) : null}
                    {applyMode === 'fifo' ? (
                      <div className="flex flex-wrap justify-between gap-2 py-1.5">
                        <dt className="text-slate-600">Monto a distribuir (FIFO)</dt>
                        <dd className="font-semibold tabular-nums text-slate-900">S/ {formatAmount(amountNumForSummary)}</dd>
                      </div>
                    ) : null}
                  </dl>
                </div>
              ) : null}
            </div>
          </section>

          <section className="lg:col-span-6 rounded-xl border border-slate-200 bg-white shadow-sm overflow-visible flex flex-col min-w-0">
            <div className="px-3 py-4 sm:p-5 space-y-3 sm:space-y-4 flex-1 flex flex-col">
              {isEdit && loadedCreatedAt ? (
                <p className="text-xs text-slate-600 bg-slate-50 border border-slate-100 rounded-lg px-3 py-2">
                  <span className="font-medium text-slate-700">Registrado en el sistema:</span>{' '}
                  {formatInTimeZone(new Date(loadedCreatedAt), 'America/Lima', 'dd/MM/yyyy HH:mm')}
                </p>
              ) : null}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-y-3 gap-x-3 sm:gap-x-4">
                <div className="min-w-0">
                  <label htmlFor="amount" className="block text-sm font-medium text-slate-700 mb-1">
                    Monto pagado
                  </label>
                  <div className="flex items-center rounded-lg border border-slate-300 focus-within:ring-2 focus-within:ring-primary-500 focus-within:border-primary-500">
                    <span className="px-3 text-slate-500 text-sm shrink-0">S/</span>
                    <input
                      type="number"
                      step="0.01"
                      min="0"
                      id="amount"
                      name="amount"
                      required
                      value={amount}
                      onChange={(ev) => {
                        setAmount(ev.target.value);
                        const n = Number(ev.target.value);
                        if (discountAmount && Number.isFinite(n)) {
                          const bal =
                            applyMode === 'single' && documentId
                              ? resolveDebtBalance(documentId)
                              : imputationTotalForDiscount;
                          if (bal > 0 && Math.abs(n + discountNumForSummary - bal) > 0.02) {
                            setDiscountAmount('');
                          }
                        }
                      }}
                      className="w-full min-w-0 px-2 py-2.5 rounded-r-lg outline-none text-sm tabular-nums"
                    />
                  </div>
                  <p className="text-2xs text-slate-500 mt-1.5 leading-snug">
                    {canUseDiscount || discountNumForSummary > 0
                      ? 'Con descuento, el monto cobrado es la suma de líneas menos el descuento.'
                      : 'La suma de líneas debe coincidir con este importe (o cubrir saldos completos para aplicar descuento).'}
                  </p>
                </div>
                {!isEdit && effectivePaymentType === 'applied' && applyMode !== 'fifo' ? (
                  <div className="min-w-0">
                    <label htmlFor="discount_amount" className="block text-sm font-medium text-slate-700 mb-1">
                      Descuento (total)
                    </label>
                    <div className="flex items-center rounded-lg border border-slate-300 focus-within:ring-2 focus-within:ring-primary-500 focus-within:border-primary-500">
                      <span className="px-3 text-slate-500 text-sm shrink-0">S/</span>
                      <input
                        type="number"
                        step="0.01"
                        min="0"
                        id="discount_amount"
                        name="discount_amount"
                        disabled={!canUseDiscount}
                        value={discountAmount}
                        onChange={(ev) => {
                          const raw = ev.target.value;
                          setDiscountAmount(raw);
                          const disc = Number(raw);
                          if (!Number.isFinite(disc) || disc <= 0) {
                            if (imputationTotalForDiscount > 0) {
                              setAmount(imputationTotalForDiscount.toFixed(2));
                            }
                            return;
                          }
                          const total = imputationTotalForDiscount;
                          if (total > 0 && disc < total) {
                            setAmount((total - disc).toFixed(2));
                          }
                        }}
                        className="w-full min-w-0 px-2 py-2.5 rounded-r-lg outline-none text-sm tabular-nums disabled:bg-slate-50 disabled:text-slate-400"
                      />
                    </div>
                    <p className="text-2xs text-slate-500 mt-1.5 leading-snug">
                      {canUseDiscount
                        ? 'Solo cuando cada ítem está imputado al saldo completo.'
                        : 'Disponible cuando las imputaciones cubren el saldo íntegro de cada deuda.'}
                    </p>
                  </div>
                ) : null}
                <div className="min-w-0">
                  <Input
                    type="date"
                    id="date"
                    name="date"
                    label="Fecha del pago"
                    value={date}
                    onChange={(ev) => setDate(ev.target.value)}
                  />
                  <p className="text-2xs text-slate-500 mt-1.5 leading-snug">
                    Día en que el cliente realizó el pago.
                  </p>
                </div>
                <div className="min-w-0">
                  <label htmlFor="method" className="block text-sm font-medium text-slate-700 mb-1">
                    Método
                  </label>
                  <SearchableSelect
                    id="method"
                    name="method"
                    value={method}
                    onChange={setMethod}
                    placeholder="Selecciona…"
                    options={methodOptions}
                  />
                </div>
                <div className="min-w-0">
                  <Input
                    type="text"
                    id="reference"
                    name="reference"
                    label="Referencia"
                    value={reference}
                    onChange={(ev) => setReference(ev.target.value)}
                    placeholder="Operación, recibo…"
                  />
                </div>
              </div>

              <div className="pt-3 mt-0.5 border-t border-slate-100">
                <label htmlFor="attachment" className="block text-sm font-medium text-slate-700 mb-1.5">
                  Comprobante del pago (imagen o PDF)
                </label>
                <div className="space-y-2">
                  <input
                    type="file"
                    accept="image/*,.pdf"
                    disabled={uploading || saving || !canUpsert}
                    onChange={(ev) => handleAttachmentFileChange(ev.target.files?.[0] ?? null)}
                    className="w-full min-w-0 text-sm text-slate-700 file:mr-2 sm:file:mr-4 file:rounded-full file:border-0 file:bg-primary-50 file:px-3 file:py-2.5 sm:file:px-4 sm:file:py-2 file:text-xs sm:file:text-sm file:font-medium file:text-primary-700 hover:file:bg-primary-100"
                  />
                  <input type="hidden" id="attachment" name="attachment" value={attachment} />
                  {uploading ? (
                    <div className="text-xs text-slate-500">
                      <i className="fas fa-spinner fa-spin mr-2"></i> Subiendo…
                    </div>
                  ) : null}
                  {attachment ? (
                    <a
                      href={resolveBackendUrl(attachment)}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center text-xs font-medium text-primary-700 hover:text-primary-800"
                    >
                      <i className="fas fa-paperclip mr-2"></i> Ver adjunto
                    </a>
                  ) : null}
                </div>
              </div>

              {!isEdit && effectivePaymentType === 'on_account' ? (
                <div className="mt-auto pt-3 border-t border-slate-200">
                  <div className="flex justify-between gap-2 text-sm py-1.5 rounded-lg bg-slate-50 px-3 border border-slate-100">
                    <span className="text-slate-600">Anticipo / a cuenta</span>
                    <span className="font-semibold tabular-nums">S/ {formatAmount(amountNumForSummary)}</span>
                  </div>
                </div>
              ) : null}
            </div>
          </section>
        </div>

        <section className="rounded-xl border border-slate-200 bg-white shadow-sm overflow-hidden">
          <div className="px-3 py-4 sm:p-5 space-y-4">
            <div>
              <label htmlFor="payment_description" className="block text-sm font-medium text-slate-700 mb-1">
                Descripción del pago
              </label>
              <p className="text-xs text-slate-500 mb-2">
                Concepto que verá el cliente en el estado de cuenta (ej. nombre del servicio o mes liquidado).
              </p>
              <textarea
                id="payment_description"
                name="description"
                rows={2}
                value={description}
                onChange={(ev) => setDescription(ev.target.value)}
                className="w-full px-3 py-2.5 rounded-lg border border-slate-300 text-sm focus:ring-2 focus:ring-primary-500 focus:border-primary-500 outline-none resize-none min-h-[4.5rem]"
                placeholder="Ej. Honorarios marzo 2026, Plan contable…"
              />
            </div>
            <div>
              <label htmlFor="notes" className="block text-sm font-medium text-slate-700 mb-1">
                Notas internas
              </label>
              <p className="text-xs text-slate-500 mb-2">
                Uso interno; no se muestra en la columna principal del estado de cuenta (solo en «ver más» si hay texto).
              </p>
              <textarea
                id="notes"
                name="notes"
                rows={3}
                value={notes}
                onChange={(ev) => setNotes(ev.target.value)}
                className="w-full px-3 py-2.5 rounded-lg border border-slate-300 text-sm focus:ring-2 focus:ring-primary-500 focus:border-primary-500 outline-none resize-none min-h-[5.5rem]"
                placeholder="Observaciones internas sobre el pago…"
              />
            </div>
          </div>
        </section>

        <footer className="flex flex-col sm:flex-row sm:items-center sm:justify-end gap-3 pt-4 border-t border-slate-200">
          <button
            type="submit"
            disabled={saving || uploading || !canUpsert}
            className="inline-flex w-full sm:w-auto items-center justify-center px-6 py-3 sm:py-2.5 min-h-[48px] sm:min-h-0 rounded-lg bg-primary-600 text-white text-sm font-medium shadow-sm hover:bg-primary-700 focus:outline-none focus:ring-2 focus:ring-offset-1 focus:ring-primary-500 disabled:opacity-60"
          >
            <i className="fas fa-save mr-2 text-xs"></i>
            {saving ? 'Guardando…' : uploading ? 'Subiendo…' : isEdit ? 'Guardar cambios' : 'Registrar pago'}
          </button>
        </footer>
      </form>
      )}

      <ProductPickerModal
        open={catalogOpen}
        onClose={() => setCatalogOpen(false)}
        onPick={(p) => {
          const unit = productUnitPrice(p);
          const unitTxt = unit > 0 ? unit.toFixed(2) : '';
          setManualAlloc((prev) => {
            const row: ManualAllocRow = {
              key: newManualAllocKey(),
              doc: '',
              amt: catalogLineAmount('1', unitTxt),
              newDebt: { description: productLabel(p), period: '', productId: p.id, qty: '1', unit: unitTxt },
            };
            // Si la única línea está vacía, el producto la reemplaza.
            const onlyEmpty = prev.length === 1 && !prev[0].newDebt && !prev[0].doc && !prev[0].amt;
            return onlyEmpty ? [row] : [...prev, row];
          });
          setCatalogOpen(false);
        }}
      />
    </div>
  );
};

export default PaymentForm;

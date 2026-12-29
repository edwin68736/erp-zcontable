import { useCallback, useEffect, useMemo, useState } from 'react';

import { Link, Navigate } from 'react-router-dom';

import ProductPickerModal from '../../components/ProductPickerModal';
import { productLabel, productUnitPrice } from '../../components/productPickerUtils';

import PosLineNoteDialog from '../../components/pos/PosLineNoteDialog';
import PosPaymentSplit, { type PosPaymentRow } from '../../components/pos/PosPaymentSplit';


import { posSalesService, type PosCartLine } from '../../services/posSales';

import type { Company } from '../../types/dashboard';

import type { FiscalSeriesItem } from '../../services/fiscalDocumentSeries';

import { auth } from '../../services/auth';

import { salesPerms } from '../../rbac/areaPermissions';

import PosReceiptModal from '../../components/pos/PosReceiptModal';
import PosSalePreviewModal from '../../components/pos/PosSalePreviewModal';
import { buildPosSaleDraft, localIsoDate, validateDraft } from '../../components/pos/posSaleDraft';
import type { SeriesArea } from '../../services/tukifacSeriesCache';
import PosQuickClientModal from '../../components/pos/PosQuickClientModal';

import { configService } from '../../services/config';

import type { PosSaleDetail } from '../../services/posSales';

import SearchableSelect from '../../components/SearchableSelect';

import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import PageHeading from '../../components/ui/PageHeading';
import { formatAmount } from '../../utils/format';
import Alert from '../../components/ui/Alert';
import { notify } from '../../utils/notify';



const newLineKey = () => `${Date.now()}-${Math.random().toString(36).slice(2)}`;



const newPaymentRow = (amount = ''): PosPaymentRow => ({

  key: newLineKey(),

  method: 'efectivo',

  amount,

  operationNumber: '',

});



const DEFAULT_KIND = 'sale_note' as const;

/** Igual que fiscal_receipt_lines.item_note (varchar 255). */
const ITEM_NOTE_MAX = 255;

const KIND_OPTIONS: { value: 'sale_note' | 'boleta' | 'factura'; label: string }[] = [
  { value: 'sale_note', label: 'Nota de venta' },
  { value: 'boleta', label: 'Boleta' },
  { value: 'factura', label: 'Factura' },
];



type PosSaleProps = {
  /** Área que vende: define las series, el catálogo y las rutas. Administración por defecto. */
  area?: SeriesArea;
};

const PosSale = ({ area = 'administracion' }: PosSaleProps) => {
  const areaName = area === 'administracion' ? 'Administración' : 'Contabilidad';
  const salesPath = area === 'administracion' ? '/administracion/ventas' : '/ventas';

  const sp = salesPerms(area);
  const canEditPrice = auth.hasPermission(sp.linePriceEdit);

  const [companies, setCompanies] = useState<Company[]>([]);

  const [series, setSeries] = useState<FiscalSeriesItem[]>([]);

  const [companyId, setCompanyId] = useState('');

  const [kind, setKind] = useState<'sale_note' | 'boleta' | 'factura'>(DEFAULT_KIND);

  const [seriesId, setSeriesId] = useState('');

  const [lines, setLines] = useState<PosCartLine[]>([]);

  const [pickerOpen, setPickerOpen] = useState(false);

  const [manualDesc, setManualDesc] = useState('');

  const [manualPrice, setManualPrice] = useState('');

  const [manualQty, setManualQty] = useState('1');

  const [paymentRows, setPaymentRows] = useState<PosPaymentRow[]>(() => [newPaymentRow()]);

  const [notes, setNotes] = useState('');

  const [saving, setSaving] = useState(false);

  const [error, setError] = useState('');

  const [issuedReceipt, setIssuedReceipt] = useState<PosSaleDetail | null>(null);

  // Vista previa: foto de la venta tal como está al pulsar el botón (no cambia mientras se mira).
  const [previewDraft, setPreviewDraft] = useState<PosSaleDetail | null>(null);

  // Línea cuya nota se está editando (clave) y el texto en edición.
  const [noteEditKey, setNoteEditKey] = useState<string | null>(null);

  const [clientSearchQuery, setClientSearchQuery] = useState('');
  const [quickClientOpen, setQuickClientOpen] = useState(false);
  const [quickClientSeed, setQuickClientSeed] = useState('');
  const canAddClient = auth.hasPermission(sp.companiesPick);
  const [firm, setFirm] = useState<{
    name?: string;
    ruc?: string;
    address?: string;
    phone?: string;
    email?: string;
    logo_url?: string;
    statement_bank_info?: string;
  }>({});



  const sunatForKind = kind === 'factura' ? '01' : kind === 'boleta' ? '03' : '00';



  const seriesForKind = useMemo(

    // Cada área vende con sus series: solo las suyas, con la «por defecto» primero.
    () =>
      series
        .filter((s) => s.sunat_code === sunatForKind && s.active && (s.area ?? 'contabilidad') === area)
        .sort((a, b) => Number(Boolean(b.is_default)) - Number(Boolean(a.is_default))),

    [series, sunatForKind, area],

  );



  const showSeriesPicker = seriesForKind.length > 1;



  const totals = useMemo(() => {

    let sub = 0;

    let tax = 0;

    let tot = 0;

    for (const ln of lines) {

      const lineTot = Math.round(ln.quantity * ln.unitPrice * 100) / 100;

      const base = Math.round((lineTot / 1.18) * 100) / 100;

      const igv = Math.round((lineTot - base) * 100) / 100;

      sub += base;

      tax += igv;

      tot += lineTot;

    }

    return {

      subtotal: Math.round(sub * 100) / 100,

      tax: Math.round(tax * 100) / 100,

      total: Math.round(tot * 100) / 100,

    };

  }, [lines]);



  const paidSum = useMemo(() => {

    let s = 0;

    for (const r of paymentRows) {

      const n = Number(String(r.amount).replace(',', '.'));

      if (Number.isFinite(n) && n > 0) s += Math.round(n * 100) / 100;

    }

    return Math.round(s * 100) / 100;

  }, [paymentRows]);



  const paymentsMatch = totals.total > 0 && Math.abs(paidSum - totals.total) < 0.02;



  const resetSaleForm = useCallback(() => {

    setLines([]);

    setNoteEditKey(null);

    setNotes('');

    setCompanyId('');

    setKind(DEFAULT_KIND);

    setPaymentRows([newPaymentRow()]);

    setError('');

  }, []);



  useEffect(() => {

    void Promise.all([

      posSalesService.listCompanies(),

      posSalesService.listSeries(),

      configService.getFirmBranding(),

    ])

      .then(([co, ser, branding]) => {

        setCompanies(co);

        setSeries(ser);

        setFirm({
          name: branding.name,
          ruc: branding.ruc,
          address: branding.address,
          phone: branding.phone,
          email: branding.email,
          logo_url: branding.logo_url,
          statement_bank_info: branding.statement_bank_info,
        });

      })

      .catch(() => setError('Error al cargar datos iniciales'));

  }, []);



  useEffect(() => {

    if (seriesForKind.length === 0) {

      setSeriesId('');

      return;

    }

    const match = seriesForKind.find((s) => String(s.id) === seriesId);

    if (!match) {

      setSeriesId(String(seriesForKind[0].id));

    }

  }, [seriesForKind, seriesId]);



  useEffect(() => {

    setPaymentRows((prev) => {

      if (prev.length !== 1) return prev;

      const amt = totals.total > 0 ? totals.total.toFixed(2) : '';

      if (prev[0].amount === amt) return prev;

      return [{ ...prev[0], amount: amt }];

    });

  }, [totals.total]);



  const handleUploadProof = async (key: string, file: File) => {

    setPaymentRows((prev) =>

      prev.map((r) => (r.key === key ? { ...r, proofUploading: true } : r)),

    );

    try {

      const url = await posSalesService.uploadPaymentProof(file);

      setPaymentRows((prev) =>

        prev.map((r) =>

          r.key === key ? { ...r, proofUrl: url, proofFile: file, proofUploading: false } : r,

        ),

      );

    } catch {

      setPaymentRows((prev) =>

        prev.map((r) => (r.key === key ? { ...r, proofUploading: false } : r)),

      );

      setError('No se pudo subir el comprobante de pago');

    }

  };



  const addProduct = (p: import('../../services/products').Product) => {

    const price = productUnitPrice(p);

    setLines((prev) => [

      ...prev,

      {

        key: newLineKey(),

        productId: p.id,

        description: productLabel(p),

        quantity: 1,

        unitPrice: price,

        isManual: false,

      },

    ]);

    setPickerOpen(false);

  };



  const addManual = () => {

    const desc = manualDesc.trim();

    const qty = Number(manualQty);

    const price = Number(manualPrice);

    if (!desc) {

      setError('Indique descripción del ítem manual');

      return;

    }

    if (!Number.isFinite(qty) || qty <= 0 || !Number.isFinite(price) || price < 0) {

      setError('Cantidad y precio inválidos');

      return;

    }

    setLines((prev) => [

      ...prev,

      { key: newLineKey(), description: desc, quantity: qty, unitPrice: price, isManual: true },

    ]);

    setManualDesc('');

    setManualPrice('');

    setManualQty('1');

    setError('');

  };



  const updateLine = (key: string, patch: Partial<PosCartLine>) => {

    setLines((prev) => prev.map((l) => (l.key === key ? { ...l, ...patch } : l)));

  };



  const removeLine = (key: string) => {
    setLines((prev) => prev.filter((l) => l.key !== key));
    if (noteEditKey === key) setNoteEditKey(null);
  };

  const noteLine = noteEditKey ? lines.find((l) => l.key === noteEditKey) : undefined;

  const saveNote = (raw: string) => {
    if (noteEditKey == null) return;
    const note = raw.replace(/\s+/g, ' ').trim().slice(0, ITEM_NOTE_MAX);
    updateLine(noteEditKey, { itemNote: note || undefined });
    setNoteEditKey(null);
  };



  const validatePayments = (): string | null => {

    if (paymentRows.length === 0) return 'Agregue al menos un método de pago';

    for (let i = 0; i < paymentRows.length; i++) {

      const r = paymentRows[i];

      const amt = Number(String(r.amount).replace(',', '.'));

      if (!Number.isFinite(amt) || amt <= 0) return `Pago ${i + 1}: monto inválido`;

    }

    if (!paymentsMatch) {

      const diff = Math.round((totals.total - paidSum) * 100) / 100;

      return diff > 0

        ? `Faltan S/ ${formatAmount(diff)} para igualar el total de la venta`

        : `Los pagos exceden el total en S/ ${formatAmount(Math.abs(diff))}`;

    }

    return null;

  };



  const openPreview = () => {
    const company = companies.find((c) => String(c.id) === companyId) ?? null;
    const problem = validateDraft({ company, lines });
    if (problem) {
      notify.warning('Falta completar la venta', problem);
      return;
    }
    setError('');
    setPreviewDraft(
      buildPosSaleDraft({
        sunatCode: sunatForKind,
        company,
        lines,
        payments: paymentRows
          .map((r) => ({
            method: r.method,
            amount: Number(String(r.amount).replace(',', '.')),
            operationNumber: r.operationNumber,
          }))
          .filter((p) => Number.isFinite(p.amount) && p.amount > 0),
        notes,
        sellerName: auth.getUser()?.name,
        issueDate: localIsoDate(),
      }),
    );
  };

  const emit = async () => {

    const cid = Number(companyId);

    if (!cid) {

      setError('Seleccione el cliente');

      return;

    }

    if (lines.length === 0) {

      setError('Agregue al menos un ítem');

      return;

    }

    const payErr = validatePayments();

    if (payErr) {

      setError(payErr);

      return;

    }

    const sid = seriesForKind.length > 0 ? Number(seriesId || seriesForKind[0].id) : 0;

    if (!sid) {

      setError(`No hay una serie activa de ${areaName} para este tipo de comprobante. Créela en Ajustes → Series y correlativos (área ${areaName}).`);

      return;

    }

    try {

      setSaving(true);

      setError('');

      const rec = await posSalesService.emit({

        area,

        kind,

        company_id: cid,

        series_id: sid,

        lines: lines.map((l) => ({

          product_id: l.productId,

          description: l.description,

          quantity: l.quantity,

          unit_price: l.unitPrice,

          is_manual: l.isManual,

          item_note: l.itemNote?.trim() || undefined,

        })),

        payments: paymentRows.map((r) => ({

          method: r.method,

          amount: Number(String(r.amount).replace(',', '.')),

          operation_number: r.operationNumber.trim() || undefined,

          proof_url: r.proofUrl,

        })),

        notes: notes.trim() || undefined,

      });

      const full = await posSalesService.getDetail(rec.id);

      setIssuedReceipt(full);

      resetSaleForm();

      notify.success(`Emitido ${rec.number}`);

    } catch (e: unknown) {

      const err = e as { response?: { data?: { error?: string } } };

      setError(err.response?.data?.error ?? 'No se pudo emitir el comprobante');

    } finally {

      setSaving(false);

    }

  };



  const companyOptions = useMemo(

    () =>

      companies.map((c) => ({

        value: String(c.id),

        label: `${c.business_name} (${c.ruc})`,

        searchText: `${c.business_name} ${c.ruc}`,

      })),

    [companies],

  );



  if (!auth.hasPermission(sp.emit)) {

    return <Navigate to={`${salesPath}/historial`} replace />;

  }



  return (

    <div className={PAGE_WORKSPACE_CLASS}>

      <div className="flex flex-wrap items-center justify-between gap-3">

        <div>

          <PageHeading hint="Emisión rápida de comprobantes">Nueva venta</PageHeading>

        </div>

        {auth.hasPermission(sp.history) ? (
          <Link to={`${salesPath}/historial`} className="text-sm text-primary-700 font-medium">
            Ver historial →
          </Link>
        ) : null}

      </div>



      {error ? <Alert variant="error">{error}</Alert> : null}



      <div className="grid grid-cols-1 gap-6 xl:grid-cols-12 2xl:gap-8">

        <div className="space-y-4 xl:col-span-8 2xl:col-span-9 min-w-0">

          <section className="rounded-xl border border-slate-200 bg-white p-4 sm:p-5 shadow-sm space-y-3">

            <div className="flex flex-wrap gap-2">

              <button

                type="button"

                onClick={() => setPickerOpen(true)}

                className="px-4 py-2 rounded-lg bg-primary-600 text-white text-sm font-medium"

              >

                <i className="fas fa-search mr-1" /> Buscar producto

              </button>

            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-12 gap-2 border-t pt-3">

              <input

                className="border rounded-lg px-3 py-2 text-sm lg:col-span-6"

                placeholder="Descripción manual"

                value={manualDesc}

                onChange={(e) => setManualDesc(e.target.value)}

              />

              <input

                className="border rounded-lg px-3 py-2 text-sm lg:col-span-2"

                placeholder="Cant."

                value={manualQty}

                onChange={(e) => setManualQty(e.target.value)}

              />

              <input

                className="border rounded-lg px-3 py-2 text-sm lg:col-span-2"

                placeholder="Precio"

                value={manualPrice}

                onChange={(e) => setManualPrice(e.target.value)}

              />

              <button

                type="button"

                onClick={addManual}

                className="px-3 py-2 rounded-lg border bg-primary-600 text-white text-sm font-medium lg:col-span-2"

              >

                + Agregar

              </button>

            </div>

          </section>



          <section className="rounded-xl border border-slate-200 bg-white shadow-sm overflow-hidden">

            <table className="min-w-full w-full text-sm">

              <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">

                <tr>

                  <th className="text-left px-3 py-2">Descripción</th>

                  <th className="text-right px-2 py-2 w-20">Cant.</th>

                  <th className="text-right px-2 py-2 w-24">Precio</th>

                  <th className="text-right px-3 py-2 w-24">Total</th>

                  <th className="w-10" />

                </tr>

              </thead>

              <tbody className="divide-y">

                {lines.map((ln) => (

                  <tr key={ln.key}>

                    <td className="px-3 py-2">

                      {ln.description}

                      {ln.isManual ? (

                        <span className="ml-1 text-2xs text-amber-700 bg-amber-50 px-1 rounded">manual</span>

                      ) : null}

                      <button
                        type="button"
                        onClick={() => setNoteEditKey(ln.key)}
                        title={ln.itemNote ? `Nota: ${ln.itemNote}` : 'Agregar nota a esta línea'}
                        aria-label={ln.itemNote ? 'Editar nota de la línea' : 'Agregar nota a la línea'}
                        aria-haspopup="dialog"
                        className={`ml-1.5 inline-flex h-6 w-6 items-center justify-center rounded-md border align-middle text-xs transition-colors ${
                          ln.itemNote
                            ? 'border-primary-600 bg-primary-600 text-white hover:bg-primary-700'
                            : 'border-primary-200 bg-primary-50 text-primary-700 hover:bg-primary-100'
                        }`}
                      >
                        <i className="fas fa-note-sticky" aria-hidden />
                      </button>

                      {ln.itemNote ? (
                        <span className="mt-0.5 block text-[11px] italic text-slate-500">Nota: {ln.itemNote}</span>
                      ) : null}

                    </td>

                    <td className="px-2 py-2">

                      <input

                        type="number"

                        min={0.01}

                        step="any"

                        className="w-full border rounded px-2 py-1 text-right text-xs"

                        value={ln.quantity}

                        onChange={(e) => updateLine(ln.key, { quantity: Number(e.target.value) || 0 })}

                      />

                    </td>

                    <td className="px-2 py-2">

                      <input

                        type="number"

                        min={0}

                        step="0.01"

                        disabled={!canEditPrice && !ln.isManual}

                        className="w-full border rounded px-2 py-1 text-right text-xs disabled:bg-slate-50"

                        value={ln.unitPrice}

                        onChange={(e) => updateLine(ln.key, { unitPrice: Number(e.target.value) || 0 })}

                      />

                    </td>

                    <td className="px-3 py-2 text-right tabular-nums">

                      {(ln.quantity * ln.unitPrice).toFixed(2)}

                    </td>

                    <td className="px-2 py-2">

                      <button type="button" className="text-red-600 text-xs" onClick={() => removeLine(ln.key)}>

                        ×

                      </button>

                    </td>

                  </tr>

                ))}

              </tbody>

            </table>

            {lines.length === 0 ? (

              <p className="text-sm text-slate-500 text-center py-12 min-h-[200px] flex items-center justify-center">

                Carrito vacío — busque un producto o agregue un ítem manual

              </p>

            ) : null}

          </section>

        </div>



        <div className="space-y-4 xl:col-span-4 2xl:col-span-3 xl:sticky xl:top-4 xl:self-start xl:max-h-[calc(100dvh-2rem)] xl:overflow-y-auto min-w-0">

          <section className="rounded-xl border border-slate-200 bg-white p-4 sm:p-5 shadow-sm space-y-3" aria-label="Procesar pago">

            <h2 className="flex items-center gap-2 text-sm font-bold text-slate-800">
              <i className="fas fa-wallet text-primary-600" aria-hidden />
              Procesar pago
            </h2>

            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">Cliente</label>
              <div className="flex gap-2">
                <div className="min-w-0 flex-1">
                  <SearchableSelect

                    value={companyId}

                    onChange={setCompanyId}

                    options={[{ value: '', label: 'Seleccione cliente…' }, ...companyOptions]}

                    placeholder="Buscar cliente"

                    onQueryChange={setClientSearchQuery}

                    emptyStateAction={
                      canAddClient && clientSearchQuery.trim().length >= 2
                        ? {
                            label: 'Agregar nuevo cliente',
                            onClick: () => {
                              setQuickClientSeed(clientSearchQuery.trim());
                              setQuickClientOpen(true);
                            },
                          }
                        : undefined
                    }
                  />
                </div>
                {canAddClient ? (
                  <button
                    type="button"
                    onClick={() => {
                      setQuickClientSeed('');
                      setQuickClientOpen(true);
                    }}
                    title="Agregar nuevo cliente"
                    className="min-h-[40px] shrink-0 rounded-xl border border-primary-500 px-3 text-xs font-medium text-primary-700 hover:bg-primary-50"
                  >
                    Nuevo
                  </button>
                ) : null}
              </div>
            </div>

            <div>
              <span className="mb-1 block text-xs font-medium text-slate-600">Comprobante</span>
              <div className="grid grid-cols-3 gap-1.5" role="group" aria-label="Tipo de comprobante">
                {KIND_OPTIONS.map((o) => (
                  <button
                    key={o.value}
                    type="button"
                    onClick={() => setKind(o.value)}
                    aria-pressed={kind === o.value}
                    className={`rounded-lg border px-2 py-1.5 text-xs font-medium transition-colors ${
                      kind === o.value
                        ? 'border-primary-600 bg-primary-600 text-white'
                        : 'border-slate-200 bg-white text-slate-700 hover:border-slate-300'
                    }`}
                  >
                    {o.label}
                  </button>
                ))}
              </div>
            </div>

            <div>
              <label className="mb-1 block text-xs font-medium text-slate-600">Serie</label>
              {showSeriesPicker ? (
                <select
                  className="min-h-[42px] w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-mono font-semibold text-slate-800"
                  value={seriesId}
                  onChange={(e) => setSeriesId(e.target.value)}
                >
                  {seriesForKind.map((s) => (
                    <option key={s.id} value={String(s.id)}>
                      {s.series}
                      {s.sends_to_sunat ? ' · SUNAT' : ''} → próx. {s.next_number}
                    </option>
                  ))}
                </select>
              ) : seriesForKind.length === 0 ? (
                <p className="text-xs text-red-600">Sin serie activa de {areaName} para este tipo de comprobante. Créela en Ajustes → Series y correlativos.</p>
              ) : (
                <div className="flex min-h-[42px] items-center rounded-xl border border-slate-200 bg-slate-50/80 px-3 py-2 text-sm font-mono font-semibold text-slate-800">
                  {seriesForKind[0].series}
                  {seriesForKind[0].sends_to_sunat ? <span className="ml-2 font-sans text-xs font-medium text-emerald-700">· SUNAT</span> : null}
                </div>
              )}
            </div>

            <PosPaymentSplit

              rows={paymentRows}

              saleTotal={totals.total}

              onChange={setPaymentRows}

              onUploadProof={handleUploadProof}

            />

            <textarea

              className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm placeholder:text-slate-400 focus:border-primary-400 focus:outline-none focus:ring-2 focus:ring-primary-500/30"

              rows={2}

              placeholder="Notas (opcional)"

              value={notes}

              onChange={(e) => setNotes(e.target.value)}

            />

            {/* La nota de venta no discrimina IGV: los precios ya lo incluyen. */}
            {kind !== 'sale_note' ? (
              <div className="space-y-1 rounded-xl border border-slate-200 bg-slate-50/80 px-3 py-2 text-xs text-slate-500">
                <div className="flex justify-between">
                  <span>Subtotal</span>
                  <span className="tabular-nums">S/ {formatAmount(totals.subtotal)}</span>
                </div>
                <div className="flex justify-between">
                  <span>IGV (18%)</span>
                  <span className="tabular-nums">S/ {formatAmount(totals.tax)}</span>
                </div>
              </div>
            ) : null}

            <button
              type="button"
              disabled={saving || lines.length === 0 || totals.total <= 0}
              onClick={openPreview}
              className="flex w-full items-center justify-center gap-2 rounded-xl border border-amber-300 bg-amber-50 py-2.5 text-sm font-semibold text-amber-900 transition-colors hover:bg-amber-100 disabled:cursor-not-allowed disabled:opacity-50"
            >
              <i className="fas fa-eye" /> Vista previa
            </button>

            <button

              type="button"

              disabled={saving || lines.length === 0 || !paymentsMatch || totals.total <= 0}

              onClick={() => void emit()}

              className="w-full rounded-xl bg-primary-600 py-3 text-sm font-semibold text-white transition-colors hover:bg-primary-700 disabled:cursor-not-allowed disabled:bg-slate-300"

            >

              {saving ? 'Emitiendo…' : `Emitir comprobante · S/ ${formatAmount(totals.total)}`}

            </button>

          </section>

        </div>

      </div>



      <ProductPickerModal open={pickerOpen} onClose={() => setPickerOpen(false)} onPick={addProduct} area={area} />



      <PosReceiptModal

        open={Boolean(issuedReceipt)}

        receipt={issuedReceipt}

        firm={firm}

        variant="post_sale"
        historyPath={`${salesPath}/historial`}

        onClose={() => {

          setIssuedReceipt(null);

        }}

      />

      <PosSalePreviewModal
        open={previewDraft !== null}
        draft={previewDraft}
        firm={firm}
        kindLabel={KIND_OPTIONS.find((o) => o.value === kind)?.label ?? 'Comprobante'}
        onClose={() => setPreviewDraft(null)}
      />

      <PosQuickClientModal
        open={quickClientOpen}
        initialSearch={quickClientSeed}
        onClose={() => setQuickClientOpen(false)}
        onCreated={(c) => {
          setCompanies((prev) => {
            if (prev.some((x) => x.id === c.id)) return prev;
            return [...prev, c].sort((a, b) => a.business_name.localeCompare(b.business_name));
          });
          setCompanyId(String(c.id));
        }}
      />

      {noteLine ? (
        <PosLineNoteDialog
          description={noteLine.description}
          initialNote={noteLine.itemNote ?? ''}
          maxLength={ITEM_NOTE_MAX}
          onSave={saveNote}
          onClose={() => setNoteEditKey(null)}
        />
      ) : null}
    </div>
  );
};

export default PosSale;



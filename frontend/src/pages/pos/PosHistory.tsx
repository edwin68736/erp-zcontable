import { useCallback, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link, Navigate } from 'react-router-dom';
import { saveAs } from 'file-saver';
import { auth } from '../../services/auth';
import { salesPerms } from '../../rbac/areaPermissions';
import PosReceiptModal from '../../components/pos/PosReceiptModal';
import SaleDetailModal from '../../components/pos/SaleDetailModal';
import type { SeriesArea } from '../../services/tukifacSeriesCache';
import CreditNoteDialog from '../../components/CreditNoteDialog';
import EInvoiceStatusBadge from '../../components/EInvoiceStatusBadge';
import { posSalesService, type PosHistoryFilters, type PosSaleDetail } from '../../services/posSales';
import { einvoiceService } from '../../services/einvoice';
import { downloadFiscalReceiptPdf, type ReceiptPdfFormat } from '../../pdf/fiscalReceiptPdf';
import Pagination from '../../components/Pagination';
import Alert from '../../components/ui/Alert';
import { configService } from '../../services/config';
import { PAGE_WORKSPACE_CLASS } from '../../constants/pageLayout';
import PageHeading from '../../components/ui/PageHeading';
import { formatAmount } from '../../utils/format';
import { extractApiErrorMessage } from '../../utils/apiError';
import { notify } from '../../utils/notify';

const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'Todos los estados' },
  { value: 'accepted', label: 'Aceptado por SUNAT' },
  { value: 'observed', label: 'Aceptado con observaciones' },
  { value: 'pending', label: 'Firmando…' },
  { value: 'signed', label: 'Enviado a SUNAT' },
  { value: 'rejected', label: 'Rechazado por SUNAT' },
  { value: 'error', label: 'Con error' },
  { value: 'annulled', label: 'Anulados' },
];

const KIND_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'Todos los tipos' },
  { value: '03', label: 'Boleta' },
  { value: '01', label: 'Factura' },
  { value: '00', label: 'Nota de venta' },
];

const FIELD =
  'rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-800 focus:border-primary-500 focus:outline-none focus:ring-1 focus:ring-primary-500';

type MenuState = { row: PosSaleDetail; top: number; left: number } | null;

type PosHistoryProps = {
  /** Área cuyas ventas se listan. Administración por defecto. */
  area?: SeriesArea;
};

const PosHistory = ({ area = 'administracion' }: PosHistoryProps) => {
  const salesPath = area === 'administracion' ? '/administracion/ventas' : '/ventas';
  const [list, setList] = useState<PosSaleDetail[]>([]);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [pagination, setPagination] = useState({ page: 1, per_page: 20, total: 0, total_pages: 0 });
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  // «Detalle de venta»: estado SUNAT, XML, CDR, anular y datos. El comprobante (PDF) se abre aparte.
  const [detail, setDetail] = useState<PosSaleDetail | null>(null);
  const [receiptView, setReceiptView] = useState<PosSaleDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [filters, setFilters] = useState<PosHistoryFilters>({});
  const [search, setSearch] = useState('');
  const [menu, setMenu] = useState<MenuState>(null);
  const [annul, setAnnul] = useState<PosSaleDetail | null>(null);
  const [firm, setFirm] = useState<{
    name?: string;
    ruc?: string;
    address?: string;
    phone?: string;
    email?: string;
    logo_url?: string;
    statement_bank_info?: string;
  }>({});
  const menuRef = useRef<HTMLDivElement>(null);

  const sp = salesPerms(area);
  const canAnnul = auth.hasPermission(sp.annul);
  const canRetry = auth.hasPermission(sp.retry);

  const load = useCallback(
    async (silent = false) => {
      if (!silent) setLoading(true);
      try {
        const res = await posSalesService.listHistory(page, perPage, filters, area);
        setList(res.items);
        setPagination(res.pagination);
        setLoadError('');
      } catch (e) {
        setLoadError(extractApiErrorMessage(e, 'No se pudo cargar el historial de ventas.'));
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [page, perPage, filters, area],
  );

  useEffect(() => {
    void load();
  }, [load]);

  // La búsqueda por texto espera a que se deje de escribir.
  useEffect(() => {
    const t = window.setTimeout(() => {
      setFilters((f) => (f.q === (search.trim() || undefined) ? f : { ...f, q: search.trim() || undefined }));
      setPage(1);
    }, 350);
    return () => window.clearTimeout(t);
  }, [search]);

  // Mientras SUNAT no responde, el estado se refresca solo.
  const hasInFlight = list.some((r) => r.einvoice_status === 'pending' || r.einvoice_status === 'signed');
  useEffect(() => {
    if (!hasInFlight) return;
    const t = window.setInterval(() => void load(true), 8000);
    return () => window.clearInterval(t);
  }, [hasInFlight, load]);

  useEffect(() => {
    void configService.getFirmBranding().then((f) =>
      setFirm({
        name: f.name,
        ruc: f.ruc,
        address: f.address,
        phone: f.phone,
        email: f.email,
        logo_url: f.logo_url,
        statement_bank_info: f.statement_bank_info,
      }),
    );
  }, []);

  // El menú de una fila se cierra al hacer clic fuera, al desplazarse o con Escape.
  useEffect(() => {
    if (!menu) return;
    const close = () => setMenu(null);
    const onDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) close();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close();
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    window.addEventListener('scroll', close, true);
    window.addEventListener('resize', close);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
      window.removeEventListener('scroll', close, true);
      window.removeEventListener('resize', close);
    };
  }, [menu]);

  const setFilter = (patch: Partial<PosHistoryFilters>) => {
    setFilters((f) => ({ ...f, ...patch }));
    setPage(1);
  };

  const openReceipt = async (id: number, target: 'detail' | 'receipt' = 'detail') => {
    setDetailLoading(true);
    try {
      const full = await posSalesService.getDetail(id);
      if (target === 'receipt') setReceiptView(full);
      else setDetail(full);
    } catch (e) {
      void notify.error('No se pudo abrir el comprobante', extractApiErrorMessage(e, 'Intente de nuevo.'));
    } finally {
      setDetailLoading(false);
    }
  };

  const downloadPdf = async (row: PosSaleDetail, format: ReceiptPdfFormat) => {
    try {
      const full = await posSalesService.getDetail(row.id);
      await downloadFiscalReceiptPdf(full, firm, undefined, format);
    } catch (e) {
      void notify.error('No se pudo generar el PDF', extractApiErrorMessage(e, 'El comprobante aún no está listo.'));
    }
  };

  const downloadFile = async (row: PosSaleDetail, kind: 'xml' | 'cdr') => {
    try {
      saveAs(await einvoiceService.downloadFile(row.id, kind), kind === 'xml' ? `${row.number}.xml` : `R-${row.number}.zip`);
    } catch (e) {
      void notify.error('No se pudo descargar', extractApiErrorMessage(e, 'El archivo aún no está disponible.'));
    }
  };

  const refreshState = async (row: PosSaleDetail) => {
    try {
      await einvoiceService.receiptState(row.id);
      await load(true);
    } catch (e) {
      void notify.error('No se pudo actualizar el estado', extractApiErrorMessage(e, 'Intente de nuevo en unos minutos.'));
    }
  };

  const retrySend = async (row: PosSaleDetail) => {
    try {
      await einvoiceService.retry(row.id);
      notify.success('Reenviado a SUNAT');
      await load(true);
    } catch (e) {
      void notify.error('No se pudo reintentar', extractApiErrorMessage(e, 'Intente de nuevo en unos minutos.'));
    }
  };

  if (!auth.hasPermission(sp.history)) {
    return <Navigate to={salesPath} replace />;
  }

  const hasFilters = Boolean(filters.q || filters.status || filters.kind || filters.dateFrom || filters.dateTo);
  const paymentLabel = (r: PosSaleDetail) => {
    const methods = [...new Set((r.payments ?? []).map((p) => p.method).filter(Boolean))];
    return methods.length ? methods.join(' + ') : r.payment_method || '—';
  };

  const menuItems = (row: PosSaleDetail) => {
    const status = row.einvoice_status ?? '';
    const docType = (row.document_type_id ?? '').trim();
    const electronic = status !== '';
    const accepted = status === 'accepted' || status === 'observed';
    const items: { label: string; onClick: () => void; danger?: boolean; divider?: boolean }[] = [
      { label: 'Ver / imprimir comprobante', onClick: () => void openReceipt(row.id, 'receipt') },
      { label: 'PDF Ticket', onClick: () => void downloadPdf(row, 'ticket'), divider: true },
      { label: 'PDF A4', onClick: () => void downloadPdf(row, 'a4') },
      { label: 'PDF A5', onClick: () => void downloadPdf(row, 'a5') },
    ];
    if (accepted) {
      items.push(
        { label: 'XML firmado', onClick: () => void downloadFile(row, 'xml'), divider: true },
        { label: 'Constancia (CDR)', onClick: () => void downloadFile(row, 'cdr') },
      );
    }
    if (electronic && !row.annulled_by_number) {
      items.push({ label: 'Actualizar estado', onClick: () => void refreshState(row), divider: true });
    }
    if (status === 'error' && canRetry) {
      items.push({ label: 'Reenviar a SUNAT', onClick: () => void retrySend(row) });
    }
    if (canAnnul && accepted && (docType === '01' || docType === '03') && !row.annulled_by_number) {
      items.push({ label: 'Anular con nota de crédito', onClick: () => setAnnul(row), danger: true, divider: true });
    }
    return items;
  };

  return (
    <div className={PAGE_WORKSPACE_CLASS}>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <PageHeading hint={`Ventas emitidas desde el punto de venta de ${area === 'administracion' ? 'Administración' : 'Contabilidad'}`}>Mis comprobantes</PageHeading>
        </div>
        {auth.hasPermission(sp.emit) ? (
          <Link
            to={salesPath}
            className="inline-flex items-center justify-center gap-2 rounded-lg bg-primary-600 px-4 py-2.5 text-sm font-medium text-white shadow-sm hover:bg-primary-700"
          >
            <i className="fas fa-plus text-xs" />
            Nueva venta
          </Link>
        ) : null}
      </div>

      <div className="flex flex-wrap items-end gap-3 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
        <label className="flex min-w-[200px] flex-1 flex-col gap-1 text-xs font-medium text-slate-600">
          Buscar
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Número, cliente o RUC/DNI"
            className={FIELD}
          />
        </label>
        <label className="flex flex-col gap-1 text-xs font-medium text-slate-600">
          Tipo
          <select value={filters.kind ?? ''} onChange={(e) => setFilter({ kind: e.target.value || undefined })} className={FIELD}>
            {KIND_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1 text-xs font-medium text-slate-600">
          Estado
          <select value={filters.status ?? ''} onChange={(e) => setFilter({ status: e.target.value || undefined })} className={FIELD}>
            {STATUS_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1 text-xs font-medium text-slate-600">
          Desde
          <input type="date" value={filters.dateFrom ?? ''} onChange={(e) => setFilter({ dateFrom: e.target.value || undefined })} className={FIELD} />
        </label>
        <label className="flex flex-col gap-1 text-xs font-medium text-slate-600">
          Hasta
          <input type="date" value={filters.dateTo ?? ''} onChange={(e) => setFilter({ dateTo: e.target.value || undefined })} className={FIELD} />
        </label>
        {hasFilters ? (
          <button
            type="button"
            onClick={() => {
              setSearch('');
              setFilters({});
              setPage(1);
            }}
            className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            Limpiar
          </button>
        ) : null}
        <button
          type="button"
          onClick={() => void load()}
          className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          title="Volver a consultar"
        >
          <i className="fas fa-rotate" />
        </button>
      </div>

      {loadError ? <Alert variant="error">{loadError}</Alert> : null}

      <div className="rounded-xl border border-slate-200 bg-white shadow-sm overflow-hidden">
        {loading ? (
          <p className="px-4 py-10 text-center text-sm text-slate-500">
            <i className="fas fa-spinner fa-spin mr-2" />
            Cargando comprobantes…
          </p>
        ) : list.length === 0 ? (
          <p className="px-4 py-12 text-center text-sm text-slate-500">
            {loadError ? 'No se pudo cargar el listado.' : hasFilters ? 'Ningún comprobante coincide con los filtros.' : 'Aún no hay comprobantes emitidos desde el POS.'}
          </p>
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-500">
                  <tr>
                    <th className="text-left px-3 py-3 font-medium">Número</th>
                    <th className="text-left px-3 py-3 font-medium">Cliente</th>
                    <th className="text-left px-3 py-3 font-medium">Fecha</th>
                    <th className="text-right px-3 py-3 font-medium">Total</th>
                    <th className="text-left px-3 py-3 font-medium">Pago</th>
                    <th className="text-left px-3 py-3 font-medium">Registrado por</th>
                    <th className="text-left px-3 py-3 font-medium">Estado SUNAT</th>
                    <th className="text-right px-3 py-3 font-medium">Acciones</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {list.map((r) => (
                    <tr key={r.id} className="hover:bg-slate-50/80">
                      <td className="px-3 py-3 font-mono text-xs text-slate-800 whitespace-nowrap">{r.number}</td>
                      <td className="px-3 py-3 text-slate-800 max-w-[180px] truncate" title={r.customer_name}>
                        {r.customer_name}
                      </td>
                      <td className="px-3 py-3 text-slate-600 whitespace-nowrap">{(r.issue_date ?? '').slice(0, 10)}</td>
                      <td className="px-3 py-3 text-right tabular-nums font-medium text-slate-800 whitespace-nowrap">
                        S/ {formatAmount(Number(r.total))}
                      </td>
                      <td className="px-3 py-3 text-slate-600 whitespace-nowrap">{paymentLabel(r)}</td>
                      <td className="px-3 py-3 text-slate-600 max-w-[130px] truncate" title={r.issued_by_user?.name}>
                        {r.issued_by_user?.name || r.issued_by_user?.username || '—'}
                      </td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <EInvoiceStatusBadge
                          status={r.einvoice_status}
                          annulledBy={r.annulled_by_number}
                          detail={r.sunat_message || r.einvoice_last_error}
                        />
                      </td>
                      <td className="px-3 py-3">
                        <div className="flex items-center justify-end gap-1.5">
                          <button
                            type="button"
                            disabled={detailLoading}
                            className="inline-flex items-center gap-1 rounded-lg border border-primary-200 bg-primary-50 px-3 py-1.5 text-xs font-medium text-primary-800 hover:bg-primary-100 disabled:opacity-50"
                            title="Ver detalle de la venta"
                            aria-label={`Ver detalle de ${r.number}`}
                            onClick={() => void openReceipt(r.id)}
                          >
                            <i className="fas fa-eye" />
                            <span className="hidden xl:inline">Ver detalle</span>
                          </button>
                          <button
                            type="button"
                            aria-label={`Más acciones de ${r.number}`}
                            aria-haspopup="menu"
                            className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-600 hover:bg-slate-50"
                            onClick={(ev) => {
                              const b = ev.currentTarget.getBoundingClientRect();
                              setMenu((m) => (m?.row.id === r.id ? null : { row: r, top: b.bottom + 4, left: Math.max(8, b.right - 208) }));
                            }}
                          >
                            <i className="fas fa-ellipsis-vertical" />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="border-t border-slate-100 px-2 py-2">
              <Pagination
                page={pagination.page || page}
                perPage={pagination.per_page || perPage}
                total={pagination.total ?? 0}
                onPageChange={setPage}
                onPerPageChange={(n) => {
                  setPerPage(n);
                  setPage(1);
                }}
              />
            </div>
          </>
        )}
      </div>

      {menu
        ? createPortal(
            <div
              ref={menuRef}
              role="menu"
              style={{ top: menu.top, left: menu.left }}
              className="fixed z-dialog w-52 overflow-hidden rounded-lg border border-slate-200 bg-white py-1 shadow-lg"
            >
              {menuItems(menu.row).map((it) => (
                <div key={it.label}>
                  {it.divider ? <div className="my-1 border-t border-slate-100" /> : null}
                  <button
                    type="button"
                    role="menuitem"
                    onClick={() => {
                      setMenu(null);
                      it.onClick();
                    }}
                    className={`block w-full px-3 py-2 text-left text-sm hover:bg-slate-50 ${it.danger ? 'text-red-700' : 'text-slate-700'}`}
                  >
                    {it.label}
                  </button>
                </div>
              ))}
            </div>,
            document.body,
          )
        : null}

      <SaleDetailModal
        open={Boolean(detail)}
        receipt={detail}
        onClose={() => {
          setDetail(null);
          void load(true);
        }}
        onViewReceipt={() => setReceiptView(detail)}
        onChanged={() => void load(true)}
      />

      <PosReceiptModal
        open={Boolean(receiptView)}
        receipt={receiptView}
        firm={firm}
        variant="history"
        historyPath={`${salesPath}/historial`}
        onClose={() => setReceiptView(null)}
      />

      {annul ? (
        <CreditNoteDialog
          open
          receiptId={annul.id}
          number={annul.number}
          documentType={(annul.document_type_id ?? '').trim()}
          total={Number(annul.total)}
          onClose={() => setAnnul(null)}
          onIssued={async () => {
            setAnnul(null);
            await load(true);
          }}
        />
      ) : null}
    </div>
  );
};

export default PosHistory;

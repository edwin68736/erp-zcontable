import { useCallback, useEffect, useMemo, useRef, useState, type InputHTMLAttributes, type MouseEvent } from 'react';
import { createPortal } from 'react-dom';
import { auth } from '../../services/auth';
import { P } from '../../rbac/codes';
import Pagination from '../../components/Pagination';
import { PAGE_FILL_CLASS } from '../../constants/pageLayout';
import { solAccessMissing, type SunatAccessTarget } from '../../utils/sunatSol';
import SunatAccessModal from '../../components/finance/SunatAccessModal';
import AccessActionsMenu from '../../components/finance/AccessActionsMenu';
import ManagerBirthdayDialog from '../../components/companies/ManagerBirthdayDialog';
import {
  companyAccessCredentialsService,
  type CompanyAccessCredentialFilterFacets,
  type CompanyAccessCredentialRow,
  type CompanyAccessCredentialUpdateInput,
  type CredentialFilterUserOption,
  type CredentialImportRowError,
} from '../../services/companyAccessCredentials';
import {
  CLAVES_SOL_DIGIT_KEYS,
  getDigRowClass,
  getPaletteSwatch,
  parseDigColorMap,
  type ClavesSolPaletteId,
} from '../../utils/clavesSolDigColors';
import PageHeading from '../../components/ui/PageHeading';
import Alert from '../../components/ui/Alert';
import { notify } from '../../utils/notify';
import { LocalHelperError, openPlame, plameBlockedReason } from '../../utils/localHelper';
import { downloadInstaller } from '../../utils/downloads';

/** Mostrar las columnas Usuario SOL y Clave SOL en la lista (ocultas a propósito; ver showSolColumns). */
const SHOW_SOL_COLUMNS = false;
/**
 * Mostrar las columnas del facturador (Link, Usuario, Contraseña) en la lista. Ocultas a propósito: se entra con
 * Accesos → Facturador, y los datos se siguen viendo y editando en la ventana de la empresa.
 */
const SHOW_FACTURADOR_COLUMNS: boolean = false;

function maskSecret(value: string): string {
  const v = (value ?? '').trim();
  if (!v) return '—';
  return '••••••';
}

/**
 * Campo de clave con ojito para ver lo que se está escribiendo. Arranca oculto; `showAll` es el interruptor general de
 * la lista (Mostrar claves), que lo deja visible.
 */
function SecretInput({
  showAll = false,
  className = '',
  ...rest
}: { showAll?: boolean } & Omit<InputHTMLAttributes<HTMLInputElement>, 'type'>) {
  const [visible, setVisible] = useState(false);
  const shown = visible || showAll;
  return (
    <div className="relative mt-1">
      <input {...rest} type={shown ? 'text' : 'password'} className={`${className.replace(/\bmt-1\b/, '').trim()} pr-10`} />
      <button
        type="button"
        onClick={() => setVisible((v) => !v)}
        disabled={showAll}
        aria-label={shown ? 'Ocultar clave' : 'Mostrar clave'}
        title={shown ? 'Ocultar clave' : 'Mostrar clave'}
        className="absolute inset-y-0 right-0 px-3 text-slate-400 hover:text-slate-700 disabled:opacity-40"
      >
        <i className={`fas ${shown ? 'fa-eye-slash' : 'fa-eye'}`} aria-hidden />
      </button>
    </div>
  );
}

/** Celda con valor copiable al portapapeles (clic). */
function CopyableCredentialCell({
  value,
  cellClass,
  secret = false,
  showSecrets = false,
  mono = false,
  linkStyle = false,
  hint,
}: {
  /** Texto al pasar el mouse (por defecto «Clic para copiar»). */
  hint?: string;
  value: string;
  cellClass: string;
  secret?: boolean;
  showSecrets?: boolean;
  mono?: boolean;
  linkStyle?: boolean;
}) {
  const [copied, setCopied] = useState(false);
  const raw = (value ?? '').trim();

  if (!raw) {
    return <td className={cellClass}>—</td>;
  }

  const display = secret && !showSecrets ? maskSecret(raw) : raw;

  const handleCopy = async (e: MouseEvent<HTMLButtonElement>) => {
    e.preventDefault();
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(raw);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1400);
      notify.success('Copiado al portapapeles');
    } catch {
      notify.error('No se pudo copiar');
    }
  };

  return (
    <td className={cellClass}>
      <button
        type="button"
        onClick={(e) => void handleCopy(e)}
        title={hint ?? 'Clic para copiar'}
        className={`group/copy inline-flex max-w-full items-center gap-1 rounded px-0.5 -mx-0.5 text-left transition-colors hover:bg-black/5 focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-400/60 ${
          mono ? 'font-mono' : ''
        } ${linkStyle ? 'text-indigo-700' : 'text-slate-700'}`}
      >
        <span className="truncate">{copied ? 'Copiado' : display}</span>
        <i
          className={`fas shrink-0 text-2xs ${
            copied ? 'fa-check text-primary-600' : 'fa-copy text-slate-400 opacity-0 group-hover/copy:opacity-100'
          }`}
          aria-hidden
        />
      </button>
    </td>
  );
}

/**
 * Qué falta para el acceso directo a SUNAT ('' si está todo). Sin permiso de ver usuario/clave SOL,
 * esos dos datos llegan vacíos del servidor: ahí manda `sol_configurado` (el acceso lo genera el
 * servidor con la clave guardada, el navegador no la necesita).
 */
function solMissing(row: CompanyAccessCredentialRow): string {
  return solAccessMissing(row);
}

function emptyForm(): CompanyAccessCredentialUpdateInput {
  return {
    dig: '',
    sol_usuario: '',
    sol_clave: '',
    sire_client_id: '',
    sire_client_secret: '',
    bnl_cuenta: '',
    bnl_dni: '',
    bnl_clave_detracciones: '',
    afp_usuario: '',
    afp_clave: '',
    rnp_clave: '',
    facturador_link: '',
    facturador_usuario: '',
    facturador_contrasena: '',
  };
}

function rowToForm(row: CompanyAccessCredentialRow): CompanyAccessCredentialUpdateInput {
  return {
    dig: row.dig ?? '',
    sol_usuario: row.sol_usuario ?? '',
    sol_clave: row.sol_clave ?? '',
    sire_client_id: row.sire_client_id ?? '',
    sire_client_secret: row.sire_client_secret ?? '',
    bnl_cuenta: row.bnl_cuenta ?? '',
    bnl_dni: row.bnl_dni ?? '',
    bnl_clave_detracciones: row.bnl_clave_detracciones ?? '',
    afp_usuario: row.afp_usuario ?? '',
    afp_clave: row.afp_clave ?? '',
    rnp_clave: row.rnp_clave ?? '',
    facturador_link: row.facturador_link ?? '',
    facturador_usuario: row.facturador_usuario ?? '',
    facturador_contrasena: row.facturador_contrasena ?? '',
  };
}

const TH_GROUP =
  'px-2 py-2 text-center text-2xs font-bold uppercase tracking-wide text-white bg-blue-900 border-b border-blue-800';
const TH_COL =
  'px-2 py-2 text-center text-2xs font-semibold uppercase whitespace-nowrap text-white bg-blue-900 border-b border-blue-800';
const TD =
  'px-2 py-2 text-xs text-slate-700 border-b border-slate-100/90 align-top max-w-[10rem] truncate';
const TD_ACTIONS =
  'px-2 py-2 text-xs border-b border-slate-100/90 align-top text-right sticky right-0 shadow-[-4px_0_8px_-4px_rgba(0,0,0,0.06)]';

const FILTER_SECTION =
  'rounded-lg border border-slate-200 bg-slate-50/50 min-w-0 flex flex-col overflow-hidden';

const FILTER_SECTION_TITLE = 'text-2xs font-medium uppercase tracking-wide text-slate-500 px-2 pt-1.5 mb-1 shrink-0';

const FILTER_SECTION_BODY = 'px-2 pb-1.5';

function filterChipClass(active: boolean, variant: 'default' | 'user' = 'default'): string {
  if (variant === 'user') {
    return [
      'max-w-full truncate px-1.5 py-0.5 rounded border text-2xs font-normal leading-snug',
      active
        ? 'border-primary-400 bg-primary-50 text-primary-800'
        : 'border-slate-200/90 bg-white text-slate-600 hover:border-slate-300 hover:bg-slate-50',
    ].join(' ');
  }
  return [
    'min-h-[2.25rem] px-2.5 py-1.5 rounded-md border text-xs font-medium transition',
    'text-center break-words leading-snug',
    active
      ? 'border-primary-500 bg-primary-50 text-primary-900 ring-2 ring-primary-400/50'
      : 'border-slate-200 bg-white text-slate-700 hover:border-slate-300 hover:bg-slate-50',
  ].join(' ');
}

function FilterUserGrid({
  title,
  users,
  selectedId,
  onSelect,
}: {
  title: string;
  users: CredentialFilterUserOption[];
  selectedId: number | null;
  onSelect: (id: number | null) => void;
}) {
  return (
    <div className={`${FILTER_SECTION} flex-1`}>
      <p className={FILTER_SECTION_TITLE}>{title}</p>
      {users.length === 0 ? (
        <p className={`text-2xs text-slate-400 ${FILTER_SECTION_BODY}`}>Sin asignaciones</p>
      ) : (
        <div className={`flex flex-wrap gap-1 ${FILTER_SECTION_BODY}`}>
          {users.map((u) => {
            const active = selectedId === u.user_id;
            const label = (u.username || '').trim() || `#${u.user_id}`;
            return (
              <button
                key={u.user_id}
                type="button"
                className={filterChipClass(active, 'user')}
                onClick={() => onSelect(active ? null : u.user_id)}
              >
                {label}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

export type CompanyAccessCredentialsVariant = 'finance' | 'assistant';

type CompanyAccessCredentialsProps = {
  variant?: CompanyAccessCredentialsVariant;
};

const CompanyAccessCredentials = ({ variant = 'finance' }: CompanyAccessCredentialsProps) => {
  const isAssistantView = variant === 'assistant';
  // Usuario y Clave SOL: solo Administrador, Supervisor y Super usuario. Sin el permiso, el servidor
  // ni siquiera los envía (llegan vacíos); el usuario entra a SUNAT con el acceso directo.
  const canSeeSol = useMemo(() => auth.hasPermission(P.companyCredentialsSolView), []);
  // Las columnas Usuario/Clave SOL de la lista están ocultas: el acceso directo ya funciona y, si falla, su ventana muestra
  // las claves (con copiar y el login de SUNAT) a quien tiene permiso de verlas. Se siguen viendo y editando en el formulario.
  const showSolColumns = SHOW_SOL_COLUMNS && canSeeSol;
  // Asistente: solo ve sus propias empresas, así que la columna "Asistente" sería siempre él mismo.
  // Se reconoce por permisos (en el frontend no está el rol): puede figurar como asistente de una
  // empresa pero no como supervisor.
  const isAsistente = useMemo(
    () => auth.hasPermission(P.companiesAssignAssistant) && !auth.hasPermission(P.companiesAssignSupervisor),
    [],
  );
  const showAssistantCol = !isAsistente;
  const solGroupCols = 2 + (showSolColumns ? 2 : 0) + (showAssistantCol ? 1 : 0) + 1;
  const totalCols = 3 + solGroupCols + 1 + 3 + 2 + 1 + (SHOW_FACTURADOR_COLUMNS ? 3 : 0) + 1;
  // Ver las claves de empresas INACTIVAS requiere un permiso propio (por defecto solo el Super usuario; se asigna por rol).
  const canSeeInactive = useMemo(() => !isAssistantView && auth.hasPermission(P.companyCredentialsInactiveView), [isAssistantView]);
  const [onlyInactive, setOnlyInactive] = useState(false);
  // Las empresas inactivas se consultan en solo lectura: no se editan credenciales ni se entra a SUNAT con ellas.
  const canManage = useMemo(
    () => !isAssistantView && !onlyInactive && auth.hasPermission(P.companyCredentialsManage),
    [isAssistantView, onlyInactive],
  );
  const canImport = useMemo(
    () => !isAssistantView && auth.hasPermission(P.companyCredentialsImport),
    [isAssistantView],
  );
  // Asistente → Empresas: registrar el gerente y su fecha de nacimiento (alimenta Administración → Cumpleaños).
  const canEditManager = useMemo(() => isAssistantView && auth.hasPermission(P.companiesManagerUpdate), [isAssistantView]);
  const [managerRow, setManagerRow] = useState<CompanyAccessCredentialRow | null>(null);

  const [q, setQ] = useState('');
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [filterAssistantId, setFilterAssistantId] = useState<number | null>(null);
  const [filterSupervisorId, setFilterSupervisorId] = useState<number | null>(null);
  const [filterDig, setFilterDig] = useState<string | null>(null);
  const [facets, setFacets] = useState<CompanyAccessCredentialFilterFacets | null>(null);
  const [facetsLoading, setFacetsLoading] = useState(true);
  const [digColorMap, setDigColorMap] = useState<Record<string, ClavesSolPaletteId>>(() => parseDigColorMap());
  const [rows, setRows] = useState<CompanyAccessCredentialRow[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const [editOpen, setEditOpen] = useState(false);
  const [editRow, setEditRow] = useState<CompanyAccessCredentialRow | null>(null);
  const [form, setForm] = useState<CompanyAccessCredentialUpdateInput>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [showSecrets, setShowSecrets] = useState(false);

  const [importOpen, setImportOpen] = useState(false);
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importErrors, setImportErrors] = useState<CredentialImportRowError[]>([]);
  const [importUnmatched, setImportUnmatched] = useState<string[]>([]);
  const [importValidatedOk, setImportValidatedOk] = useState(false);
  const [importRowCount, setImportRowCount] = useState(0);
  const [importBanner, setImportBanner] = useState('');
  const [importBannerKind, setImportBannerKind] = useState<'info' | 'success' | 'warning' | 'error'>('info');
  const [importValidateLoading, setImportValidateLoading] = useState(false);
  const [importCommitLoading, setImportCommitLoading] = useState(false);
  const [sunatModal, setSunatModal] = useState<{ row: CompanyAccessCredentialRow; target: SunatAccessTarget } | null>(null);
  // Llave (validar clave SOL) y enchufe (generar credenciales de API) en curso, por empresa.
  const [apiBusy, setApiBusy] = useState<Record<number, 'validate' | 'generate'>>({});
  const canGenerateApi = useMemo(() => auth.hasPermission(P.companyCredentialsSireEdit), []);

  const tableScrollRef = useRef<HTMLDivElement>(null);
  // Al cambiar de página o de filtro la lista se ve desde la primera fila.
  useEffect(() => {
    tableScrollRef.current?.scrollTo({ top: 0 });
  }, [page, perPage, filterAssistantId, filterSupervisorId, filterDig, onlyInactive]);

  /** Ingreso directo a SUNAT, Pagos o SUNAFIL con la clave SOL de la fila (pestaña nueva, ver utils/sunatSol.ts). */
  const handleOpenSunat = (row: CompanyAccessCredentialRow, target: SunatAccessTarget = 'sunat') => {
    const missing = solMissing(row);
    if (missing) {
      notify.warning('Faltan datos', `${row.business_name || 'La empresa'} no tiene ${missing} cargado: complételo con "Editar".`);
      return;
    }
    setSunatModal({ row, target });
  };

  /**
   * PLAME es una aplicación de escritorio: el navegador no puede abrirla, así que se lo pide al auxiliar de ZContable instalado en
   * esta PC (utils/localHelper), que la abre, escribe RUC, usuario y clave SOL y pulsa «Acceder».
   */
  const plameOpening = useRef(false);
  const handleOpenPlame = async (row: CompanyAccessCredentialRow) => {
    const name = row.business_name || 'La empresa';
    const blocked = plameBlockedReason(row);
    if (blocked) {
      notify.warning('No se puede abrir PLAME', `${name}: ${blocked}.`);
      return;
    }
    if (plameOpening.current) return;
    plameOpening.current = true;
    const loading = notify.loading('Abriendo PLAME…', 'No use el teclado ni el mouse hasta que termine.');
    try {
      await openPlame({ ruc: row.ruc, usuario: row.sol_usuario, clave: row.sol_clave });
      loading.close();
      void notify.success('PLAME abierto', name);
    } catch (e) {
      loading.close();
      const err = e as LocalHelperError;
      if (err.code === 'unreachable') {
        const download = await notify.confirm({
          title: 'Falta el auxiliar de ZContable',
          message:
            'Para abrir PLAME desde aquí hay que instalar una sola vez el auxiliar de ZContable en esta PC (y tener PLAME instalado).\n\nSi ya lo instaló y no responde, permita el acceso a la red local si el navegador lo pregunta y reinícielo desde el menú Inicio.',
          confirmLabel: 'Descargar el auxiliar',
          cancelLabel: 'Cerrar',
          icon: 'info',
        });
        if (download) downloadInstaller('ZContableHelper.exe');
      } else if (err.code === 'layout' && err.message.includes('(1000×750)')) {
        // Ese texto solo lo dan los auxiliares anteriores a la 1.1.1, que solo reconocían pantallas con escala 125 %.
        const download = await notify.confirm({
          title: 'Actualice el auxiliar de ZContable',
          message:
            'El auxiliar instalado en esta PC no reconoce PLAME con el tamaño de esta pantalla. Cierre PLAME, descargue la versión nueva y ábrala: reemplaza a la anterior.',
          confirmLabel: 'Descargar el auxiliar',
          cancelLabel: 'Cerrar',
          icon: 'info',
        });
        if (download) downloadInstaller('ZContableHelper.exe');
      } else if (err.code === 'plame_not_installed') {
        notify.warning('PLAME no está instalado', 'No se encontró PDT_PLAME.exe en esta PC. Instale el PDT PLAME de SUNAT y vuelva a intentar.');
      } else {
        notify.error('No se pudo abrir PLAME', err.message || 'Inténtelo de nuevo.');
      }
    } finally {
      plameOpening.current = false;
    }
  };

  const setBusy = (id: number, kind: 'validate' | 'generate' | null) =>
    setApiBusy((prev) => {
      const next = { ...prev };
      if (kind) next[id] = kind;
      else delete next[id];
      return next;
    });

  const apiErrorMessage = (row: CompanyAccessCredentialRow, e: unknown) => {
    const err = e as { message?: string; attempts_left?: number };
    const left = typeof err.attempts_left === 'number' && err.attempts_left > 0 ? ` Quedan ${err.attempts_left} intento(s) automático(s).` : '';
    return `${row.business_name || 'La empresa'}: ${err.message || 'No se pudo completar la acción.'}${left}`;
  };

  /** Llave: prueba la clave SOL con SUNAT. Si la acepta, la fila queda validada y se habilita el enchufe. */
  const handleValidateSol = async (row: CompanyAccessCredentialRow) => {
    const missing = solMissing(row);
    if (missing) {
      notify.warning('Faltan datos', `${row.business_name || 'La empresa'} no tiene ${missing} cargado: complételo con "Editar".`);
      return;
    }
    setBusy(row.company_id, 'validate');
    try {
      await companyAccessCredentialsService.validateSol(row.company_id);
      setRows((prev) => prev.map((r) => (r.company_id === row.company_id ? { ...r, sol_validada: true } : r)));
      notify.success('Clave SOL validada', `${row.business_name || 'La empresa'}: SUNAT aceptó la clave SOL. Ya puede generar sus credenciales de API.`);
    } catch (e) {
      setRows((prev) => prev.map((r) => (r.company_id === row.company_id ? { ...r, sol_validada: false } : r)));
      notify.fromMessage('error', apiErrorMessage(row, e));
    } finally {
      setBusy(row.company_id, null);
    }
  };

  /** Enchufe: el servidor entra a SOL, crea o completa la aplicación de API SUNAT y guarda el ID y la clave. */
  const handleGenerateApi = async (row: CompanyAccessCredentialRow) => {
    setBusy(row.company_id, 'generate');
    try {
      const res = await companyAccessCredentialsService.generateApiCredentials(row.company_id);
      const what = res.created
        ? 'Se creó la aplicación de API en SUNAT'
        : res.updated
          ? 'Se completó la aplicación de API existente en SUNAT'
          : 'La aplicación de API ya estaba completa en SUNAT';
      const warn = res.warnings?.length ? ` Aviso: ${res.warnings.join(' ')}` : '';
      notify.success('Credenciales de API listas', `${row.business_name || 'La empresa'}: ${what} y se guardó su Client ID y Secret.${warn}`);
      void load();
    } catch (e) {
      notify.fromMessage('error', apiErrorMessage(row, e));
    } finally {
      setBusy(row.company_id, null);
    }
  };

  const importBannerClass =
    importBannerKind === 'success'
      ? 'text-sm text-primary-900 bg-primary-50 border border-primary-200 px-3 py-2 rounded-lg'
      : importBannerKind === 'error'
        ? 'text-sm text-red-900 bg-red-50 border border-red-200 px-3 py-2 rounded-lg'
        : importBannerKind === 'warning'
          ? 'text-sm text-amber-900 bg-amber-50 border border-amber-200 px-3 py-2 rounded-lg'
          : 'text-sm text-slate-700 bg-slate-50 border border-slate-200 px-3 py-2 rounded-lg';

  const hasActiveFilters = isAssistantView
    ? filterDig != null
    : filterAssistantId != null || filterSupervisorId != null || filterDig != null;

  const loadFacets = useCallback(async () => {
    try {
      setFacetsLoading(true);
      const data = await companyAccessCredentialsService.filterFacets(onlyInactive ? 'inactivo' : undefined);
      setFacets(data);
      setDigColorMap(parseDigColorMap(data.claves_sol_dig_colors_json));
    } catch (e) {
      console.error(e);
    } finally {
      setFacetsLoading(false);
    }
  }, [onlyInactive]);

  const load = useCallback(async (opts?: { page?: number }) => {
    const targetPage = opts?.page ?? page;
    try {
      setLoading(true);
      setError('');
      const res = await companyAccessCredentialsService.list({
        q: q.trim().length >= 2 ? q.trim() : undefined,
        page: targetPage,
        per_page: perPage,
        assistant_user_id: filterAssistantId ?? undefined,
        supervisor_user_id: filterSupervisorId ?? undefined,
        dig: filterDig ?? undefined,
        status: onlyInactive ? 'inactivo' : undefined,
      });
      setRows(res.data ?? []);
      setTotal(res.total ?? 0);
    } catch (e) {
      console.error(e);
      setError('No se pudo cargar el listado de claves.');
    } finally {
      setLoading(false);
    }
  }, [q, page, perPage, filterAssistantId, filterSupervisorId, filterDig, onlyInactive]);

  const clearFilters = () => {
    if (!isAssistantView) {
      setFilterAssistantId(null);
      setFilterSupervisorId(null);
    }
    setFilterDig(null);
    setPage(1);
  };

  const handlePageChange = (nextPage: number) => {
    setPage(nextPage);
  };

  const handlePerPageChange = (nextPerPage: number) => {
    setPerPage(nextPerPage);
    setPage(1);
  };

  useEffect(() => {
    void loadFacets();
  }, [loadFacets]);

  useEffect(() => {
    void load();
  }, [load]);

  const openEdit = (row: CompanyAccessCredentialRow) => {
    setEditRow(row);
    setForm(rowToForm(row));
    setShowSecrets(false);
    setEditOpen(true);
  };

  const closeEdit = () => {
    setEditOpen(false);
    setEditRow(null);
    setForm(emptyForm());
  };

  const handleSave = async () => {
    if (!editRow || !canManage) return;
    try {
      setSaving(true);
      await companyAccessCredentialsService.update(editRow.company_id, form);
      showToast('success', 'Credenciales guardadas.');
      closeEdit();
      void load();
    } catch (e) {
      console.error(e);
      notify.error('No se pudo guardar');
    } finally {
      setSaving(false);
    }
  };

  const closeImportModal = () => {
    setImportOpen(false);
    setImportFile(null);
    setImportErrors([]);
    setImportUnmatched([]);
    setImportValidatedOk(false);
    setImportRowCount(0);
    setImportBanner('');
    setImportBannerKind('info');
  };

  const showToast = (type: 'success' | 'error', message: string) => {
    window.setTimeout(() => {
      notify.fromMessage(type, message);
    }, 150);
  };

  useEffect(() => {
    if (!editOpen && !importOpen) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key !== 'Escape') return;
      if (editOpen) closeEdit();
      else if (importOpen) closeImportModal();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [editOpen, importOpen]);

  const handleDownloadTemplate = async () => {
    try {
      await companyAccessCredentialsService.downloadImportTemplate();
      notify.success('Plantilla descargada');
    } catch (e) {
      console.error(e);
      notify.error('No se pudo descargar la plantilla');
    }
  };

  const handleValidateImport = async () => {
    if (!importFile) {
      setImportBannerKind('warning');
      setImportBanner('Seleccione un archivo Excel (.xlsx).');
      return;
    }
    if (!importFile.name.toLowerCase().endsWith('.xlsx')) {
      setImportBannerKind('warning');
      setImportBanner('El archivo debe ser Excel .xlsx.');
      return;
    }
    try {
      setImportValidateLoading(true);
      setImportBanner('');
      setImportValidatedOk(false);
      const res = await companyAccessCredentialsService.importValidate(importFile);
      setImportRowCount(res.row_count ?? 0);
      setImportErrors(res.errors ?? []);
      setImportUnmatched(res.unmatched_rucs ?? []);
      if (res.ok) {
        setImportValidatedOk(true);
        const unmatchedN = res.unmatched_count ?? res.unmatched_rucs?.length ?? 0;
        const matched = Math.max(0, (res.row_count ?? 0) - unmatchedN);
        if (matched === 0 && (res.row_count ?? 0) > 0) {
          setImportBannerKind('warning');
          setImportBanner(
            'Ningún RUC del archivo coincide con empresas del estudio. Revise los RUC o elimine la fila de ejemplo de la plantilla.',
          );
        } else {
          setImportBannerKind('success');
          setImportBanner(
            `Validación correcta: ${matched} empresa(s) se actualizarán al importar.${
              unmatchedN > 0 ? ` ${unmatchedN} RUC no registrado(s) se omitirán.` : ''
            }`,
          );
        }
      } else {
        setImportBannerKind('error');
        setImportBanner('Hay errores en el archivo. Corríjalos y vuelva a validar.');
      }
    } catch (e: unknown) {
      console.error(e);
      setImportValidatedOk(false);
      const ax = e as { response?: { data?: { error?: string; errors?: CredentialImportRowError[] } } };
      if (ax.response?.data?.errors?.length) setImportErrors(ax.response.data.errors);
      setImportBannerKind('error');
      setImportBanner(ax.response?.data?.error ?? 'No se pudo validar el archivo.');
    } finally {
      setImportValidateLoading(false);
    }
  };

  const handleCommitImport = async () => {
    if (!importFile || !importValidatedOk) return;
    try {
      setImportCommitLoading(true);
      setImportBanner('');
      const res = await companyAccessCredentialsService.importCommit(importFile);
      const unmatched = res.unmatched_rucs ?? [];
      const updated = res.updated ?? 0;
      setImportUnmatched(unmatched);

      if (updated === 0) {
        setImportBannerKind('warning');
        setImportBanner(
          unmatched.length > 0
            ? 'No se actualizó ninguna empresa: todos los RUC del archivo no están registrados en el estudio.'
            : 'No se actualizó ninguna empresa. Verifique el archivo y que la hoja se llame «Claves».',
        );
        return;
      }

      closeImportModal();
      setPage(1);
      await load({ page: 1 });
      const msg = `Se actualizaron ${updated} empresa(s).${
        unmatched.length > 0 ? ` ${unmatched.length} RUC no registrado(s) se omitieron.` : ''
      }`;
      showToast('success', msg);
    } catch (e: unknown) {
      console.error(e);
      const ax = e as { response?: { data?: { error?: string; errors?: CredentialImportRowError[] } } };
      if (ax.response?.data?.errors?.length) {
        setImportErrors(ax.response.data.errors);
        setImportValidatedOk(false);
      }
      setImportBannerKind('error');
      setImportBanner(ax.response?.data?.error ?? 'No se pudo importar.');
    } finally {
      setImportCommitLoading(false);
    }
  };

  return (
    <div className={PAGE_FILL_CLASS}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <PageHeading hint={isAssistantView ? 'Empresas asignadas a su alcance operativo.' : undefined}>
          {isAssistantView ? 'Empresas' : 'Claves sol y accesos'}
        </PageHeading>
        {canImport ? (
          <button
            type="button"
            onClick={() => setImportOpen(true)}
            className="inline-flex items-center justify-center gap-2 px-3 py-1.5 rounded-lg border border-primary-300 bg-white text-primary-800 text-sm font-medium shadow-sm hover:bg-primary-50"
          >
            <i className="fas fa-file-excel text-xs" aria-hidden />
            Importar Excel
          </button>
        ) : null}
      </div>

      <div className="overflow-hidden">
        {hasActiveFilters ? (
          <div className="flex justify-end px-2 pt-1.5">
            <button
              type="button"
              onClick={clearFilters}
              className="text-xs font-medium text-primary-700 hover:text-primary-900 hover:underline"
            >
              Limpiar filtros
            </button>
          </div>
        ) : null}
        {facetsLoading ? (
          <p className="text-xs text-slate-500 px-2 py-2">
            <i className="fas fa-spinner fa-spin mr-1" aria-hidden />
            Cargando filtros…
          </p>
        ) : (
          <div
            className={
              isAssistantView
                ? 'w-full'
                : 'grid grid-cols-1 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] gap-2 items-stretch'
            }
          >
            {!isAssistantView ? (
              <>
                <FilterUserGrid
                  title="Asistentes"
                  users={facets?.assistants ?? []}
                  selectedId={filterAssistantId}
                  onSelect={(id) => {
                    setFilterAssistantId(id);
                    setPage(1);
                  }}
                />
                <FilterUserGrid
                  title="Supervisores"
                  users={facets?.supervisors ?? []}
                  selectedId={filterSupervisorId}
                  onSelect={(id) => {
                    setFilterSupervisorId(id);
                    setPage(1);
                  }}
                />
              </>
            ) : null}
            <div
              className={`${FILTER_SECTION} ${isAssistantView ? 'w-full flex-1 min-w-0' : 'w-full sm:w-[11rem] shrink-0'}`}
            >
              <p className={FILTER_SECTION_TITLE}>Dígitos</p>
              <div
                className={
                  isAssistantView
                    ? `flex flex-nowrap gap-1.5 ${FILTER_SECTION_BODY}`
                    : `grid grid-cols-5 gap-1 ${FILTER_SECTION_BODY}`
                }
              >
                {CLAVES_SOL_DIGIT_KEYS.map((key) => {
                  const active = filterDig === key;
                  const swatch = getPaletteSwatch(digColorMap[key] ?? 'slate');
                  return (
                    <button
                      key={key}
                      type="button"
                      title={`Dígito ${key}`}
                      className={[
                        'flex items-center justify-center rounded border font-bold font-mono text-slate-800',
                        isAssistantView ? 'h-8 min-w-0 flex-1 text-xs' : 'h-7 w-full text-2xs',
                        swatch,
                        active
                          ? 'ring-2 ring-primary-500 ring-offset-1 border-primary-500'
                          : 'border-slate-300/70 hover:brightness-95',
                      ].join(' ')}
                      onClick={() => {
                        setFilterDig(active ? null : key);
                        setPage(1);
                      }}
                    >
                      {key}
                    </button>
                  );
                })}
              </div>
            </div>
          </div>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-3 bg-white rounded-xl border border-slate-200 px-3 py-2 shadow-sm">
        <div className="flex-1 min-w-[200px]">
          <input
            type="text"
            aria-label="Buscar empresa"
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              setPage(1);
            }}
            className="w-full px-3 py-1.5 rounded-lg border border-slate-300 text-sm outline-none focus:ring-2 focus:ring-primary-500"
            placeholder="Buscar por RUC o razón social (mín. 2 caracteres)…"
          />
        </div>
        {canSeeInactive ? (
          <label className="inline-flex items-center gap-2 text-sm text-slate-600 cursor-pointer select-none shrink-0" title="Muestra únicamente las empresas inactivas (requiere el permiso 'Ver claves de empresas inactivas')">
            <input
              type="checkbox"
              checked={onlyInactive}
              onChange={(e) => {
                setOnlyInactive(e.target.checked);
                setFilterAssistantId(null);
                setFilterSupervisorId(null);
                setPage(1);
              }}
              className="rounded border-slate-300 text-primary-600"
            />
            Solo empresas inactivas
          </label>
        ) : null}
        <label className="inline-flex items-center gap-2 text-sm text-slate-600 cursor-pointer select-none shrink-0">
          <input
            type="checkbox"
            checked={showSecrets}
            onChange={(e) => setShowSecrets(e.target.checked)}
            className="rounded border-slate-300 text-primary-600"
          />
          Mostrar contraseñas
        </label>
        <div
          className="flex shrink-0 items-baseline gap-2 rounded-lg border border-slate-200 bg-slate-50/80 px-3 py-1"
          aria-live="polite"
        >
          <p className="text-2xs font-semibold uppercase tracking-wide text-slate-500">Empresas</p>
          <p className="text-base font-semibold text-slate-800 tabular-nums leading-tight">
            {loading ? '—' : total}
          </p>
        </div>
      </div>

      {error ? (
        <Alert variant="error">{error}</Alert>
      ) : null}

      <div className="page-fill-body bg-white rounded-xl border border-slate-200 shadow-sm overflow-clip">
        {/* Panel de desplazamiento propio: los títulos de columna quedan arriba y solo se mueven las filas. */}
        <div ref={tableScrollRef} className="page-fill-scroll overflow-x-auto">
          <table className="min-w-[1500px] w-full text-left border-collapse">
            <thead className="sticky top-0 z-20">
              <tr>
                <th colSpan={3} className={TH_GROUP}>
                  Columnas generales
                </th>
                <th colSpan={solGroupCols} className={TH_GROUP}>
                  Claves SOL
                </th>
                <th rowSpan={2} className={`${TH_COL} min-w-[11rem]`}>
                  Accesos
                </th>
                <th colSpan={3} className={TH_GROUP}>
                  Banco de la Nación (detracciones)
                </th>
                <th colSpan={2} className={TH_GROUP}>
                  AFP Net
                </th>
                <th colSpan={1} className={TH_GROUP}>
                  RNP
                </th>
                {SHOW_FACTURADOR_COLUMNS ? (
                  <th colSpan={3} className={TH_GROUP}>
                    Facturador
                  </th>
                ) : null}
                <th rowSpan={2} className={`${TH_COL} sticky right-0 bg-blue-900 shadow-[-4px_0_8px_-4px_rgba(0,0,0,0.08)]`}>
                  Acciones
                </th>
              </tr>
              <tr>
                <th className={TH_COL}>N°</th>
                <th className={TH_COL}>Cod</th>
                <th className={TH_COL}>Dig</th>
                <th className={TH_COL}>Razón social</th>
                <th className={TH_COL}>RUC</th>
                {showSolColumns ? (
                  <>
                    <th className={TH_COL}>Usuario</th>
                    <th className={TH_COL}>Clave</th>
                  </>
                ) : null}
                {showAssistantCol ? <th className={TH_COL}>Asistente</th> : null}
                <th className={TH_COL}>Supervisor</th>
                <th className={TH_COL}>Cta</th>
                <th className={TH_COL}>DNI</th>
                <th className={TH_COL}>Clave detr.</th>
                <th className={TH_COL}>Usuario</th>
                <th className={TH_COL}>Clave AFP</th>
                <th className={TH_COL}>Clave RNP</th>
                {SHOW_FACTURADOR_COLUMNS ? (
                  <>
                    <th className={TH_COL}>Link</th>
                    <th className={TH_COL}>Usuario</th>
                    <th className={TH_COL}>Contraseña</th>
                  </>
                ) : null}
              </tr>
            </thead>
            <tbody>
              {loading && rows.length === 0 ? (
                <tr>
                  <td colSpan={totalCols} className="px-4 py-8 text-center text-slate-500 text-sm">
                    <i className="fas fa-spinner fa-spin mr-2" aria-hidden />
                    Cargando…
                  </td>
                </tr>
              ) : rows.length === 0 ? (
                <tr>
                  <td colSpan={totalCols} className="px-4 py-8 text-center text-slate-500 text-sm">
                    No hay empresas para mostrar.
                  </td>
                </tr>
              ) : (
                rows.map((row, index) => {
                  const rowBg = getDigRowClass(row.dig, digColorMap);
                  const rowNum = (page - 1) * perPage + index + 1;
                  return (
                  <tr key={row.company_id} className={`group ${rowBg}`}>
                    <td className={`${TD} text-center text-slate-500 tabular-nums w-10`}>{rowNum}</td>
                    <td className={`${TD} font-mono`}>{row.code || '—'}</td>
                    <td className={TD}>{row.dig || '—'}</td>
                    <CopyableCredentialCell
                      value={row.business_name}
                      cellClass={`${TD} max-w-[12rem] font-medium`}
                      hint={`Clic para copiar la razón social: ${row.business_name}`}
                    />
                    <CopyableCredentialCell value={row.ruc} cellClass={`${TD} whitespace-nowrap`} mono />
                    {showSolColumns ? (
                      <>
                        <CopyableCredentialCell value={row.sol_usuario} cellClass={TD} />
                        <CopyableCredentialCell
                          value={row.sol_clave}
                          cellClass={TD}
                          secret
                          showSecrets={showSecrets}
                        />
                      </>
                    ) : null}
                    {showAssistantCol ? <td className={`${TD} text-center`}>{row.assistant_username || '—'}</td> : null}
                    <td className={`${TD} text-center`}>{row.supervisor_username || '—'}</td>
                    <td className="px-2 py-2 text-xs border-b border-slate-100/90 align-top whitespace-nowrap">
                      <div className="flex items-center justify-center gap-1">
                        <AccessActionsMenu row={row} solMissing={solMissing(row)} onOpenSunat={handleOpenSunat} onOpenPlame={(r) => void handleOpenPlame(r)} />
                        {(() => {
                          const missing = solMissing(row);
                          const busy = apiBusy[row.company_id];
                          const validated = Boolean(row.sol_validada);
                          const base =
                            'inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full ring-1 text-xs transition focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-400 disabled:cursor-not-allowed disabled:opacity-60';
                          return (
                            <>
                              <button
                                type="button"
                                onClick={() => void handleValidateSol(row)}
                                disabled={Boolean(missing) || Boolean(busy)}
                                title={
                                  missing
                                    ? `Falta ${missing}: complételo con "Editar"`
                                    : validated
                                      ? 'La clave SOL ya fue aceptada por SUNAT (clic para volver a probar)'
                                      : 'Validar la clave SOL con SUNAT'
                                }
                                aria-label={`Validar la clave SOL de ${row.business_name || 'la empresa'}`}
                                className={`${base} ${validated ? 'bg-emerald-50 text-emerald-700 ring-emerald-300 hover:bg-emerald-100' : 'bg-white text-slate-500 ring-slate-200 hover:bg-slate-50'}`}
                              >
                                <i className={`fas ${busy === 'validate' ? 'fa-spinner fa-spin' : 'fa-key'}`} aria-hidden />
                              </button>
                              {canGenerateApi ? (
                                (() => {
                                  // Gris: falta validar la clave SOL. Ámbar: validada pero aún sin credenciales de API.
                                  // Verde: la empresa ya tiene sus credenciales de API guardadas (conectada).
                                  const connected = Boolean(row.sire_configurado);
                                  const plugClass = connected
                                    ? 'bg-emerald-500 text-white ring-emerald-500 hover:bg-emerald-600'
                                    : validated
                                      ? 'bg-amber-400 text-white ring-amber-400 hover:bg-amber-500'
                                      : 'bg-white text-slate-400 ring-slate-200';
                                  const plugTitle = !validated
                                    ? connected
                                      ? 'Conectada: ya tiene credenciales de API. Valide la clave SOL (llave) para volver a leerlas'
                                      : 'Primero valide la clave SOL (botón de la llave)'
                                    : connected
                                      ? 'Conectada: ya tiene credenciales de API SUNAT (clic para volver a leerlas)'
                                      : 'Falta conectar: clic para generar las credenciales de API SUNAT';
                                  return (
                                    <button
                                      type="button"
                                      onClick={() => void handleGenerateApi(row)}
                                      disabled={!validated || Boolean(busy)}
                                      title={plugTitle}
                                      aria-label={`${connected ? 'Credenciales de API conectadas' : 'Generar credenciales de API'} de ${row.business_name || 'la empresa'}`}
                                      className={`${base} ${plugClass}`}
                                    >
                                      <i className={`fas ${busy === 'generate' ? 'fa-spinner fa-spin' : 'fa-plug'}`} aria-hidden />
                                    </button>
                                  );
                                })()
                              ) : null}
                            </>
                          );
                        })()}
                      </div>
                    </td>
                    <CopyableCredentialCell value={row.bnl_cuenta} cellClass={TD} mono />
                    <CopyableCredentialCell value={row.bnl_dni} cellClass={TD} mono />
                    <CopyableCredentialCell
                      value={row.bnl_clave_detracciones}
                      cellClass={TD}
                      secret
                      showSecrets={showSecrets}
                    />
                    <CopyableCredentialCell value={row.afp_usuario} cellClass={TD} />
                    <CopyableCredentialCell
                      value={row.afp_clave}
                      cellClass={TD}
                      secret
                      showSecrets={showSecrets}
                    />
                    <CopyableCredentialCell
                      value={row.rnp_clave}
                      cellClass={TD}
                      secret
                      showSecrets={showSecrets}
                    />
                    {SHOW_FACTURADOR_COLUMNS ? (
                      <>
                        <CopyableCredentialCell value={row.facturador_link} cellClass={TD} linkStyle />
                        <CopyableCredentialCell value={row.facturador_usuario} cellClass={TD} />
                        <CopyableCredentialCell
                          value={row.facturador_contrasena}
                          cellClass={TD}
                          secret
                          showSecrets={showSecrets}
                        />
                      </>
                    ) : null}
                    <td className={`${TD_ACTIONS} ${rowBg}`}>
                      {canEditManager ? (
                        <button
                          type="button"
                          title={
                            row.manager_birth_date
                              ? `Gerente: ${row.manager_name || 'sin nombre'} · nació el ${row.manager_birth_date.split('-').reverse().join('/')}`
                              : 'Registrar gerente y fecha de nacimiento'
                          }
                          onClick={() => setManagerRow(row)}
                          className={`mr-1.5 inline-flex items-center px-2.5 py-1 rounded-full border text-xs font-medium hover:bg-slate-50 ${
                            row.manager_birth_date ? 'border-emerald-200 text-emerald-700' : 'border-slate-200 text-slate-700'
                          }`}
                        >
                          <i className="fas fa-cake-candles mr-1" aria-hidden />
                          Gerente
                        </button>
                      ) : null}
                      <button
                        type="button"
                        title={canManage ? 'Editar credenciales' : 'Ver credenciales'}
                        onClick={() => openEdit(row)}
                        className="inline-flex items-center px-2.5 py-1 rounded-full border border-slate-200 text-xs font-medium text-slate-700 hover:bg-slate-50"
                      >
                        <i className={`fas ${canManage ? 'fa-pen' : 'fa-eye'} mr-1`} aria-hidden />
                        {canManage ? 'Editar' : 'Ver'}
                      </button>
                    </td>
                  </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
        <div className="shrink-0 px-4 sm:px-6 py-2 border-t border-slate-100">
          <Pagination
            page={page}
            perPage={perPage}
            total={total}
            onPageChange={handlePageChange}
            onPerPageChange={handlePerPageChange}
          />
        </div>
      </div>

      {managerRow ? (
        <ManagerBirthdayDialog
          open
          companyId={managerRow.company_id}
          businessName={managerRow.business_name}
          managerName={managerRow.manager_name ?? ''}
          managerBirthDate={managerRow.manager_birth_date ?? ''}
          onClose={() => setManagerRow(null)}
          onSaved={(v) =>
            setRows((prev) => prev.map((r) => (r.company_id === managerRow.company_id ? { ...r, manager_name: v.manager_name, manager_birth_date: v.manager_birth_date } : r)))
          }
        />
      ) : null}

      {editOpen && editRow
        ? createPortal(
            <div className="fixed inset-0 z-dialog flex items-end sm:items-center justify-center p-0 sm:p-4">
              <button
                type="button"
                className="absolute inset-0 bg-slate-900/40 backdrop-blur-sm"
                onClick={closeEdit}
                aria-label="Cerrar"
              />
              <div
                role="dialog"
                aria-modal="true"
                className="relative bg-white rounded-t-2xl sm:rounded-2xl shadow-2xl border border-slate-200 max-w-2xl w-full max-h-[min(90vh,100dvh)] overflow-y-auto flex flex-col"
              >
            <div className="px-6 py-4 border-b border-slate-100 flex items-start justify-between gap-3">
              <div>
                <h3 className="text-lg font-semibold text-slate-800">
                  {canManage ? 'Editar' : 'Ver'} credenciales
                </h3>
                <p className="text-sm text-slate-500 mt-0.5">
                  {editRow.business_name} · <span className="font-mono">{editRow.ruc}</span> · Cod{' '}
                  {editRow.code}
                </p>
              </div>
              <button type="button" onClick={closeEdit} className="text-slate-400 hover:text-slate-600" aria-label="Cerrar">
                <i className="fas fa-times" aria-hidden />
              </button>
            </div>
            <div className="px-6 py-4 space-y-6">
              <fieldset className="space-y-3">
                <legend className="text-xs font-bold uppercase text-slate-500">Columnas generales</legend>
                <label className="block text-sm">
                  <span className="text-slate-600">Dig</span>
                  <input
                    type="text"
                    disabled={!canManage}
                    value={form.dig}
                    onChange={(e) => setForm((f) => ({ ...f, dig: e.target.value }))}
                    className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                  />
                </label>
              </fieldset>

              <fieldset className="space-y-3">
                <legend className="text-xs font-bold uppercase text-slate-500">Claves SOL</legend>
                <p className="text-xs text-slate-500">
                  Asistente: {editRow.assistant_username || '—'} · Supervisor: {editRow.supervisor_username || '—'}
                </p>
                {/* Usuario/Clave SOL solo con permiso de verlos (sin él llegan vacíos del servidor y,
                    al guardar, el servidor conserva los guardados). */}
                {canSeeSol ? (
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <label className="block text-sm sm:col-span-2">
                    <span className="text-slate-600">Usuario SOL</span>
                    <input
                      type="text"
                      disabled={!canManage}
                      value={form.sol_usuario}
                      onChange={(e) => setForm((f) => ({ ...f, sol_usuario: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                  <label className="block text-sm sm:col-span-2">
                    <span className="text-slate-600">Clave SOL</span>
                    <SecretInput
                      showAll={showSecrets}
                      disabled={!canManage}
                      value={form.sol_clave}
                      onChange={(e) => setForm((f) => ({ ...f, sol_clave: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                  {form.sol_usuario.trim().length > 8 || form.sol_clave.trim().length > 12 ? (
                    <p className="sm:col-span-2 -mt-1 text-xs text-amber-700" role="status">
                      SUNAT solo admite usuario de 8 caracteres y clave de hasta 12.
                      {form.sol_usuario.trim().length > 8 ? ' El usuario tiene de más.' : ''}
                      {form.sol_clave.trim().length > 12 ? ' La clave tiene de más.' : ''} Revise que no se haya copiado un carácter extra.
                    </p>
                  ) : null}
                  <p className="sm:col-span-2 mt-1 text-xs font-semibold uppercase text-slate-500">
                    API SUNAT · SIRE (Herramientas → SIRE)
                  </p>
                  <p className="sm:col-span-2 -mt-2 text-xs text-slate-500">
                    Se generan en SOL: Empresas → Credenciales de API SUNAT → Gestión Credenciales de API SUNAT, marcando
                    «MIGE RCE y RVIE - SIRE» con alcance Web.
                  </p>
                  <label className="block text-sm sm:col-span-2">
                    <span className="text-slate-600">Client ID (API SIRE)</span>
                    <input
                      type="text"
                      disabled={!canManage}
                      autoComplete="off"
                      value={form.sire_client_id}
                      onChange={(e) => setForm((f) => ({ ...f, sire_client_id: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono disabled:bg-slate-50"
                    />
                  </label>
                  <label className="block text-sm sm:col-span-2">
                    <span className="text-slate-600">Client Secret (API SIRE)</span>
                    <SecretInput
                      showAll={showSecrets}
                      disabled={!canManage}
                      autoComplete="off"
                      value={form.sire_client_secret}
                      onChange={(e) => setForm((f) => ({ ...f, sire_client_secret: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono disabled:bg-slate-50"
                    />
                  </label>
                </div>
                ) : (
                  <p className="text-xs text-slate-500">
                    Usuario y clave SOL reservados al administrador y al supervisor. Para entrar a SUNAT use el
                    botón «SUNAT» de la lista.
                  </p>
                )}
              </fieldset>

              <fieldset className="space-y-3">
                <legend className="text-xs font-bold uppercase text-slate-500">Banco de la Nación (detracciones)</legend>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <label className="block text-sm">
                    <span className="text-slate-600">Cta</span>
                    <input
                      type="text"
                      disabled={!canManage}
                      value={form.bnl_cuenta}
                      onChange={(e) => setForm((f) => ({ ...f, bnl_cuenta: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                  <label className="block text-sm">
                    <span className="text-slate-600">DNI</span>
                    <input
                      type="text"
                      disabled={!canManage}
                      value={form.bnl_dni}
                      onChange={(e) => setForm((f) => ({ ...f, bnl_dni: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                  <label className="block text-sm sm:col-span-2">
                    <span className="text-slate-600">Clave detracciones</span>
                    <SecretInput
                      showAll={showSecrets}
                      disabled={!canManage}
                      value={form.bnl_clave_detracciones}
                      onChange={(e) => setForm((f) => ({ ...f, bnl_clave_detracciones: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                </div>
              </fieldset>

              <fieldset className="space-y-3">
                <legend className="text-xs font-bold uppercase text-slate-500">AFP Net</legend>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <label className="block text-sm">
                    <span className="text-slate-600">Usuario</span>
                    <input
                      type="text"
                      disabled={!canManage}
                      value={form.afp_usuario}
                      onChange={(e) => setForm((f) => ({ ...f, afp_usuario: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                  <label className="block text-sm">
                    <span className="text-slate-600">Clave AFP</span>
                    <SecretInput
                      showAll={showSecrets}
                      disabled={!canManage}
                      value={form.afp_clave}
                      onChange={(e) => setForm((f) => ({ ...f, afp_clave: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                </div>
              </fieldset>

              <fieldset className="space-y-3">
                <legend className="text-xs font-bold uppercase text-slate-500">RNP</legend>
                <label className="block text-sm">
                  <span className="text-slate-600">Clave RNP</span>
                  <SecretInput
                    showAll={showSecrets}
                    disabled={!canManage}
                    value={form.rnp_clave}
                    onChange={(e) => setForm((f) => ({ ...f, rnp_clave: e.target.value }))}
                    className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                  />
                </label>
              </fieldset>

              <fieldset className="space-y-3">
                <legend className="text-xs font-bold uppercase text-slate-500">Facturador</legend>
                <label className="block text-sm">
                  <span className="text-slate-600">Link</span>
                  <input
                    type="url"
                    disabled={!canManage}
                    value={form.facturador_link}
                    onChange={(e) => setForm((f) => ({ ...f, facturador_link: e.target.value }))}
                    className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                  />
                </label>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <label className="block text-sm">
                    <span className="text-slate-600">Usuario</span>
                    <input
                      type="text"
                      disabled={!canManage}
                      value={form.facturador_usuario}
                      onChange={(e) => setForm((f) => ({ ...f, facturador_usuario: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                  <label className="block text-sm">
                    <span className="text-slate-600">Contraseña</span>
                    <SecretInput
                      showAll={showSecrets}
                      disabled={!canManage}
                      value={form.facturador_contrasena}
                      onChange={(e) => setForm((f) => ({ ...f, facturador_contrasena: e.target.value }))}
                      className="mt-1 w-full px-3 py-2 border border-slate-300 rounded-lg text-sm disabled:bg-slate-50"
                    />
                  </label>
                </div>
              </fieldset>
            </div>
            <div className="px-6 py-4 border-t border-slate-100 flex justify-end gap-2">
              <button
                type="button"
                onClick={closeEdit}
                className="px-4 py-2 rounded-lg border border-slate-200 text-sm font-medium text-slate-700 hover:bg-slate-50"
              >
                {canManage ? 'Cancelar' : 'Cerrar'}
              </button>
              {canManage ? (
                <button
                  type="button"
                  disabled={saving}
                  onClick={() => void handleSave()}
                  className="px-4 py-2 rounded-lg bg-primary-600 text-white text-sm font-medium hover:bg-primary-700 disabled:opacity-50"
                >
                  {saving ? 'Guardando…' : 'Guardar'}
                </button>
              ) : null}
            </div>
              </div>
            </div>,
            document.body,
          )
        : null}

      {importOpen
        ? createPortal(
            <div className="fixed inset-0 z-dialog flex items-end sm:items-center justify-center p-0 sm:p-4">
              <button
                type="button"
                className="absolute inset-0 bg-slate-900/40 backdrop-blur-sm"
                onClick={closeImportModal}
                aria-label="Cerrar"
              />
              <div
                role="dialog"
                aria-modal="true"
                className="relative bg-white rounded-t-2xl sm:rounded-2xl shadow-2xl border border-slate-200 max-w-lg w-full max-h-[min(90vh,100dvh)] overflow-y-auto p-6 space-y-4"
              >
            <h3 className="text-lg font-semibold text-slate-800">Importar claves desde Excel</h3>
            <p className="text-sm text-slate-600">
              Descargue la plantilla, complete una fila por RUC y cargue el archivo. Solo se actualizan empresas ya
              registradas; los RUC no encontrados se listan al final sin modificar datos. Elimine la fila de ejemplo
              antes de importar.
            </p>
            {importBanner ? <p className={importBannerClass}>{importBanner}</p> : null}
            <button
              type="button"
              onClick={() => void handleDownloadTemplate()}
              className="text-sm font-medium text-primary-700 hover:underline"
            >
              Descargar plantilla (.xlsx)
            </button>
            <div>
              <label className="block text-xs font-medium text-slate-500 mb-1">Archivo .xlsx</label>
              <input
                type="file"
                accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                onChange={(e) => {
                  setImportFile(e.target.files?.[0] ?? null);
                  setImportValidatedOk(false);
                  setImportErrors([]);
                  setImportUnmatched([]);
                }}
                className="block w-full text-sm"
              />
            </div>
            {importErrors.length > 0 ? (
              <ul className="text-xs text-red-700 max-h-32 overflow-y-auto space-y-1">
                {importErrors.map((er, i) => (
                  <li key={`${er.row}-${i}`}>
                    Fila {er.row}: {er.message}
                  </li>
                ))}
              </ul>
            ) : null}
            {importUnmatched.length > 0 ? (
              <Alert variant="warning">
                <p className="font-semibold mb-1">RUC no registrados ({importUnmatched.length}):</p>
                <p className="font-mono break-all">{importUnmatched.join(', ')}</p>
              </Alert>
            ) : null}
            {importValidatedOk && importRowCount > 0 && !importBanner ? (
              <p className="text-sm text-primary-800 bg-primary-50 border border-primary-100 px-3 py-2 rounded-lg">
                {importRowCount} fila(s) en el archivo. Pulse Importar para guardar.
              </p>
            ) : null}
            <div className="flex flex-wrap justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={closeImportModal}
                className="px-4 py-2 rounded-full border border-slate-200 text-sm"
              >
                Cancelar
              </button>
              <button
                type="button"
                disabled={!importFile || importValidateLoading}
                onClick={() => void handleValidateImport()}
                className="px-4 py-2 rounded-lg border border-primary-300 text-primary-800 text-sm font-medium disabled:opacity-50"
              >
                {importValidateLoading ? 'Validando…' : 'Validar'}
              </button>
              <button
                type="button"
                disabled={!importValidatedOk || importCommitLoading}
                onClick={() => void handleCommitImport()}
                className="px-4 py-2 rounded-lg bg-primary-700 text-white text-sm font-medium disabled:opacity-50"
              >
                {importCommitLoading ? 'Importando…' : 'Importar'}
              </button>
            </div>
              </div>
            </div>,
            document.body,
          )
        : null}

      {sunatModal ? <SunatAccessModal row={sunatModal.row} target={sunatModal.target} onClose={() => setSunatModal(null)} /> : null}
    </div>
  );
};

export default CompanyAccessCredentials;

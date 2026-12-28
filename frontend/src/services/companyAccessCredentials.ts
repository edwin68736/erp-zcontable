import client from '../api/client';

export interface CredentialFilterUserOption {
  user_id: number;
  username: string;
}

export interface CompanyAccessCredentialFilterFacets {
  assistants: CredentialFilterUserOption[];
  supervisors: CredentialFilterUserOption[];
  claves_sol_dig_colors_json?: string;
}

export interface CompanyAccessCredentialRow {
  company_id: number;
  code: string;
  dig: string;
  ruc: string;
  business_name: string;
  assistant_user_id?: number;
  supervisor_user_id?: number;
  assistant_username: string;
  supervisor_username: string;
  /** Gerente de la empresa y su fecha de nacimiento (AAAA-MM-DD; vacía si no se registró). */
  manager_name?: string;
  manager_birth_date?: string;
  sol_usuario: string;
  sol_clave: string;
  /** Hay usuario y clave SOL cargados. Llega siempre, aunque usuario/clave vengan vacíos porque el
   * usuario no tiene permiso de verlos (finance.company_credentials_sol_view). */
  sol_configurado?: boolean;
  /** Credenciales de API SUNAT del SIRE (Menú SOL → Credenciales de API SUNAT). Vacías si el usuario no puede verlas. */
  sire_client_id: string;
  sire_client_secret: string;
  /** Hay Client ID y Secret de la API SIRE cargados. Llega siempre, aunque los datos vengan vacíos. */
  sire_configurado?: boolean;
  /** SUNAT aceptó el usuario y la clave SOL actuales (botón de la llave). Se pierde si cambian. */
  sol_validada?: boolean;
  bnl_cuenta: string;
  bnl_dni: string;
  bnl_clave_detracciones: string;
  afp_usuario: string;
  afp_clave: string;
  rnp_clave: string;
  facturador_link: string;
  facturador_usuario: string;
  facturador_contrasena: string;
  credentials_updated_at?: string;
}

export type CompanyAccessCredentialUpdateInput = Omit<
  CompanyAccessCredentialRow,
  'company_id' | 'code' | 'ruc' | 'business_name' | 'assistant_username' | 'supervisor_username' | 'credentials_updated_at'
>;

export interface CompanyAccessCredentialListResponse {
  data: CompanyAccessCredentialRow[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}

export interface CredentialImportRowError {
  row: number;
  message: string;
}

export interface CredentialImportValidateResult {
  ok: boolean;
  row_count: number;
  errors: CredentialImportRowError[];
  unmatched_rucs: string[];
  unmatched_count: number;
}

export interface CredentialImportCommitResult {
  ok: boolean;
  updated: number;
  unmatched_rucs: string[];
  unmatched_count: number;
  errors?: CredentialImportRowError[];
}

/** Error al generar el acceso a SUNAT: mensaje para el usuario, código estable y detalle técnico (sin claves). */
export interface SunatAccessError {
  message: string;
  code?: string;
  detail?: string;
  /** Intentos automáticos que quedan antes de pasar al ingreso manual (lo cuenta el servidor). */
  attempts_left?: number;
}

export interface SunatAccessResult {
  url: string;
  expires_hint_seconds: number;
}

/** Lo que se hizo al generar las credenciales de API SUNAT de una empresa (nunca incluye el ID ni la clave). */
export interface SunatApiCredentialsResult {
  created: boolean;
  updated: boolean;
  url_added: boolean;
  warnings?: string[];
}

function toSunatAccessError(err: unknown, fallback: string): SunatAccessError {
  const data = (err as { response?: { data?: { error?: string; code?: string; detail?: string; attempts_left?: number } } }).response?.data;
  return { message: data?.error || fallback, code: data?.code, detail: data?.detail, attempts_left: data?.attempts_left };
}

export const companyAccessCredentialsService = {
  /** Registra el gerente de la empresa y su fecha de nacimiento (vacía = quitarla). Permiso companies.manager_update. */
  async updateManager(
    companyId: number,
    body: { manager_name: string; manager_birth_date: string },
  ): Promise<{ manager_name: string; manager_birth_date: string }> {
    const res = await client.put<{ data: { manager_name: string; manager_birth_date: string } }>(
      `/finance/company-credentials/${companyId}/manager`,
      body,
    );
    return res.data.data;
  },

  /** Botón de la llave: prueba el usuario y la clave SOL de la empresa contra SUNAT. */
  async validateSol(companyId: number): Promise<void> {
    try {
      await client.post(`/finance/company-credentials/${companyId}/validate-sol`, {}, { timeout: 45000 });
    } catch (err) {
      throw toSunatAccessError(err, 'No se pudo validar la clave SOL. Intente de nuevo.');
    }
  },

  /** Botón del enchufe: crea o completa la aplicación de API SUNAT de la empresa y guarda su Client ID y Secret. */
  async generateApiCredentials(companyId: number): Promise<SunatApiCredentialsResult> {
    try {
      const res = await client.post<{ data: SunatApiCredentialsResult }>(
        `/finance/company-credentials/${companyId}/sunat-api-credentials`,
        {},
        { timeout: 90000 },
      );
      return res.data.data;
    } catch (err) {
      throw toSunatAccessError(err, 'No se pudieron generar las credenciales de API. Intente de nuevo.');
    }
  },

  /** El servidor inicia sesión con las credenciales de la empresa (SUNAT, Pagos o SUNAFIL) y devuelve un enlace de un solo uso. */
  async sunatAccess(companyId: number, target: 'sunat' | 'pagos' | 'sunafil' = 'sunat'): Promise<SunatAccessResult> {
    try {
      const res = await client.post<{ data: SunatAccessResult }>(
        `/finance/company-credentials/${companyId}/sunat-access`,
        { target },
        { timeout: 45000 },
      );
      return res.data.data;
    } catch (err) {
      const data = (err as { response?: { data?: { error?: string; code?: string; detail?: string; attempts_left?: number } } }).response?.data;
      const e: SunatAccessError = {
        message: data?.error || 'No se pudo generar el acceso. Intente de nuevo.',
        code: data?.code,
        detail: data?.detail,
        attempts_left: data?.attempts_left,
      };
      throw e;
    }
  },

  async filterFacets(status?: 'inactivo'): Promise<CompanyAccessCredentialFilterFacets> {
    const res = await client.get<{ data: CompanyAccessCredentialFilterFacets }>(
      '/finance/company-credentials/filter-facets',
      { params: status ? { status } : undefined },
    );
    return res.data.data;
  },

  async list(params?: {
    q?: string;
    page?: number;
    per_page?: number;
    assistant_user_id?: number;
    supervisor_user_id?: number;
    dig?: string;
    /** Solo el administrador: 'inactivo' lista las empresas inactivas (por defecto, las activas). */
    status?: 'inactivo';
  }): Promise<CompanyAccessCredentialListResponse> {
    const res = await client.get<CompanyAccessCredentialListResponse>('/finance/company-credentials/', { params });
    return res.data;
  },

  async get(companyId: number): Promise<CompanyAccessCredentialRow> {
    const res = await client.get<{ data: CompanyAccessCredentialRow }>(`/finance/company-credentials/${companyId}`);
    return res.data.data;
  },

  async update(companyId: number, body: CompanyAccessCredentialUpdateInput): Promise<CompanyAccessCredentialRow> {
    const res = await client.put<{ data: CompanyAccessCredentialRow }>(
      `/finance/company-credentials/${companyId}`,
      body,
    );
    return res.data.data;
  },

  async downloadImportTemplate(): Promise<void> {
    const res = await client.get<Blob>('/finance/company-credentials/import/template', { responseType: 'blob' });
    const url = window.URL.createObjectURL(res.data);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'plantilla_claves_acceso_empresas.xlsx';
    a.click();
    window.URL.revokeObjectURL(url);
  },

  async importValidate(file: File): Promise<CredentialImportValidateResult> {
    const fd = new FormData();
    fd.append('file', file);
    const res = await client.post<CredentialImportValidateResult>(
      '/finance/company-credentials/import?dry_run=1',
      fd,
      { headers: { 'Content-Type': 'multipart/form-data' } },
    );
    return res.data;
  },

  async importCommit(file: File): Promise<CredentialImportCommitResult> {
    const fd = new FormData();
    fd.append('file', file);
    const res = await client.post<CredentialImportCommitResult>('/finance/company-credentials/import', fd, {
      headers: { 'Content-Type': 'multipart/form-data' },
    });
    return res.data;
  },
};

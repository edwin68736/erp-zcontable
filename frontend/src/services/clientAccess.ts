import client from '../api/client';

/**
 * API del PERSONAL para administrar la app Android de clientes («ZContable Clientes»): /api/client-access/*, protegida por
 * el permiso único `client_access.manage`. Las respuestas vienen como `{ data }` y los errores como `{ code, message }`
 * (ver utils/clientAccess.ts → clientApiErrorMessage). Los tipos reflejan backend/clientapi/access y manage.
 */

// ───────────────────────────── Accesos ─────────────────────────────

export interface ClientAccessCompany {
  id: number;
  ruc: string;
  business_name: string;
  active: boolean;
}

export interface ClientAccessAccount {
  id: number;
  username: string;
  name: string;
  phone?: string;
  /** En el listado por empresa: la cuenta está activa Y su vínculo con ESA empresa también. */
  active: boolean;
  locked: boolean;
  must_change_password: boolean;
  temp_password_expires_at?: string | null;
  terms_accepted: boolean;
  last_login_at?: string | null;
  active_sessions: number;
  companies?: ClientAccessCompany[];
  created_at: string;
}

export interface ClientAccessCredentials {
  account: ClientAccessAccount;
  /** Clave temporal de 12 caracteres: el servidor la devuelve UNA sola vez. */
  temporary_password: string;
  temp_password_expires_at: string;
  notice: string;
}

export interface CreateClientAccessInput {
  username: string;
  name: string;
  phone?: string;
  company_ids: number[];
}

export const clientAccessService = {
  async listByCompany(companyId: number): Promise<ClientAccessAccount[]> {
    const res = await client.get<{ data: ClientAccessAccount[] }>(`/client-access/companies/${companyId}/accounts`);
    return res.data?.data ?? [];
  },

  async create(input: CreateClientAccessInput): Promise<ClientAccessCredentials> {
    const res = await client.post<{ data: ClientAccessCredentials }>('/client-access/accounts', input);
    return res.data.data;
  },

  async resetPassword(accountId: number): Promise<ClientAccessCredentials> {
    const res = await client.post<{ data: ClientAccessCredentials }>(`/client-access/accounts/${accountId}/reset-password`);
    return res.data.data;
  },

  async unlock(accountId: number): Promise<void> {
    await client.post(`/client-access/accounts/${accountId}/unlock`);
  },

  async linkCompany(accountId: number, companyId: number): Promise<void> {
    await client.post(`/client-access/accounts/${accountId}/companies`, { company_id: companyId });
  },

  async unlinkCompany(accountId: number, companyId: number): Promise<void> {
    await client.delete(`/client-access/accounts/${accountId}/companies/${companyId}`);
  },

  async revokeSessions(accountId: number): Promise<void> {
    await client.post(`/client-access/accounts/${accountId}/revoke-sessions`);
  },

  async setActive(accountId: number, active: boolean): Promise<void> {
    await client.post(`/client-access/accounts/${accountId}/active`, { active });
  },
};

// ───────────────────────────── Administración de la app ─────────────────────────────

export interface ClientAppSettings {
  office_hours_text: string;
  whatsapp_number: string;
  assistant_enabled: boolean;
  indicators_enabled: boolean;
  updated_at: string;
}

/** Solo cambia lo que se envía. */
export type ClientAppSettingsInput = Partial<Omit<ClientAppSettings, 'updated_at'>>;

export interface ClientTeamProfile {
  user_id: number;
  /** Nombre interno del usuario del ERP: solo lo ve el personal. */
  user_name?: string;
  display_name: string;
  role_label: string;
  work_phone: string;
  work_email: string;
  has_photo: boolean;
  /** Es el consentimiento de la persona para aparecer (y con foto) en la app. */
  visible: boolean;
  updated_at: string;
}

export interface ClientTeamProfileInput {
  display_name: string;
  role_label: string;
  work_phone: string;
  work_email: string;
  visible: boolean;
}

export interface ClientPaymentAccount {
  id: number;
  document_type: 'rh' | 'factura';
  bank: string;
  holder: string;
  account_type: string;
  account_number: string;
  cci: string;
  sort_order: number;
  active: boolean;
  has_qr: boolean;
  updated_at: string;
}

export interface ClientPaymentAccountInput {
  document_type: 'rh' | 'factura';
  bank: string;
  holder: string;
  account_type: string;
  account_number: string;
  cci: string;
  sort_order: number;
  active: boolean;
}

export interface ClientAnnouncementInput {
  company_ids: number[];
  title: string;
  body: string;
}

export interface ClientAnnouncementResult {
  created: number;
  skipped: number;
}

function imageForm(file: File): FormData {
  const form = new FormData();
  form.append('file', file);
  return form;
}

export const clientAppAdminService = {
  async getSettings(): Promise<ClientAppSettings> {
    const res = await client.get<{ data: ClientAppSettings }>('/client-access/settings');
    return res.data.data;
  },

  async saveSettings(input: ClientAppSettingsInput): Promise<ClientAppSettings> {
    const res = await client.put<{ data: ClientAppSettings }>('/client-access/settings', input);
    return res.data.data;
  },

  // Equipo público
  async listProfiles(): Promise<ClientTeamProfile[]> {
    const res = await client.get<{ data: ClientTeamProfile[] }>('/client-access/team-profiles');
    return res.data?.data ?? [];
  },

  async saveProfile(userId: number, input: ClientTeamProfileInput): Promise<ClientTeamProfile> {
    const res = await client.put<{ data: ClientTeamProfile }>(`/client-access/team-profiles/${userId}`, input);
    return res.data.data;
  },

  async deleteProfile(userId: number): Promise<void> {
    await client.delete(`/client-access/team-profiles/${userId}`);
  },

  /** Foto para la vista previa del personal (el servidor exige el JWT, por eso va como blob y no como <img src>). */
  async getPhoto(userId: number): Promise<Blob> {
    const res = await client.get<Blob>(`/client-access/team-profiles/${userId}/photo`, { responseType: 'blob' });
    return res.data;
  },

  async putPhoto(userId: number, file: File): Promise<void> {
    await client.put(`/client-access/team-profiles/${userId}/photo`, imageForm(file));
  },

  async deletePhoto(userId: number): Promise<void> {
    await client.delete(`/client-access/team-profiles/${userId}/photo`);
  },

  // Cuentas de pago
  async listPaymentAccounts(documentType?: 'rh' | 'factura'): Promise<ClientPaymentAccount[]> {
    const res = await client.get<{ data: ClientPaymentAccount[] }>('/client-access/payment-accounts', {
      params: documentType ? { document_type: documentType } : undefined,
    });
    return res.data?.data ?? [];
  },

  async createPaymentAccount(input: ClientPaymentAccountInput): Promise<ClientPaymentAccount> {
    const res = await client.post<{ data: ClientPaymentAccount }>('/client-access/payment-accounts', input);
    return res.data.data;
  },

  async updatePaymentAccount(id: number, input: ClientPaymentAccountInput): Promise<ClientPaymentAccount> {
    const res = await client.put<{ data: ClientPaymentAccount }>(`/client-access/payment-accounts/${id}`, input);
    return res.data.data;
  },

  async deletePaymentAccount(id: number): Promise<void> {
    await client.delete(`/client-access/payment-accounts/${id}`);
  },

  async putPaymentQR(id: number, file: File): Promise<void> {
    await client.put(`/client-access/payment-accounts/${id}/qr`, imageForm(file));
  },

  async deletePaymentQR(id: number): Promise<void> {
    await client.delete(`/client-access/payment-accounts/${id}/qr`);
  },

  // Comunicados
  async announce(input: ClientAnnouncementInput): Promise<ClientAnnouncementResult> {
    const res = await client.post<{ data: ClientAnnouncementResult }>('/client-access/announcements', input);
    return res.data.data;
  },
};

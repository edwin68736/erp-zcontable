import client from '../api/client';

export type MailboxType = 'sunat' | 'sunafil';

export interface SunatInboxMailboxSide {
  /** Solo SUNAT: estado según las notificaciones del buzón. Si viene, no hay captura que subir. */
  buzon?: import('./sunatInboxNotifications').BuzonCutStatus;
  status: string;
  attachment_id?: number;
  file_name?: string;
  file_url?: string;
  uploaded_at?: string;
  verified_at?: string;
  /** Motivo vigente cuando el supervisor observó la captura (estado `observado`). */
  observation?: string;
  observed_by?: string;
  observed_at?: string;
  timeliness?: {
    timeliness: string;
    due_at?: string;
    uploaded_at?: string;
    /** Captura de más (sin plazo real en el calendario): no cuenta como pendiente obligatoria. */
    optional?: boolean;
  };
}

export interface SunatInboxCaptureSlot {
  id?: number;
  slot_index: number;
  sunat: SunatInboxMailboxSide;
  sunafil: SunatInboxMailboxSide;
}

export interface SunatInboxWeekOption {
  week_start: string;
  week_index: number;
  label: string;
  date_range?: string;
}

export interface SunatInboxListMeta {
  captures_per_week: number;
  week_start: string;
  weeks: SunatInboxWeekOption[];
}

export interface SunatInboxListRow {
  company_id: number;
  code: string;
  dig: string;
  business_name: string;
  ruc: string;
  assistant_username: string;
  supervisor_username: string;
  control_id?: number;
  declaration_id?: number;
  summary_status: string;
  slots: SunatInboxCaptureSlot[];
  // suspendida: global por periodo (docs/diseno-limpieza-control-detail-2026-09-16.md §5.9.7/§5.9.8)
  // — Buzón SOL solo la lee, se marca desde Estado cta. detracciones.
  suspendida: boolean;
  /** La empresa no hace esta actividad en el periodo. */
  no_corresponde?: boolean;
}

export interface SunatInboxDetail {
  suspendida?: boolean;
  no_corresponde?: boolean;
  period_ym: string;
  week_start: string;
  captures_per_week: number;
  weeks: SunatInboxWeekOption[];
  company_id: number;
  code: string;
  dig: string;
  business_name: string;
  ruc: string;
  assistant_username: string;
  control_id: number;
  declaration_id: number;
  slots: SunatInboxCaptureSlot[];
  summary_status: string;
}

export interface SunatInboxListResponse {
  meta: SunatInboxListMeta;
  data: SunatInboxListRow[];
  pagination: {
    page: number;
    per_page: number;
    total: number;
    total_pages: number;
  };
}

/** Fila por empresa para el reporte Excel: capturas de TODAS las semanas del periodo (no solo una). */
export interface SunatInboxExportRow {
  company_id: number;
  code: string;
  dig: string;
  business_name: string;
  ruc: string;
  assistant_username: string;
  supervisor_username: string;
  weeks: Record<string, SunatInboxCaptureSlot[]>;
  // suspendida: ver comentario en SunatInboxListRow.suspendida.
  suspendida: boolean;
  /** La empresa no hace esta actividad en el periodo. */
  no_corresponde?: boolean;
}

export interface SunatInboxExportResponse {
  meta: SunatInboxListMeta;
  data: SunatInboxExportRow[];
}

/** Vista "Mes completo" en pantalla: mismas filas que el reporte Excel, pero paginadas. */
export interface SunatInboxMonthListResponse {
  meta: SunatInboxListMeta;
  data: SunatInboxExportRow[];
  pagination: {
    page: number;
    per_page: number;
    total: number;
    total_pages: number;
  };
}

export type SunatInboxScope = 'week' | 'month';

export const sunatInboxService = {
  async list(params: {
    period_ym: string;
    week_start?: string;
    q?: string;
    status?: string;
    assistant_user_id?: number;
    supervisor_user_id?: number;
    page?: number;
    per_page?: number;
    /** '1': solo empresas con notificaciones de SUNAT sin leer. */
    notif_sin_leer?: string;
  }): Promise<SunatInboxListResponse> {
    const res = await client.get<SunatInboxListResponse>('/supervisors/activity-modules/sunat-inbox', { params });
    return res.data;
  },

  async getDetail(companyId: number, periodYm: string, weekStart?: string): Promise<SunatInboxDetail> {
    const res = await client.get<{ data: SunatInboxDetail }>(
      `/supervisors/activity-modules/sunat-inbox/companies/${companyId}`,
      { params: { period_ym: periodYm, week_start: weekStart } },
    );
    return res.data.data;
  },

  async uploadCapture(
    companyId: number,
    slotIndex: number,
    file: File,
    mailboxType: MailboxType,
    periodYm: string,
    weekStart: string,
  ): Promise<SunatInboxCaptureSlot> {
    const fd = new FormData();
    fd.append('file', file);
    fd.append('mailbox_type', mailboxType);
    const res = await client.post<{ data: SunatInboxCaptureSlot }>(
      `/supervisors/activity-modules/sunat-inbox/companies/${companyId}/slots/${slotIndex}/upload`,
      fd,
      {
        params: { period_ym: periodYm, week_start: weekStart },
        headers: { 'Content-Type': 'multipart/form-data' },
      },
    );
    return res.data.data;
  },

  async verifyCapture(slotId: number, mailboxType: MailboxType): Promise<SunatInboxCaptureSlot> {
    const res = await client.post<{ data: SunatInboxCaptureSlot }>(
      `/supervisors/activity-modules/sunat-inbox/slots/${slotId}/verify`,
      { mailbox_type: mailboxType },
    );
    return res.data.data;
  },

  /** El supervisor devuelve una captura cargada con un motivo; el asistente la levanta subiendo la corregida. */
  async observeCapture(slotId: number, mailboxType: MailboxType, observation: string): Promise<SunatInboxCaptureSlot> {
    const res = await client.post<{ data: SunatInboxCaptureSlot }>(
      `/supervisors/activity-modules/sunat-inbox/slots/${slotId}/observe`,
      { mailbox_type: mailboxType, observation },
    );
    return res.data.data;
  },

  /**
   * Todas las empresas que matchean los filtros (q, status), con sus capturas — para el reporte
   * Excel. scope="week" exporta solo week_start (igual que la tabla en modo semana); scope="month"
   * (o si se omite) exporta todas las semanas del periodo. Una sola llamada al backend (antes se
   * hacía una llamada paginada por cada semana del periodo, repitiendo trabajo de BD).
   */
  async fetchExportData(params: {
    period_ym: string;
    week_start?: string;
    q?: string;
    status?: string;
    assistant_user_id?: number;
    supervisor_user_id?: number;
    scope?: SunatInboxScope;
  }): Promise<SunatInboxExportResponse> {
    const res = await client.get<SunatInboxExportResponse>('/supervisors/activity-modules/sunat-inbox/export', {
      params,
    });
    return res.data;
  },

  /** Vista "Mes completo": cada fila trae las capturas de TODAS las semanas del periodo, paginada. */
  async listMonth(params: {
    period_ym: string;
    q?: string;
    status?: string;
    assistant_user_id?: number;
    supervisor_user_id?: number;
    page?: number;
    per_page?: number;
  }): Promise<SunatInboxMonthListResponse> {
    const res = await client.get<SunatInboxMonthListResponse>('/supervisors/activity-modules/sunat-inbox/month', {
      params,
    });
    return res.data;
  },
};

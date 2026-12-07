import client from '../api/client';

/** Estado de un corte (miércoles/sábado) para SUNAT, calculado con las notificaciones sincronizadas. */
export type BuzonCutStatus =
  | 'programado'
  | 'pendiente'
  | 'cumplido'
  | 'fuera_de_hora'
  | 'vencido'
  | 'sin_novedades'
  | 'sin_verificar'
  | 'sin_sync'
  | 'no_aplica';

export interface BuzonWeekItem {
  asunto: string;
  fecha?: string;
  etiqueta: string;
  leido: boolean;
  urgente: boolean;
}

export interface BuzonWeekDay {
  leidas: number;
  no_leidas: number;
  items: BuzonWeekItem[] | null;
}

export interface BuzonWeekRow {
  company_id: number;
  code: string;
  business_name: string;
  ruc: string;
  assistant_username: string;
  synced: boolean;
  sync_error?: string;
  last_sync_at?: string;
  /** Lunes a sábado. */
  days: BuzonWeekDay[];
  /** Sin leer publicadas desde el inicio del control y antes de esta semana. */
  anteriores: BuzonWeekDay;
  /** Sin leer anteriores al inicio del control (no cuentan). */
  antiguas: number;
  cuts: { sunat: BuzonCutStatus; sunafil: string }[];
}

export interface BuzonWeek {
  meta: {
    week_start: string;
    days: string[];
    cuts: { date: string; deadline: string }[] | null;
    from_calendar: boolean;
    control_desde: string;
  };
  totals: { empresas: number; con_pendientes: number; leidas: number; no_leidas: number; vencidas: number; sin_sync: number };
  data: BuzonWeekRow[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}

export interface BuzonWeekParams {
  week_start: string;
  q?: string;
  status?: string;
  assistant_user_id?: number;
  supervisor_user_id?: number;
  page: number;
  per_page: number;
}

export async function fetchBuzonWeek(params: BuzonWeekParams): Promise<BuzonWeek> {
  const res = await client.get<BuzonWeek>('/supervisors/activity-modules/sunat-inbox/notifications', { params });
  return res.data;
}

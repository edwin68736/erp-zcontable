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
  synced: boolean;
  sync_error?: string;
  last_sync_at?: string;
  /** Lunes a sábado. */
  days: BuzonWeekDay[];
  /** Sin leer publicadas desde el inicio del control y antes de esta semana. */
  anteriores: BuzonWeekDay;
  /** Sin leer anteriores al inicio del control (no cuentan). */
  antiguas: number;
  /** Estado de cada corte, en el mismo orden que meta.cuts. */
  cuts: BuzonCutStatus[] | null;
}

export interface BuzonWeekCut {
  date: string;
  deadline: string;
  /** Casilla de la tabla (periodo y número de carga) a la que corresponde el corte. */
  period_ym: string;
  slot_index: number;
}

export interface BuzonWeek {
  meta: {
    week_start: string;
    days: string[];
    cuts: BuzonWeekCut[] | null;
    from_calendar: boolean;
    control_desde: string;
  };
  data: BuzonWeekRow[];
}

/** La semana de notificaciones de las empresas que está mostrando la tabla de Buzón SOL. */
export async function fetchBuzonWeek(weekStart: string, companyIds: number[]): Promise<BuzonWeek> {
  const res = await client.get<BuzonWeek>('/supervisors/activity-modules/sunat-inbox/notifications', {
    params: { week_start: weekStart, company_ids: companyIds.join(',') },
  });
  return res.data;
}

import client from '../api/client';

/** Estado de un día de control de SUNAT (lunes a sábado), calculado con las notificaciones sincronizadas. */
export type BuzonCutStatus =
  | 'programado'
  | 'pendiente'
  | 'cumplido'
  | 'vencido'
  | 'sin_novedades'
  | 'sin_verificar'
  | 'sin_sync'
  | 'no_aplica';

export interface BuzonWeekItem {
  asunto: string;
  fecha?: string;
  etiqueta: string;
  /** Leída hoy en SUNAT. */
  leido: boolean;
  /** Leída dentro del día que le tocaba (no hay lectura tardía: leída después es como no leída ese día). */
  leido_en_dia: boolean;
  /** Cuándo detectó una sincronización que se había leído. */
  leido_at?: string;
  /** Ya estaba leída cuando se empezó a registrar la empresa: no se sabe cuándo se leyó. */
  ya_leida?: boolean;
  urgente: boolean;
}

export interface BuzonWeekDay {
  /** Leídas dentro de su día. */
  leidas: number;
  /** Sin leer, o leídas después de su día. */
  no_leidas: number;
  estado: BuzonCutStatus;
  items: BuzonWeekItem[] | null;
}

export interface BuzonWeekRow {
  company_id: number;
  synced: boolean;
  sync_error?: string;
  last_sync_at?: string;
  /** Lunes a sábado (lo del domingo o de después de las 18:00 cuenta para el siguiente día de trabajo). */
  days: BuzonWeekDay[];
  /** Sin leer publicadas desde el inicio del control y antes de esta semana. */
  anteriores: BuzonWeekDay;
  /** Sin leer anteriores al inicio del control (no cuentan). */
  antiguas: number;
  /** El de hoy (semana en curso) o el resumen de la semana (semana pasada). */
  estado: BuzonCutStatus;
}

export interface BuzonWeek {
  meta: {
    week_start: string;
    days: string[];
    control_desde: string;
    /** Hora en que termina el día de control, «18:00». */
    cierre_hora: string;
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

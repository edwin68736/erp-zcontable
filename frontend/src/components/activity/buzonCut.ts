import type { BuzonCutStatus } from '../../services/sunatInboxNotifications';

/** Estado de SUNAT según las notificaciones del buzón (desde que ya no se sube captura). */
export const BUZON_CUT: Record<Exclude<BuzonCutStatus, 'no_aplica'>, { label: string; cls: string; help: string }> = {
  cumplido: { label: 'Cumplido', cls: 'bg-emerald-100 text-emerald-800', help: 'Todo leído antes del plazo.' },
  fuera_de_hora: { label: 'Fuera de hora', cls: 'bg-amber-100 text-amber-800', help: 'Todo leído, pero se detectó después del plazo.' },
  vencido: { label: 'Vencido', cls: 'bg-red-100 text-red-800', help: 'Pasó el plazo y quedan notificaciones sin leer.' },
  pendiente: { label: 'Pendiente', cls: 'bg-orange-50 text-orange-800 ring-1 ring-orange-300', help: 'Hay sin leer y todavía hay plazo.' },
  sin_novedades: { label: 'Sin novedades', cls: 'bg-slate-100 text-slate-500', help: 'No hubo nada que atender: no cuenta.' },
  programado: { label: 'Por venir', cls: 'text-slate-500 ring-1 ring-slate-200', help: 'El corte todavía no llega.' },
  sin_verificar: { label: 'Sin verificar', cls: 'bg-violet-100 text-violet-800', help: 'No hubo sincronización posterior al corte: actualice lo leído.' },
  sin_sync: { label: 'Sin sincronizar', cls: 'bg-slate-200 text-slate-600', help: 'No se puede leer el buzón: revise la clave SOL de la empresa.' },
};

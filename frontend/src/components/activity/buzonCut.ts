import type { BuzonCutStatus } from '../../services/sunatInboxNotifications';

/** Estado de SUNAT según las notificaciones del buzón: se controla día por día (lunes a sábado, cierre 18:00). */
export const BUZON_CUT: Record<Exclude<BuzonCutStatus, 'no_aplica'>, { label: string; cls: string; help: string }> = {
  cumplido: { label: 'Al día', cls: 'bg-emerald-100 text-emerald-800', help: 'Todas las notificaciones del día se leyeron dentro del día.' },
  vencido: { label: 'No leído', cls: 'bg-red-100 text-red-800', help: 'El día cerró con notificaciones sin leer. Leerlas después no corrige ese día.' },
  pendiente: { label: 'Por leer', cls: 'bg-orange-50 text-orange-800 ring-1 ring-orange-300', help: 'Hay notificaciones del día sin leer y todavía se puede (el día cierra a las 18:00).' },
  sin_novedades: { label: 'Sin novedades', cls: 'bg-slate-100 text-slate-500', help: 'No hubo notificaciones que atender: no cuenta.' },
  programado: { label: 'Por venir', cls: 'text-slate-500 ring-1 ring-slate-200', help: 'El día todavía no llega.' },
  sin_verificar: { label: 'Sin verificar', cls: 'bg-violet-100 text-violet-800', help: 'No hubo sincronización después del cierre del día: actualice lo leído.' },
  sin_sync: { label: 'Sin sincronizar', cls: 'bg-slate-200 text-slate-600', help: 'No se puede leer el buzón: revise la clave SOL de la empresa.' },
};

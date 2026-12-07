import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { fetchBuzonWeek, type BuzonWeek, type BuzonWeekRow } from '../../services/sunatInboxNotifications';
import { extractApiErrorMessage } from '../../utils/apiError';

/** Notificaciones de SUNAT de las filas visibles; se vuelven a pedir cuando cambian las filas o la semana. */
export function useBuzonWeek(enabled: boolean, weekStart: string, companies: { company_id: number }[]) {
  const [data, setData] = useState<BuzonWeek | null>(null);
  const [error, setError] = useState('');
  const latest = useRef(0);

  const reload = useCallback(async () => {
    const turn = ++latest.current;
    if (!enabled || companies.length === 0) return;
    try {
      const res = await fetchBuzonWeek(weekStart, companies.map((c) => c.company_id));
      if (turn !== latest.current) return;
      setData(res);
      setError('');
    } catch (err) {
      if (turn !== latest.current) return;
      setData(null);
      setError(extractApiErrorMessage(err, 'No se pudieron cargar las notificaciones de SUNAT.'));
    }
  }, [enabled, weekStart, companies]);

  useEffect(() => {
    void reload();
  }, [reload]);

  // Lo de otra semana no sirve mientras llega la nueva.
  const week = data?.meta.week_start === weekStart ? data : null;
  const rows = useMemo(() => new Map<number, BuzonWeekRow>((week?.data ?? []).map((r) => [r.company_id, r])), [week]);

  return { week, rows, error };
}

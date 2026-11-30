import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { P } from '../../rbac/codes';
import { auth } from '../../services/auth';
import { exchangeRatesService, type ExchangeRateDay } from '../../services/exchangeRates';
import { supervisorsService, type AssistantOverview, type DashboardOverview } from '../../services/supervisors';
import { previousMonthPeriodYM } from '../../utils/supervisorLabels';
import { limaDateKey, rateForDate } from '../../utils/todayExchangeRate';

type Mode = 'review' | 'work' | 'none';

type Kpi = { label: string; value: number; to: string; color: string };

const GREEN = '#34d399';
const AMBER = '#fbbf24';
const BLUE = '#60a5fa';
const PURPLE = '#c4a1ff';

function greetingForHour(): string {
  const h = new Date().getHours();
  if (h < 12) return 'Buenos días';
  if (h < 19) return 'Buenas tardes';
  return 'Buenas noches';
}

/** Hoy en SUNAT: primero lo ya guardado (no gasta consultas) y solo si falta el de hoy se pide al servidor que lo traiga. */
async function loadTodayRate(today: string): Promise<ExchangeRateDay | null> {
  const [year, month] = today.split('-').map(Number);
  const stored = await exchangeRatesService.month(year, month, false);
  const saved = rateForDate(stored.days, today);
  if (saved?.date === today) return saved;
  try {
    const full = await exchangeRatesService.month(year, month, true);
    return rateForDate(full.days, today) ?? saved;
  } catch {
    return saved;
  }
}

const shortDate = (key: string) => `${key.slice(8, 10)}/${key.slice(5, 7)}`;

/** Columna derecha del Inicio: la fecha, el tipo de cambio SUNAT de hoy y los contadores del usuario según su rol. */
const HomeRail = () => {
  const mode: Mode = useMemo(() => {
    if (auth.hasPermission(P.supervisorsReportsView) && auth.hasPermission(P.supervisorsDashboardView)) return 'review';
    if (auth.hasPermission(P.supervisorsControlsView)) return 'work';
    return 'none';
  }, []);
  const periodYm = useMemo(() => previousMonthPeriodYM(), []);
  const today = useMemo(() => limaDateKey(), []);

  const [review, setReview] = useState<DashboardOverview | null>(null);
  const [work, setWork] = useState<AssistantOverview | null>(null);
  const [loading, setLoading] = useState(mode !== 'none');
  /** undefined = cargando; null = no se pudo obtener. */
  const [rate, setRate] = useState<ExchangeRateDay | null | undefined>(undefined);

  useEffect(() => {
    let cancelled = false;
    if (mode === 'review') {
      supervisorsService
        .dashboardOverview({ period_ym: periodYm })
        .then((o) => !cancelled && setReview(o))
        .catch(() => undefined)
        .finally(() => !cancelled && setLoading(false));
    } else if (mode === 'work') {
      supervisorsService
        .assistantOverview({ period_ym: periodYm })
        .then((o) => !cancelled && setWork(o))
        .catch(() => undefined)
        .finally(() => !cancelled && setLoading(false));
    }
    return () => {
      cancelled = true;
    };
  }, [mode, periodYm]);

  useEffect(() => {
    let cancelled = false;
    loadTodayRate(today)
      .then((r) => !cancelled && setRate(r))
      .catch(() => !cancelled && setRate(null));
    return () => {
      cancelled = true;
    };
  }, [today]);

  const kpis: Kpi[] = useMemo(() => {
    if (mode === 'review' && review) {
      const to = '/supervisors/dashboard';
      return [
        { label: 'Por revisar', value: review.review.total, to, color: GREEN },
        { label: 'Vencimientos próximos', value: review.upcoming.length, to, color: AMBER },
        { label: 'Con más de 3 días', value: review.review.over_3_days, to, color: BLUE },
        { label: 'Observadas', value: review.review.observed, to, color: PURPLE },
      ];
    }
    if (mode === 'work' && work) {
      const to = '/assistant';
      return [
        { label: 'Por entregar', value: work.counts.to_deliver, to, color: GREEN },
        { label: 'Vencen esta semana', value: work.counts.due_this_week, to, color: AMBER },
        { label: 'En revisión', value: work.counts.in_review, to, color: BLUE },
        { label: 'Observadas', value: work.counts.observed, to, color: PURPLE },
      ];
    }
    return [];
  }, [mode, review, work]);

  const now = new Date(`${today}T12:00:00`);
  const weekday = now.toLocaleDateString('es-PE', { weekday: 'long' });
  const monthYear = now.toLocaleDateString('es-PE', { month: 'long', year: 'numeric' });

  return (
    <aside className="hm-rail" aria-label="Resumen del día">
      <div className="hm-glass hm-day">
        <section className="hm-day-block" aria-label="Fecha de hoy">
          <p className="hm-day-weekday">{weekday}</p>
          <p className="hm-day-number">{now.getDate()}</p>
          <p className="hm-day-month">{monthYear}</p>
          <p className="hm-day-greeting">{greetingForHour()}</p>
        </section>

        <section className="hm-day-block" aria-label="Tipo de cambio SUNAT">
          <h2 className="hm-day-title">Tipo de cambio SUNAT</h2>
          {rate === undefined ? (
            <p className="hm-day-note">
              <i className="fas fa-spinner fa-spin" aria-hidden /> Consultando…
            </p>
          ) : rate === null ? (
            <p className="hm-day-note">No disponible por ahora.</p>
          ) : (
            <>
              <dl className="hm-rate">
                <div>
                  <dt>Compra</dt>
                  <dd>{rate.compra.toFixed(3)}</dd>
                </div>
                <div>
                  <dt>Venta</dt>
                  <dd>{rate.venta.toFixed(3)}</dd>
                </div>
              </dl>
              <p className="hm-day-note">{rate.date === today ? 'Dólar · hoy' : `Dólar · último: ${shortDate(rate.date)}`}</p>
            </>
          )}
          <Link to="/finance/tipo-de-cambio" className="hm-day-link">
            Ver el mes
          </Link>
        </section>

        {mode !== 'none' ? (
          <section className="hm-day-block" aria-label="Mis contadores">
            {loading ? (
              <p className="hm-day-note">
                <i className="fas fa-spinner fa-spin" aria-hidden /> Cargando tu resumen…
              </p>
            ) : (
              kpis.map((k) => (
                <Link key={k.label} to={k.to} className="hm-kpi">
                  <span className="hm-kpi-dot" style={{ background: k.color }} aria-hidden />
                  <span className="hm-kpi-label">{k.label}</span>
                  <span className="hm-kpi-value">{k.value}</span>
                </Link>
              ))
            )}
          </section>
        ) : null}
      </div>
    </aside>
  );
};

export default HomeRail;

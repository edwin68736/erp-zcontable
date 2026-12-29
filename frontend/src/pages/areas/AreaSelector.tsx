import { useEffect, useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import HomeRobot from '../../components/home/HomeRobot';
import { AREAS, getAccessibleAreas, permissionsLoaded } from '../../navigation/areas';
import { usePermissionsVersion } from '../../rbac/hooks';
import { auth } from '../../services/auth';
import { notify } from '../../utils/notify';
import { AREA_BG_STYLE, areaAngles, areaNodeStyle, useAreaScene } from './useAreaScene';
import './areaSelector.css';

/** Ilustración de cada área (frontend/public/home/iconos/). */
const AREA_ART: Record<string, string> = {
  contabilidad: '/home/iconos/contabilidad.svg',
  administracion: '/home/iconos/administracion.svg',
  estudio: '/home/iconos/estudio.svg',
};

/**
 * Pantalla de entrada (/): la persona elige a qué área del ERP va —Contabilidad o Administración—. Se muestra SIEMPRE
 * (no exige ningún permiso, ni siquiera con una sola área): las áreas a las que no tiene acceso aparecen bloqueadas.
 * Vista propia e independiente del Inicio de cada área (solo comparte el dibujo del robot).
 */
const AreaSelector = () => {
  usePermissionsVersion();
  const navigate = useNavigate();
  const user = auth.getUser();
  const displayName = user?.name?.trim() || user?.username?.trim() || 'Usuario';
  const firstName = displayName.split(/\s+/)[0].toUpperCase();
  const areas = AREAS;
  const accessibleIds = getAccessibleAreas().map((a) => a.id);
  const angles = useMemo(() => areaAngles(areas.length), [areas.length]);
  const { rootRef, onMove, onLeave } = useAreaScene();

  // Atajo de teclado: 1, 2… entran al área correspondiente (salvo mientras se escribe en un campo).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      const t = e.target as HTMLElement | null;
      if (t && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))) return;
      const n = Number(e.key);
      if (Number.isInteger(n) && n >= 1 && n <= areas.length && accessibleIds.includes(areas[n - 1].id)) navigate(areas[n - 1].home);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [areas, navigate, accessibleIds.join(',')]);

  const noAreas = accessibleIds.length === 0 && permissionsLoaded();

  return (
    <div className="-mx-2 md:-mx-6 -mt-4 -mb-6">
      <div ref={rootRef} className="as-root" style={AREA_BG_STYLE} onMouseMove={onMove} onMouseLeave={onLeave}>
        <div className="as-content">
          <div className="as-stagewrap">
            <section className="as-stage" aria-label="Áreas del ERP">
              <div className="as-bubble">
                <svg width="26" height="26" viewBox="0 0 24 24" fill="#7ef0c0" aria-hidden style={{ flex: '0 0 26px', marginTop: 2 }}>
                  <path d="M12 2l2.2 6.3L21 10l-5.3 3.7L17 21l-5-4-5 4 1.3-7.3L3 10l6.8-1.7z" />
                </svg>
                <div>
                  <h1 className="as-bubble-title">¡Hola {firstName}!</h1>
                  <p className="as-bubble-sub">¿A dónde vamos hoy?</p>
                </div>
              </div>

              <HomeRobot />

              {areas.map((a, i) => (
                <div key={a.id} className="as-node" style={areaNodeStyle(angles[i], i)}>
                  <img className="as-art" src={AREA_ART[a.id]} alt="" aria-hidden draggable={false} />
                  {accessibleIds.includes(a.id) ? (
                    <Link className={`as-card${a.ready ? '' : ' as-card--soon'}`} to={a.home} title={`Entrar a ${a.label} (tecla ${i + 1})`}>
                      <span className="as-card-top">
                        <span className="as-ico">
                          <i className={a.icon} aria-hidden />
                        </span>
                        <span className="as-chip">{a.ready ? 'Disponible' : 'Próximamente'}</span>
                      </span>
                      <span className="as-title">{a.label}</span>
                      <span className="as-desc">{a.description}</span>
                      <span className="as-go">
                        Entrar <i className="fas fa-arrow-right" aria-hidden />
                      </span>
                    </Link>
                  ) : (
                    <button
                      type="button"
                      className="as-card as-card--locked"
                      title={`Sin acceso a ${a.label}`}
                      onClick={() =>
                        notify.warning(
                          'Sin acceso a esta área',
                          `Su usuario no tiene acceso a ${a.label}. Pídale al administrador del estudio que se lo asigne en Roles y permisos.`,
                        )
                      }
                    >
                      <span className="as-card-top">
                        <span className="as-ico">
                          <i className={a.icon} aria-hidden />
                        </span>
                        <span className="as-chip">Sin acceso</span>
                      </span>
                      <span className="as-title">{a.label}</span>
                      <span className="as-desc">{a.description}</span>
                      <span className="as-go">
                        Bloqueada <i className="fas fa-lock" aria-hidden />
                      </span>
                      </button>
                  )}
                </div>
              ))}
            </section>
          </div>
        </div>

        {noAreas ? (
          <div className="as-notice">
            <p style={{ fontWeight: 600 }}>Sin áreas asignadas</p>
            <p>
              Su usuario no tiene acceso a ningún área del ERP. Contacte al administrador del estudio para asignarle un rol.
            </p>
          </div>
        ) : null}
      </div>
    </div>
  );
};

export default AreaSelector;

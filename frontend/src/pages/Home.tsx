import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import HomeRail from '../components/home/HomeRail';
import HomeRobot from '../components/home/HomeRobot';
import { getArea, type AreaId } from '../navigation/areas';
import { getAreaHomeModules } from '../navigation/homeModules';
import { getHomeSections } from '../navigation/homeShortcuts';
import { auth } from '../services/auth';
import { usePermissionsVersion } from '../rbac/hooks';
import { HOME_BG_STYLE, nodeStyle, ringAngles, useHomeScene } from './home/useHomeScene';
import './home/home.css';

type HomeProps = {
  /** Área cuyo Home se muestra (por defecto Contabilidad: lo que siempre fue el Inicio). */
  area?: AreaId;
};

const Home = ({ area = 'contabilidad' }: HomeProps) => {
  usePermissionsVersion();
  const user = auth.getUser();
  const displayName = user?.name?.trim() || user?.username?.trim() || 'Usuario';
  const firstName = displayName.split(/\s+/)[0].toUpperCase();
  const areaCfg = getArea(area);
  const inConstruction = !areaCfg.ready;
  // Los accesos que giran alrededor del robot son los de cada área; un área en construcción no tiene ninguno.
  const modules = useMemo(() => (inConstruction ? [] : getAreaHomeModules(area)), [inConstruction, area]);
  const sections = useMemo(() => getHomeSections(areaCfg.moduleIds), [areaCfg]);
  const angles = useMemo(() => ringAngles(modules.length), [modules.length]);
  const { rootRef, onMove, onLeave } = useHomeScene();

  return (
    <div className="-mx-2 md:-mx-6 -mt-4 -mb-6">
      <div ref={rootRef} className="hm-root" style={HOME_BG_STYLE} onMouseMove={onMove} onMouseLeave={onLeave}>
        <div className="hm-content">
          <div className="hm-stagewrap">
          <section className="hm-stage" aria-label="Accesos rápidos por módulo">
            <div className="hm-bubble">
              <svg width="26" height="26" viewBox="0 0 24 24" fill="#7ef0c0" aria-hidden style={{ flex: '0 0 26px', marginTop: 2 }}>
                <path d="M12 2l2.2 6.3L21 10l-5.3 3.7L17 21l-5-4-5 4 1.3-7.3L3 10l6.8-1.7z" />
              </svg>
              <div>
                <h1 className="hm-bubble-title">¡Hola {firstName}!</h1>
                <p className="hm-bubble-sub">{inConstruction ? `Área de ${areaCfg.label}` : '¿Qué vamos a hacer hoy?'}</p>
              </div>
            </div>

            <HomeRobot />

            {modules.map((m, i) => (
              <div key={m.key} className="hm-node" style={nodeStyle(angles[i], i)}>
                <img className="hm-art" src={m.icon} alt="" aria-hidden draggable={false} />
                <Link className="hm-card" to={m.to}>
                  <span className="hm-ico">
                    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#fff" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                      <path d={m.glyph} />
                    </svg>
                  </span>
                  <span>
                    <span style={{ display: 'block', fontSize: 15, fontWeight: 700 }}>{m.title}</span>
                    <span style={{ display: 'block', fontSize: 11.5, color: '#cfeadd' }}>{m.subtitle}</span>
                  </span>
                </Link>
              </div>
            ))}

            {inConstruction ? (
              <div className="hm-node" style={nodeStyle(30, 0)}>
                <div className="hm-card hm-card--static" role="status">
                  <span className="hm-ico">
                    <i className="fas fa-person-digging" aria-hidden />
                  </span>
                  <span>
                    <span style={{ display: 'block', fontSize: 15, fontWeight: 700 }}>En construcción</span>
                    <span style={{ display: 'block', fontSize: 11.5, color: '#cfeadd' }}>Aquí irán las nuevas funciones</span>
                  </span>
                </div>
              </div>
            ) : null}
          </section>
          </div>

          {inConstruction || area !== 'contabilidad' ? null : <HomeRail />}
        </div>

        {sections.length === 0 && !inConstruction ? (
          <div className="hm-white" style={{ position: 'relative', zIndex: 2, margin: '0 16px 16px', padding: '20px 24px', fontSize: 14, color: '#78350f', background: '#fffbeb' }}>
            <p style={{ margin: 0, fontWeight: 600 }}>Sin módulos asignados</p>
            <p style={{ margin: '4px 0 0' }}>
              Su usuario no tiene permisos de navegación configurados. Contacte al administrador del estudio para asignarle un rol.
            </p>
          </div>
        ) : sections.length === 0 ? null : (
          <details
            className="hm-white hm-all"
            onToggle={(e) => {
              if (e.currentTarget.open) e.currentTarget.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
            }}
          >
            <summary style={{ cursor: 'pointer', fontSize: 14, fontWeight: 700 }}>Todos mis accesos</summary>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 18, marginTop: 14 }}>
              {sections.map((section) => (
                <section key={section.id} aria-labelledby={`home-${section.id}`}>
                  <h2 id={`home-${section.id}`} style={{ margin: '0 0 8px', fontSize: 14, fontWeight: 700, color: '#0b6b3f' }}>
                    <i className={section.icon} aria-hidden style={{ marginRight: 8 }} />
                    {section.label}
                  </h2>
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                    {section.items.map((item) => (
                      <Link
                        key={`${section.id}-${item.to}`}
                        to={item.to}
                        style={{ display: 'inline-flex', alignItems: 'center', gap: 8, padding: '7px 12px', border: '1px solid #e2e8f0', borderRadius: 10, fontSize: 13, color: '#1e293b' }}
                      >
                        <i className={item.icon} aria-hidden style={{ color: '#0b6b3f' }} />
                        {item.label}
                      </Link>
                    ))}
                  </div>
                </section>
              ))}
            </div>
          </details>
        )}
      </div>
    </div>
  );
};

export default Home;

import { useEffect, useRef, type CSSProperties, type MouseEvent } from 'react';

/**
 * Escena del selector de áreas (/): el robot sigue el cursor y las tarjetas de área se reparten en órbita a su
 * alrededor. Es independiente del Inicio de cada área (pages/home). Solo comparte con él el dibujo del robot
 * (components/home/HomeRobot), que lee --hm-x / --hm-y (-1…1) del contenedor.
 */

/** Fondo de la escena (frontend/public/home/fondo-inicio.jpeg); si no existe se ve el degradado de respaldo. */
const BG_IMAGE = `url(${import.meta.env.BASE_URL}home/fondo-inicio.jpeg)`;
export const AREA_BG_STYLE: CSSProperties = {
  backgroundImage: [
    BG_IMAGE,
    'radial-gradient(ellipse 60% 55% at 92% 18%, rgba(200,225,240,.8), transparent 70%)',
    'radial-gradient(circle at 6% 36%, rgba(34,150,100,.6), transparent 20%)',
    'radial-gradient(ellipse 70% 30% at 45% 100%, rgba(222,228,226,.9), transparent 70%)',
    'linear-gradient(180deg, #3b4a47 0%, #2b3a37 50%, #8c9a97 100%)',
  ].join(', '),
};

const clamp = (v: number) => Math.max(-1, Math.min(1, v));

/**
 * Ángulo (grados; 0° = derecha, 90° = abajo) de cada tarjeta sobre la elipse del robot. Con pocas áreas se reparten
 * simétricas por los lados y la parte baja (sin tapar al robot ni el saludo); desde 5 parejo por todo el círculo.
 */
export function areaAngles(n: number): number[] {
  const fixed: Record<number, number[]> = {
    1: [90],
    2: [150, 30],
    3: [150, 90, 30],
    4: [210, 330, 30, 150],
  };
  if (fixed[n]) return fixed[n];
  const step = 360 / n;
  return Array.from({ length: n }, (_, k) => -90 - step / 2 + step * k);
}

/** Variables CSS de una tarjeta en órbita (ver .as-node en areaSelector.css). */
export function areaNodeStyle(angleDeg: number, index: number): CSSProperties {
  const rad = (angleDeg * Math.PI) / 180;
  return {
    ['--as-sx' as string]: Math.abs(Math.cos(rad)) < 0.05 ? 0 : Math.sign(Math.cos(rad)),
    ['--as-axa' as string]: Math.abs(Math.cos(rad)).toFixed(4),
    ['--as-ay' as string]: Math.sin(rad).toFixed(4),
    ['--as-d' as string]: 8 + (index % 3) * 4,
  };
}

/** Seguimiento del mouse: el giro es horizontal; el movimiento vertical solo mueve los ojos del robot. */
export function useAreaScene() {
  const rootRef = useRef<HTMLDivElement | null>(null);
  const raf = useRef(0);
  const target = useRef({ x: 0, y: 0 });

  const flush = () => {
    raf.current = 0;
    const el = rootRef.current;
    if (!el) return;
    el.style.setProperty('--hm-x', String(target.current.x));
    el.style.setProperty('--hm-y', String(target.current.y));
  };
  const schedule = () => {
    if (!raf.current) raf.current = requestAnimationFrame(flush);
  };
  useEffect(
    () => () => {
      if (raf.current) cancelAnimationFrame(raf.current);
    },
    [],
  );

  const onMove = (e: MouseEvent<HTMLDivElement>) => {
    const robot = e.currentTarget.querySelector('.hm-robot');
    if (!robot) return;
    const r = robot.getBoundingClientRect();
    target.current = {
      x: Math.round(clamp((e.clientX - (r.left + r.width / 2)) / 520) * 1000) / 1000,
      y: Math.round(clamp((e.clientY - (r.top + r.height * 0.22)) / 380) * 1000) / 1000,
    };
    schedule();
  };
  const onLeave = () => {
    target.current = { x: 0, y: 0 };
    schedule();
  };

  return { rootRef, onMove, onLeave };
}

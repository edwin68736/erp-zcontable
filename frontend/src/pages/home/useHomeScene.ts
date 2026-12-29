import { useEffect, useRef, type CSSProperties, type MouseEvent } from 'react';

/**
 * Lógica de la escena del robot del Inicio de cada área: el cuerpo y la cabeza giran con
 * el movimiento horizontal del mouse y el vertical solo mueve los ojos. Los valores van en --hm-x / --hm-y.
 */

/**
 * Fondo de la escena: frontend/public/home/fondo-inicio.jpeg (ver LEEME.txt ahí). Si el archivo no
 * existe se ve el degradado de respaldo.
 */
const BG_IMAGE = `url(${import.meta.env.BASE_URL}home/fondo-inicio.jpeg)`;
export const HOME_BG_STYLE: CSSProperties = {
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
 * Ángulos (en grados, 0° = derecha, 90° = abajo) de cada acceso sobre la elipse que rodea al robot.
 * Con pocos accesos se reparten en simétrico por los lados y la parte baja (sin tapar al robot ni el
 * saludo); desde 5 se reparten parejo en todo el círculo, sin ninguno justo arriba (ahí va el saludo).
 * Siempre en sentido horario empezando por arriba a la izquierda.
 */
export function ringAngles(n: number): number[] {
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

/** Variables CSS de un acceso en órbita (ver .hm-node en home.css). */
export function nodeStyle(angleDeg: number, index: number): CSSProperties {
  const rad = (angleDeg * Math.PI) / 180;
  return {
    ['--hm-sx' as string]: Math.abs(Math.cos(rad)) < 0.05 ? 0 : Math.sign(Math.cos(rad)),
    ['--hm-axa' as string]: Math.abs(Math.cos(rad)).toFixed(4),
    ['--hm-ay' as string]: Math.sin(rad).toFixed(4),
    ['--hm-d' as string]: 8 + (index % 3) * 4,
  };
}

export function useHomeScene() {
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

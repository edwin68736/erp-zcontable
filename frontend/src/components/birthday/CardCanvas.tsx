import { useEffect, useMemo, type ReactNode, type RefObject } from 'react';
import { drawCardDesign, type CardDesign, type CardVars } from '../../utils/cardDesign';
import { useCardImages } from './useCardImages';

interface CardCanvasProps {
  design: CardDesign;
  vars?: CardVars;
  overrides?: Record<string, string>;
  logoUrl?: string;
  /** Para exportar la tarjeta a PNG desde fuera. */
  canvasRef?: RefObject<HTMLCanvasElement>;
  /** Contenedor cuadrado (el editor lo mide para convertir el puntero a coordenadas de la tarjeta). */
  containerRef?: RefObject<HTMLDivElement>;
  /** En el editor se dibuja un recuadro donde falta una imagen. */
  placeholders?: boolean;
  className?: string;
  /** Capa encima del lienzo (selección y tiradores del editor). */
  children?: ReactNode;
}

/** Dibuja la tarjeta (1080×1080) y la muestra a la medida del contenedor. */
const CardCanvas = ({ design, vars, overrides, logoUrl, canvasRef, containerRef, placeholders, className = '', children }: CardCanvasProps) => {
  const { logo, images } = useCardImages(design, logoUrl);
  const innerRef = useMemo(() => ({ current: null as HTMLCanvasElement | null }), []);
  const ref = (canvasRef ?? innerRef) as RefObject<HTMLCanvasElement>;

  useEffect(() => {
    if (ref.current) drawCardDesign(ref.current, { design, vars, overrides, logo, images, placeholders });
  }, [design, vars, overrides, logo, images, placeholders, ref]);

  return (
    <div ref={containerRef} className={`relative aspect-square w-full select-none overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm ${className}`}>
      <canvas ref={ref} role="img" aria-label="Tarjeta de cumpleaños" className="absolute inset-0 h-full w-full" />
      {children}
    </div>
  );
};

export default CardCanvas;

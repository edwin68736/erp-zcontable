import { useCallback, useEffect, useRef, useState, type PointerEvent } from 'react';
import { nextZoom, ZOOM_STEPS } from '../utils/imageZoom';

type Props = { src: string; alt: string };

const BTN = 'inline-flex h-9 min-w-9 items-center justify-center rounded-lg px-2 text-slate-700 hover:bg-slate-100 disabled:opacity-40';

/**
 * Imagen con zoom. Abre «ajustada» (entera en la ventana); se acerca con los botones, con un clic (alterna con el tamaño real),
 * con Ctrl + rueda o con las teclas + / − / 0, y ya acercada se arrastra para moverse.
 */
export default function ZoomableImage({ src, alt }: Props) {
  const boxRef = useRef<HTMLDivElement>(null);
  const imgRef = useRef<HTMLImageElement>(null);
  const drag = useRef<{ x: number; y: number; left: number; top: number; moved: boolean } | null>(null);
  /** null = ajustada a la ventana. */
  const [zoom, setZoom] = useState<number | null>(null);
  const [natural, setNatural] = useState<{ w: number; h: number } | null>(null);
  const [fitScale, setFitScale] = useState(1);

  // Escala a la que se ve la imagen ajustada: de ahí parte el primer acercamiento y es lo que muestra el porcentaje.
  const measureFit = useCallback(() => {
    const box = boxRef.current;
    if (!box || !natural) return;
    setFitScale(Math.min(1, box.clientWidth / natural.w, box.clientHeight / natural.h));
  }, [natural]);

  useEffect(() => {
    measureFit();
    window.addEventListener('resize', measureFit);
    return () => window.removeEventListener('resize', measureFit);
  }, [measureFit]);

  const step = useCallback((dir: 1 | -1) => setZoom((z) => nextZoom(z ?? fitScale, dir)), [fitScale]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === '+' || e.key === '=') step(1);
      else if (e.key === '-') step(-1);
      else if (e.key === '0') setZoom(null);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [step]);

  // Ctrl + rueda acerca la imagen y no toda la página (hay que registrarlo como no pasivo para poder detener el zoom del navegador).
  useEffect(() => {
    const box = boxRef.current;
    if (!box) return;
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey) return;
      e.preventDefault();
      step(e.deltaY < 0 ? 1 : -1);
    };
    box.addEventListener('wheel', onWheel, { passive: false });
    return () => box.removeEventListener('wheel', onWheel);
  }, [step]);

  const down = (e: PointerEvent<HTMLDivElement>) => {
    const box = boxRef.current;
    if (!box || e.button !== 0 || e.target !== imgRef.current) return;
    drag.current = { x: e.clientX, y: e.clientY, left: box.scrollLeft, top: box.scrollTop, moved: false };
    box.setPointerCapture(e.pointerId);
  };
  const move = (e: PointerEvent<HTMLDivElement>) => {
    const box = boxRef.current;
    const d = drag.current;
    if (!box || !d) return;
    const dx = e.clientX - d.x;
    const dy = e.clientY - d.y;
    if (Math.abs(dx) + Math.abs(dy) > 4) d.moved = true;
    box.scrollLeft = d.left - dx;
    box.scrollTop = d.top - dy;
  };
  const up = () => {
    const d = drag.current;
    drag.current = null;
    // Un clic sin arrastre alterna entre ajustada y tamaño real (o el doble, si ya cabía a tamaño real).
    if (d && !d.moved) setZoom((z) => (z === null ? (fitScale < 1 ? 1 : 2) : null));
  };

  const shown = zoom ?? fitScale;

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2">
      <div
        ref={boxRef}
        onPointerDown={down}
        onPointerMove={move}
        onPointerUp={up}
        onPointerCancel={() => {
          drag.current = null;
        }}
        className="flex min-h-0 flex-1 overflow-auto rounded-lg border border-slate-200 bg-white"
      >
        <img
          ref={imgRef}
          src={src}
          alt={alt}
          draggable={false}
          onLoad={(e) => setNatural({ w: e.currentTarget.naturalWidth || 1, h: e.currentTarget.naturalHeight || 1 })}
          style={zoom !== null && natural ? { width: natural.w * zoom, height: natural.h * zoom } : undefined}
          className={`m-auto select-none ${zoom === null ? 'max-h-full max-w-full object-contain cursor-zoom-in' : 'max-w-none shrink-0 cursor-grab active:cursor-grabbing'}`}
        />
      </div>

      <div className="flex shrink-0 items-center gap-1 self-center rounded-xl border border-slate-200 bg-white px-1.5 py-1">
        <button type="button" onClick={() => step(-1)} disabled={shown <= ZOOM_STEPS[0]} className={BTN} aria-label="Alejar" title="Alejar (−)">
          <i className="fas fa-magnifying-glass-minus" aria-hidden />
        </button>
        <span className="w-14 text-center text-xs font-semibold tabular-nums text-slate-600" aria-live="polite">
          {Math.round(shown * 100)} %
        </span>
        <button type="button" onClick={() => step(1)} disabled={shown >= ZOOM_STEPS[ZOOM_STEPS.length - 1]} className={BTN} aria-label="Acercar" title="Acercar (+)">
          <i className="fas fa-magnifying-glass-plus" aria-hidden />
        </button>
        <button type="button" onClick={() => setZoom(null)} className={`${BTN} text-xs font-medium`} title="Ajustar a la ventana (0)">
          Ajustar
        </button>
        <button type="button" onClick={() => setZoom(1)} className={`${BTN} text-xs font-medium`} title="Tamaño real">
          100 %
        </button>
      </div>
    </div>
  );
}

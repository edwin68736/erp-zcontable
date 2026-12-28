import { useEffect, useRef, type RefObject } from 'react';
import { drawBirthdayCard, loadCardImage, type BirthdayCardContent, type BirthdayCardTemplate } from '../../utils/birthdayCard';

interface BirthdayCardPreviewProps {
  template: BirthdayCardTemplate;
  content: BirthdayCardContent;
  logoUrl?: string;
  backgroundUrl?: string;
  /** Para exportar la tarjeta a PNG desde fuera. */
  canvasRef?: RefObject<HTMLCanvasElement>;
  className?: string;
}

/** Dibuja la tarjeta (1080×1080) y la muestra a la medida del contenedor. */
const BirthdayCardPreview = ({ template, content, logoUrl, backgroundUrl, canvasRef, className = '' }: BirthdayCardPreviewProps) => {
  const innerRef = useRef<HTMLCanvasElement>(null);
  const ref = canvasRef ?? innerRef;
  const needsBackground = template.design === 'custom';

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      const [logo, background] = await Promise.all([
        template.show_logo ? loadCardImage(logoUrl) : Promise.resolve(null),
        needsBackground ? loadCardImage(backgroundUrl) : Promise.resolve(null),
      ]);
      if (cancelled || !ref.current) return;
      drawBirthdayCard(ref.current, { template, content, logo, background });
    })();
    return () => {
      cancelled = true;
    };
  }, [template, content, logoUrl, backgroundUrl, needsBackground, ref]);

  return (
    <canvas
      ref={ref}
      role="img"
      aria-label={`Tarjeta de cumpleaños: ${content.title} ${content.name}`.trim()}
      className={`aspect-square w-full rounded-2xl border border-slate-200 bg-white shadow-sm ${className}`}
    />
  );
};

export default BirthdayCardPreview;

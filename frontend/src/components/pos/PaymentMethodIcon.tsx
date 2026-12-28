import { useEffect, useState } from 'react';

/** Imagen de cada método de pago (public/img/pagos). Lo que no se reconoce usa «otros». */
function paymentMethodImage(method: string): string {
  const s = method.trim().toLowerCase();
  if (s.includes('efectivo') || s.includes('cash') || s.includes('contado')) return '/img/pagos/efectivo.png';
  if (s.includes('yape')) return '/img/pagos/yape.png';
  if (s.includes('plin')) return '/img/pagos/plin.png';
  if (s.includes('tarjeta') || s.includes('card')) return '/img/pagos/tarjeta.png';
  if (s.includes('transfer')) return '/img/pagos/transferencia.png';
  return '/img/pagos/otros.png';
}

interface PaymentMethodIconProps {
  method: string;
  className?: string;
}

const PaymentMethodIcon = ({ method, className = 'h-7 w-7 object-contain' }: PaymentMethodIconProps) => {
  const src = paymentMethodImage(method);
  const [failed, setFailed] = useState(false);
  useEffect(() => setFailed(false), [src]);
  if (failed) return <i className="fas fa-credit-card text-xl text-slate-400" aria-hidden />;
  return <img src={src} alt="" aria-hidden className={className} onError={() => setFailed(true)} draggable={false} />;
};

export default PaymentMethodIcon;

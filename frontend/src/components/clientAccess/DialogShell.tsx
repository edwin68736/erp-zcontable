import { useEffect, type ReactNode } from 'react';
import { createPortal } from 'react-dom';

type Props = {
  title: string;
  onClose: () => void;
  /** Mientras se guarda no se puede cerrar con Esc ni haciendo clic fuera. */
  busy?: boolean;
  /** Ancho máximo: md (por defecto) o lg. */
  size?: 'md' | 'lg';
  children: ReactNode;
};

/**
 * Ventana de las pantallas de la app de clientes. Va por debajo de las alertas centradas (z-dialog) para que una
 * confirmación o un aviso siempre se vea encima. Se dibuja en `document.body`, pero los eventos de React suben por el árbol: los formularios de
 * dentro deben detener el `submit` (stopPropagation) porque esta ventana puede abrirse dentro del formulario de la ficha de empresa.
 */
const DialogShell = ({ title, onClose, busy = false, size = 'md', children }: Props) => {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !busy) onClose();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [busy, onClose]);

  return createPortal(
    <div
      className="fixed inset-0 z-panel overflow-y-auto bg-slate-900/40"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onMouseDown={(e) => {
        if (e.target === e.currentTarget && !busy) onClose();
      }}
    >
      <div className="flex min-h-full items-center justify-center p-4">
        <div className={`w-full ${size === 'lg' ? 'max-w-2xl' : 'max-w-lg'} space-y-3 rounded-xl bg-white p-5 shadow-xl`}>
          <h2 className="m-0 text-lg font-semibold text-slate-800">{title}</h2>
          {children}
        </div>
      </div>
    </div>,
    document.body,
  );
};

export default DialogShell;

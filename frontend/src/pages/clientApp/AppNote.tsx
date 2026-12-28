import type { ReactNode } from 'react';

/** Nota corta de lo que el cliente verá en la app («Esto se muestra en la app: …»). */
const AppNote = ({ children }: { children: ReactNode }) => (
  <p className="m-0 flex items-start gap-2 rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-xs text-sky-900">
    <i className="fas fa-mobile-screen-button mt-0.5" aria-hidden="true" />
    <span>
      <strong>Esto se muestra en la app:</strong> {children}
    </span>
  </p>
);

export default AppNote;

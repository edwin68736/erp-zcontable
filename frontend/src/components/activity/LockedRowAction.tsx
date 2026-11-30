type Props = {
  /** true = la empresa está suspendida; si no, la actividad está marcada «No corresponde». */
  suspendida?: boolean;
  /** Nombre de la marca (PDT 601 la llama «Sin planilla»). */
  markLabel?: string;
};

/** Ocupa el lugar del botón que abre el formulario cuando la actividad está bloqueada. */
export default function LockedRowAction({ suspendida, markLabel = 'No corresponde' }: Props) {
  const label = `${suspendida ? 'Suspendida' : markLabel} en este periodo: no se puede abrir ni cargar`;
  return (
    <span
      title={label}
      aria-label={label}
      className="inline-flex shrink-0 items-center justify-center w-8 h-8 rounded-full bg-slate-100 text-slate-400 cursor-not-allowed"
    >
      <i className="fas fa-lock text-xs" aria-hidden />
    </span>
  );
}

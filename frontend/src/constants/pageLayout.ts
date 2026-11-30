/** Contenedor de páginas de listado / trabajo: ocupa el ancho del área principal en pantallas grandes. */
export const PAGE_WORKSPACE_CLASS = 'w-full min-w-0 max-w-full space-y-3';

/**
 * Página que ocupa el alto de la ventana: cabecera y filtros quedan quietos y solo se desplaza el contenido, que va en un
 * `page-fill-body` con un `page-fill-scroll` dentro (reglas en index.css). En ventanas bajas o angostas se desplaza toda la
 * página, como las demás.
 */
export const PAGE_FILL_CLASS = 'w-full min-w-0 max-w-full flex flex-col gap-3 page-fill';

import { useEffect, useState } from 'react';
import Alert from '../components/ui/Alert';
import { parseSunatBridgeHash, SUNAT_BRIDGE_PATH } from '../utils/sunatBridge';
import { openSunatAccessUrl, SUNAT_TARGETS } from '../utils/sunatSol';

/**
 * Página intermedia para entrar a SUNAT / Pagos / SUNAFIL en otro navegador (ver utils/sunatBridge.ts). Es pública: no usa la
 * sesión de ZContable ni consulta nada; solo lee el «#» de la dirección. Entrar pide un clic porque cerrar la sesión anterior de
 * SUNAT abre una pestaña, y los navegadores solo lo permiten desde un clic.
 */
const OpenSunatBridge = () => {
  const [access, setAccess] = useState(() => parseSunatBridgeHash(window.location.hash));
  const [used, setUsed] = useState(false);

  useEffect(() => {
    // El enlace de un solo uso no debe quedar en la barra ni en el historial.
    const clean = () => window.history.replaceState(null, '', SUNAT_BRIDGE_PATH);
    if (window.location.hash) clean();
    // Pegar otro enlace en esta misma pestaña solo cambia el «#»: la página no se vuelve a cargar.
    const onHash = () => {
      if (!window.location.hash) return;
      setAccess(parseSunatBridgeHash(window.location.hash));
      setUsed(false);
      clean();
    };
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  const label = access ? SUNAT_TARGETS[access.target].label : 'SUNAT';

  const enter = () => {
    if (!access) return;
    openSunatAccessUrl(access.url, access.target);
    setUsed(true);
  };

  return (
    <main className="min-h-screen flex items-center justify-center bg-slate-100 p-4">
      <div className="w-full max-w-sm rounded-2xl border border-slate-200 bg-white p-6 text-center shadow-sm space-y-4">
        <h1 className="text-lg font-bold text-slate-900">Acceso a {label}</h1>
        {!access ? (
          <Alert variant="error">Este enlace no es válido o está incompleto. Genere uno nuevo desde ZContable y cópielo completo.</Alert>
        ) : used ? (
          <Alert variant="success">Se abrió {label} en otra pestaña. Ya puede cerrar esta.</Alert>
        ) : (
          <>
            <p className="text-sm text-slate-600">
              Entrará en este navegador. El enlace funciona una sola vez y vence en pocos minutos: no lo comparta.
            </p>
            <button type="button" autoFocus onClick={enter} className="w-full rounded-lg bg-slate-900 px-4 py-2.5 text-sm font-semibold text-white hover:bg-slate-800">
              Entrar a {label}
            </button>
          </>
        )}
      </div>
    </main>
  );
};

export default OpenSunatBridge;

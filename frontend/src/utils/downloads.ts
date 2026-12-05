import client from '../api/client';

/**
 * Instaladores que el ERP ofrece y que viajan DENTRO del propio backend (backend/downloads): el auxiliar de Windows (abre PLAME) y
 * la extensión del navegador (entra al facturador y a AFP Net). Se descargan del mismo servidor que atiende al ERP.
 */
export type InstallerName = 'ZContableHelper.exe' | 'ZContableAccesos.zip';

/** Dirección de descarga de un instalador (la del API del ERP; en desarrollo, el proxy `/api`). */
export function installerUrl(name: InstallerName): string {
  const base = (client.defaults.baseURL ?? '/api').replace(/\/+$/, '');
  return `${base}/downloads/${name}`;
}

/** Descarga el instalador sin salir de la pantalla (el servidor lo marca como adjunto). */
export function downloadInstaller(name: InstallerName): void {
  const a = document.createElement('a');
  a.href = installerUrl(name);
  a.download = name;
  a.rel = 'noopener';
  document.body.appendChild(a);
  a.click();
  a.remove();
}

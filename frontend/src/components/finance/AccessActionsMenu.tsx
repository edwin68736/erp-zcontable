import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { SUNAT_TARGETS, type SunatAccessTarget } from '../../utils/sunatSol';
import { accessSiteUrl, AFP_NET_URL } from '../../utils/accessLinks';
import { plameBlockedReason } from '../../utils/localHelper';
import { accessExtensionAvailable, openLoginViaExtension } from '../../utils/accessExtension';
import { downloadInstaller, installerUrl } from '../../utils/downloads';
import { notify } from '../../utils/notify';
import type { CompanyAccessCredentialRow } from '../../services/companyAccessCredentials';
import AccessHandoffModal from './AccessHandoffModal';

type Props = {
  row: CompanyAccessCredentialRow;
  /** Qué falta para el acceso directo a SUNAT de la empresa ('' si está todo). */
  solMissing: string;
  onOpenSunat: (row: CompanyAccessCredentialRow, target: SunatAccessTarget) => void;
  /** Abre PLAME en esta PC con la clave SOL de la empresa (lo hace el auxiliar local; ver utils/localHelper). */
  onOpenPlame: (row: CompanyAccessCredentialRow) => void;
};

/** Si la persona ya eligió «Entrar a mano» en esta sesión, no se le vuelve a ofrecer instalar la extensión en cada clic. */
const EXT_PROMPT_DISMISSED = 'zc_access_extension_prompt_dismissed';

const PILL =
  'inline-flex shrink-0 rounded-full bg-white ring-1 ring-slate-200 transition hover:brightness-95 hover:shadow-sm focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-400 disabled:cursor-not-allowed disabled:opacity-40 disabled:grayscale disabled:hover:brightness-100 disabled:hover:shadow-none';

type Item = {
  key: string;
  label: string;
  image: string;
  imageWidth: number;
  disabled: boolean;
  title: string;
  onClick: () => void;
};

/**
 * Columna «Accesos» de Claves SOL: un menú desplegable con los accesos de la empresa (SUNAT, Pagos, SUNAFIL, PLAME, AFP y
 * Facturador), cada uno con su botón y su logo. SUNAT, Pagos y SUNAFIL entran con la clave SOL; PLAME se abre en la PC con el
 * auxiliar local y entra solo; AFP y Facturador abren su sitio y ofrecen copiar el usuario y la clave guardados. El menú sale en una capa aparte (no lo recorta el desplazamiento de la tabla).
 */
export default function AccessActionsMenu({ row, solMissing, onOpenSunat, onOpenPlame }: Props) {
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<{ top: number; left: number } | null>(null);
  const [handoff, setHandoff] = useState<'afp' | 'facturador' | null>(null);
  /** Sin la extensión «ZContable Accesos», el facturador cae al modal de copiar usuario y contraseña (con una nota para instalarla). */
  const [noExtension, setNoExtension] = useState(false);
  const company = row.business_name || 'la empresa';

  const close = useCallback(() => setOpen(false), []);

  // Ubica el menú junto al botón; si abajo no cabe, sale hacia arriba.
  useLayoutEffect(() => {
    if (!open) return;
    const t = triggerRef.current?.getBoundingClientRect();
    const h = panelRef.current?.offsetHeight ?? 290;
    if (!t) return;
    const below = window.innerHeight - t.bottom;
    const top = below >= h + 12 ? t.bottom + 6 : Math.max(8, t.top - h - 6);
    setPos({ top, left: Math.min(t.left, window.innerWidth - 270) });
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      const el = e.target as Node;
      if (panelRef.current?.contains(el) || triggerRef.current?.contains(el)) return;
      close();
    };
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close();
    window.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', close);
    window.addEventListener('scroll', close, true);
    return () => {
      window.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', close);
      window.removeEventListener('scroll', close, true);
    };
  }, [open, close]);

  const sunatItem = (target: SunatAccessTarget): Item => {
    const t = SUNAT_TARGETS[target];
    return {
      key: target,
      label: t.label,
      image: t.image,
      imageWidth: t.imageWidth,
      disabled: Boolean(solMissing),
      title: solMissing ? `Falta ${solMissing}: complételo con "Editar"` : `Ingresar a ${t.label} con la clave SOL de esta empresa (abre una pestaña nueva)`,
      onClick: () => onOpenSunat(row, target),
    };
  };

  /**
   * AFP Net y Facturador: con la extensión «ZContable Accesos» instalada, abre el sitio y entra solo (rellena el formulario de acceso).
   * Sin ella ofrece instalarla (se descarga del propio ERP); en todo caso, o si faltan datos, abre el modal que deja copiarlos a mano.
   */
  const openWithExtension = async (kind: 'afp' | 'facturador', login: { url: string; usuario: string; clave: string; documento?: string }) => {
    if (login.usuario.trim() && login.clave) {
      if (await accessExtensionAvailable()) {
        const r = await openLoginViaExtension({ ...login, usuario: login.usuario.trim() });
        if (r.ok) return;
        notify.warning('No se pudo abrir con la extensión', 'Se muestra el acceso manual.');
      } else {
        let dismissed = false;
        try {
          dismissed = window.sessionStorage.getItem(EXT_PROMPT_DISMISSED) === '1';
        } catch {
          /* sin almacenamiento: se pregunta siempre */
        }
        if (!dismissed) {
          const install = await notify.confirm({
            title: 'Instale la extensión de ZContable',
            message:
              'Con la extensión «ZContable Accesos», este botón abre el sitio y entra solo, sin copiar usuario ni contraseña.\n\nSe instala una sola vez: 1) descargue y descomprima el archivo; 2) abra chrome://extensions (o edge://extensions) y active «Modo de desarrollador»; 3) pulse «Cargar descomprimida» y elija la carpeta.',
            confirmLabel: 'Descargar la extensión',
            cancelLabel: 'Entrar a mano',
            icon: 'info',
          });
          if (install) downloadInstaller('ZContableAccesos.zip');
          else
            try {
              window.sessionStorage.setItem(EXT_PROMPT_DISMISSED, '1');
            } catch {
              /* nada */
            }
        }
      }
      setNoExtension(true);
    }
    setHandoff(kind);
  };

  const plameBlocked = plameBlockedReason(row);
  const hasAfp = Boolean((row.afp_usuario ?? '').trim() || (row.afp_clave ?? '').trim());
  const facturadorUrl = accessSiteUrl(row.facturador_link);

  const items: Item[] = [
    sunatItem('sunat'),
    sunatItem('pagos'),
    sunatItem('sunafil'),
    {
      key: 'plame',
      label: 'PLAME',
      image: '/icons/acceso-plame.svg',
      imageWidth: 300,
      disabled: Boolean(plameBlocked),
      title: plameBlocked
        ? plameBlocked.startsWith('Falta') ? `${plameBlocked}: complételo con "Editar"` : plameBlocked
        : 'Abrir PLAME en esta PC y entrar con la clave SOL de esta empresa (requiere el auxiliar de ZContable)',
      onClick: () => onOpenPlame(row),
    },
    {
      key: 'afp',
      label: 'AFP Net',
      image: '/icons/acceso-afp.svg',
      imageWidth: 300,
      disabled: false,
      title: hasAfp ? 'Abrir AFP Net y entrar con el RUC, usuario y clave de esta empresa (el captcha lo escribe usted)' : 'Abrir AFP Net (esta empresa no tiene usuario ni clave AFP cargados)',
      onClick: () => void openWithExtension('afp', { url: AFP_NET_URL, usuario: row.afp_usuario ?? '', clave: row.afp_clave ?? '', documento: (row.ruc ?? '').trim() }),
    },
    {
      key: 'facturador',
      label: 'Facturador',
      image: '/icons/acceso-facturador.svg',
      imageWidth: 350,
      disabled: !facturadorUrl,
      title: facturadorUrl ? 'Abrir el facturador de esta empresa y entrar con su usuario y contraseña' : 'Falta el enlace del facturador: complételo con "Editar"',
      onClick: () => void openWithExtension('facturador', { url: facturadorUrl, usuario: row.facturador_usuario ?? '', clave: row.facturador_contrasena ?? '' }),
    },
  ];

  const extensionHint = noExtension ? (
    <>
      Para entrar sin copiar nada, instale la extensión <b>ZContable Accesos</b> (Chrome o Edge):{' '}
      <a href={installerUrl('ZContableAccesos.zip')} className="font-semibold underline" download>
        descargarla
      </a>
      .
    </>
  ) : null;

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={`Accesos de ${company}`}
        title="Accesos: SUNAT, Pagos, SUNAFIL, PLAME, AFP y Facturador"
        className="inline-flex h-7 items-center gap-1.5 rounded-full bg-white px-3 text-xs font-semibold text-slate-700 ring-1 ring-slate-300 transition hover:bg-slate-50 focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-400"
      >
        Accesos
        <i className={`fas fa-chevron-down text-2xs transition-transform ${open ? 'rotate-180' : ''}`} aria-hidden />
      </button>

      {open
        ? createPortal(
            <div
              ref={panelRef}
              role="menu"
              aria-label={`Accesos de ${company}`}
              style={{ position: 'fixed', top: pos?.top ?? -9999, left: pos?.left ?? -9999 }}
              className="z-dialog flex w-64 flex-col gap-1.5 rounded-xl border border-slate-200 bg-white p-2.5 shadow-xl"
            >
              <p className="m-0 px-1 text-2xs font-semibold uppercase tracking-wide text-slate-400">{company}</p>
              {items.map((it) => (
                <button
                  key={it.key}
                  type="button"
                  role="menuitem"
                  disabled={it.disabled}
                  title={it.title}
                  aria-label={`${it.label} de ${company}`}
                  onClick={() => {
                    close();
                    it.onClick();
                  }}
                  className={`${PILL} self-start`}
                >
                  <img src={it.image} width={it.imageWidth} height={96} alt="" aria-hidden draggable={false} className="h-7 w-auto max-w-none shrink-0 select-none" />
                </button>
              ))}
            </div>,
            document.body,
          )
        : null}

      {handoff === 'afp' ? (
        <AccessHandoffModal
          title="Acceso a AFP Net"
          companyName={company}
          url={AFP_NET_URL}
          openLabel="Abrir AFP Net"
          hint={extensionHint}
          fields={[
            { label: 'RUC', value: (row.ruc ?? '').trim() },
            { label: 'Usuario', value: row.afp_usuario ?? '' },
            { label: 'Clave', value: row.afp_clave ?? '', secret: true },
          ]}
          onClose={() => {
            setHandoff(null);
            setNoExtension(false);
          }}
        />
      ) : null}
      {handoff === 'facturador' && facturadorUrl ? (
        <AccessHandoffModal
          title="Acceso al facturador"
          companyName={company}
          url={facturadorUrl}
          openLabel="Abrir el facturador"
          hint={extensionHint}
          fields={[
            { label: 'Usuario', value: row.facturador_usuario ?? '' },
            { label: 'Contraseña', value: row.facturador_contrasena ?? '', secret: true },
          ]}
          onClose={() => {
            setHandoff(null);
            setNoExtension(false);
          }}
        />
      ) : null}
    </>
  );
}

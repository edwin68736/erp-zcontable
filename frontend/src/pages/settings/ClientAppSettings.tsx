import { useState } from 'react';
import PageHeading from '../../components/ui/PageHeading';
import AnnouncementsTab from '../clientApp/AnnouncementsTab';
import AppSettingsTab from '../clientApp/AppSettingsTab';
import PaymentAccountsTab from '../clientApp/PaymentAccountsTab';
import TeamTab from '../clientApp/TeamTab';

type TabId = 'settings' | 'team' | 'payments' | 'announcements';

const TABS: { id: TabId; label: string }[] = [
  { id: 'settings', label: 'Ajustes de la app' },
  { id: 'team', label: 'Equipo público' },
  { id: 'payments', label: 'Cuentas de pago' },
  { id: 'announcements', label: 'Comunicados' },
];

/**
 * Estudio → App de clientes: lo que la app Android «ZContable Clientes» muestra y que no sale del resto del ERP (horario,
 * WhatsApp, equipo, cuentas de pago y comunicados). La ruta exige el permiso estudio.client_access.manage; el servidor lo valida.
 * Los accesos de cada cliente (usuarios y claves) se gestionan en la ficha de cada empresa, pestaña «Accesos de clientes».
 */
const ClientAppSettings = () => {
  const [tab, setTab] = useState<TabId>('settings');

  return (
    <div className="space-y-3">
      <PageHeading hint="Datos que ve el cliente en la app Android «ZContable Clientes». Los usuarios y claves de cada cliente se administran en la ficha de la empresa, pestaña «Accesos de clientes».">
        App de clientes
      </PageHeading>

      <div className="flex flex-wrap gap-1 border-b border-slate-200" role="tablist">
        {TABS.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            onClick={() => setTab(t.id)}
            className={`-mb-px border-b-2 px-4 py-2 text-sm font-medium ${tab === t.id ? 'border-primary-600 text-primary-700' : 'border-transparent text-slate-500 hover:text-slate-700'}`}
          >
            {t.label}
          </button>
        ))}
      </div>

      {tab === 'settings' ? <AppSettingsTab /> : null}
      {tab === 'team' ? <TeamTab /> : null}
      {tab === 'payments' ? <PaymentAccountsTab /> : null}
      {tab === 'announcements' ? <AnnouncementsTab /> : null}
    </div>
  );
};

export default ClientAppSettings;

import { BrowserRouter as Router, Routes, Route, Navigate, useNavigate } from 'react-router-dom';
import { useEffect, type ReactElement } from 'react';
import Layout from './layouts/Layout';
import Dashboard from './pages/Dashboard';
import Companies from './pages/Companies';
import ExternalClients from './pages/ExternalClients';
import CompanyForm from './pages/CompanyForm';
import CompanyStatement from './pages/CompanyStatement';
import CompanyContacts from './pages/CompanyContacts';
import CompanyContactForm from './pages/CompanyContactForm';
import CompanyClientAccess from './pages/CompanyClientAccess';
import Documents from './pages/Documents';
import FiscalDocumentSeries from './pages/FiscalDocumentSeries';
import EInvoiceSettingsPage from './pages/settings/EInvoiceSettings';
import FiscalReceipts from './pages/FiscalReceipts';
import TaxSettlements from './pages/TaxSettlements';
import TaxSettlementNew from './pages/TaxSettlementNew';
import TaxSettlementDetail from './pages/TaxSettlementDetail';
import Comprobantes from './pages/Comprobantes';
import PlanCategories from './pages/PlanCategories';
import PlanCategoryForm from './pages/PlanCategoryForm';
import SubscriptionPlansList from './pages/SubscriptionPlansList';
import SubscriptionPlanForm from './pages/SubscriptionPlanForm';
import Products from './pages/Products';
import ProductForm from './pages/ProductForm';
import DocumentForm from './pages/DocumentForm';
import Payments from './pages/Payments';
import PaymentsVoided from './pages/PaymentsVoided';
import PaymentForm from './pages/PaymentForm';
import Reports from './pages/Reports';
import Settings from './pages/Settings';
import Profile from './pages/Profile';
import SecurityCenter from './pages/settings/SecurityCenter';
import ClientAppSettings from './pages/settings/ClientAppSettings';
import ActivityConfigurationSettings from './pages/settings/ActivityConfigurationSettings';
import Users from './pages/Users';
import UserForm from './pages/UserForm';
import RolePermissions from './pages/RolePermissions';
import Login from './pages/Login';
import OpenSunatBridge from './pages/OpenSunatBridge';
import ModuleComingSoon from './pages/ModuleComingSoon';
import AdminSectionPlaceholder from './pages/AdminSectionPlaceholder';
import IncorporationPage from './pages/administracion/IncorporationPage';
import IncorporationFilePage from './pages/administracion/IncorporationFilePage';
import IncorporationCollectionsPage from './pages/administracion/IncorporationCollectionsPage';
import IncorporationControlPage from './pages/administracion/IncorporationControlPage';
import IncorporationVouchersPage from './pages/administracion/IncorporationVouchersPage';
import IncorporationTariffPage from './pages/administracion/IncorporationTariffPage';
import IncorporationImportPage from './pages/administracion/IncorporationImportPage';
import IncorporationCertificatesPage from './pages/administracion/IncorporationCertificatesPage';
import IncorporationSunarpPage from './pages/administracion/IncorporationSunarpPage';
import IncorporationTemplatesPage from './pages/administracion/IncorporationTemplatesPage';
import AdminBirthdaysPage from './pages/administracion/AdminBirthdaysPage';
import BooksPage from './pages/administracion/BooksPage';
import BookLoansPage from './pages/administracion/BookLoansPage';
import BookTypesPage from './pages/administracion/BookTypesPage';
import BirthdayCardSettings from './pages/settings/BirthdayCardSettings';
import AdminCalendarPage from './pages/administracion/AdminCalendarPage';
import ToolUnderConstruction from './pages/tools/ToolUnderConstruction';
import ExchangeRates from './pages/finance/ExchangeRates';
import ItfCompanies from './pages/tools/itf/ItfCompanies';
import ItfCompany from './pages/tools/itf/ItfCompany';
import NpdCompanies from './pages/tools/npd/NpdCompanies';
import NpdCompany from './pages/tools/npd/NpdCompany';
import DetraccionesCompany from './pages/tools/detracciones/DetraccionesCompany';
import DamCompanies from './pages/tools/dam/DamCompanies';
import DamCompany from './pages/tools/dam/DamCompany';
import SireCompanies from './pages/tools/sire/SireCompanies';
import SireCompany from './pages/tools/sire/SireCompany';
import RhCompanies from './pages/tools/rh/RhCompanies';
import RhCompany from './pages/tools/rh/RhCompany';
import BuzonCompanies from './pages/tools/buzon/BuzonCompanies';
import BuzonCompany from './pages/tools/buzon/BuzonCompany';
import AssistantBuzonCompanyPage from './pages/assistant/buzon/AssistantBuzonCompanyPage';
import SupervisorBuzonCompanyPage from './pages/supervisors/buzon/SupervisorBuzonCompanyPage';
import SupervisorDashboard from './pages/supervisors/SupervisorDashboard';
import SupervisorPeriods from './pages/supervisors/SupervisorPeriods';
import SupervisorCompaniesPage from './pages/supervisors/SupervisorCompaniesPage';
import SupervisorSunatInboxListPage from './pages/supervisors/activities/SupervisorSunatInboxListPage';
import SupervisorSunatInboxDetailPage from './pages/supervisors/activities/SupervisorSunatInboxDetailPage';
import SupervisorDetraccionesListPage from './pages/supervisors/activities/SupervisorDetraccionesListPage';
import SupervisorDetraccionesDetailPage from './pages/supervisors/activities/SupervisorDetraccionesDetailPage';
import SupervisorPdt601ListPage from './pages/supervisors/activities/SupervisorPdt601ListPage';
import SupervisorPdt601DetailPage from './pages/supervisors/activities/SupervisorPdt601DetailPage';
import SupervisorPdt621ListPage from './pages/supervisors/activities/SupervisorPdt621ListPage';
import SupervisorPdt621DetailPage from './pages/supervisors/activities/SupervisorPdt621DetailPage';
import SupervisorControlDetail from './pages/supervisors/SupervisorControlDetail';
import SupervisorReports from './pages/supervisors/SupervisorReports';
import SupervisorNotifications from './pages/supervisors/SupervisorNotifications';
import SupervisorLiquidacionesListPage from './pages/supervisors/SupervisorLiquidacionesListPage';
import SupervisorLiquidacionCreatePage from './pages/supervisors/SupervisorLiquidacionCreatePage';
import FinanceCalendar from './pages/finance/FinanceCalendar';
import ActivityTemplates from './pages/finance/ActivityTemplates';
import ActivityTemplateForm from './pages/finance/ActivityTemplateForm';
import CompanyAccessCredentials from './pages/finance/CompanyAccessCredentials';
import SunatDueDatesCalendar from './pages/finance/SunatDueDatesCalendar';
import AssistantWorkspace from './pages/assistant/AssistantWorkspace';
import AssistantDashboard from './pages/assistant/AssistantDashboard';
import AssistantCompaniesPage from './pages/assistant/AssistantCompaniesPage';
import AssistantSunatInboxListPage from './pages/assistant/activities/AssistantSunatInboxListPage';
import AssistantSunatInboxDetailPage from './pages/assistant/activities/AssistantSunatInboxDetailPage';
import AssistantDetraccionesListPage from './pages/assistant/activities/AssistantDetraccionesListPage';
import AssistantDetraccionesDetailPage from './pages/assistant/activities/AssistantDetraccionesDetailPage';
import AssistantPreliminarVentasListPage from './pages/assistant/activities/AssistantPreliminarVentasListPage';
import AssistantPreliminarVentasDetailPage from './pages/assistant/activities/AssistantPreliminarVentasDetailPage';
import AssistantInformeDeudasListPage from './pages/assistant/activities/AssistantInformeDeudasListPage';
import { LegacyDetraccionesRedirect } from './components/activity/LegacyDetraccionesRedirect';
import PreliminarVentasListPage from './pages/activity/PreliminarVentasListPage';
import PreliminarVentasDetailPage from './pages/activity/PreliminarVentasDetailPage';
import PdfReportListPage from './pages/activity/PdfReportListPage';
import PdfReportDetailPage from './pages/activity/PdfReportDetailPage';
import AssistantPdt601ListPage from './pages/assistant/activities/AssistantPdt601ListPage';
import AssistantPdt601DetailPage from './pages/assistant/activities/AssistantPdt601DetailPage';
import AssistantPdt621ListPage from './pages/assistant/activities/AssistantPdt621ListPage';
import AssistantPdt621DetailPage from './pages/assistant/activities/AssistantPdt621DetailPage';
import ProtectedRoute from './components/ProtectedRoute';
import AreaSelector from './pages/areas/AreaSelector';
import Home from './pages/Home';
import PosSale from './pages/pos/PosSale';
import PosHistory from './pages/pos/PosHistory';
import { auth } from './services/auth';
import { RequirePermission } from './rbac/access';
import { P } from './rbac/codes';

/** Envuelve un elemento de ruta con la guarda de permiso (string) o alguno-de (array). */
const guard = (perm: string | string[], el: ReactElement): ReactElement =>
  Array.isArray(perm) ? (
    <RequirePermission anyOf={perm}>{el}</RequirePermission>
  ) : (
    <RequirePermission permission={perm}>{el}</RequirePermission>
  );

const Logout = () => {
  const navigate = useNavigate();

  useEffect(() => {
    auth.logout().finally(() => {
      navigate('/login', { replace: true });
    });
  }, [navigate]);

  return null;
};

function App() {
  return (
    <Router>
      <Routes>
        <Route path="/login" element={<Login />} />
        {/* Pública a propósito: se abre en otro navegador, donde no hay sesión (ver pages/OpenSunatBridge.tsx). */}
        <Route path="/abrir-sunat" element={<OpenSunatBridge />} />
        
        <Route element={<ProtectedRoute />}>
          <Route path="/" element={<Layout />}>
            {/* Entrada: el selector de áreas. Sin permiso propio: lo ve todo el que inicie sesión (las áreas sin acceso salen bloqueadas). */}
            <Route index element={<AreaSelector />} />
            <Route path="contabilidad" element={guard(P.accessAccounting, <Home area="contabilidad" />)} />
            <Route path="administracion" element={guard(P.accessAdministration, <Home area="administracion" />)} />
            <Route path="estudio" element={guard(P.accessStudioArea, <Home area="estudio" />)} />
            <Route path="administracion/recursos/calendario" element={guard(P.adminCalendarView, <AdminCalendarPage />)} />
            <Route path="administracion/recursos/cumpleanos" element={guard(P.adminBirthdaysView, <AdminBirthdaysPage />)} />
            <Route path="administracion/archivos-contables" element={guard(P.booksView, <BooksPage />)} />
            <Route path="administracion/archivos-contables/entregas" element={guard(P.booksView, <BookLoansPage />)} />
            <Route path="administracion/archivos-contables/tipos" element={guard(P.booksCatalog, <BookTypesPage />)} />
            <Route path="administracion/ventas" element={guard(P.adminSalesEmit, <PosSale />)} />
            <Route path="administracion/ventas/historial" element={guard(P.adminSalesHistory, <PosHistory />)} />
            <Route path="ventas" element={guard(P.salesEmit, <PosSale area="contabilidad" />)} />
            <Route path="ventas/historial" element={guard(P.salesHistory, <PosHistory area="contabilidad" />)} />
            <Route path="administracion/constitucion-empresas" element={guard(P.incorporationView, <IncorporationPage />)} />
            <Route path="administracion/constitucion-cobranzas" element={guard(P.incorporationView, <IncorporationCollectionsPage />)} />
            <Route path="administracion/constitucion-comprobantes" element={guard(P.incorporationView, <IncorporationVouchersPage />)} />
            <Route path="administracion/constitucion-tarifario" element={guard(P.incorporationView, <IncorporationTariffPage />)} />
            <Route path="administracion/constitucion-carga" element={guard(P.incorporationCatalog, <IncorporationImportPage />)} />
            <Route path="administracion/constitucion-control" element={guard(P.incorporationView, <IncorporationControlPage />)} />
            <Route path="administracion/constitucion-certificados" element={guard(P.incorporationView, <IncorporationCertificatesPage />)} />
            <Route path="administracion/constitucion-sunarp" element={guard(P.incorporationView, <IncorporationSunarpPage />)} />
            <Route path="administracion/constitucion-plantillas" element={guard(P.incorporationView, <IncorporationTemplatesPage />)} />
            <Route path="administracion/constitucion-empresas/:id" element={guard(P.incorporationView, <IncorporationFilePage />)} />
            <Route path="administracion/:slug" element={guard(P.accessAdministration, <AdminSectionPlaceholder />)} />
            <Route path="logout" element={<Logout />} />
            <Route path="dashboard" element={guard(P.dashboardView, <Dashboard />)} />
            <Route path="m/:slug" element={<ModuleComingSoon />} />
            {/* Herramientas: sin permisos por ahora; cada una muestra "En construcción". */}
            <Route path="tools/sire" element={guard(P.companyCredentialsView, <SireCompanies />)} />
            <Route path="tools/sire/:companyId" element={guard(P.companyCredentialsView, <SireCompany />)} />
            <Route path="tools/rh" element={guard(P.companyCredentialsView, <RhCompanies />)} />
            <Route path="tools/rh/:companyId" element={guard(P.companyCredentialsView, <RhCompany />)} />
            <Route path="tools/consulta-itf" element={guard(P.companyCredentialsView, <ItfCompanies />)} />
            <Route path="tools/consulta-itf/:companyId" element={guard(P.companyCredentialsView, <ItfCompany />)} />
            <Route path="tools/consulta-detracciones" element={guard(P.companyCredentialsView, <NpdCompanies />)} />
            <Route path="tools/consulta-detracciones/:companyId" element={guard(P.companyCredentialsView, <DetraccionesCompany />)} />
            <Route path="tools/consulta-detracciones/:companyId/npd" element={guard(P.companyCredentialsView, <NpdCompany />)} />
            <Route path="tools/consulta-dam" element={guard(P.companyCredentialsView, <DamCompanies />)} />
            <Route path="tools/consulta-dam/:companyId" element={guard(P.companyCredentialsView, <DamCompany />)} />
            <Route path="tools/notificaciones-sunat" element={guard(P.companyCredentialsView, <BuzonCompanies />)} />
            <Route path="tools/notificaciones-sunat/:companyId" element={guard(P.companyCredentialsView, <BuzonCompany />)} />
            <Route path="tools/:slug" element={<ToolUnderConstruction />} />
            <Route path="companies" element={guard(P.companiesView, <Companies />)} />
            <Route path="companies/external" element={guard([P.companiesExternalView, P.accessStudio], <ExternalClients />)} />
            <Route path="companies/new" element={guard(P.companiesCreate, <CompanyForm />)} />
            <Route path="companies/:id/edit" element={guard([P.companiesUpdate, P.companiesConvertToStudio], <CompanyForm />)} />
            <Route path="companies/:id/statement" element={guard(P.companiesView, <CompanyStatement />)} />
            <Route path="companies/:companyID/contacts" element={guard(P.companiesView, <CompanyContacts />)} />
            <Route path="companies/:companyID/contacts/new" element={guard(P.companiesView, <CompanyContactForm />)} />
            <Route path="companies/:companyID/contacts/:id/edit" element={guard(P.companiesView, <CompanyContactForm />)} />
            <Route path="companies/:companyID/client-access" element={guard(P.clientAccessManage, <CompanyClientAccess />)} />
            <Route path="documents" element={guard(P.documentsView, <Documents />)} />
            <Route path="tax-settlements" element={guard(P.taxSettlementsList, <TaxSettlements />)} />
            <Route path="tax-settlements/new" element={guard(P.taxSettlementsList, <TaxSettlementNew />)} />
            <Route path="tax-settlements/:id/edit" element={guard(P.taxSettlementsList, <TaxSettlementNew />)} />
            <Route path="tax-settlements/:id" element={guard(P.taxSettlementsList, <TaxSettlementDetail />)} />
            <Route path="comprobantes" element={guard(P.fiscalReceiptsList, <Comprobantes />)} />
            <Route path="tukifac/documentos" element={<Navigate to="/comprobantes" replace />} />
            <Route path="documents/tukifac" element={<Navigate to="/comprobantes" replace />} />
            <Route path="documents/fiscal-receipts" element={guard(P.fiscalReceiptsList, <FiscalReceipts />)} />
            <Route path="fiscal-receipts" element={<Navigate to="/comprobantes?status=pendiente_vincular" replace />} />
            <Route path="plan-categories" element={guard(P.planCategoriesView, <PlanCategories />)} />
            <Route path="plan-categories/new" element={guard(P.planCategoriesView, <PlanCategoryForm />)} />
            <Route path="plan-categories/:id/edit" element={guard(P.planCategoriesView, <PlanCategoryForm />)} />
            <Route path="subscription-plans" element={guard(P.subscriptionPlansView, <SubscriptionPlansList />)} />
            <Route path="subscription-plans/new" element={guard(P.subscriptionPlansView, <SubscriptionPlanForm />)} />
            <Route path="subscription-plans/:id/edit" element={guard(P.subscriptionPlansView, <SubscriptionPlanForm />)} />
            <Route path="products" element={guard(P.productsView, <Products area="contabilidad" />)} />
            <Route path="products/new" element={guard(P.productsCreate, <ProductForm area="contabilidad" />)} />
            <Route path="products/:id/edit" element={guard(P.productsUpdate, <ProductForm area="contabilidad" />)} />
            <Route path="administracion/productos" element={guard(P.adminProductsView, <Products area="administracion" />)} />
            <Route path="administracion/productos/nuevo" element={guard(P.adminProductsCreate, <ProductForm area="administracion" />)} />
            <Route path="administracion/productos/:id/editar" element={guard(P.adminProductsUpdate, <ProductForm area="administracion" />)} />
            <Route path="documents/new" element={guard(P.documentsView, <DocumentForm />)} />
            <Route path="documents/:id/edit" element={guard(P.documentsView, <DocumentForm />)} />
            <Route path="payments" element={guard(P.paymentsView, <Payments />)} />
            <Route path="payments/voided" element={guard(P.paymentsViewVoided, <PaymentsVoided />)} />
            <Route path="payments/new" element={guard(P.paymentsView, <PaymentForm />)} />
            <Route path="payments/:id/edit" element={guard(P.paymentsView, <PaymentForm />)} />
            <Route path="reports/financial" element={guard(P.reportsFinancialView, <Reports />)} />
            <Route path="supervisors/dashboard" element={guard(P.supervisorsDashboardView, <SupervisorDashboard />)} />
            <Route path="supervisors/periods" element={guard(P.supervisorsPeriodsView, <SupervisorPeriods />)} />
            <Route path="supervisors/companies" element={guard(P.supervisorsControlsView, <SupervisorCompaniesPage />)} />
            <Route path="supervisors/liquidaciones" element={guard(P.supervisorsLiquidationsView, <SupervisorLiquidacionesListPage />)} />
            <Route path="supervisors/liquidaciones/crear/:companyId" element={guard(P.supervisorsLiquidationsView, <SupervisorLiquidacionCreatePage />)} />
            <Route path="supervisors/liquidaciones/editar/:settlementId" element={guard(P.supervisorsLiquidationsView, <SupervisorLiquidacionCreatePage />)} />
            <Route path="supervisors/liquidaciones/ver/:settlementId" element={guard(P.supervisorsLiquidationsView, <SupervisorLiquidacionCreatePage />)} />
            <Route path="supervisors/activities" element={<Navigate to="/supervisors/dashboard" replace />} />
            <Route path="supervisors/activities/pdt-601" element={guard(P.supervisorsControlsView, <SupervisorPdt601ListPage />)} />
            <Route path="supervisors/activities/pdt-601/:companyId" element={guard(P.supervisorsControlsView, <SupervisorPdt601DetailPage />)} />
            <Route path="supervisors/activities/pdt-621" element={guard(P.supervisorsControlsView, <SupervisorPdt621ListPage />)} />
            <Route path="supervisors/activities/pdt-621/:companyId" element={guard(P.supervisorsControlsView, <SupervisorPdt621DetailPage />)} />
            <Route path="supervisors/activities/sunat-inbox" element={guard(P.supervisorsControlsView, <SupervisorSunatInboxListPage />)} />
            <Route path="supervisors/activities/sunat-inbox/:companyId" element={guard(P.supervisorsControlsView, <SupervisorSunatInboxDetailPage />)} />
            <Route path="supervisors/notificaciones-sunat/:companyId" element={guard(P.companyCredentialsView, <SupervisorBuzonCompanyPage />)} />
            <Route path="supervisors/activities/detracciones" element={guard(P.supervisorsControlsView, <SupervisorDetraccionesListPage />)} />
            <Route path="supervisors/activities/detracciones/:companyId" element={guard(P.supervisorsControlsView, <SupervisorDetraccionesDetailPage />)} />
            <Route path="supervisors/activities/preliminar-ventas" element={guard(P.supervisorsControlsView, <PreliminarVentasListPage workspace="supervisor" />)} />
            <Route path="supervisors/activities/preliminar-ventas/:companyId/:slotIndex" element={guard(P.supervisorsControlsView, <PreliminarVentasDetailPage workspace="supervisor" />)} />
            <Route path="supervisors/activities/informe-detracciones" element={guard(P.supervisorsControlsView, <PdfReportListPage workspace="supervisor" slug="informe-detracciones" />)} />
            <Route path="supervisors/activities/informe-detracciones/:companyId" element={guard(P.supervisorsControlsView, <PdfReportDetailPage workspace="supervisor" slug="informe-detracciones" />)} />
            <Route path="supervisors/activities/siscont-balances" element={guard(P.supervisorsControlsView, <PdfReportListPage workspace="supervisor" slug="siscont-balances" />)} />
            <Route path="supervisors/activities/siscont-balances/:companyId" element={guard(P.supervisorsControlsView, <PdfReportDetailPage workspace="supervisor" slug="siscont-balances" />)} />
            <Route path="supervisors/activities/distractions" element={<LegacyDetraccionesRedirect workspace="supervisor" />} />
            <Route path="supervisors/activities/distractions/:companyId" element={<LegacyDetraccionesRedirect workspace="supervisor" />} />
            <Route path="supervisors/controls" element={<Navigate to="/supervisors/dashboard" replace />} />
            <Route path="supervisors/controls/:id" element={guard(P.supervisorsControlsView, <SupervisorControlDetail />)} />
            <Route path="supervisors/reports" element={guard(P.supervisorsReportsView, <SupervisorReports />)} />
            <Route path="supervisors/notifications" element={guard(P.supervisorsNotificationsView, <SupervisorNotifications />)} />
            <Route path="finance/calendar" element={guard(P.financeCalendarView, <FinanceCalendar />)} />
            <Route path="finance/activity-templates">
              <Route index element={guard([P.financeCalendarManage, P.settingsFirmView], <ActivityTemplates />)} />
              <Route path="new" element={guard([P.financeCalendarManage, P.settingsFirmView], <ActivityTemplateForm />)} />
              <Route path=":id/edit" element={guard([P.financeCalendarManage, P.settingsFirmView], <ActivityTemplateForm />)} />
            </Route>
            <Route path="finance/tipo-de-cambio" element={<ExchangeRates />} />
            <Route path="tools/tipo-de-cambio" element={<Navigate to="/finance/tipo-de-cambio" replace />} />
            <Route path="finance/claves-sol" element={guard(P.companyCredentialsView, <CompanyAccessCredentials />)} />
            <Route path="finance/sunat-due-dates" element={guard(P.financeSunatDueDatesView, <SunatDueDatesCalendar />)} />
            <Route path="assistant" element={guard(P.supervisorsControlsView, <AssistantWorkspace />)} />
            <Route path="assistant/dashboard" element={guard(P.supervisorsDashboardView, <AssistantDashboard />)} />
            <Route path="assistant/companies" element={guard(P.companyCredentialsView, <AssistantCompaniesPage />)} />
            <Route path="assistant/activities" element={<Navigate to="/assistant" replace />} />
            <Route path="assistant/activities/pdt-601" element={guard(P.supervisorsControlsView, <AssistantPdt601ListPage />)} />
            <Route path="assistant/activities/pdt-601/:companyId" element={guard(P.supervisorsControlsView, <AssistantPdt601DetailPage />)} />
            <Route path="assistant/activities/pdt-621" element={guard(P.supervisorsControlsView, <AssistantPdt621ListPage />)} />
            <Route path="assistant/activities/pdt-621/:companyId" element={guard(P.supervisorsControlsView, <AssistantPdt621DetailPage />)} />
            <Route path="assistant/activities/sunat-inbox" element={guard(P.supervisorsControlsView, <AssistantSunatInboxListPage />)} />
            <Route path="assistant/activities/sunat-inbox/:companyId" element={guard(P.supervisorsControlsView, <AssistantSunatInboxDetailPage />)} />
            <Route path="assistant/notificaciones-sunat/:companyId" element={guard(P.companyCredentialsView, <AssistantBuzonCompanyPage />)} />
            <Route path="assistant/activities/detracciones" element={guard(P.supervisorsControlsView, <AssistantDetraccionesListPage />)} />
            <Route path="assistant/activities/detracciones/:companyId" element={guard(P.supervisorsControlsView, <AssistantDetraccionesDetailPage />)} />
            <Route path="assistant/activities/preliminar-ventas" element={guard(P.supervisorsControlsView, <AssistantPreliminarVentasListPage />)} />
            <Route path="assistant/activities/preliminar-ventas/:companyId/:slotIndex" element={guard(P.supervisorsControlsView, <AssistantPreliminarVentasDetailPage />)} />
            <Route path="assistant/activities/informe-detracciones" element={guard(P.supervisorsControlsView, <PdfReportListPage workspace="assistant" slug="informe-detracciones" />)} />
            <Route path="assistant/activities/informe-detracciones/:companyId" element={guard(P.supervisorsControlsView, <PdfReportDetailPage workspace="assistant" slug="informe-detracciones" />)} />
            <Route path="assistant/activities/siscont-balances" element={guard(P.supervisorsControlsView, <PdfReportListPage workspace="assistant" slug="siscont-balances" />)} />
            <Route path="assistant/activities/siscont-balances/:companyId" element={guard(P.supervisorsControlsView, <PdfReportDetailPage workspace="assistant" slug="siscont-balances" />)} />
            <Route path="assistant/activities/informe-deudas" element={guard(P.supervisorsControlsView, <AssistantInformeDeudasListPage />)} />
            <Route path="assistant/activities/distractions" element={<LegacyDetraccionesRedirect workspace="assistant" />} />
            <Route path="assistant/activities/distractions/:companyId" element={<LegacyDetraccionesRedirect workspace="assistant" />} />
            <Route path="assistant/notifications" element={guard(P.supervisorsNotificationsView, <SupervisorNotifications />)} />
            <Route path="assistant/controls" element={<Navigate to="/assistant" replace />} />
            <Route path="assistant/controls/:id" element={guard(P.supervisorsControlsView, <SupervisorControlDetail />)} />
            {/* Ventas pasó al área Administración: las URLs antiguas siguen funcionando. */}
            <Route path="pos" element={<Navigate to="/administracion/ventas" replace />} />
            <Route path="pos/history" element={<Navigate to="/administracion/ventas/historial" replace />} />
            <Route path="settings/security" element={guard([P.securityEventsView, P.securityDevicesManage], <SecurityCenter />)} />
            <Route path="settings/client-app" element={guard(P.clientAccessManage, <ClientAppSettings />)} />
            <Route path="settings/firm" element={guard(P.settingsFirmView, <Settings />)} />
            <Route path="settings/activity-configuration" element={guard(P.settingsFirmView, <ActivityConfigurationSettings />)} />
            <Route path="settings/birthday-card" element={guard(P.settingsFirmView, <BirthdayCardSettings />)} />
            <Route path="settings/fiscal-series" element={guard([P.fiscalSeriesView, P.seriesAdministracionView], <FiscalDocumentSeries />)} />
            <Route path="settings/einvoice" element={guard(P.settingsFirmView, <EInvoiceSettingsPage />)} />
            <Route path="users" element={guard(P.usersView, <Users />)} />
            <Route path="users/roles" element={guard(P.rbacRolesView, <RolePermissions />)} />
            <Route path="users/new" element={guard(P.usersView, <UserForm />)} />
            <Route path="users/:id/edit" element={guard(P.usersView, <UserForm />)} />
            
            {/* Rutas anidadas para formularios (por ahora placeholders) */}
            <Route path="profile" element={<Profile />} />
          </Route>
        </Route>
      </Routes>
    </Router>
  );
}

export default App;

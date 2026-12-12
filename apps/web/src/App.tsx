import { BrowserRouter, Route, Routes } from "react-router-dom";
import { ProtectedLayout } from "./components/layout/protected-layout";
import { APIKeysPage } from "./pages/api-keys-page";
import { AuditPage } from "./pages/audit-page";
import { EngagementsPage } from "./pages/engagements-page";
import { LabPage } from "./pages/lab-page";
import { LoginPage } from "./pages/login-page";
import { NotFoundPage } from "./pages/not-found-page";
import { OverviewPage } from "./pages/overview-page";
import { PoliciesPage } from "./pages/policies-page";
import { ReportDetailPage } from "./pages/report-detail-page";
import { ReportsPage } from "./pages/reports-page";
import { RunDetailPage } from "./pages/run-detail-page";
import { RunsPage } from "./pages/runs-page";
import { ServiceAccountsPage } from "./pages/service-accounts-page";
import { SettingsPage } from "./pages/settings-page";
import { SystemPage } from "./pages/system-page";
import { ToolDetailPage } from "./pages/tool-detail-page";
import { ToolsPage } from "./pages/tools-page";
import { UsersPage } from "./pages/users-page";

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<ProtectedLayout />}>
          <Route index element={<OverviewPage />} />
          <Route path="tools" element={<ToolsPage />} />
          <Route path="tools/:id" element={<ToolDetailPage />} />
          <Route path="runs" element={<RunsPage />} />
          <Route path="runs/:id" element={<RunDetailPage />} />
          <Route path="lab" element={<LabPage />} />
          <Route path="reports" element={<ReportsPage />} />
          <Route path="reports/:id" element={<ReportDetailPage />} />
          <Route path="engagements" element={<EngagementsPage />} />
          <Route path="policies" element={<PoliciesPage />} />
          <Route path="users" element={<UsersPage />} />
          <Route path="service-accounts" element={<ServiceAccountsPage />} />
          <Route path="api-keys" element={<APIKeysPage />} />
          <Route path="audit" element={<AuditPage />} />
          <Route path="settings" element={<SettingsPage />} />
          <Route path="system" element={<SystemPage />} />
        </Route>
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
    </BrowserRouter>
  );
}

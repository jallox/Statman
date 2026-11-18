import { Route, Routes } from "react-router-dom";
import { AppShell } from "@/components/layout/app-shell";
import { LoginPage } from "@/features/auth/login-page";
import { AuditPage } from "@/features/audit/audit-page";
import { GroupsPage } from "@/features/groups/groups-page";
import { MonitorDetailPage } from "@/features/monitors/monitor-detail-page";
import { MonitorFormPage } from "@/features/monitors/monitor-form-page";
import { MonitorsPage } from "@/features/monitors/monitors-page";
import { NotFoundPage } from "@/features/not-found-page";
import { OverviewPage } from "@/features/overview/overview-page";
import { SettingsPage } from "@/features/settings/settings-page";
import { StatusPageDetailPage } from "@/features/status-pages/status-page-detail-page";
import { StatusPagesPage } from "@/features/status-pages/status-pages-page";
import { UsersPage } from "@/features/users/users-page";
import { ProtectedRoute } from "@/lib/auth";

export function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route
        element={
          <ProtectedRoute>
            <AppShell />
          </ProtectedRoute>
        }
      >
        <Route index element={<OverviewPage />} />
        <Route
          path="monitors"
          element={
            <ProtectedRoute permission="monitor:read">
              <MonitorsPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="monitors/new"
          element={
            <ProtectedRoute permission="monitor:write">
              <MonitorFormPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="monitors/:id"
          element={
            <ProtectedRoute permission="monitor:read">
              <MonitorDetailPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="monitors/:id/edit"
          element={
            <ProtectedRoute permission="monitor:write">
              <MonitorFormPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="groups"
          element={
            <ProtectedRoute permission="group:read">
              <GroupsPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="status-pages"
          element={
            <ProtectedRoute permission="statuspage:read">
              <StatusPagesPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="status-pages/:id"
          element={
            <ProtectedRoute permission="statuspage:read">
              <StatusPageDetailPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="users"
          element={
            <ProtectedRoute permission="user:read">
              <UsersPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="audit"
          element={
            <ProtectedRoute permission="audit:read">
              <AuditPage />
            </ProtectedRoute>
          }
        />
        <Route
          path="settings"
          element={
            <ProtectedRoute permission="settings:read">
              <SettingsPage />
            </ProtectedRoute>
          }
        />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  );
}

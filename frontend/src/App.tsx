import { useEffect } from "react";
import { Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { toast } from "sonner";
import { AppLayout } from "@/components/layout/AppLayout";
import { isAdmin } from "@/lib/utils";
import { useAuthStore } from "@/stores/auth";
import LoginPage from "@/pages/LoginPage";
import DashboardPage from "@/pages/DashboardPage";
import RequestsPage from "@/pages/RequestsPage";
import CreateRequestPage from "@/pages/CreateRequestPage";
import RequestDetailPage from "@/pages/RequestDetailPage";
import UsersPage from "@/pages/UsersPage";
import AnalyticsPage from "@/pages/AnalyticsPage";
import NotFoundPage from "@/pages/NotFoundPage";

export default function App() {
  const token = useAuthStore((state) => state.token);
  const user = useAuthStore((state) => state.user);
  const clear = useAuthStore((state) => state.clear);
  const isExpired = useAuthStore((state) => state.isExpired);
  const location = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    function onUnauthorized() {
      if (location.pathname !== "/login") {
        toast.error("Сессия истекла. Войдите снова.");
        navigate("/login", { replace: true });
      }
    }
    window.addEventListener("accessflow:unauthorized", onUnauthorized);
    return () => window.removeEventListener("accessflow:unauthorized", onUnauthorized);
  }, [location.pathname, navigate]);

  useEffect(() => {
    if (token && isExpired()) {
      clear();
    }
  }, [token, isExpired, clear]);

  const authenticated = Boolean(token && user && !isExpired());

  return (
    <Routes>
      <Route
        path="/login"
        element={authenticated ? <Navigate to="/" replace /> : <LoginPage />}
      />
      <Route
        element={
          authenticated ? (
            <AppLayout />
          ) : (
            <Navigate to="/login" replace state={{ from: location.pathname }} />
          )
        }
      >
        <Route index element={<DashboardPage />} />
        <Route path="requests" element={<RequestsPage />} />
        <Route path="requests/new" element={<CreateRequestPage />} />
        <Route path="requests/:id" element={<RequestDetailPage />} />
        <Route path="analytics" element={<AnalyticsPage />} />
        <Route
          path="users"
          element={user && isAdmin(user.roles) ? <UsersPage /> : <Navigate to="/" replace />}
        />
      </Route>
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  );
}

import { useEffect } from "react";
import { Navigate, Outlet, useLocation, useNavigate } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { AppShell } from "./app-shell";
import { MFAEnrollmentGate } from "./mfa-enrollment-gate";
import { Splash } from "./splash";
import { ErrorState } from "../states";
import { useMe } from "../../features/auth/useAuth";
import { ApiError } from "../../lib/api/client";

export function ProtectedLayout() {
  const query = useMe();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const location = useLocation();

  useEffect(() => {
    const handler = () => {
      queryClient.removeQueries({ queryKey: ["me"] });
      navigate("/login", { replace: true, state: { from: location.pathname } });
    };
    window.addEventListener("monarch:unauthorized", handler);
    return () => window.removeEventListener("monarch:unauthorized", handler);
  }, [location.pathname, navigate, queryClient]);

  if (query.isLoading) {
    return <Splash />;
  }

  if (query.isError) {
    if (query.error instanceof ApiError && query.error.status === 401) {
      return <Navigate to="/login" replace state={{ from: location.pathname }} />;
    }
    return (
      <div className="mx-auto flex min-h-screen max-w-lg items-center p-6">
        <ErrorState
          title="Control plane unavailable"
          message="Monarch could not verify the current session. Check the gateway and database, then retry."
          onRetry={() => query.refetch()}
        />
      </div>
    );
  }

  if (!query.data) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  }

  const enrollmentRequired = (query.data as typeof query.data & { mfa_enrollment_required?: boolean }).mfa_enrollment_required;
  if (enrollmentRequired) {
    return <MFAEnrollmentGate />;
  }

  return (
    <AppShell>
      <Outlet />
    </AppShell>
  );
}

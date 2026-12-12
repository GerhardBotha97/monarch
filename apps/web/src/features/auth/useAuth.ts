import { useQuery } from "@tanstack/react-query";
import { fetchMe } from "./api";

export function useMe() {
  return useQuery({
    queryKey: ["me"],
    queryFn: fetchMe,
    staleTime: 30_000,
    retry: false,
  });
}

export function useAuth() {
  const query = useMe();
  const identity = query.data ?? null;
  const extended = query.data as (typeof query.data & { mfa_enrollment_required?: boolean }) | undefined;

  return {
    identity,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    user: identity?.user ?? null,
    workspace: identity?.workspace ?? null,
    session: identity?.session ?? null,
    mfaEnrollmentRequired: extended?.mfa_enrollment_required ?? false,
    can: (permission: string) => identity?.permissions.includes(permission) ?? false,
  };
}

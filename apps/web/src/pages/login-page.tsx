import { useState, type FormEvent } from "react";
import { Navigate, useLocation, useNavigate, useSearchParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  Eye,
  EyeOff,
  FileSearch,
  KeyRound,
  Loader2,
  Lock,
  Mail,
  ShieldCheck,
} from "lucide-react";
import { Brand } from "../components/layout/brand";
import { Splash } from "../components/layout/splash";
import { Alert } from "../components/ui/alert";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { Label } from "../components/ui/label";
import { login } from "../features/auth/api";
import { verifyMFA, oidcEnabled } from "../features/auth/api";
import { useMe } from "../features/auth/useAuth";
import { ApiError, errorMessage } from "../lib/api/client";

const assurances = [
  {
    icon: ShieldCheck,
    title: "Governed by design",
    body: "Deny-by-default access, server-side sessions and auditable administrative changes.",
  },
  {
    icon: FileSearch,
    title: "Assessment traceability",
    body: "Tool versions, documentation state and report compatibility stay visible in one registry.",
  },
  {
    icon: KeyRound,
    title: "Credential hygiene",
    body: "Argon2id password storage, HTTP-only session cookies and no client-side authorization decisions.",
  },
];

export function LoginPage() {
  const me = useMe();
  const navigate = useNavigate();
  const location = useLocation();
  const queryClient = useQueryClient();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [challenge, setChallenge] = useState<string | null>(null);
  const [mfaCode, setMfaCode] = useState("");
  const [searchParams] = useSearchParams();

  const from = safeReturnPath((location.state as { from?: string } | null)?.from);
  const sso = useQuery({ queryKey: ["oidc-enabled"], queryFn: oidcEnabled, retry: false, staleTime: 300_000 });

  const mutation = useMutation({
    mutationFn: login,
    onSuccess: (result) => {
      if ("mfa_required" in result) {
        setChallenge(result.challenge_token);
        return;
      }
      queryClient.setQueryData(["me"], result);
      navigate(from, { replace: true });
    },
  });

  const mfaMutation = useMutation({
    mutationFn: () => verifyMFA(challenge ?? "", mfaCode.trim()),
    onSuccess: (identity) => {
      queryClient.setQueryData(["me"], identity);
      navigate(from, { replace: true });
    },
  });

  if (me.isLoading) {
    return <Splash label="Checking for an existing session…" />;
  }
  if (me.data) {
    return <Navigate to={from} replace />;
  }

  const error = challenge ? mfaMutation.error : mutation.error;
  const errorText =
    error instanceof ApiError && error.status === 401
      ? "The email, password or authenticator code is incorrect."
      : error instanceof ApiError && error.status === 429
        ? "Too many authentication attempts. Wait a minute before trying again."
        : error
          ? errorMessage(error)
          : null;

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!email.trim() || !password) return;
    mutation.mutate({ email: email.trim(), password });
  }

  function onMfaSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!challenge || mfaCode.trim().length < 6) return;
    mfaMutation.mutate();
  }

  return (
    <div className="grid grid-cols-1 min-h-screen lg:grid-cols-[1.08fr_1fr]">
      <section className="relative hidden flex-col justify-between overflow-hidden border-r border-zinc-800/70 p-12 lg:flex">
        <div className="absolute inset-0 -z-10 bg-[radial-gradient(900px_500px_at_20%_0%,rgba(245,158,11,0.09),transparent_60%),radial-gradient(700px_400px_at_100%_100%,rgba(16,185,129,0.05),transparent_55%)]" />
        <Brand />

        <div className="max-w-xl space-y-8">
          <div className="space-y-4">
            <p className="text-xs font-semibold uppercase tracking-[0.22em] text-amber-400/90">
              Monarch v0.1.0 — Control Plane
            </p>
            <h1 className="text-4xl font-semibold leading-[1.12] tracking-tight text-zinc-50 xl:text-5xl">
              One governed plane for security assessment tooling.
            </h1>
            <p className="text-sm leading-relaxed text-zinc-400 xl:text-base">
              Register external tools, preserve version history and keep every administrative
              action accountable. Strix, Artex and Decepticon are registered through validated
              declarative manifests.
            </p>
          </div>

          <div className="space-y-4">
            {assurances.map((item) => (
              <div key={item.title} className="flex gap-3.5">
                <div className="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900/70">
                  <item.icon className="size-4 text-amber-300/80" />
                </div>
                <div>
                  <p className="text-sm font-medium text-zinc-200">{item.title}</p>
                  <p className="mt-0.5 max-w-md text-xs leading-relaxed text-zinc-500">{item.body}</p>
                </div>
              </div>
            ))}
          </div>
        </div>

        <div className="flex items-center gap-3 text-[11px] text-zinc-600">
          <span className="size-1.5 rounded-full bg-emerald-400/80" />
          Management and governance plane. No offensive execution API.
        </div>
      </section>

      <section className="flex min-h-screen items-center justify-center px-5 py-12 sm:px-8">
        <div className="w-full max-w-sm">
          <div className="mb-8 lg:hidden">
            <Brand />
          </div>

          <div className="space-y-2">
            <h2 className="text-xl font-semibold tracking-tight text-zinc-50">Sign in to Monarch</h2>
            <p className="text-sm text-zinc-500">Administrative access is restricted to authorized personnel.</p>
          </div>

          {searchParams.get("error") === "sso_failed" || searchParams.get("error") === "sso_unavailable" ? (
            <Alert variant="danger" title="SSO sign-in failed" className="mt-5">
              The identity provider did not complete the sign-in flow. Try again or use local credentials.
            </Alert>
          ) : null}

          {challenge ? (
            <form className="mt-7 space-y-5" onSubmit={onMfaSubmit}>
              <Alert variant="info" title="Multi-factor authentication required">
                Enter the six-digit code from your authenticator app, or a recovery code.
              </Alert>
              {errorText ? (
                <Alert variant={error instanceof ApiError && error.status === 429 ? "warning" : "danger"} title="Verification failed">
                  {errorText}
                </Alert>
              ) : null}
              <div className="space-y-2">
                <Label htmlFor="mfa-code">Authenticator code</Label>
                <Input
                  id="mfa-code"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  autoFocus
                  placeholder="123456"
                  value={mfaCode}
                  onChange={(event) => setMfaCode(event.target.value)}
                />
              </div>
              <Button type="submit" className="w-full" size="lg" disabled={mfaMutation.isPending}>
                {mfaMutation.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />}
                {mfaMutation.isPending ? "Verifying…" : "Verify and continue"}
              </Button>
              <Button
                type="button"
                variant="ghost"
                className="w-full"
                onClick={() => {
                  setChallenge(null);
                  setMfaCode("");
                  mfaMutation.reset();
                }}
              >
                Use a different account
              </Button>
            </form>
          ) : (
            <form className="mt-7 space-y-5" onSubmit={onSubmit}>
              {errorText ? (
                <Alert variant={error instanceof ApiError && error.status === 429 ? "warning" : "danger"} title="Sign-in failed">
                  {errorText}
                  {error instanceof ApiError && error.requestId ? (
                    <span className="mt-1 block font-mono text-[10px] opacity-60">Request {error.requestId}</span>
                  ) : null}
                </Alert>
              ) : null}

              <div className="space-y-2">
                <Label htmlFor="email">Email</Label>
                <div className="relative">
                  <Mail className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-zinc-500" />
                  <Input
                    id="email"
                    name="email"
                    type="email"
                    autoComplete="username"
                    autoFocus
                    required
                    placeholder="you@organization.com"
                    className="pl-9"
                    value={email}
                    onChange={(event) => setEmail(event.target.value)}
                  />
                </div>
              </div>

              <div className="space-y-2">
                <Label htmlFor="password">Password</Label>
                <div className="relative">
                  <Lock className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-zinc-500" />
                  <Input
                    id="password"
                    name="password"
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    required
                    placeholder="Enter your password"
                    className="pl-9 pr-10"
                    value={password}
                    onChange={(event) => setPassword(event.target.value)}
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword((value) => !value)}
                    className="focus-ring absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-1.5 text-zinc-500 hover:text-zinc-300"
                    aria-label={showPassword ? "Hide password" : "Show password"}
                  >
                    {showPassword ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                  </button>
                </div>
              </div>

              <Button type="submit" className="w-full" size="lg" disabled={mutation.isPending}>
                {mutation.isPending ? <Loader2 className="animate-spin" /> : null}
                {mutation.isPending ? "Verifying credentials…" : "Sign in"}
                {!mutation.isPending ? <ArrowRight /> : null}
              </Button>

              {sso.data?.enabled ? (
                <a
                  href={`/api/v1/auth/oidc/start?redirect=${encodeURIComponent(from)}`}
                  className="focus-ring flex h-10 w-full items-center justify-center gap-2 rounded-lg border border-zinc-700 text-sm text-zinc-200 hover:bg-zinc-900"
                >
                  <ShieldCheck className="size-4" /> Sign in with enterprise SSO
                </a>
              ) : null}
            </form>
          )}

          <div className="mt-8 space-y-4 border-t border-zinc-800/70 pt-5">
            <p className="text-[11px] leading-relaxed text-zinc-600">
              Sessions are server-side and expire after 30 minutes of inactivity (12 hours absolute).
              Authentication attempts are rate limited and recorded in the audit log.
            </p>
            <p className="text-[10px] uppercase tracking-[0.16em] text-zinc-700">
              Authorized use only · Monarch v0.1.0
            </p>
          </div>
        </div>
      </section>
    </div>
  );
}

function safeReturnPath(value: string | undefined): string {
  if (!value || !value.startsWith("/") || value.startsWith("//") || value.startsWith("/login")) {
    return "/";
  }
  return value;
}

import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { Crown, KeyRound, Loader2, LogOut, ShieldCheck } from "lucide-react";
import { Alert } from "../ui/alert";
import { Button } from "../ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../ui/card";
import { Input } from "../ui/input";
import { Label } from "../ui/label";
import { logout } from "../../features/auth/api";
import { mfaEnable, mfaSetup } from "../../features/settings/api";
import { useAuth } from "../../features/auth/useAuth";
import { errorMessage } from "../../lib/api/client";

export function MFAEnrollmentGate() {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [setup, setSetup] = useState<{ secret: string; otpauth_url: string } | null>(null);
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState<string[] | null>(null);
  const start = useMutation({ mutationFn: mfaSetup, onSuccess: setSetup });
  const enable = useMutation({
    mutationFn: () => mfaEnable(code),
    onSuccess: (result) => {
      setRecovery(result.recovery_codes);
      setSetup(null);
      void queryClient.invalidateQueries({ queryKey: ["me"] });
    },
  });
  const signOut = useMutation({
    mutationFn: logout,
    onSettled: () => {
      queryClient.clear();
      navigate("/login", { replace: true });
    },
  });

  return (
    <div className="flex min-h-screen items-center justify-center p-4">
      <Card className="w-full max-w-xl">
        <CardHeader className="border-b border-zinc-800/70">
          <div className="mb-3 flex items-center gap-3">
            <div className="flex size-9 items-center justify-center rounded-lg border border-amber-400/25 bg-amber-400/10">
              <Crown className="size-5 text-amber-300" />
            </div>
            <div>
              <p className="text-sm font-semibold tracking-[0.18em] text-zinc-100">MONARCH</p>
              <p className="text-[10px] uppercase tracking-[0.16em] text-zinc-500">Administrator security gate</p>
            </div>
          </div>
          <CardTitle className="flex items-center gap-2"><ShieldCheck className="size-4 text-amber-300" /> Multi-factor enrollment required</CardTitle>
          <CardDescription>
            The platform policy requires privileged accounts to enroll a TOTP authenticator before
            accessing operational data. Signed in as {user?.email}.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4 pt-5">
          {recovery ? (
            <div className="space-y-3">
              <Alert variant="success" title="MFA enabled">Store these recovery codes offline. They are shown only once.</Alert>
              <div className="grid grid-cols-2 gap-1 rounded-lg border border-amber-400/25 bg-amber-400/[0.04] p-3 font-mono text-xs text-amber-100 sm:grid-cols-5">{recovery.map((value) => <span key={value}>{value}</span>)}</div>
              <div className="flex gap-2">
                <Button onClick={async () => { await navigator.clipboard.writeText(recovery.join("\n")); }}><KeyRound /> Copy codes</Button>
                <Button onClick={() => queryClient.invalidateQueries({ queryKey: ["me"] })}>Continue to Monarch</Button>
              </div>
            </div>
          ) : setup ? (
            <>
              {enable.isError ? <Alert variant="danger">{errorMessage(enable.error)}</Alert> : null}
              <Alert variant="info" title="Add this secret to your authenticator app">
                <span className="break-all font-mono text-xs">{setup.secret}</span>
              </Alert>
              <p className="break-all font-mono text-[10px] text-zinc-600">{setup.otpauth_url}</p>
              <form className="flex gap-2" onSubmit={(event) => { event.preventDefault(); enable.mutate(); }}>
                <div className="flex-1 space-y-1.5">
                  <Label htmlFor="gate-code" className="normal-case tracking-normal">Six-digit code</Label>
                  <Input id="gate-code" inputMode="numeric" autoFocus value={code} onChange={(event) => setCode(event.target.value)} />
                </div>
                <Button type="submit" className="mt-6" disabled={enable.isPending || code.length < 6}>
                  {enable.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />} Verify
                </Button>
              </form>
            </>
          ) : (
            <>
              {start.isError ? <Alert variant="danger">{errorMessage(start.error)}</Alert> : null}
              <Button disabled={start.isPending} onClick={() => start.mutate()}>
                {start.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />} Set up authenticator
              </Button>
            </>
          )}
          <div className="border-t border-zinc-800/70 pt-4">
            <Button variant="ghost" size="sm" onClick={() => signOut.mutate()} disabled={signOut.isPending}><LogOut /> Sign out</Button>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}

import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, Loader2, Pencil, Plus, ShieldCheck, UserPlus, Users } from "lucide-react";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { EmptyState, ErrorState } from "../components/states";
import { Alert } from "../components/ui/alert";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Checkbox } from "../components/ui/checkbox";
import { Field } from "../components/ui/field";
import { Input } from "../components/ui/input";
import { Modal } from "../components/ui/modal";
import { Skeleton } from "../components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";
import { createUser, listRoles, listUsers, resetUserPassword, updateUser } from "../features/admin/api";
import { useAuth } from "../features/auth/useAuth";
import { errorMessage } from "../lib/api/client";
import { formatRelative, formatUTC } from "../lib/format";
import type { UserSummary } from "../lib/api/types";

export function UsersPage() {
  const { can, user: currentUser } = useAuth();
  const queryClient = useQueryClient();
  const [createOpen, setCreateOpen] = useState(false);
  const [editing, setEditing] = useState<UserSummary | null>(null);
  const [resetUser, setResetUser] = useState<UserSummary | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const users = useQuery({ queryKey: ["users"], queryFn: listUsers, enabled: can("users:manage") });
  const roles = useQuery({ queryKey: ["roles"], queryFn: listRoles, enabled: can("users:manage") });

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ["users"] });
    void queryClient.invalidateQueries({ queryKey: ["roles"] });
    void queryClient.invalidateQueries({ queryKey: ["audit"] });
  };

  if (!can("users:manage")) {
    return <PermissionDenied title="Users & Roles" />;
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Administration"
        title="Users & Roles"
        description="Manage local accounts, role assignments and credential resets. Disabled accounts cannot authenticate."
        actions={
          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <UserPlus /> New user
          </Button>
        }
      />
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      <Card>
        <CardHeader className="flex-row items-start justify-between space-y-0">
          <div>
            <CardTitle>Accounts</CardTitle>
            <CardDescription>{users.data?.users.length ?? 0} local identities in this workspace.</CardDescription>
          </div>
          <Badge variant="outline">
            <Users className="size-3" /> {users.data?.users.length ?? 0}
          </Badge>
        </CardHeader>
        <CardContent className="p-0">
          {users.isLoading || roles.isLoading ? (
            <div className="space-y-2 p-5">{Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-12 w-full" />)}</div>
          ) : users.isError ? (
            <div className="p-5"><ErrorState message={errorMessage(users.error)} onRetry={() => users.refetch()} /></div>
          ) : !users.data?.users.length ? (
            <EmptyState icon={<Users className="size-8" />} title="No users" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>User</TableHead>
                  <TableHead>Roles</TableHead>
                  <TableHead>MFA</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Last sign-in</TableHead>
                  <TableHead className="text-right">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {users.data.users.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell>
                      <p className="text-sm text-zinc-200">{item.display_name}</p>
                      <p className="text-[11px] text-zinc-500">{item.email}</p>
                    </TableCell>
                    <TableCell>
                      <div className="flex flex-wrap gap-1">
                        {item.roles.map((role) => <Badge key={role} variant="outline" className="capitalize">{role.replaceAll("_", " ")}</Badge>)}
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant={item.mfa_enabled ? "success" : "muted"}>{item.mfa_enabled ? "Enabled" : "Not enrolled"}</Badge>
                    </TableCell>
                    <TableCell><StateBadge value={item.is_active ? "enabled" : "disabled"} /></TableCell>
                    <TableCell title={formatUTC(item.last_login_at)}>
                      <span className="text-xs text-zinc-500">{item.last_login_at ? formatRelative(item.last_login_at) : "Never"}</span>
                    </TableCell>
                    <TableCell>
                      <div className="flex justify-end gap-1">
                        <Button variant="ghost" size="sm" onClick={() => setEditing(item)}><Pencil /> Edit</Button>
                        <Button variant="ghost" size="sm" onClick={() => setResetUser(item)}><KeyRound /> Reset</Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <CreateUserModal
        open={createOpen}
        roles={roles.data?.roles ?? []}
        onClose={() => setCreateOpen(false)}
        onCreated={(name) => {
          setCreateOpen(false);
          setNotice(`User ${name} created.`);
          refresh();
        }}
      />
      {editing ? (
        <EditUserModal
          user={editing}
          roles={roles.data?.roles ?? []}
          isSelf={editing.id === currentUser?.id}
          onClose={() => setEditing(null)}
          onSaved={(name) => {
            setEditing(null);
            setNotice(`User ${name} updated.`);
            refresh();
          }}
        />
      ) : null}
      {resetUser ? (
        <ResetPasswordModal
          user={resetUser}
          onClose={() => setResetUser(null)}
          onSaved={() => {
            setNotice(`Password reset for ${resetUser.email}; active sessions were revoked.`);
            setResetUser(null);
            refresh();
          }}
        />
      ) : null}
    </div>
  );
}

function CreateUserModal({
  open,
  roles,
  onClose,
  onCreated,
}: {
  open: boolean;
  roles: Array<{ key: string; name: string }>;
  onClose: () => void;
  onCreated: (name: string) => void;
}) {
  const [email, setEmail] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [selected, setSelected] = useState<string[]>(["viewer"]);
  const mutation = useMutation({ mutationFn: createUser });

  function submit(event: FormEvent) {
    event.preventDefault();
    mutation.mutate(
      { email, display_name: displayName, password, roles: selected },
      { onSuccess: (user) => onCreated(user.display_name) },
    );
  }

  return (
    <Modal open={open} title="Create user" description="Set a temporary password and assign at least one role." onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        <Field label="Email" required><Input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} /></Field>
        <Field label="Display name" required><Input required value={displayName} onChange={(e) => setDisplayName(e.target.value)} /></Field>
        <Field label="Temporary password" required hint="Minimum 15 characters. The user should rotate it after first sign-in.">
          <Input type="password" required value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <RolePicker roles={roles} selected={selected} onChange={setSelected} />
        <Button type="submit" className="w-full" disabled={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" /> : <Plus />} Create user
        </Button>
      </form>
    </Modal>
  );
}

function EditUserModal({
  user,
  roles,
  isSelf,
  onClose,
  onSaved,
}: {
  user: UserSummary;
  roles: Array<{ key: string; name: string }>;
  isSelf: boolean;
  onClose: () => void;
  onSaved: (name: string) => void;
}) {
  const [displayName, setDisplayName] = useState(user.display_name);
  const [isActive, setIsActive] = useState(user.is_active);
  const [selected, setSelected] = useState<string[]>(user.roles);
  const mutation = useMutation({
    mutationFn: () => updateUser(user.id, { display_name: displayName, is_active: isActive, roles: selected }),
  });

  return (
    <Modal open title={`Edit ${user.email}`} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          mutation.mutate(undefined, { onSuccess: (updated) => onSaved(updated.display_name) });
        }}
      >
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        <Field label="Display name" required><Input required value={displayName} onChange={(e) => setDisplayName(e.target.value)} /></Field>
        <label className="flex items-center gap-2 text-xs text-zinc-300">
          <Checkbox checked={isActive} disabled={isSelf} onChange={(e) => setIsActive(e.target.checked)} />
          Account is active
        </label>
        <RolePicker roles={roles} selected={selected} onChange={setSelected} />
        <Button type="submit" className="w-full" disabled={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" /> : <ShieldCheck />} Save changes
        </Button>
      </form>
    </Modal>
  );
}

function ResetPasswordModal({ user, onClose, onSaved }: { user: UserSummary; onClose: () => void; onSaved: () => void }) {
  const [password, setPassword] = useState("");
  const mutation = useMutation({ mutationFn: () => resetUserPassword(user.id, password) });
  return (
    <Modal open title={`Reset password for ${user.email}`} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          mutation.mutate(undefined, { onSuccess: onSaved });
        }}
      >
        {mutation.isError ? <Alert variant="danger">{errorMessage(mutation.error)}</Alert> : null}
        <Field label="New password" required hint="All active sessions for this user are revoked.">
          <Input type="password" required value={password} onChange={(e) => setPassword(e.target.value)} />
        </Field>
        <Button type="submit" className="w-full" disabled={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" /> : <KeyRound />} Reset password
        </Button>
      </form>
    </Modal>
  );
}

function RolePicker({ roles, selected, onChange }: { roles: Array<{ key: string; name: string }>; selected: string[]; onChange: (roles: string[]) => void }) {
  return (
    <div className="space-y-2">
      <p className="text-[11px] font-medium uppercase tracking-[0.12em] text-zinc-500">Roles</p>
      <div className="grid gap-2 sm:grid-cols-2">
        {roles.map((role) => (
          <label key={role.key} className="flex items-center gap-2 rounded-lg border border-zinc-800 bg-zinc-900/40 px-3 py-2 text-xs text-zinc-300">
            <Checkbox
              checked={selected.includes(role.key)}
              onChange={(event) => {
                if (event.target.checked) onChange([...selected, role.key]);
                else onChange(selected.filter((value) => value !== role.key));
              }}
            />
            {role.name}
          </label>
        ))}
      </div>
    </div>
  );
}

export function PermissionDenied({ title }: { title: string }) {
  return (
    <div className="space-y-6">
      <PageHeader title={title} />
      <Card className="p-8"><p className="text-sm text-zinc-400">Your role does not include permission for this page.</p></Card>
    </div>
  );
}

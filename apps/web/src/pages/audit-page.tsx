import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  ChevronLeft,
  ChevronRight,
  Filter,
  Lock,
  RefreshCw,
  RotateCcw,
  ScrollText,
  Search,
} from "lucide-react";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { EmptyState, ErrorState } from "../components/states";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Input, Select } from "../components/ui/input";
import { Skeleton } from "../components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";
import { listAuditEvents } from "../features/audit/api";
import { useAuth } from "../features/auth/useAuth";
import { errorMessage } from "../lib/api/client";
import { formatRelative, formatUTC, humanizeAction } from "../lib/format";

type Filters = {
  action: string;
  outcome: "" | "success" | "failure";
  resourceType: string;
  limit: number;
};

const defaultFilters: Filters = {
  action: "",
  outcome: "",
  resourceType: "",
  limit: 50,
};

export function AuditPage() {
  const { can } = useAuth();
  const [draft, setDraft] = useState<Filters>(defaultFilters);
  const [applied, setApplied] = useState<Filters>(defaultFilters);
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [cursorStack, setCursorStack] = useState<Array<string | undefined>>([]);

  const audit = useQuery({
    queryKey: ["audit", "page", applied, cursor],
    queryFn: () =>
      listAuditEvents({
        limit: applied.limit,
        cursor,
        action: applied.action,
        outcome: applied.outcome || undefined,
        resourceType: applied.resourceType,
      }),
    enabled: can("audit:read"),
  });

  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setApplied({ ...draft, action: draft.action.trim(), resourceType: draft.resourceType.trim() });
    setCursor(undefined);
    setCursorStack([]);
  }

  function resetFilters() {
    setDraft(defaultFilters);
    setApplied(defaultFilters);
    setCursor(undefined);
    setCursorStack([]);
  }

  function older() {
    if (!audit.data?.next_cursor) return;
    setCursorStack((previous) => [...previous, cursor]);
    setCursor(audit.data.next_cursor);
  }

  function newer() {
    if (!cursorStack.length) return;
    const next = [...cursorStack];
    const target = next.pop();
    setCursorStack(next);
    setCursor(target);
  }

  if (!can("audit:read")) {
    return (
      <div className="space-y-6">
        <PageHeader eyebrow="Governance" title="Audit Logs" />
        <Card className="p-8">
          <div className="flex items-center gap-3 text-sm text-zinc-400">
            <Lock className="size-5 text-zinc-600" />
            Your role does not include the audit:read permission.
          </div>
        </Card>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Governance"
        title="Audit Logs"
        description="Append-only administrative and security events. Times are rendered in UTC."
        actions={
          <>
            <Badge variant="outline">
              <ScrollText className="size-3" />
              {audit.data?.events.length ?? 0} on page
            </Badge>
            <Button variant="outline" size="sm" onClick={() => audit.refetch()} disabled={audit.isFetching}>
              <RefreshCw className={audit.isFetching ? "animate-spin" : undefined} /> Refresh
            </Button>
          </>
        }
      />

      <Card>
        <CardHeader className="border-b border-zinc-800/70">
          <CardTitle className="flex items-center gap-2">
            <Filter className="size-3.5 text-zinc-500" /> Filters
          </CardTitle>
          <CardDescription>Filter by action prefix, outcome or resource type.</CardDescription>
        </CardHeader>
        <CardContent className="pt-5">
          <form onSubmit={applyFilters} className="grid grid-cols-1 gap-3 md:grid-cols-[1.5fr_1fr_1fr_auto_auto] md:items-end">
            <div className="space-y-1.5">
              <label className="text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500" htmlFor="action-filter">
                Action prefix
              </label>
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 size-3.5 -translate-y-1/2 text-zinc-500" />
                <Input
                  id="action-filter"
                  value={draft.action}
                  onChange={(event) => setDraft((value) => ({ ...value, action: event.target.value }))}
                  placeholder="e.g. tool."
                  className="pl-8 font-mono text-xs"
                />
              </div>
            </div>
            <div className="space-y-1.5">
              <label className="text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500" htmlFor="outcome-filter">
                Outcome
              </label>
              <Select
                id="outcome-filter"
                value={draft.outcome}
                onChange={(event) =>
                  setDraft((value) => ({ ...value, outcome: event.target.value as Filters["outcome"] }))
                }
              >
                <option value="">Any outcome</option>
                <option value="success">Success</option>
                <option value="failure">Failure</option>
              </Select>
            </div>
            <div className="space-y-1.5">
              <label className="text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500" htmlFor="resource-filter">
                Resource type
              </label>
              <Input
                id="resource-filter"
                value={draft.resourceType}
                onChange={(event) => setDraft((value) => ({ ...value, resourceType: event.target.value }))}
                placeholder="e.g. tool"
              />
            </div>
            <div className="space-y-1.5">
              <label className="text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-500" htmlFor="limit-filter">
                Page size
              </label>
              <Select
                id="limit-filter"
                value={draft.limit}
                onChange={(event) => setDraft((value) => ({ ...value, limit: Number(event.target.value) }))}
                className="w-24"
              >
                <option value={25}>25</option>
                <option value={50}>50</option>
                <option value={100}>100</option>
                <option value={200}>200</option>
              </Select>
            </div>
            <div className="flex gap-2">
              <Button type="submit" size="sm">
                Apply
              </Button>
              <Button type="button" variant="ghost" size="sm" onClick={resetFilters}>
                <RotateCcw /> Reset
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      <Card>
        <CardContent className="p-0">
          {audit.isLoading ? (
            <div className="space-y-2 p-5">
              {Array.from({ length: 6 }).map((_, index) => (
                <Skeleton key={index} className="h-11 w-full" />
              ))}
            </div>
          ) : audit.isError ? (
            <div className="p-5">
              <ErrorState message={errorMessage(audit.error)} onRetry={() => audit.refetch()} />
            </div>
          ) : !audit.data?.events.length ? (
            <EmptyState
              icon={<ScrollText className="size-8" />}
              title="No matching audit events"
              description="Adjust the filters or perform an administrative action to generate an event."
            />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Time</TableHead>
                  <TableHead>Actor</TableHead>
                  <TableHead>Action</TableHead>
                  <TableHead>Resource</TableHead>
                  <TableHead>Outcome</TableHead>
                  <TableHead>Request</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {audit.data.events.map((event) => (
                  <TableRow key={event.id}>
                    <TableCell>
                      <p className="text-xs text-zinc-300">{formatUTC(event.created_at)}</p>
                      <p className="mt-0.5 text-[10px] text-zinc-600">{formatRelative(event.created_at)}</p>
                    </TableCell>
                    <TableCell>
                      <p className="text-xs text-zinc-300">
                        {event.actor_email ?? (event.actor_type === "system" ? "System" : "Anonymous")}
                      </p>
                      <p className="mt-0.5 font-mono text-[10px] text-zinc-600">{event.actor_type}</p>
                    </TableCell>
                    <TableCell>
                      <p className="text-xs text-zinc-300">{humanizeAction(event.action)}</p>
                      <p className="mt-0.5 font-mono text-[10px] text-zinc-600">{event.action}</p>
                    </TableCell>
                    <TableCell>
                      <p className="text-xs text-zinc-300">{event.resource_type}</p>
                      {event.resource_id ? (
                        <p className="mt-0.5 max-w-40 truncate font-mono text-[10px] text-zinc-600" title={event.resource_id}>
                          {event.resource_id}
                        </p>
                      ) : null}
                    </TableCell>
                    <TableCell>
                      <StateBadge value={event.outcome} />
                    </TableCell>
                    <TableCell>
                      <span className="font-mono text-[10px] text-zinc-600" title={event.request_id ?? undefined}>
                        {event.request_id ? `${event.request_id.slice(0, 8)}…` : "—"}
                      </span>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <div className="flex items-center justify-between">
        <p className="text-[11px] text-zinc-600">
          Cursor pagination · newest first · server-enforced 200 event maximum
        </p>
        <div className="flex gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={newer}
            disabled={cursorStack.length === 0 || audit.isFetching}
          >
            <ChevronLeft /> Newer
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={older}
            disabled={!audit.data?.next_cursor || audit.isFetching}
          >
            Older <ChevronRight />
          </Button>
        </div>
      </div>
    </div>
  );
}

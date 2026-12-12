import { useDeferredValue, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
import { Boxes, ChevronRight, FileWarning, Search, ShieldCheck } from "lucide-react";
import { PageHeader } from "../components/page-header";
import { StateBadge } from "../components/state-badge";
import { EmptyState, ErrorState } from "../components/states";
import { Badge } from "../components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "../components/ui/card";
import { Input } from "../components/ui/input";
import { Skeleton } from "../components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";
import { useAuth } from "../features/auth/useAuth";
import { listTools } from "../features/tools/api";
import { errorMessage } from "../lib/api/client";
import { formatRelative, formatUTC } from "../lib/format";

export function ToolsPage() {
  const { can } = useAuth();
  const navigate = useNavigate();
  const [search, setSearch] = useState("");
  const deferredSearch = useDeferredValue(search.trim());

  const tools = useQuery({
    queryKey: ["tools", { q: deferredSearch }],
    queryFn: () => listTools({ q: deferredSearch }),
  });

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Integrations"
        title="Tool Registry"
        description="Declarative registrations for externally managed security tooling. Administrative state never deletes historical records."
        actions={
          <Badge variant="outline">
            <Boxes className="size-3" />
            {tools.data?.tools.length ?? 0} registered
          </Badge>
        }
      />

      <Card>
        <CardHeader className="gap-4 border-b border-zinc-800/70 sm:flex-row sm:items-center sm:justify-between sm:space-y-0">
          <div>
            <CardTitle>Registered modules</CardTitle>
            <CardDescription>
              Only Strix is registered in this MVP. New tools are added through validated manifests.
            </CardDescription>
          </div>
          <div className="relative w-full sm:w-72">
            <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-zinc-500" />
            <Input
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder="Search name, slug or description"
              className="pl-9"
              aria-label="Search tools"
            />
          </div>
        </CardHeader>
        <CardContent className="p-0">
          {tools.isLoading ? (
            <div className="space-y-2 p-5">
              {Array.from({ length: 4 }).map((_, index) => (
                <Skeleton key={index} className="h-12 w-full" />
              ))}
            </div>
          ) : tools.isError ? (
            <div className="p-5">
              <ErrorState message={errorMessage(tools.error)} onRetry={() => tools.refetch()} />
            </div>
          ) : !tools.data?.tools.length ? (
            <EmptyState
              icon={<Boxes className="size-8" />}
              title={deferredSearch ? "No tools match this search" : "No tools registered"}
              description={
                deferredSearch
                  ? "Try a different name, slug or description."
                  : "Add a declarative manifest under integrations/manifests and restart the gateway."
              }
            />
          ) : (
            <>
              <div className="hidden md:block">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Tool</TableHead>
                      <TableHead>Integration</TableHead>
                      <TableHead>Administrative</TableHead>
                      <TableHead>Version</TableHead>
                      <TableHead>Installation</TableHead>
                      <TableHead>Documentation</TableHead>
                      <TableHead>Updated</TableHead>
                      <TableHead className="w-10" />
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {tools.data.tools.map((tool) => {
                      const documented = Boolean(tool.homepage || tool.user_guide);
                      return (
                        <TableRow
                          key={tool.id}
                          className="cursor-pointer"
                          onClick={() => navigate(`/tools/${tool.slug}`)}
                        >
                          <TableCell>
                            <div className="flex items-center gap-3">
                              <div className="flex size-9 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900">
                                <ShieldCheck className="size-4 text-amber-300/90" />
                              </div>
                              <div className="min-w-0">
                                <Link
                                  to={`/tools/${tool.slug}`}
                                  onClick={(event) => event.stopPropagation()}
                                  className="focus-ring rounded text-sm font-medium text-zinc-100 hover:text-amber-200"
                                >
                                  {tool.name}
                                </Link>
                                <p className="font-mono text-[10px] text-zinc-600">{tool.slug}</p>
                              </div>
                            </div>
                          </TableCell>
                          <TableCell>
                            <Badge variant="outline">{tool.integration_type}</Badge>
                          </TableCell>
                          <TableCell>
                            <StateBadge value={tool.admin_state} />
                          </TableCell>
                          <TableCell>
                            <div className="flex flex-col gap-1">
                              <span className="font-mono text-xs text-zinc-300">
                                {tool.current_version ?? "Not reported"}
                              </span>
                              <StateBadge value={tool.version_state} />
                            </div>
                          </TableCell>
                          <TableCell>
                            <StateBadge value={tool.installation_state} />
                          </TableCell>
                          <TableCell>
                            {documented ? (
                              <Badge variant="success">Linked</Badge>
                            ) : (
                              <Badge variant="warning">
                                <FileWarning className="size-3" /> Pending
                              </Badge>
                            )}
                          </TableCell>
                          <TableCell title={formatUTC(tool.updated_at)}>
                            <span className="text-xs text-zinc-500">{formatRelative(tool.updated_at)}</span>
                          </TableCell>
                          <TableCell>
                            <ChevronRight className="size-4 text-zinc-600" />
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
              </div>

              <div className="divide-y divide-zinc-800/60 md:hidden">
                {tools.data.tools.map((tool) => {
                  const documented = Boolean(tool.homepage || tool.user_guide);
                  return (
                    <Link key={tool.id} to={`/tools/${tool.slug}`} className="block p-4 active:bg-zinc-900/60">
                      <div className="flex items-start gap-3">
                        <div className="flex size-9 shrink-0 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900">
                          <ShieldCheck className="size-4 text-amber-300/90" />
                        </div>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center justify-between gap-2">
                            <div className="min-w-0">
                              <p className="truncate text-sm font-medium text-zinc-100">{tool.name}</p>
                              <p className="font-mono text-[10px] text-zinc-600">{tool.slug}</p>
                            </div>
                            <ChevronRight className="size-4 shrink-0 text-zinc-600" />
                          </div>
                          <p className="mt-1.5 line-clamp-2 text-[11px] leading-relaxed text-zinc-500">
                            {tool.description || "No description recorded."}
                          </p>
                          <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
                            <StateBadge value={tool.admin_state} />
                            <StateBadge value={tool.version_state} />
                            <Badge variant="outline">{tool.integration_type}</Badge>
                            {documented ? (
                              <Badge variant="success">Docs linked</Badge>
                            ) : (
                              <Badge variant="warning">
                                <FileWarning className="size-3" /> Docs pending
                              </Badge>
                            )}
                          </div>
                          <div className="mt-2 flex items-center justify-between text-[10px] text-zinc-600">
                            <span className="font-mono">
                              Version {tool.current_version ?? "not reported"}
                            </span>
                            <span title={formatUTC(tool.updated_at)}>Updated {formatRelative(tool.updated_at)}</span>
                          </div>
                        </div>
                      </div>
                    </Link>
                  );
                })}
              </div>
            </>
          )}
        </CardContent>
      </Card>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card className="border-zinc-800/80">
          <CardHeader>
            <CardTitle>Manifest-only registration</CardTitle>
            <CardDescription>
              Tool manifests are declarative metadata and never accept shell commands, runtime
              arguments or invocation endpoints.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex items-center gap-3 rounded-lg border border-zinc-800 bg-zinc-950/50 p-3 font-mono text-[11px] text-zinc-500">
            <Boxes className="size-4 shrink-0 text-amber-300/70" />
            integrations/manifests/strix.yaml
          </CardContent>
        </Card>

        <Card className="border-zinc-800/80">
          <CardHeader>
            <CardTitle>Lifecycle safeguards</CardTitle>
            <CardDescription>
              {can("tools:manage")
                ? "Enable, disable and archive actions are written to the audit log in the same transaction."
                : "Your role can inspect the registry but cannot change administrative state."}
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-wrap gap-2">
            <Badge variant="muted">History retained on archive</Badge>
            <Badge variant="muted">Version snapshots immutable</Badge>
            <Badge variant="muted">Deny by default</Badge>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

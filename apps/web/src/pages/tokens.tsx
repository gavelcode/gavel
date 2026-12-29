import { ScrollTable } from "@/shared/ui/scroll-table";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  useTable,
  tableFeatures,
  flexRender,
  createColumnHelper,
} from "@tanstack/react-table";
import { tokenState, type Token, type CreateTokenResult } from "@/entities/token/model";
import * as tokenApi from "@/entities/token/api";
import { CreateTokenForm } from "@/entities/token/ui/create-token-form";
import { TokenReveal } from "@/entities/token/ui/token-reveal";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadGate } from "@/shared/ui/load-gate";
import { reasonOf } from "@/shared/api/client";
import { usePagedList } from "@/shared/lib/use-paged-list";
import { TopBar } from "@/shared/ui/top-bar";
import { Trash2, Plus } from "lucide-react";

const features = tableFeatures({});

const columnHelper = createColumnHelper<typeof features, Token>();

const STATE_STYLES = {
  working: { label: "Working", className: "bg-success/15 text-success" },
  revoked: { label: "Revoked", className: "bg-danger/15 text-danger" },
  expired: { label: "Expired", className: "bg-muted text-muted-foreground" },
} as const;

const SCOPE_COLORS: Record<string, string> = {
  ingest: "bg-primary/15 text-primary",
  read: "bg-success/15 text-success",
  admin: "bg-danger/15 text-danger",
};

function formatDate(iso: string | undefined) {
  if (!iso) return "-";
  return new Date(iso).toLocaleDateString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

export function TokensPage() {
  const queryClient = useQueryClient();
  const [showCreate, setShowCreate] = useState(false);
  const [newToken, setNewToken] = useState<CreateTokenResult | null>(null);
  const [deleteConfirm, setDeleteConfirm] = useState<string | null>(null);

  const {
    items: tokens,
    isLoading,
    error,
    stale,
    reload,
    hasMore,
    loadMore,
    isLoadingMore,
    loadMoreFailed,
  } = usePagedList({
    queryKey: ["tokens"],
    fetchPage: (cursor) => tokenApi.listTokens({ cursor }),
  });

  const [revokeFailure, setRevokeFailure] = useState<string | null>(null);
  const deleteMutation = useMutation({
    mutationFn: (token: Token) => tokenApi.deleteToken(token.id),
    onMutate: () => setRevokeFailure(null),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["tokens"] });
      setDeleteConfirm(null);
    },
    onError: (error, token) => {
      setRevokeFailure(`Could not revoke ${token.name}: ${reasonOf(error)}`);
      setDeleteConfirm(null);
    },
  });

  const columns = columnHelper.columns([
    columnHelper.accessor("name", { header: "Name" }),
    columnHelper.display({
      id: "state",
      header: "State",
      cell: (info) => {
        const style = STATE_STYLES[tokenState(info.row.original)];
        return (
          <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ${style.className}`}>
            {style.label}
          </span>
        );
      },
    }),
    columnHelper.accessor("prefix", { header: "Prefix" }),
    columnHelper.accessor("scopes", {
      header: "Scopes",
      cell: (info) => (
        <div className="flex flex-wrap gap-1">
          {info.getValue().map((scope) => (
            <span key={scope} className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ${SCOPE_COLORS[scope] ?? ""}`}>
              {scope}
            </span>
          ))}
        </div>
      ),
    }),
    columnHelper.accessor("createdAt", {
      header: "Created",
      cell: (info) => <span className="whitespace-nowrap">{formatDate(info.getValue())}</span>,
    }),
    columnHelper.accessor("lastUsedAt", {
      header: "Last used",
      cell: (info) => {
        const v = info.getValue();
        return v ? <span className="whitespace-nowrap">{formatDate(v)}</span> : <span className="text-muted-foreground">never</span>;
      },
    }),
    columnHelper.accessor("expiresAt", {
      header: "Expires",
      cell: (info) => <span className="whitespace-nowrap">{formatDate(info.getValue())}</span>,
    }),
    columnHelper.display({
      id: "actions",
      cell: (info) => {
        const token = info.row.original;
        const id = token.id;
        if (tokenState(token) !== "working") return null;
        if (deleteConfirm === id) {
          return (
            <div className="flex items-center gap-2">
              <Button
                variant="destructive"
                size="sm"
                onClick={() => deleteMutation.mutate(token)}
                disabled={deleteMutation.isPending}
              >
                Confirm
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setDeleteConfirm(null)}
              >
                Cancel
              </Button>
            </div>
          );
        }
        return (
          <Button
            variant="ghost"
            size="icon"
            aria-label={`Revoke ${token.name}`}
            onClick={() => setDeleteConfirm(id)}
          >
            <Trash2 className="h-4 w-4 text-muted-foreground" />
          </Button>
        );
      },
    }),
  ]);

  const table = useTable({
    features,
    data: tokens,
    columns,
  });

  return (
    <div className="flex flex-col">
      <TopBar
        crumbs={["API Tokens"]}
        action={
          <Button onClick={() => setShowCreate(true)}>
            <Plus className="mr-2 h-4 w-4" />
            Create token
          </Button>
        }
      />
      <div className="flex flex-col gap-d-gap overflow-auto p-d-page">

      {showCreate && (
        <CreateTokenForm
          onCreated={(result) => {
            setNewToken(result);
            setShowCreate(false);
            void queryClient.invalidateQueries({ queryKey: ["tokens"] });
          }}
          onCancel={() => setShowCreate(false)}
        />
      )}

      {newToken && <TokenReveal result={newToken} onDismiss={() => setNewToken(null)} />}

      {revokeFailure && (
        <div role="alert" className="rounded-md bg-danger/10 px-3 py-2 text-sm text-danger">
          {revokeFailure}
        </div>
      )}

      <Card>
        <CardContent className="p-0">
          <LoadGate
            what="API tokens"
            loading={isLoading}
            error={error}
            stale={stale}
            onRetry={reload}
            isEmpty={tokens.length === 0}
            empty={
              <p className="p-6 text-muted-foreground">
                No API tokens yet. Create one to get started.
              </p>
            }
          >
              <ScrollTable label="Tokens">
              <thead>
                {table.getHeaderGroups().map((hg) => (
                  <tr key={hg.id} className="border-b">
                    {hg.headers.map((h) => (
                      <th
                        key={h.id}
                        className="px-4 py-3 text-left font-medium text-muted-foreground"
                      >
                        {flexRender(h.column.columnDef.header, h.getContext())}
                      </th>
                    ))}
                  </tr>
                ))}
              </thead>
              <tbody>
                {table.getRowModel().rows.map((row) => (
                  <tr key={row.id} className="border-b last:border-0">
                    {row.getAllCells().map((cell) => (
                      <td key={cell.id} className="px-4 py-3">
                        {flexRender(cell.column.columnDef.cell, cell.getContext())}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </ScrollTable>
          </LoadGate>
          <LoadMore
            shown={tokens.length}
            hasMore={hasMore}
            onLoadMore={loadMore}
            isLoading={isLoadingMore}
            failed={loadMoreFailed}
          />
        </CardContent>
      </Card>
      </div>
    </div>
  );
}

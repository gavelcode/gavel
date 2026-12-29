import { ScrollTable } from "@/shared/ui/scroll-table";
import { useState, type FormEvent } from "react";
import { useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { Navigate } from "react-router-dom";
import { useAuth } from "@/entities/user/use-auth";
import { mayDo } from "@/entities/user/model";
import * as userApi from "@/entities/user/api";
import * as personApi from "@/entities/person/api";
import { ROLES, type Person } from "@/entities/person/model";
import { PersonActionPanel, type PersonAction, type PersonOutcome } from "@/entities/person/ui/person-action-panel";
import { TemporaryPasswordReveal } from "@/entities/person/ui/temporary-password-reveal";
import type { PaginatedResponse } from "@/shared/api/types";
import { ApiErrorResponse } from "@/shared/api/client";
import { usePagedList } from "@/shared/lib/use-paged-list";
import { TopBar } from "@/shared/ui/top-bar";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadError } from "@/shared/ui/load-error";
import { EmptyState } from "@/shared/ui/empty-state";
import { Spinner } from "@/shared/ui/spinner";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/shared/ui/card";

const selectClass =
  "flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-raised focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring";

function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString("en-US", {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

function tokensRevoked(count: number) {
  if (count === 0) return "They had no token that still works.";
  return `Revoked ${count} ${count === 1 ? "token" : "tokens"}.`;
}

export function AdminUsersPage() {
  const { user, refresh } = useAuth();
  const queryClient = useQueryClient();
  const [email, setEmail] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState<string>("viewer");
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [typed, setTyped] = useState("");
  const [searched, setSearched] = useState("");
  const [action, setAction] = useState<PersonAction | null>(null);
  const [results, setResults] = useState<Record<string, PersonResult>>({});

  const allowed = mayDo(user, "manage_people");
  const people = usePagedList({
    queryKey: ["people", searched],
    fetchPage: (cursor) => personApi.listPeople(searched, { cursor }),
    enabled: allowed,
  });

  if (!allowed) {
    return <Navigate to="/" replace />;
  }

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setSuccess("");

    if (password.length < 8) {
      setError("Password must be at least 8 characters");
      return;
    }

    setSubmitting(true);
    try {
      const created = await userApi.createUser(email, displayName, password, role);
      setSuccess(`User ${created.email} created with role ${created.role}`);
      setEmail("");
      setDisplayName("");
      setPassword("");
      setRole("viewer");
      people.reload();
    } catch (err) {
      if (err instanceof ApiErrorResponse) {
        setError(err.message);
      } else {
        setError("Connection error");
      }
    } finally {
      setSubmitting(false);
    }
  };

  const isOneself = (person: Person) => String(user?.id) === person.id;

  const begin = (next: PersonAction) => {
    setAction(next);
  };

  const keepResult = (personId: string, result: PersonResult) =>
    setResults((previous) => ({ ...previous, [personId]: result }));

  const dismissResult = (personId: string) =>
    setResults((previous) => {
      const { [personId]: _gone, ...rest } = previous;
      return rest;
    });

  const finish = (outcome: PersonOutcome) => {
    setAction(null);
    if (outcome.kind === "changed") {
      queryClient.setQueriesData<InfiniteData<PaginatedResponse<Person>>>(
        { queryKey: ["people"] },
        (cached) =>
          cached && {
            ...cached,
            pages: cached.pages.map((page) => ({
              ...page,
              items: page.items.map((item) => (item.id === outcome.person.id ? outcome.person : item)),
            })),
          },
      );
      if (isOneself(outcome.person)) void refresh();
    } else if (outcome.kind === "password") {
      keepResult(outcome.person.id, {
        kind: "password",
        name: outcome.person.displayName,
        password: outcome.password,
        inactive: !outcome.person.isActive,
      });
    } else {
      keepResult(outcome.person.id, { kind: "tokens", text: tokensRevoked(outcome.revoked) });
    }
  };

  const submitSearch = (e: FormEvent) => {
    e.preventDefault();
    setAction(null);
    setSearched(typed.trim());
  };

  const rows = people.items;

  return (
    <div className="flex flex-col">
      <TopBar crumbs={["Users"]} />
      <div className="flex flex-col gap-d-gap overflow-auto p-d-page">
        <Card>
          <CardHeader>
            <CardTitle>People</CardTitle>
            <CardDescription>Change what somebody may do, or end their access.</CardDescription>
          </CardHeader>
          <CardContent className="p-0">
            <form onSubmit={submitSearch} className="flex max-w-md gap-2 px-6 pb-4">
              <Input
                type="search"
                aria-label="Search people"
                placeholder="Search by email or name"
                value={typed}
                onChange={(event) => setTyped(event.target.value)}
              />
              <Button type="submit" variant="outline">
                Search
              </Button>
            </form>
            {people.isLoading ? (
              <Spinner />
            ) : people.failed ? (
              <LoadError what="people" onRetry={people.reload} />
            ) : rows.length === 0 ? (
              <EmptyState
                title="Nobody found"
                description={searched ? "Nobody matches that search." : "There are no people yet."}
              />
            ) : (
              <ScrollTable label="People">
                <thead>
                  <tr className="border-b">
                    {["Email", "Name", "Role", "Status", "Since", ""].map((heading) => (
                      <th key={heading} className="px-4 py-3 text-left font-medium text-muted-foreground">
                        {heading}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((person) => (
                    <PersonRows
                      key={person.id}
                      person={person}
                      oneself={isOneself(person)}
                      action={action}
                      result={results[person.id] ?? null}
                      onDismissResult={() => dismissResult(person.id)}
                      onBegin={begin}
                      onDone={finish}
                      onCancel={() => setAction(null)}
                    />
                  ))}
                </tbody>
              </ScrollTable>
            )}
            <LoadMore
              shown={rows.length}
              hasMore={people.hasMore}
              onLoadMore={people.loadMore}
              isLoading={people.isLoadingMore}
              failed={people.loadMoreFailed}
            />
          </CardContent>
        </Card>

        <Card elevated>
          <CardHeader>
            <CardTitle>Create user</CardTitle>
            <CardDescription>New users must change their password on first login.</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={(e) => void handleSubmit(e)} className="max-w-sm space-y-4">
              {error && <div className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">{error}</div>}
              {success && <div className="rounded-md bg-success/10 px-3 py-2 text-sm text-success">{success}</div>}
              <div className="space-y-2">
                <Label htmlFor="user-email">Email</Label>
                <Input id="user-email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
              </div>
              <div className="space-y-2">
                <Label htmlFor="user-name">Display name</Label>
                <Input id="user-name" value={displayName} onChange={(e) => setDisplayName(e.target.value)} required />
              </div>
              <div className="space-y-2">
                <Label htmlFor="user-password">Password</Label>
                <Input
                  id="user-password"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="user-role">Role</Label>
                <select id="user-role" value={role} onChange={(e) => setRole(e.target.value)} className={selectClass}>
                  {ROLES.map((r) => (
                    <option key={r} value={r}>
                      {r}
                    </option>
                  ))}
                </select>
              </div>
              <Button type="submit" loading={submitting}>
                Create user
              </Button>
            </form>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

type PersonResult =
  | { kind: "password"; name: string; password: string; inactive: boolean }
  | { kind: "tokens"; text: string };

interface PersonRowsProps {
  person: Person;
  oneself: boolean;
  action: PersonAction | null;
  result: PersonResult | null;
  onDismissResult: () => void;
  onBegin: (action: PersonAction) => void;
  onDone: (outcome: PersonOutcome) => void;
  onCancel: () => void;
}

function PersonRows({ person, oneself, action, result, onDismissResult, onBegin, onDone, onCancel }: PersonRowsProps) {
  const open = action?.person.id === person.id ? action : null;
  return (
    <>
      <tr className="border-b last:border-0">
        <td className="px-4 py-3">{person.email}</td>
        <td className="px-4 py-3">{person.displayName}</td>
        <td className="px-4 py-3">
          <select
            aria-label={`Role of ${person.displayName}`}
            value={person.role}
            onChange={(event) => onBegin({ kind: "role", person, role: event.target.value })}
            className={`${selectClass} min-w-28`}
          >
            {ROLES.map((role) => (
              <option key={role} value={role}>
                {role}
              </option>
            ))}
          </select>
        </td>
        <td className="px-4 py-3">
          {person.pending ? (
            <Badge tone="warning">No password yet</Badge>
          ) : (
            <Badge tone={person.isActive ? "success" : "neutral"}>{person.isActive ? "Active" : "Inactive"}</Badge>
          )}
        </td>
        <td className="whitespace-nowrap px-4 py-3">{formatDate(person.createdAt)}</td>
        <td className="px-4 py-3">
          <div className="flex flex-wrap justify-end gap-2">
            {person.isActive && (
              <Button
                size="sm"
                variant="outline"
                aria-label={`Deactivate ${person.displayName}`}
                onClick={() => onBegin({ kind: "deactivate", person })}
              >
                Deactivate
              </Button>
            )}
            {!person.isActive && !person.pending && (
              <Button
                size="sm"
                variant="outline"
                aria-label={`Activate ${person.displayName}`}
                onClick={() => onBegin({ kind: "activate", person })}
              >
                Activate
              </Button>
            )}
            {!oneself && (
              <Button
                size="sm"
                variant="outline"
                aria-label={`Temporary password for ${person.displayName}`}
                onClick={() => onBegin({ kind: "password", person })}
              >
                Temporary password
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              aria-label={`Revoke tokens of ${person.displayName}`}
              onClick={() => onBegin({ kind: "tokens", person })}
            >
              Revoke tokens
            </Button>
          </div>
        </td>
      </tr>
      {result && (
        <tr className="border-b">
          <td colSpan={6} className="px-4 py-3">
            {result.kind === "password" ? (
              <TemporaryPasswordReveal
                name={result.name}
                password={result.password}
                inactive={result.inactive}
                onDismiss={onDismissResult}
              />
            ) : (
              <div role="status" className="flex items-center justify-between gap-3 rounded-md bg-success/10 px-3 py-2 text-sm text-success">
                <span>{result.text}</span>
                <Button size="sm" variant="ghost" onClick={onDismissResult}>
                  Dismiss
                </Button>
              </div>
            )}
          </td>
        </tr>
      )}
      {open && (
        <tr className="border-b">
          <td colSpan={6} className="px-4 py-3">
            <PersonActionPanel key={`${open.kind}-${person.id}`} action={open} onDone={onDone} onCancel={onCancel} />
          </td>
        </tr>
      )}
    </>
  );
}

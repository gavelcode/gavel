const BASE = "";

export const CONNECTION_ERROR = "Connection error";

const REFUSES_WITH_401 = [
  { method: "POST", path: "/api/v1/sessions" },
  { method: "POST", path: "/api/v1/me/password" },
];

let onUnauthorized: (() => void) | null = null;

export function setUnauthorizedHandler(handler: (() => void) | null) {
  onUnauthorized = handler;
}

function answersWithoutSession(path: string, init?: RequestInit): boolean {
  const method = (init?.method ?? "GET").toUpperCase();
  const bare = path.split("?")[0];
  return !REFUSES_WITH_401.some((r) => r.method === method && r.path === bare);
}

export async function request<T>(
  path: string,
  init?: RequestInit,
): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${BASE}${path}`, {
      ...init,
      credentials: "include",
      headers: {
        "Content-Type": "application/json",
        ...init?.headers,
      },
    });
  } catch {
    throw new ApiErrorResponse(0, CONNECTION_ERROR);
  }
  if (!res.ok) {
    if (res.status === 401 && answersWithoutSession(path, init)) onUnauthorized?.();
    const body = (await res.json().catch(() => ({}))) as {
      detail?: string;
      title?: string;
      error?: string;
    };
    const message = body.detail ?? body.title ?? body.error ?? res.statusText;
    throw new ApiErrorResponse(res.status, message);
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

export class ApiErrorResponse extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export function reasonOf(error: unknown): string {
  if (error instanceof ApiErrorResponse) return error.message;
  if (error instanceof TypeError) return CONNECTION_ERROR;
  if (error instanceof Error) return error.message;
  return String(error);
}

// Central API client of the TonkaGo-Studio. Every request goes through
// here: base URL, session cookie, CSRF header and error handling live in
// one place (ARCHITECTURE.md §14).

const BASE_URL = import.meta.env.VITE_API_BASE_URL as string | undefined;

const API_ROOT = `${BASE_URL ?? ""}/admin/api/v1`;

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields: Record<string, string[]>;

  constructor(status: number, code: string, message: string, fields: Record<string, string[]>) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

export function apiUrl(path: string): string {
  return `${API_ROOT}${path}`;
}

export async function apiFetch(path: string, init: RequestInit = {}, csrfToken?: string): Promise<Response> {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.body !== undefined && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  if (csrfToken) {
    headers.set("X-CSRF-Token", csrfToken);
  }
  const response = await fetch(apiUrl(path), { ...init, headers, credentials: "include" });
  if (response.status === 401) {
    // The session is gone: let the auth store react on the next guard run.
    window.dispatchEvent(new CustomEvent("tonkago:unauthorized"));
  }
  if (!response.ok) {
    throw await toApiError(response);
  }
  return response;
}

export async function apiJson<T>(path: string, init: RequestInit = {}, csrfToken?: string): Promise<T> {
  const response = await apiFetch(path, init, csrfToken);
  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

async function toApiError(response: Response): Promise<ApiError> {
  let code = "internal_error";
  let message = response.statusText || "Request failed";
  let fields: Record<string, string[]> = {};
  try {
    const envelope = (await response.json()) as {
      error?: { code?: string; message?: string; fields?: Record<string, string[]> };
    };
    if (envelope.error) {
      code = envelope.error.code ?? code;
      message = envelope.error.message ?? message;
      fields = envelope.error.fields ?? {};
    }
  } catch {
    // Body was not the error envelope; fall back to status text.
  }
  return new ApiError(response.status, code, message, fields);
}

// Typed endpoint functions for the studio API (thin wrappers over the
// central client).

import { ApiError, apiFetch, apiJson } from "./client";
import type {
  Class,
  ClassDefinition,
  ObjectDetail,
  ObjectKind,
  ObjectNode,
  SessionResponse,
  VersionResult,
} from "./types";

// --- auth ---

export async function login(username: string, password: string): Promise<SessionResponse> {
  return apiJson<SessionResponse>("/auth/login", {
    method: "POST",
    body: JSON.stringify({ username, password }),
  });
}

export async function logout(csrfToken: string): Promise<void> {
  await apiFetch("/auth/logout", { method: "POST" }, csrfToken);
}

export async function me(): Promise<SessionResponse> {
  return apiJson<SessionResponse>("/auth/me");
}

// --- search and field types ---

export interface SearchResult {
  classes: { id: number; name: string; definition: ClassDefinition }[];
  objects: { id: number; path: string; type: string; class_name: string | null; published: boolean }[];
}

export async function search(query: string): Promise<SearchResult> {
  return apiJson<SearchResult>(`/search?q=${encodeURIComponent(query)}`);
}

export interface FieldType {
  name: string;
  requires_options: boolean;
}

export async function listFieldTypes(): Promise<FieldType[]> {
  return apiJson<FieldType[]>("/fieldtypes");
}

// --- classes ---

export async function listClasses(): Promise<Class[]> {
  return apiJson<Class[]>("/classes");
}

export async function createClass(
  csrfToken: string,
  name: string,
  group: string,
  definition: ClassDefinition,
): Promise<{ id: number; key: string; name: string }> {
  return apiJson<{ id: number; key: string; name: string }>("/classes", {
    method: "POST",
    body: JSON.stringify({ name, group_name: group, definition }),
  }, csrfToken);
}

export async function updateClass(
  csrfToken: string,
  id: number,
  definition: ClassDefinition,
): Promise<void> {
  await apiFetch(`/classes/${id}`, { method: "PUT", body: JSON.stringify({ definition }) }, csrfToken);
}

// updateClassWithConfirmation performs the class update. When the server
// answers 422 (data loss) it returns the analysis instead of throwing.
export async function updateClassWithConfirmation(
  csrfToken: string,
  id: number,
  definition: ClassDefinition,
  confirmDataLoss: boolean,
): Promise<"saved" | DataLossChange[]> {
  const { status, body } = await apiRaw(`/classes/${id}`, {
    method: "PUT",
    body: JSON.stringify({ definition, confirm_data_loss: confirmDataLoss }),
  }, csrfToken);
  if (status >= 200 && status < 300) {
    return "saved";
  }
  if (status === 422 && (body as { error?: { code?: string } })?.error?.code === "data_loss") {
    return (body.changes as DataLossChange[]) ?? [];
  }
  // Map the remaining statuses to the typed error for the callers.
  throw new ApiError(
    status,
    (body as { error?: { code?: string; message?: string; fields?: Record<string, string[]> } })?.error?.code ?? "internal_error",
    (body as { error?: { message?: string } })?.error?.message ?? "Request failed",
    (body as { error?: { fields?: Record<string, string[]> } })?.error?.fields ?? {},
  );
}

export interface DataLossChange {
  kind: string;
  old_name: string;
  new_name?: string;
  migratable: boolean;
  reason: string;
}

// apiRaw decodes a response with top-level extras; the body is returned
// as raw any so callers can read both envelope and extras.
export async function apiRaw(path: string, init: RequestInit, csrfToken?: string): Promise<{ status: number; body: any }> {
  const response = await apiFetch(path, init, csrfToken);
  const body = response.status === 204 ? null : await response.json();
  return { status: response.status, body };
}

export async function deleteClass(csrfToken: string, id: number): Promise<void> {
  await apiFetch(`/classes/${id}`, { method: "DELETE" }, csrfToken);
}

// --- objects ---

// --- object grid (ReferenceCMS-style table over all objects) ---

export interface ObjectGridRow {
  id: number;
  key: string;
  path: string;
  class: string;
  published: boolean;
  data: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}

export interface ObjectGridResult {
  items: ObjectGridRow[];
  page: number;
  per_page: number;
  total: number;
  pages: number;
}

export async function objectGrid(params: {
  class?: string;
  q?: string;
  published?: string;
  order?: string;
  page?: number;
  per_page?: number;
}): Promise<ObjectGridResult> {
  const search = new URLSearchParams();
  if (params.class) search.set("class", params.class);
  if (params.q) search.set("q", params.q);
  if (params.published) search.set("published", params.published);
  if (params.order) search.set("order", params.order);
  if (params.page) search.set("page", String(params.page));
  if (params.per_page) search.set("per_page", String(params.per_page));
  return apiJson<ObjectGridResult>(`/objects/grid?${search.toString()}`);
}

export async function listRoots(): Promise<ObjectNode[]> {
  return apiJson<ObjectNode[]>("/objects");
}

export async function listChildren(parentId: number): Promise<ObjectNode[]> {
  return apiJson<ObjectNode[]>(`/objects?parent_id=${parentId}`);
}

export async function createObject(
  csrfToken: string,
  input: {
    kind: ObjectKind;
    key: string;
    parent_id?: number | null;
    class?: string;
    data?: unknown;
    sort_index?: number;
  },
): Promise<ObjectNode> {
  return apiJson<ObjectNode>("/objects", { method: "POST", body: JSON.stringify(input) }, csrfToken);
}

export async function getObject(id: number): Promise<ObjectDetail> {
  return apiJson<ObjectDetail>(`/objects/${id}`);
}

export async function saveObject(
  csrfToken: string,
  id: number,
  data: unknown,
  baseVersion: number,
  note?: string,
): Promise<VersionResult> {
  return apiJson<VersionResult>(`/objects/${id}`, {
    method: "PUT",
    body: JSON.stringify({ data, base_version: baseVersion, note }),
  }, csrfToken);
}

export async function publishObject(csrfToken: string, id: number, baseVersion: number): Promise<VersionResult> {
  return apiJson<VersionResult>(`/objects/${id}/publish`, {
    method: "POST",
    body: JSON.stringify({ base_version: baseVersion }),
  }, csrfToken);
}

export async function unpublishObject(csrfToken: string, id: number, baseVersion: number): Promise<VersionResult> {
  return apiJson<VersionResult>(`/objects/${id}/unpublish`, {
    method: "POST",
    body: JSON.stringify({ base_version: baseVersion }),
  }, csrfToken);
}

export async function restoreObject(csrfToken: string, id: number, number_: number): Promise<VersionResult> {
  return apiJson<VersionResult>(`/objects/${id}/restore`, {
    method: "POST",
    body: JSON.stringify({ number: number_ }),
  }, csrfToken);
}

export async function deleteObject(csrfToken: string, id: number): Promise<void> {
  await apiFetch(`/objects/${id}`, { method: "DELETE" }, csrfToken);
}

// --- tree move ---

export async function moveObject(csrfToken: string, id: number, parentId: number | null): Promise<void> {
  await apiFetch(`/objects/${id}/move`, {
    method: "POST",
    body: JSON.stringify({ parent_id: parentId }),
  }, csrfToken);
}

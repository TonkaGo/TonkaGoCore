// Asset endpoints for the studio.

import { apiFetch, apiJson } from "./client";

export interface Asset {
  id: number;
  parent_id: number | null;
  filename: string;
  path: string;
  type: string;
  mime_type: string;
  size_bytes: number;
  checksum: string;
  width: number | null;
  height: number | null;
  locked: boolean;
  metadata: Record<string, unknown> | null;
  updated_at: string;
}

export interface AssetVersionRow {
  version: number;
  kind: string;
  checksum: string;
  size_bytes: number;
  created_at: string;
}

// assetUploadURL is the multipart upload endpoint; the studio uses fetch
// with FormData so the progress comes from the browser.
export function assetUploadURL(): string {
  return apiAssetBase() + "/assets/upload";
}

function apiAssetBase(): string {
  const base = import.meta.env.VITE_API_BASE_URL as string | undefined;
  return `${base ?? ""}/admin/api/v1`;
}

export async function listRootAssets(): Promise<Asset[]> {
  return apiJson<Asset[]>("/assets");
}

export interface AssetGridResult {
  items: Asset[];
  page: number;
  per_page: number;
  total: number;
  pages: number;
}

// assetGrid lists all assets (recursively) with search, type filter,
// order and pagination for the asset grid tab.
export async function assetGrid(params: {
  q?: string;
  type?: string;
  sort?: string;
  dir?: string;
  page?: number;
  per_page?: number;
}): Promise<AssetGridResult> {
  const search = new URLSearchParams();
  if (params.q) search.set("q", params.q);
  if (params.type) search.set("type", params.type);
  if (params.sort) search.set("sort", params.sort);
  if (params.dir) search.set("dir", params.dir);
  if (params.page) search.set("page", String(params.page));
  if (params.per_page) search.set("per_page", String(params.per_page));
  return apiJson<AssetGridResult>(`/assets/grid?${search.toString()}`);
}

export async function listAssetChildren(parentId: number): Promise<Asset[]> {
  return apiJson<Asset[]>(`/assets?parent_id=${parentId}`);
}

export async function createAssetFolder(csrfToken: string, filename: string, parentId?: number | null): Promise<Asset> {
  return apiJson<Asset>("/assets", {
    method: "POST",
    body: JSON.stringify({ kind: "folder", filename, parent_id: parentId ?? null }),
  }, csrfToken);
}

export async function getAsset(id: number): Promise<Asset> {
  return apiJson<Asset>(`/assets/${id}`);
}

// uploadAsset posts a multipart upload and returns the created asset.
export async function uploadAsset(csrfToken: string, parentId: number | null, file: File): Promise<Asset> {
  const form = new FormData();
  if (parentId !== null) {
    form.append("parent_id", String(parentId));
  }
  form.append("file", file);
  const response = await fetch(assetUploadURL(), {
    method: "POST",
    headers: { "X-CSRF-Token": csrfToken },
    credentials: "include",
    body: form,
  });
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    const error = body.error ?? {};
    throw new (await import("./client")).ApiError(
      response.status,
      error.code ?? "internal_error",
      error.message ?? "Upload fehlgeschlagen",
      error.fields ?? {},
    );
  }
  return (await response.json()) as Asset;
}

export function assetContentURL(id: number): string {
  return `${apiAssetBase()}/assets/${id}/content`;
}

export async function listAssetVersions(id: number): Promise<AssetVersionRow[]> {
  return apiJson<AssetVersionRow[]>(`/assets/${id}/versions`);
}

export interface AssetMetadata {
  alt?: Record<string, string>;
  title?: string;
  copyright?: string;
  focus_x?: number;
  focus_y?: number;
  seo_description?: string;
}

export async function updateAssetMetadata(csrfToken: string, id: number, metadata: AssetMetadata): Promise<Asset> {
  return apiJson<Asset>(`/assets/${id}/metadata`, {
    method: "PUT",
    body: JSON.stringify({ metadata }),
  }, csrfToken);
}

export async function deleteAsset(csrfToken: string, id: number): Promise<void> {
  await apiFetch(`/assets/${id}`, { method: "DELETE" }, csrfToken);
}

export async function moveAsset(csrfToken: string, id: number, parentId: number | null): Promise<void> {
  await apiFetch(`/assets/${id}/move`, {
    method: "POST",
    body: JSON.stringify({ parent_id: parentId }),
  }, csrfToken);
}

// Documents API for the studio.
import { apiFetch, apiJson } from "./client";

export interface Document {
  id: number;
  site_id: number;
  parent_id: number | null;
  key: string;
  path: string;
  type: "page" | "snippet" | "link" | "folder";
  template: string;
  language: string;
  published: boolean;
  locked: boolean;
  seo_title: string;
  nav_name: string;
  link_target: string;
  updated_at: string;
}

export interface DocumentEditableRow {
  name: string;
  type: string;
  data: unknown;
}

export interface DocumentSite {
  id: number;
  key: string;
  name: string;
  default_language: string;
}

export function listRootDocuments(): Promise<Document[]> {
  return apiJson<Document[]>("/documents");
}

export function listDocumentChildren(parentId: number): Promise<Document[]> {
  return apiJson<Document[]>(`/documents?parent_id=${parentId}`);
}

export function listSites(): Promise<DocumentSite[]> {
  return apiJson<DocumentSite[]>("/documents/sites");
}

export async function createDocument(
  csrfToken: string,
  input: { site_id: number; parent_id?: number | null; key: string; type: string; language?: string },
): Promise<Document> {
  return apiJson<Document>("/documents", { method: "POST", body: JSON.stringify(input) }, csrfToken);
}

export async function getDocument(id: number): Promise<Document & { editables: DocumentEditableRow[] }> {
  return apiJson<Document & { editables: DocumentEditableRow[] }>(`/documents/${id}`);
}

export async function updateDocumentSettings(
  csrfToken: string,
  id: number,
  settings: {
    template: string;
    language: string;
    seo_title: string;
    seo_description: string;
    seo_canonical: string;
    seo_robots: string;
    nav_name: string;
    nav_title: string;
    nav_hidden: boolean;
    link_target: string;
  },
): Promise<Document> {
  return apiJson<Document>(`/documents/${id}/settings`, {
    method: "PUT",
    body: JSON.stringify(settings),
  }, csrfToken);
}

export async function publishDocument(
  csrfToken: string,
  id: number,
  editables: DocumentEditableRow[],
): Promise<{ version: number }> {
  return apiJson<{ version: number }>(`/documents/${id}/publish`, {
    method: "POST",
    body: JSON.stringify({ editables }),
  }, csrfToken);
}

export async function renameDocument(csrfToken: string, id: number, key: string): Promise<void> {
  await apiFetch(`/documents/${id}/rename`, {
    method: "POST",
    body: JSON.stringify({ key }),
  }, csrfToken);
}

export async function lockDocument(csrfToken: string, id: number, locked: boolean): Promise<void> {
  await apiFetch(`/documents/${id}/lock`, {
    method: "POST",
    body: JSON.stringify({ locked }),
  }, csrfToken);
}

export async function deleteDocument(csrfToken: string, id: number): Promise<void> {
  await apiFetch(`/documents/${id}`, { method: "DELETE" }, csrfToken);
}

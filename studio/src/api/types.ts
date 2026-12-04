// Domain types of the studio API (mirrors openapi/admin-v1.yaml; the
// generated schema.d.ts stays authoritative once codegen is wired).

export interface User {
  id: number;
  username: string;
  email: string;
  display_name: string;
  language: string;
  is_admin: boolean;
  active: boolean;
}

export interface SessionResponse {
  user: User;
  csrf_token: string;
}

export interface ClassDefinition {
  name?: string;
  fields: ClassField[];
}

export interface ClassField {
  name: string;
  type: string;
  required?: boolean;
  localized?: boolean;
  options?: string[];
  allowed_classes?: string[];
  allowed?: string[];
}

export interface Class {
  id: number;
  key?: string;
  name: string;
  group_name?: string;
  definition: ClassDefinition;
  created_at: string;
  updated_at: string;
}

export type ObjectKind = "folder" | "object";

export interface ObjectNode {
  id: number;
  parent_id: number | null;
  key: string;
  path: string;
  type: "folder" | "object";
  class_id: number | null;
  class_name: string | null;
  published: boolean;
  locked: boolean;
  data?: unknown;
  sort_index?: number;
  updated_at: string;
}

export interface Version {
  number: number;
  kind: "save" | "publish" | "unpublish";
  note: string | null;
  restored_from: number | null;
  schema_version: number;
  pinned: boolean;
  created_at: string;
  user_id: number | null;
}

export interface ObjectDetail {
  object: ObjectNode;
  class_name: string | null;
  class_definition: ClassDefinition | null;
  versions: Version[];
}

export interface VersionResult {
  version: number;
  skipped_duplicate: boolean;
}

-- Element extras: properties (incl. predefined), tags, notes.

-- name: ListPredefinedProperties :many
SELECT * FROM predefined_properties ORDER BY key;

-- name: GetPredefinedProperty :one
SELECT * FROM predefined_properties WHERE id = $1;

-- name: InsertPredefinedProperty :one
INSERT INTO predefined_properties (name, key, type, data, description, inheritable, element_types)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdatePredefinedProperty :one
UPDATE predefined_properties
SET name = $2, key = $3, type = $4, data = $5, description = $6, inheritable = $7, element_types = $8, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeletePredefinedProperty :execrows
DELETE FROM predefined_properties WHERE id = $1;

-- name: ListElementProperties :many
SELECT * FROM element_properties WHERE element_kind = $1 AND element_id = $2 ORDER BY key;

-- name: UpsertElementProperty :one
INSERT INTO element_properties (element_kind, element_id, key, type, data, inheritable)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (element_kind, element_id, key)
DO UPDATE SET type = EXCLUDED.type, data = EXCLUDED.data, inheritable = EXCLUDED.inheritable
RETURNING *;

-- name: DeleteElementProperty :execrows
DELETE FROM element_properties WHERE element_kind = $1 AND element_id = $2 AND key = $3;

-- name: ListTags :many
SELECT * FROM tags ORDER BY name;

-- name: GetTag :one
SELECT * FROM tags WHERE id = $1;

-- name: InsertTag :one
INSERT INTO tags (name, parent_id) VALUES ($1, $2) RETURNING *;

-- name: UpdateTag :one
UPDATE tags SET name = $2, parent_id = $3 WHERE id = $1 RETURNING *;

-- name: DeleteTag :execrows
DELETE FROM tags WHERE id = $1;

-- name: ListElementTagIDs :many
SELECT t.* FROM element_tags et JOIN tags t ON t.id = et.tag_id
WHERE et.element_kind = $1 AND et.element_id = $2 ORDER BY t.name;

-- name: AssignElementTag :exec
INSERT INTO element_tags (element_kind, element_id, tag_id) VALUES ($1, $2, $3);

-- name: UnassignElementTag :execrows
DELETE FROM element_tags WHERE element_kind = $1 AND element_id = $2 AND tag_id = $3;

-- name: ListElementNotes :many
SELECT n.*, u.username FROM element_notes n LEFT JOIN users u ON u.id = n.user_id
WHERE n.element_kind = $1 AND n.element_id = $2 ORDER BY n.created_at DESC;

-- name: ListRecentElementNotes :many
SELECT n.id, n.element_kind, n.element_id, n.type, n.title, n.description, n.user_id, n.created_at, u.username FROM element_notes n LEFT JOIN users u ON u.id = n.user_id
ORDER BY n.created_at DESC, n.id DESC LIMIT $1;

-- name: InsertElementNote :one
INSERT INTO element_notes (element_kind, element_id, type, title, description, user_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: DeleteElementNote :execrows
DELETE FROM element_notes WHERE id = $1 AND element_kind = $2 AND element_id = $3;

-- name: CleanupElementExtras :execrows
DELETE FROM element_properties WHERE element_kind = $1 AND element_id = $2;

-- name: CleanupElementTagAssignments :execrows
DELETE FROM element_tags WHERE element_kind = $1 AND element_id = $2;

-- name: CleanupElementNotes :execrows
DELETE FROM element_notes WHERE element_kind = $1 AND element_id = $2;

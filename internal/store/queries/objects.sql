-- name: CreateObjectClass :one
INSERT INTO object_classes (key, name, group_name, icon, definition)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetObjectClassByName :one
SELECT * FROM object_classes WHERE name = $1;

-- name: GetObjectClassByKey :one
SELECT * FROM object_classes WHERE key = $1;

-- name: GetObjectClass :one
SELECT * FROM object_classes WHERE id = $1;

-- name: ListObjectClasses :many
SELECT * FROM object_classes ORDER BY group_name, name;

-- name: UpdateObjectClass :one
UPDATE object_classes SET definition = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteObjectClass :execrows
DELETE FROM object_classes WHERE id = $1;

-- name: CountObjectsOfClass :one
SELECT count(*) FROM objects WHERE class_id = $1;

-- name: InsertObject :one
INSERT INTO objects (parent_id, key, path, type, class_id, published, data, sort_index, created_by, inherit_parent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: RestoreObject :one
INSERT INTO objects (id, parent_id, key, path, type, class_id, published, data, sort_index, created_by, inherit_parent)
OVERRIDING SYSTEM VALUE
SELECT rb.element_id, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
FROM recycle_bin rb
WHERE rb.id = sqlc.arg(bin_id)::bigint AND rb.element_kind = 'object'
 AND rb.path = $3 AND rb.element_type = $4
 AND NOT EXISTS (SELECT 1 FROM recycle_bin other WHERE other.element_kind = rb.element_kind
                 AND other.element_id = rb.element_id AND other.id <> rb.id)
RETURNING *;

-- name: GetObjectByPath :one
SELECT * FROM objects WHERE path = $1;

-- name: GetObjectByID :one
SELECT * FROM objects WHERE id = $1;

-- name: GetObjectInheritanceChain :many
WITH RECURSIVE ancestors AS (
    SELECT initial.id, ARRAY[initial.id]::bigint[] AS visited, false AS cycle, 0 AS depth
    FROM objects initial WHERE initial.id = sqlc.arg('object_id')
    UNION ALL
    SELECT parent.id, ancestors.visited || parent.id,
           parent.id = ANY(ancestors.visited), ancestors.depth + 1
    FROM ancestors
    JOIN objects child ON child.id = ancestors.id
    JOIN objects parent ON parent.id = child.parent_id
    WHERE child.inherit_parent AND NOT ancestors.cycle
)
SELECT sqlc.embed(o), COALESCE(v.snapshot, o.data)::jsonb AS working_snapshot,
       COALESCE(v.version_number, 0)::integer AS working_version,
       c.definition AS class_definition, COALESCE(c.key, '')::text AS class_key,
       COALESCE(c.name, '')::text AS class_name, ancestors.cycle
FROM ancestors
JOIN objects o ON o.id = ancestors.id
LEFT JOIN object_classes c ON c.id = o.class_id
LEFT JOIN LATERAL (
    SELECT snapshot, version_number FROM versions
    WHERE element_type = 'object' AND element_id = o.id
    ORDER BY version_number DESC LIMIT 1
) v ON true
ORDER BY ancestors.depth;

-- name: HasPublishedInheritedObjects :one
SELECT EXISTS (
    SELECT 1 FROM objects
    WHERE class_id = sqlc.arg('class_id')::bigint
      AND type = 'object' AND published AND inherit_parent
)::boolean;

-- name: HasInvalidPublishedInheritanceChain :one
WITH RECURSIVE ancestors
    (id, parent_id, class_id, inherit_parent, visited, cycle) AS (
    SELECT o.id, o.parent_id, o.class_id, o.inherit_parent, ARRAY[o.id]::bigint[], false
    FROM objects o
    WHERE o.class_id = sqlc.arg('class_id')::bigint AND o.published AND o.type = 'object' AND o.inherit_parent
    UNION ALL
    SELECT p.id, p.parent_id, p.class_id, p.inherit_parent, a.visited || p.id, p.id = ANY(a.visited)
    FROM ancestors a JOIN objects p ON p.id = a.parent_id
    WHERE a.inherit_parent AND NOT a.cycle AND p.published AND p.type = 'object' AND p.class_id = a.class_id
)
SELECT EXISTS (
    SELECT 1 FROM ancestors a LEFT JOIN objects p ON p.id = a.parent_id
    WHERE a.cycle OR (a.inherit_parent AND
        (p.id IS NULL OR p.type <> 'object' OR p.class_id IS DISTINCT FROM a.class_id))
)::boolean;

-- name: HasInvalidPublishedInheritanceData :one
SELECT EXISTS (
    SELECT 1 FROM objects o
    WHERE o.class_id = sqlc.arg('class_id')::bigint AND o.published AND o.type = 'object' AND (
        jsonb_typeof(o.data) <> 'object' OR EXISTS (
            SELECT 1 FROM unnest(sqlc.arg('localized_fields')::text[]) AS f(name)
            WHERE o.data ? f.name AND jsonb_typeof(o.data -> f.name) NOT IN ('object', 'null')
        )
    )
)::boolean;

-- name: ListObjectChildren :many
SELECT sqlc.embed(node), cls.name AS class_name, cls.key AS class_key,
       (SELECT count(*) FROM objects child WHERE child.parent_id = node.id) AS child_count
FROM objects node LEFT JOIN object_classes cls ON cls.id = node.class_id WHERE node.parent_id = $1
ORDER BY node.sort_index, node.key;

-- name: ListRootObjects :many
SELECT sqlc.embed(node), cls.name AS class_name, cls.key AS class_key,
       (SELECT count(*) FROM objects child WHERE child.parent_id = node.id) AS child_count
FROM objects node LEFT JOIN object_classes cls ON cls.id = node.class_id WHERE node.parent_id IS NULL
ORDER BY node.sort_index, node.key;

-- name: ReorderObject :execrows
UPDATE objects SET sort_index = $2, updated_at = now()
WHERE id = $1 AND parent_id IS NOT DISTINCT FROM sqlc.narg('parent_id');

-- name: CountObjectChildren :one
SELECT count(*) FROM objects WHERE parent_id = $1;

-- name: CountObjectKey :one
SELECT count(*) FROM objects
WHERE key = sqlc.arg('key') AND parent_id IS NOT DISTINCT FROM CAST(sqlc.narg('parent_id') AS bigint);

-- name: UpdateObjectContent :one
UPDATE objects SET data = $2, published = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteObject :execrows
DELETE FROM objects WHERE id = $1;

-- name: DeleteObjectsByIDs :execrows
DELETE FROM objects WHERE id = ANY(sqlc.arg('ids')::bigint[]);

-- name: LockObjectForUpdate :one
SELECT * FROM objects WHERE id = $1
FOR UPDATE;

-- name: LockInheritanceClasses :many
SELECT id FROM object_classes
WHERE id = ANY(sqlc.arg('class_ids')::bigint[])
ORDER BY id
FOR SHARE;

-- name: LockInheritanceObjects :many
SELECT id FROM objects
WHERE id = ANY(sqlc.arg('object_ids')::bigint[])
ORDER BY id
FOR UPDATE;

-- name: SearchObjectClasses :many
SELECT * FROM object_classes
WHERE name ILIKE $1
ORDER BY name LIMIT 20;

-- name: SearchObjects :many
SELECT * FROM objects
WHERE key ILIKE sqlc.arg('pattern')::text OR path ILIKE sqlc.arg('pattern')::text
ORDER BY path, id LIMIT sqlc.arg('max_rows')::int OFFSET sqlc.arg('row_offset')::int;

-- name: MigrateRenameObjectField :execrows
UPDATE objects
SET data = jsonb_set(data - sqlc.arg('old_name')::text, ARRAY[sqlc.arg('new_name')::text], data -> sqlc.arg('old_name')::text)
WHERE class_id = sqlc.arg('class_id') AND data ? sqlc.arg('old_name')::text;

-- name: MigrateWrapObjectField :execrows
UPDATE objects
SET data = jsonb_set(data, ARRAY[sqlc.arg('new_name')::text], jsonb_build_array(data -> sqlc.arg('old_name')::text))
WHERE class_id = sqlc.arg('class_id') AND data ? sqlc.arg('old_name')::text
  AND jsonb_typeof(data -> sqlc.arg('old_name')::text) <> 'array';

-- name: MigrateEscapeHTMLObjectField :execrows
-- Text → wysiwyg: plain values (and each language of a localized
-- value) are HTML-escaped so stored text never becomes markup.
UPDATE objects
SET data = jsonb_set(data, ARRAY[sqlc.arg('field_name')::text],
  CASE jsonb_typeof(data -> sqlc.arg('field_name')::text)
    WHEN 'string' THEN to_jsonb(replace(replace(replace(replace(replace(
      data ->> sqlc.arg('field_name')::text, '&', '&amp;'), '<', '&lt;'), '>', '&gt;'), '"', '&quot;'), '''', '&#39;'))
    WHEN 'object' THEN COALESCE((
      SELECT jsonb_object_agg(language,
        CASE WHEN jsonb_typeof(value) = 'string' THEN to_jsonb(replace(replace(replace(replace(replace(
          value #>> '{}', '&', '&amp;'), '<', '&lt;'), '>', '&gt;'), '"', '&quot;'), '''', '&#39;'))
        ELSE value END)
      FROM jsonb_each(data -> sqlc.arg('field_name')::text) AS localized_values(language, value)
    ), '{}'::jsonb)
    ELSE data -> sqlc.arg('field_name')::text
  END)
WHERE class_id = sqlc.arg('class_id') AND data ? sqlc.arg('field_name')::text;

-- name: MigrateWrapLocalizedObjectField :execrows
UPDATE objects
SET data = jsonb_set(
  data,
  ARRAY[sqlc.arg('field_name')::text],
  COALESCE(
    (
      SELECT jsonb_object_agg(
        language,
        CASE WHEN jsonb_typeof(value) = 'array' THEN value ELSE jsonb_build_array(value) END
      )
      FROM jsonb_each(data -> sqlc.arg('field_name')::text) AS localized_values(language, value)
    ),
    '{}'::jsonb
  )
)
WHERE class_id = sqlc.arg('class_id')
  AND jsonb_typeof(data -> sqlc.arg('field_name')::text) = 'object';

-- name: MigrateDropObjectField :execrows
UPDATE objects
SET data = data - sqlc.arg('old_name')::text
WHERE class_id = sqlc.arg('class_id') AND data ? sqlc.arg('old_name')::text;

-- name: MigrateRenameVersionField :execrows
-- The newest version is what editors and imports continue with, so it follows
-- the class. Its hash no longer fits the content and must not match a later save.
UPDATE versions v
SET snapshot = jsonb_set(v.snapshot - sqlc.arg('old_name')::text, ARRAY[sqlc.arg('new_name')::text], v.snapshot -> sqlc.arg('old_name')::text),
    content_hash = ''
FROM objects o
WHERE o.class_id = sqlc.arg('class_id') AND v.element_type = 'object' AND v.element_id = o.id
  AND v.snapshot ? sqlc.arg('old_name')::text
  AND v.version_number = (SELECT MAX(l.version_number) FROM versions l WHERE l.element_type = 'object' AND l.element_id = o.id);

-- name: MigrateDropVersionField :execrows
UPDATE versions v
SET snapshot = v.snapshot - sqlc.arg('old_name')::text, content_hash = ''
FROM objects o
WHERE o.class_id = sqlc.arg('class_id') AND v.element_type = 'object' AND v.element_id = o.id
  AND v.snapshot ? sqlc.arg('old_name')::text
  AND v.version_number = (SELECT MAX(l.version_number) FROM versions l WHERE l.element_type = 'object' AND l.element_id = o.id);

-- name: MigrateLocalizeObjectField :execrows
UPDATE objects
SET data = jsonb_set(
  data,
  ARRAY[sqlc.arg('field_name')::text],
  jsonb_build_object(sqlc.arg('language')::text, data -> sqlc.arg('field_name')::text)
)
WHERE class_id = sqlc.arg('class_id')
  AND data ? sqlc.arg('field_name')::text
  AND jsonb_typeof(data -> sqlc.arg('field_name')::text) IS DISTINCT FROM 'object';

-- name: MigrateUnlocalizeObjectField :execrows
UPDATE objects
SET data = jsonb_set(
  data,
  ARRAY[sqlc.arg('field_name')::text],
  COALESCE(data -> sqlc.arg('field_name')::text -> sqlc.arg('language')::text, 'null'::jsonb)
)
WHERE class_id = sqlc.arg('class_id')
  AND jsonb_typeof(data -> sqlc.arg('field_name')::text) = 'object';

-- name: UpdateClassIcon :one
UPDATE object_classes SET icon = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListObjectsByQuery :many
SELECT id, class_id, key, path, published, inherit_parent,
       CASE WHEN sqlc.arg(with_data)::boolean THEN data ELSE '{}'::jsonb END AS data
FROM objects
WHERE type = 'object'
  AND id > sqlc.arg(after)
  AND (sqlc.narg(ids)::bigint[] IS NULL OR id = ANY(sqlc.narg(ids)::bigint[]))
  AND (sqlc.narg(class_id)::bigint IS NULL OR class_id = sqlc.narg(class_id)::bigint)
  AND (sqlc.narg(published)::boolean IS NULL OR published = sqlc.narg(published)::boolean)
  AND (sqlc.narg(data_filter)::jsonb IS NULL OR data @> sqlc.narg(data_filter)::jsonb)
ORDER BY id
LIMIT sqlc.arg(row_limit);

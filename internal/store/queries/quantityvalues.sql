-- name: ListQuantityValues :many
SELECT * FROM quantity_values ORDER BY id;

-- name: GetQuantityValue :one
SELECT * FROM quantity_values WHERE id = $1;

-- name: InsertQuantityValue :one
INSERT INTO quantity_values (id, abbreviation, name, base_unit, factor, "offset", converter)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateQuantityValue :one
UPDATE quantity_values
SET abbreviation = $2, name = $3, base_unit = $4, factor = $5, "offset" = $6, converter = $7, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteQuantityValue :execrows
DELETE FROM quantity_values WHERE id = $1;

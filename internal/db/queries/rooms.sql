-- name: CreateRoom :one
INSERT INTO rooms (floor_id, code, type, capacity, features, bookable, svg_element_id)
VALUES (
    @floor_id, @code, @type, @capacity,
    -- A nil Go slice arrives as NULL, but the column is NOT NULL.
    coalesce(@features::text[], '{}'),
    @bookable, @svg_element_id
)
RETURNING *;

-- name: GetRoom :one
SELECT * FROM rooms WHERE id = @id;

-- name: ListRooms :many
-- An empty search matches every room.
SELECT * FROM rooms
WHERE (active OR @include_inactive::boolean)
  AND strpos(lower(code), lower(@search::text)) > 0
ORDER BY code
LIMIT @page_limit OFFSET @page_offset;

-- name: UpdateRoom :one
UPDATE rooms
SET floor_id = @floor_id,
    code = @code,
    type = @type,
    capacity = @capacity,
    features = coalesce(@features::text[], '{}'),
    bookable = @bookable,
    svg_element_id = @svg_element_id
WHERE id = @id
RETURNING *;

-- name: DeactivateRoom :execrows
-- Returns 0 when the room does not exist.
UPDATE rooms SET active = false WHERE id = @id;

-- name: CreateGroup :one
INSERT INTO groups (program_id, code, year_of_study)
VALUES (@program_id, @code, @year_of_study)
RETURNING *;

-- name: GetGroup :one
SELECT * FROM groups WHERE id = @id;

-- name: ListGroups :many
-- An empty search matches every group.
SELECT * FROM groups
WHERE (active OR @include_inactive::boolean)
  AND strpos(lower(code), lower(@search::text)) > 0
ORDER BY code
LIMIT @page_limit OFFSET @page_offset;

-- name: UpdateGroup :one
UPDATE groups
SET program_id = @program_id,
    code = @code,
    year_of_study = @year_of_study
WHERE id = @id
RETURNING *;

-- name: DeactivateGroup :execrows
-- Returns 0 when the group does not exist.
UPDATE groups SET active = false WHERE id = @id;

-- name: GetUserReportTemplates :many
SELECT * FROM report_templates
WHERE user_id = $1
ORDER BY lower(name), id;

-- name: GetUserReportTemplate :one
SELECT * FROM report_templates
WHERE id = $1 AND user_id = $2;

-- name: CreateReportTemplate :one
INSERT INTO report_templates (name, description, layout, user_id)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateReportTemplate :one
-- No row means that the template is gone or that it changed since the revision the caller read.
UPDATE report_templates
SET name = @name, description = @description, layout = @layout, revision = revision + 1
WHERE id = @id AND user_id = @user_id AND revision = @revision
RETURNING *;

-- name: DeleteUserReportTemplate :one
DELETE FROM report_templates
WHERE id = $1 AND user_id = $2
RETURNING *;

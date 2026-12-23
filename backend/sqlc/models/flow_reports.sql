-- name: GetFlowReports :many
SELECT * FROM flow_reports
WHERE flow_id = $1
ORDER BY created_at DESC, id DESC;

-- name: GetFlowReport :one
SELECT * FROM flow_reports
WHERE id = $1 AND flow_id = $2;

-- name: CreateFlowReport :one
INSERT INTO flow_reports (template, title, client, language, flow_id, layout, template_name)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ClaimFlowReport :one
-- Marks a finished report as being generated again. No row means that it already is.
UPDATE flow_reports
SET status = 'generating', error = ''
WHERE id = $1 AND flow_id = $2 AND status <> 'generating'
RETURNING *;

-- name: FinishFlowReport :one
UPDATE flow_reports
SET status = 'ready', narrative = $1, content = $2, diagnostics = $3, error = $4
WHERE id = $5
RETURNING *;

-- name: FailFlowReport :one
-- A report that has content keeps it: a failed revision leaves the previous version usable.
UPDATE flow_reports
SET status = (CASE WHEN content = '' THEN 'failed' ELSE 'ready' END)::REPORT_STATUS, error = $1
WHERE id = $2
RETURNING *;

-- name: FailInterruptedFlowReports :exec
UPDATE flow_reports
SET status = (CASE WHEN content = '' THEN 'failed' ELSE 'ready' END)::REPORT_STATUS, error = $1
WHERE status = 'generating';

-- name: DeleteFlowReport :one
DELETE FROM flow_reports
WHERE id = $1 AND flow_id = $2
RETURNING *;

-- name: GetReportBranding :one
SELECT * FROM report_brandings
WHERE user_id = $1;

-- name: SaveReportBranding :one
INSERT INTO report_brandings (user_id, company, accent, footer, logo)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id) DO UPDATE SET
  company = EXCLUDED.company, accent = EXCLUDED.accent, footer = EXCLUDED.footer, logo = EXCLUDED.logo
RETURNING *;

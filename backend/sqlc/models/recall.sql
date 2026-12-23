-- name: MarkToolcallSummarized :exec
UPDATE toolcalls SET summarized = true WHERE id = $1;

-- name: SearchFlowToolcalls :many
-- The words are ILIKE patterns; '%' stands for no word. The calls that search and read are left
-- out, because their results repeat whatever they were asked for.
SELECT tc.*
FROM toolcalls tc
WHERE tc.flow_id = sqlc.arg(flow_id)
  AND tc.name NOT IN ('search_tool_calls', 'read_tool_call')
  AND (sqlc.arg(tool)::text = '' OR tc.name = sqlc.arg(tool)::text)
  AND (sqlc.arg(subtask_id)::bigint = 0 OR tc.subtask_id = sqlc.arg(subtask_id)::bigint)
  AND (sqlc.arg(before_id)::bigint = 0 OR tc.id < sqlc.arg(before_id)::bigint)
  AND (sqlc.narg(since)::timestamptz IS NULL OR tc.created_at >= sqlc.narg(since)::timestamptz)
  AND (sqlc.narg(until)::timestamptz IS NULL OR tc.created_at <= sqlc.narg(until)::timestamptz)
  AND (tc.args::text || ' ' || tc.result) ILIKE sqlc.arg(word1)::text
  AND (tc.args::text || ' ' || tc.result) ILIKE sqlc.arg(word2)::text
  AND (tc.args::text || ' ' || tc.result) ILIKE sqlc.arg(word3)::text
  AND (tc.args::text || ' ' || tc.result) ILIKE sqlc.arg(word4)::text
  AND (tc.args::text || ' ' || tc.result) ILIKE sqlc.arg(word5)::text
ORDER BY tc.id DESC
LIMIT sqlc.arg(max_rows);

-- name: GetFlowLongestToolcalls :many
SELECT tc.*
FROM toolcalls tc
WHERE tc.flow_id = $1
  AND tc.status IN ('finished', 'failed')
  AND (tc.name IN ('terminal', 'browser') OR tc.name LIKE 'browser\_%' OR tc.name LIKE 'mcp\_\_%')
  AND tc.duration_seconds >= sqlc.arg(min_seconds)::double precision
ORDER BY tc.duration_seconds DESC, tc.id DESC
LIMIT sqlc.arg(max_rows);

-- name: GetFlowWrittenFiles :many
SELECT (tc.args->>'path')::text AS path
FROM toolcalls tc
WHERE tc.flow_id = $1
  AND tc.name = 'file'
  AND tc.status = 'finished'
  AND tc.args->>'action' <> 'read_file'
  AND tc.args->>'path' IS NOT NULL
GROUP BY 1
ORDER BY max(tc.id) DESC
LIMIT sqlc.arg(max_rows);

-- name: GetFlowUserMessages :many
SELECT id, message
FROM msglogs
WHERE flow_id = $1 AND type = 'input' AND id > sqlc.arg(after_id)::bigint
ORDER BY id;

-- name: GetFlowAssistantInputs :many
SELECT id, message
FROM assistantlogs
WHERE flow_id = $1 AND type = 'input' AND id > sqlc.arg(after_id)::bigint
ORDER BY id;

-- name: GetFlowRawToolOutputs :many
-- Terminal output is read from the terminal log, which keeps it whole.
SELECT tc.args, tc.result
FROM toolcalls tc
WHERE tc.flow_id = $1
  AND tc.status = 'finished'
  AND NOT tc.summarized
  AND (tc.name IN ('file', 'browser') OR tc.name LIKE 'browser\_%' OR tc.name LIKE 'mcp\_\_%')
ORDER BY tc.id DESC
LIMIT sqlc.arg(max_rows);

-- name: GetFlowTerminalOutputs :many
SELECT text
FROM termlogs
WHERE flow_id = $1 AND type = 'stdout'
ORDER BY id DESC
LIMIT sqlc.arg(max_rows);

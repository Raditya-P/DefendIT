-- name: GetUserMcpServers :many
SELECT * FROM mcp_servers
WHERE user_id = $1
ORDER BY name;

-- name: GetUserMcpServer :one
SELECT * FROM mcp_servers
WHERE id = $1 AND user_id = $2;

-- name: CreateMcpServer :one
INSERT INTO mcp_servers (
  name, description, transport, url, headers, header_names, enabled, user_id
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: UpdateMcpServer :one
-- The tools of one address say nothing about those of another, so a new address drops them.
UPDATE mcp_servers SET
  name = @name, description = @description, transport = @transport, url = @url,
  headers = @headers, header_names = @header_names, enabled = @enabled,
  tools = CASE WHEN url = @url THEN tools ELSE '[]' END,
  approvals = CASE WHEN url = @url THEN approvals ELSE '{}' END
WHERE id = @id AND user_id = @user_id
RETURNING *;

-- name: SaveMcpServerTools :one
-- Skipped when the server was given another address in the meantime.
UPDATE mcp_servers SET tools = @tools, error = '', checked_at = CURRENT_TIMESTAMP
WHERE id = @id AND url = @url
RETURNING *;

-- name: SaveMcpServerError :one
UPDATE mcp_servers SET error = @error, checked_at = CURRENT_TIMESTAMP
WHERE id = @id AND url = @url
RETURNING *;

-- name: UpdateMcpServerApprovals :one
UPDATE mcp_servers SET approvals = $1
WHERE id = $2 AND user_id = $3
RETURNING *;

-- name: DeleteMcpServer :one
DELETE FROM mcp_servers
WHERE id = $1 AND user_id = $2
RETURNING *;

-- name: GetUserAgentProfiles :many
SELECT * FROM agent_profiles
WHERE user_id = $1
ORDER BY key;

-- name: CountUserAgentProfiles :one
SELECT count(*) FROM agent_profiles
WHERE user_id = $1;

-- name: CreateAgentProfile :one
INSERT INTO agent_profiles (
  key, title, description, role, model, tools, max_tool_calls, subagents, user_id
) VALUES (
  @key, @title, @description, @role, @model, @tools, @max_tool_calls, @subagents, @user_id
)
RETURNING *;

-- name: UpdateAgentProfile :one
UPDATE agent_profiles SET
  title = @title, description = @description, role = @role, model = @model, tools = @tools,
  max_tool_calls = @max_tool_calls, subagents = @subagents
WHERE user_id = @user_id AND key = @key
RETURNING *;

-- name: SetAgentProfileEnabled :one
UPDATE agent_profiles SET enabled = @enabled
WHERE user_id = @user_id AND key = @key
RETURNING *;

-- name: DeleteAgentProfile :one
DELETE FROM agent_profiles
WHERE user_id = @user_id AND key = @key
RETURNING *;

-- name: GetUserAgentProfileStates :many
SELECT * FROM agent_profile_states
WHERE user_id = $1;

-- name: SetAgentProfileState :exec
INSERT INTO agent_profile_states (user_id, key, enabled)
VALUES (@user_id, @key, @enabled)
ON CONFLICT (user_id, key) DO UPDATE SET enabled = EXCLUDED.enabled;

-- name: GetUserPluginProfiles :many
SELECT pp.id, pp.key, pp.content, pp.plugin_id, p.name AS plugin_name, p.enabled AS plugin_enabled
FROM plugin_profiles pp
INNER JOIN plugins p ON p.id = pp.plugin_id
WHERE p.user_id = $1
ORDER BY p.name, pp.key;

-- name: GetSubtaskProfile :one
SELECT * FROM subtask_profiles
WHERE subtask_id = $1;

-- name: CreateSubtaskProfile :exec
INSERT INTO subtask_profiles (subtask_id, content)
VALUES ($1, $2)
ON CONFLICT (subtask_id) DO NOTHING;

-- name: GetUserPlugins :many
SELECT * FROM plugins
WHERE user_id = $1
ORDER BY name;

-- name: GetUserPlugin :one
SELECT * FROM plugins
WHERE id = $1 AND user_id = $2;

-- name: GetUserPluginSkills :many
SELECT s.id, s.name, s.description, s.instructions, s.file_names, s.plugin_id
FROM plugin_skills s
INNER JOIN plugins p ON p.id = s.plugin_id
WHERE p.user_id = $1
ORDER BY p.name, s.name;

-- name: GetUserEnabledSkills :many
SELECT s.id, s.name, s.description, p.name AS plugin_name
FROM plugin_skills s
INNER JOIN plugins p ON p.id = s.plugin_id
WHERE p.user_id = $1 AND p.enabled
ORDER BY p.name, s.name;

-- name: GetUserEnabledSkill :one
SELECT s.*
FROM plugin_skills s
INNER JOIN plugins p ON p.id = s.plugin_id
WHERE p.user_id = $1 AND p.enabled AND p.name = @plugin_name AND s.name = @skill_name;

-- name: ImportPlugin :one
-- Replaces the plugin of the same name with all its skills, and keeps it off if it was off.
WITH saved AS (
  INSERT INTO plugins (
    name, title, version, description, author, homepage, license, servers, warnings, user_id
  ) VALUES (
    @name, @title, @version, @description, @author, @homepage, @license, @servers, @warnings, @user_id
  )
  ON CONFLICT (user_id, name) DO UPDATE SET
    title = EXCLUDED.title, version = EXCLUDED.version, description = EXCLUDED.description,
    author = EXCLUDED.author, homepage = EXCLUDED.homepage, license = EXCLUDED.license,
    servers = EXCLUDED.servers, warnings = EXCLUDED.warnings
  RETURNING *
), dropped AS (
  DELETE FROM plugin_skills
  WHERE plugin_id IN (SELECT id FROM saved) AND NOT name = ANY(@skill_names::text[])
), dropped_profiles AS (
  DELETE FROM plugin_profiles
  WHERE plugin_id IN (SELECT id FROM saved) AND NOT key = ANY(@profile_keys::text[])
), profiles AS (
  INSERT INTO plugin_profiles (plugin_id, key, content)
  SELECT saved.id, unnest(@profile_keys::text[]), unnest(@profile_contents::text[])::json
  FROM saved
  ON CONFLICT (plugin_id, key) DO UPDATE SET content = EXCLUDED.content
), skills AS (
  INSERT INTO plugin_skills (plugin_id, name, description, instructions, file_names, files)
  SELECT saved.id, unnest(@skill_names::text[]), unnest(@skill_descriptions::text[]), unnest(@skill_instructions::text[]),
    unnest(@skill_file_names::text[])::json, NULLIF(unnest(@skill_files::bytea[]), ''::bytea)
  FROM saved
  ON CONFLICT (plugin_id, name) DO UPDATE SET
    description = EXCLUDED.description, instructions = EXCLUDED.instructions,
    file_names = EXCLUDED.file_names, files = EXCLUDED.files
)
SELECT * FROM saved;

-- name: SetPluginEnabled :one
UPDATE plugins SET enabled = $1
WHERE id = $2 AND user_id = $3
RETURNING *;

-- name: DeletePlugin :one
DELETE FROM plugins
WHERE id = $1 AND user_id = $2
RETURNING *;

-- +goose Up
-- +goose StatementBegin
CREATE TABLE agent_profiles (
  id              BIGINT       PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  key             TEXT         NOT NULL,
  title           TEXT         NOT NULL,
  description     TEXT         NOT NULL,
  role            TEXT         NOT NULL,
  model           TEXT         NOT NULL,
  tools           JSON         NOT NULL DEFAULT '[]',
  max_tool_calls  INT          NULL,
  subagents       JSON         NOT NULL DEFAULT '[]',
  enabled         BOOLEAN      NOT NULL DEFAULT true,
  user_id         BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at      TIMESTAMPTZ  DEFAULT CURRENT_TIMESTAMP,
  updated_at      TIMESTAMPTZ  DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT agent_profiles_user_id_key_unique UNIQUE (user_id, key)
);

CREATE OR REPLACE TRIGGER update_agent_profiles_modified
  BEFORE UPDATE ON agent_profiles
  FOR EACH ROW EXECUTE PROCEDURE update_modified_column();

-- Switches of the profiles that are not the user's own rows: built-in ones and those of plugins.
CREATE TABLE agent_profile_states (
  user_id  BIGINT   NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  key      TEXT     NOT NULL,
  enabled  BOOLEAN  NOT NULL,

  PRIMARY KEY (user_id, key)
);

CREATE TABLE plugin_profiles (
  id         BIGINT  PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  key        TEXT    NOT NULL,
  content    JSON    NOT NULL,
  plugin_id  BIGINT  NOT NULL REFERENCES plugins(id) ON DELETE CASCADE,

  CONSTRAINT plugin_profiles_plugin_id_key_unique UNIQUE (plugin_id, key)
);

ALTER TABLE subtasks ADD COLUMN profile TEXT NOT NULL DEFAULT 'universal';

-- What a subtask started with, so that an edit or a restart does not change a running agent.
CREATE TABLE subtask_profiles (
  subtask_id  BIGINT  PRIMARY KEY REFERENCES subtasks(id) ON DELETE CASCADE,
  content     JSON    NOT NULL
);

INSERT INTO privileges (role_id, name) VALUES
  (1, 'settings.profiles.view'),
  (1, 'settings.profiles.edit'),
  (2, 'settings.profiles.view'),
  (2, 'settings.profiles.edit')
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM privileges WHERE name IN ('settings.profiles.view', 'settings.profiles.edit');

DROP TABLE IF EXISTS subtask_profiles;
ALTER TABLE subtasks DROP COLUMN IF EXISTS profile;
DROP TABLE IF EXISTS plugin_profiles;
DROP TABLE IF EXISTS agent_profile_states;
DROP TABLE IF EXISTS agent_profiles;
-- +goose StatementEnd

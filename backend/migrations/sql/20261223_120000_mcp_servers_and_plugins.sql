-- +goose Up
-- +goose StatementBegin
CREATE TYPE MCP_TRANSPORT AS ENUM ('streamable_http', 'sse');

CREATE TABLE mcp_servers (
  id            BIGINT         PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  name          TEXT           NOT NULL,
  description   TEXT           NOT NULL DEFAULT '',
  transport     MCP_TRANSPORT  NOT NULL,
  url           TEXT           NOT NULL,
  headers       BYTEA          NULL,
  header_names  JSON           NOT NULL DEFAULT '[]',
  enabled       BOOLEAN        NOT NULL DEFAULT true,
  tools         JSON           NOT NULL DEFAULT '[]',
  approvals     JSON           NOT NULL DEFAULT '{}',
  error         TEXT           NOT NULL DEFAULT '',
  user_id       BIGINT         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  checked_at    TIMESTAMPTZ    NULL,
  created_at    TIMESTAMPTZ    DEFAULT CURRENT_TIMESTAMP,
  updated_at    TIMESTAMPTZ    DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT mcp_servers_user_id_name_unique UNIQUE (user_id, name)
);

CREATE OR REPLACE TRIGGER update_mcp_servers_modified
  BEFORE UPDATE ON mcp_servers
  FOR EACH ROW EXECUTE PROCEDURE update_modified_column();

CREATE TABLE plugins (
  id           BIGINT       PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  name         TEXT         NOT NULL,
  title        TEXT         NOT NULL,
  version      TEXT         NOT NULL DEFAULT '',
  description  TEXT         NOT NULL DEFAULT '',
  author       TEXT         NOT NULL DEFAULT '',
  homepage     TEXT         NOT NULL DEFAULT '',
  license      TEXT         NOT NULL DEFAULT '',
  enabled      BOOLEAN      NOT NULL DEFAULT true,
  servers      JSON         NOT NULL DEFAULT '[]',
  warnings     JSON         NOT NULL DEFAULT '[]',
  user_id      BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at   TIMESTAMPTZ  DEFAULT CURRENT_TIMESTAMP,
  updated_at   TIMESTAMPTZ  DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT plugins_user_id_name_unique UNIQUE (user_id, name)
);

CREATE OR REPLACE TRIGGER update_plugins_modified
  BEFORE UPDATE ON plugins
  FOR EACH ROW EXECUTE PROCEDURE update_modified_column();

CREATE TABLE plugin_skills (
  id            BIGINT  PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  name          TEXT    NOT NULL,
  description   TEXT    NOT NULL,
  instructions  TEXT    NOT NULL,
  file_names    JSON    NOT NULL DEFAULT '[]',
  files         BYTEA   NULL,
  plugin_id     BIGINT  NOT NULL REFERENCES plugins(id) ON DELETE CASCADE,

  CONSTRAINT plugin_skills_plugin_id_name_unique UNIQUE (plugin_id, name)
);

-- Adding a value leaves msglogs and assistantlogs as they are; rebuilding the type would rewrite them.
ALTER TYPE MSGLOG_TYPE ADD VALUE IF NOT EXISTS 'mcp';

INSERT INTO privileges (role_id, name) VALUES
  (1, 'settings.mcp.view'),
  (1, 'settings.mcp.edit'),
  (1, 'settings.plugins.view'),
  (1, 'settings.plugins.edit'),
  (2, 'settings.mcp.view'),
  (2, 'settings.mcp.edit'),
  (2, 'settings.plugins.view'),
  (2, 'settings.plugins.edit')
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM privileges WHERE name IN (
  'settings.mcp.view', 'settings.mcp.edit', 'settings.plugins.view', 'settings.plugins.edit'
);

CREATE TYPE MSGLOG_TYPE_NEW AS ENUM (
  'answer', 'report', 'thoughts', 'browser', 'terminal', 'file', 'search', 'advice', 'ask', 'input', 'done'
);
ALTER TABLE msglogs
  ALTER COLUMN type TYPE MSGLOG_TYPE_NEW USING (CASE WHEN type::text = 'mcp' THEN 'thoughts' ELSE type::text END)::MSGLOG_TYPE_NEW;
ALTER TABLE assistantlogs
  ALTER COLUMN type TYPE MSGLOG_TYPE_NEW USING (CASE WHEN type::text = 'mcp' THEN 'thoughts' ELSE type::text END)::MSGLOG_TYPE_NEW;
DROP TYPE MSGLOG_TYPE;
ALTER TYPE MSGLOG_TYPE_NEW RENAME TO MSGLOG_TYPE;

DROP TABLE IF EXISTS plugin_skills;
DROP TABLE IF EXISTS plugins;
DROP TABLE IF EXISTS mcp_servers;
DROP TYPE IF EXISTS MCP_TRANSPORT;
-- +goose StatementEnd

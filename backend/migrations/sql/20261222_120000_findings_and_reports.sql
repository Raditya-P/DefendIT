-- +goose Up
-- +goose StatementBegin
CREATE TYPE FINDING_SEVERITY AS ENUM ('critical', 'high', 'medium', 'low', 'info');
CREATE TYPE FINDING_STATUS AS ENUM ('open', 'confirmed', 'false_positive', 'resolved');
CREATE TYPE FINDING_SOURCE AS ENUM ('agent', 'extracted');

CREATE TABLE findings (
  id                BIGINT            PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  title             TEXT              NOT NULL,
  severity          FINDING_SEVERITY  NOT NULL,
  status            FINDING_STATUS    NOT NULL DEFAULT 'open',
  source            FINDING_SOURCE    NOT NULL DEFAULT 'agent',
  cvss_score        DOUBLE PRECISION  NULL,
  cvss_vector       TEXT              NOT NULL DEFAULT '',
  cve               TEXT              NOT NULL DEFAULT '',
  cwe               TEXT              NOT NULL DEFAULT '',
  target            TEXT              NOT NULL DEFAULT '',
  description       TEXT              NOT NULL DEFAULT '',
  proof_of_concept  TEXT              NOT NULL DEFAULT '',
  impact            TEXT              NOT NULL DEFAULT '',
  remediation       TEXT              NOT NULL DEFAULT '',
  edited            BOOLEAN           NOT NULL DEFAULT false,
  flow_id           BIGINT            NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
  task_id           BIGINT            NULL REFERENCES tasks(id) ON DELETE SET NULL,
  subtask_id        BIGINT            NULL REFERENCES subtasks(id) ON DELETE SET NULL,
  created_at        TIMESTAMPTZ       DEFAULT CURRENT_TIMESTAMP,
  updated_at        TIMESTAMPTZ       DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT findings_title_not_empty CHECK (length(trim(title)) > 0)
);

-- One weakness of one target is one finding however many agents report it. Hashed, because a
-- title or a target may exceed what a btree entry can hold.
CREATE UNIQUE INDEX findings_identity_idx ON findings(flow_id, md5(lower(title)), md5(lower(target)));
CREATE INDEX findings_task_id_idx ON findings(task_id);
CREATE INDEX findings_subtask_id_idx ON findings(subtask_id);

CREATE OR REPLACE TRIGGER update_findings_modified
  BEFORE UPDATE ON findings
  FOR EACH ROW EXECUTE PROCEDURE update_modified_column();

CREATE TYPE REPORT_TEMPLATE AS ENUM ('client', 'technical', 'executive');
CREATE TYPE REPORT_STATUS AS ENUM ('generating', 'ready', 'failed');

CREATE TABLE flow_reports (
  id           BIGINT           PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  status       REPORT_STATUS    NOT NULL DEFAULT 'generating',
  template     REPORT_TEMPLATE  NOT NULL,
  title        TEXT             NOT NULL,
  client       TEXT             NOT NULL DEFAULT '',
  language     TEXT             NOT NULL DEFAULT '',
  narrative    JSON             NOT NULL DEFAULT '{}',
  content      TEXT             NOT NULL DEFAULT '',
  diagnostics  JSON             NOT NULL DEFAULT '[]',
  error        TEXT             NOT NULL DEFAULT '',
  flow_id      BIGINT           NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
  created_at   TIMESTAMPTZ      DEFAULT CURRENT_TIMESTAMP,
  updated_at   TIMESTAMPTZ      DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT flow_reports_title_not_empty CHECK (length(trim(title)) > 0)
);

CREATE INDEX flow_reports_flow_id_idx ON flow_reports(flow_id);
CREATE INDEX flow_reports_generating_idx ON flow_reports(id) WHERE status = 'generating';

CREATE OR REPLACE TRIGGER update_flow_reports_modified
  BEFORE UPDATE ON flow_reports
  FOR EACH ROW EXECUTE PROCEDURE update_modified_column();

CREATE TABLE report_brandings (
  user_id     BIGINT       PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  company     TEXT         NOT NULL DEFAULT '',
  accent      TEXT         NOT NULL DEFAULT '',
  footer      TEXT         NOT NULL DEFAULT '',
  logo        BYTEA        NULL,
  updated_at  TIMESTAMPTZ  DEFAULT CURRENT_TIMESTAMP
);

CREATE OR REPLACE TRIGGER update_report_brandings_modified
  BEFORE UPDATE ON report_brandings
  FOR EACH ROW EXECUTE PROCEDURE update_modified_column();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS report_brandings;
DROP TABLE IF EXISTS flow_reports;
DROP TABLE IF EXISTS findings;
DROP TYPE IF EXISTS REPORT_STATUS;
DROP TYPE IF EXISTS REPORT_TEMPLATE;
DROP TYPE IF EXISTS FINDING_SOURCE;
DROP TYPE IF EXISTS FINDING_STATUS;
DROP TYPE IF EXISTS FINDING_SEVERITY;
-- +goose StatementEnd

-- +goose Up
-- +goose StatementBegin
-- Adding a value leaves flow_reports as it is; no statement of this migration may use it yet.
ALTER TYPE REPORT_TEMPLATE ADD VALUE IF NOT EXISTS 'custom';
-- The table of the same name needs the name for its row type.
ALTER TYPE REPORT_TEMPLATE RENAME TO REPORT_KIND;

CREATE TABLE report_templates (
  id           BIGINT       PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  name         TEXT         NOT NULL,
  description  TEXT         NOT NULL DEFAULT '',
  layout       JSON         NOT NULL,
  revision     INTEGER      NOT NULL DEFAULT 1,
  user_id      BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at   TIMESTAMPTZ  DEFAULT CURRENT_TIMESTAMP,
  updated_at   TIMESTAMPTZ  DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT report_templates_user_id_name_unique UNIQUE (user_id, name),
  CONSTRAINT report_templates_name_not_empty CHECK (length(trim(name)) > 0)
);

CREATE OR REPLACE TRIGGER update_report_templates_modified
  BEFORE UPDATE ON report_templates
  FOR EACH ROW EXECUTE PROCEDURE update_modified_column();

-- A report keeps the layout it was made from; a null one is that of the shipped template.
ALTER TABLE flow_reports
  ADD COLUMN layout         JSON  NULL,
  ADD COLUMN template_name  TEXT  NOT NULL DEFAULT '';

INSERT INTO privileges (role_id, name) VALUES
  (1, 'settings.report_templates.view'),
  (1, 'settings.report_templates.edit'),
  (2, 'settings.report_templates.view'),
  (2, 'settings.report_templates.edit')
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM privileges WHERE name IN ('settings.report_templates.view', 'settings.report_templates.edit');

ALTER TABLE flow_reports
  DROP COLUMN IF EXISTS layout,
  DROP COLUMN IF EXISTS template_name;

CREATE TYPE REPORT_TEMPLATE_NEW AS ENUM ('client', 'technical', 'executive');
ALTER TABLE flow_reports
  ALTER COLUMN template TYPE REPORT_TEMPLATE_NEW
  USING (CASE WHEN template::text = 'custom' THEN 'client' ELSE template::text END)::REPORT_TEMPLATE_NEW;
DROP TYPE REPORT_KIND;

-- The table has to give up the name before the type can take it.
DROP TABLE IF EXISTS report_templates;
ALTER TYPE REPORT_TEMPLATE_NEW RENAME TO REPORT_TEMPLATE;
-- +goose StatementEnd

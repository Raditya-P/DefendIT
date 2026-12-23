-- +goose Up
-- +goose StatementBegin
CREATE TYPE ATTACK_NODE_KIND AS ENUM (
  'host', 'port', 'service', 'web_app', 'endpoint', 'vulnerability', 'misconfiguration', 'credential', 'account', 'access', 'privilege_change', 'attempt', 'artifact'
);
CREATE TYPE ATTACK_EDGE_KIND AS ENUM (
  'has_port', 'runs_service', 'hosts_app', 'has_endpoint', 'has_vulnerability', 'has_misconfiguration', 'exposes', 'authenticates_as', 'yields_access', 'has_account', 'has_access', 'as_account', 'enables', 'escalates_from', 'escalates_to', 'pivots_to', 'targeted_by', 'produced'
);

CREATE TABLE attack_nodes (
  id          BIGINT            PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  kind        ATTACK_NODE_KIND  NOT NULL,
  key         TEXT              NOT NULL,
  label       TEXT              NOT NULL DEFAULT '',
  properties  JSONB             NOT NULL DEFAULT '{}',
  history     JSONB             NOT NULL DEFAULT '[]',
  finding_id  BIGINT            NULL REFERENCES findings(id) ON DELETE CASCADE,
  flow_id     BIGINT            NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
  task_id     BIGINT            NULL REFERENCES tasks(id) ON DELETE SET NULL,
  subtask_id  BIGINT            NULL REFERENCES subtasks(id) ON DELETE SET NULL,
  first_seen  TIMESTAMPTZ       NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at  TIMESTAMPTZ       NOT NULL DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT attack_nodes_identity UNIQUE (flow_id, kind, key)
);

CREATE INDEX attack_nodes_finding_id_idx ON attack_nodes(finding_id);
CREATE INDEX attack_nodes_task_id_idx ON attack_nodes(task_id);
CREATE INDEX attack_nodes_subtask_id_idx ON attack_nodes(subtask_id);

CREATE TABLE attack_edges (
  id          BIGINT            PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  kind        ATTACK_EDGE_KIND  NOT NULL,
  properties  JSONB             NOT NULL DEFAULT '{}',
  from_id     BIGINT            NOT NULL REFERENCES attack_nodes(id) ON DELETE CASCADE,
  to_id       BIGINT            NOT NULL REFERENCES attack_nodes(id) ON DELETE CASCADE,
  flow_id     BIGINT            NOT NULL REFERENCES flows(id) ON DELETE CASCADE,
  first_seen  TIMESTAMPTZ       NOT NULL DEFAULT CURRENT_TIMESTAMP,

  CONSTRAINT attack_edges_identity UNIQUE (from_id, to_id, kind)
);

CREATE INDEX attack_edges_flow_id_idx ON attack_edges(flow_id);
CREATE INDEX attack_edges_to_id_idx ON attack_edges(to_id);

-- Earlier states of a node, for replaying the chain. The first one stays, so that the state a node
-- appeared in is never lost.
CREATE FUNCTION attack_history(history JSONB, since TIMESTAMPTZ, label TEXT, properties JSONB) RETURNS JSONB
LANGUAGE sql STABLE AS $$
  SELECT CASE WHEN jsonb_array_length(history) >= 16 THEN history - 1 ELSE history END
    || jsonb_build_array(jsonb_build_object('at', since, 'label', label, 'properties', properties))
$$;

-- Flows are only marked as deleted, so the foreign keys never fire for them.
CREATE FUNCTION delete_flow_attack_chain() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
  DELETE FROM attack_nodes WHERE flow_id = NEW.id;
  RETURN NEW;
END;
$$;

CREATE TRIGGER delete_flow_attack_chain
  AFTER UPDATE OF deleted_at ON flows
  FOR EACH ROW WHEN (NEW.deleted_at IS NOT NULL)
  EXECUTE PROCEDURE delete_flow_attack_chain();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS delete_flow_attack_chain ON flows;
DROP FUNCTION IF EXISTS delete_flow_attack_chain();
DROP TABLE IF EXISTS attack_edges;
DROP TABLE IF EXISTS attack_nodes;
DROP FUNCTION IF EXISTS attack_history(JSONB, TIMESTAMPTZ, TEXT, JSONB);
DROP TYPE IF EXISTS ATTACK_EDGE_KIND;
DROP TYPE IF EXISTS ATTACK_NODE_KIND;
-- +goose StatementEnd

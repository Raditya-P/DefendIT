-- name: GetFlowAttackNodes :many
SELECT * FROM attack_nodes
WHERE flow_id = $1
ORDER BY id;

-- name: GetFlowAttackEdges :many
SELECT * FROM attack_edges
WHERE flow_id = $1
ORDER BY id;

-- name: CountFlowAttackChain :one
SELECT
  (SELECT count(*) FROM attack_nodes n WHERE n.flow_id = @flow_id)::bigint AS nodes,
  (SELECT count(*) FROM attack_edges e WHERE e.flow_id = @flow_id)::bigint AS edges;

-- name: GetAttackNodesByRefs :many
SELECT * FROM attack_nodes
WHERE flow_id = @flow_id AND (kind::text || ':' || key) = ANY(@refs::text[]);

-- name: GetAttackEdgesFrom :many
SELECT * FROM attack_edges
WHERE flow_id = @flow_id AND from_id = ANY(@from_ids::bigint[]);

-- name: UpsertAttackNode :one
-- A node that restates a finding keeps what the finding says against what is observed later.
INSERT INTO attack_nodes (kind, key, label, properties, finding_id, flow_id, task_id, subtask_id)
VALUES (@kind, @key, @label, @properties, @finding_id, @flow_id, @task_id, @subtask_id)
ON CONFLICT (flow_id, kind, key) DO UPDATE SET
  label = CASE
    WHEN EXCLUDED.label = '' OR (attack_nodes.finding_id IS NOT NULL AND EXCLUDED.finding_id IS NULL) THEN attack_nodes.label
    ELSE EXCLUDED.label END,
  properties = CASE
    WHEN attack_nodes.finding_id IS NOT NULL AND EXCLUDED.finding_id IS NULL THEN EXCLUDED.properties || attack_nodes.properties
    ELSE attack_nodes.properties || EXCLUDED.properties END,
  finding_id = COALESCE(EXCLUDED.finding_id, attack_nodes.finding_id),
  history = CASE
    WHEN (CASE
        WHEN attack_nodes.finding_id IS NOT NULL AND EXCLUDED.finding_id IS NULL THEN EXCLUDED.properties || attack_nodes.properties
        ELSE attack_nodes.properties || EXCLUDED.properties END) <> attack_nodes.properties
      OR (EXCLUDED.label <> '' AND EXCLUDED.label <> attack_nodes.label
        AND NOT (attack_nodes.finding_id IS NOT NULL AND EXCLUDED.finding_id IS NULL))
    THEN attack_history(attack_nodes.history, attack_nodes.updated_at, attack_nodes.label, attack_nodes.properties)
    ELSE attack_nodes.history END,
  updated_at = CASE
    WHEN (CASE
        WHEN attack_nodes.finding_id IS NOT NULL AND EXCLUDED.finding_id IS NULL THEN EXCLUDED.properties || attack_nodes.properties
        ELSE attack_nodes.properties || EXCLUDED.properties END) <> attack_nodes.properties
      OR (EXCLUDED.label <> '' AND EXCLUDED.label <> attack_nodes.label
        AND NOT (attack_nodes.finding_id IS NOT NULL AND EXCLUDED.finding_id IS NULL))
    THEN CURRENT_TIMESTAMP
    ELSE attack_nodes.updated_at END
RETURNING *;

-- name: UpsertAttackEdge :one
INSERT INTO attack_edges (kind, properties, from_id, to_id, flow_id)
VALUES (@kind, @properties, @from_id, @to_id, @flow_id)
ON CONFLICT (from_id, to_id, kind) DO UPDATE SET
  properties = attack_edges.properties || EXCLUDED.properties
RETURNING *;

-- name: GetFindingAttackNode :one
SELECT * FROM attack_nodes
WHERE flow_id = @flow_id AND finding_id = @finding_id::bigint
ORDER BY id
LIMIT 1;

-- name: RenameAttackNode :exec
UPDATE attack_nodes SET
  key = @key,
  history = attack_history(history, updated_at, label, properties),
  label = @label,
  updated_at = CURRENT_TIMESTAMP
WHERE id = @id AND flow_id = @flow_id;

-- name: DeleteAttackNode :exec
DELETE FROM attack_nodes
WHERE id = $1 AND flow_id = $2;

-- name: DeleteFindingAttackEdges :exec
DELETE FROM attack_edges
WHERE flow_id = @flow_id AND to_id = @to_id AND properties->>'origin' = 'finding';

-- name: GetLatestAttackNodes :many
SELECT * FROM attack_nodes
WHERE flow_id = @flow_id AND (@kind::text = '' OR kind::text = @kind::text)
ORDER BY updated_at DESC, id DESC
LIMIT @max_rows;

-- name: SearchAttackNodes :many
-- An exact id first, then whatever carries the term in its key or label.
SELECT * FROM attack_nodes
WHERE flow_id = @flow_id
  AND (kind::text || ':' || key = @term::text
    OR strpos(lower(key), lower(@term::text)) > 0
    OR strpos(lower(label), lower(@term::text)) > 0)
ORDER BY (kind::text || ':' || key = @term::text) DESC, (lower(key) = lower(@term::text)) DESC, id
LIMIT @max_rows;

-- name: GetAttackNodeLinks :many
SELECT e.kind, f.kind AS from_kind, f.key AS from_key, t.kind AS to_kind, t.key AS to_key
FROM attack_edges e
JOIN attack_nodes f ON f.id = e.from_id
JOIN attack_nodes t ON t.id = e.to_id
WHERE e.flow_id = @flow_id AND (e.from_id = @node_id OR e.to_id = @node_id)
ORDER BY e.id
LIMIT @max_rows;

-- name: CountAttackNodesByKind :many
SELECT kind, count(*)::bigint AS total FROM attack_nodes
WHERE flow_id = $1
GROUP BY kind
ORDER BY kind;

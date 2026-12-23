-- name: GetFlowFindings :many
SELECT * FROM findings
WHERE flow_id = $1
ORDER BY severity, cvss_score DESC NULLS LAST, id;

-- name: GetFlowFinding :one
SELECT * FROM findings
WHERE id = $1 AND flow_id = $2;

-- name: RecordFinding :one
INSERT INTO findings (
  title, severity, source, cvss_score, cvss_vector, cve, cwe, target,
  description, proof_of_concept, impact, remediation, flow_id, task_id, subtask_id
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
)
ON CONFLICT (flow_id, md5(lower(title)), md5(lower(target))) DO UPDATE SET
  severity = CASE WHEN findings.edited THEN findings.severity ELSE EXCLUDED.severity END,
  cvss_score = CASE WHEN findings.edited THEN findings.cvss_score ELSE EXCLUDED.cvss_score END,
  cvss_vector = CASE WHEN findings.edited THEN findings.cvss_vector ELSE EXCLUDED.cvss_vector END,
  cve = CASE WHEN findings.edited OR EXCLUDED.cve = '' THEN findings.cve ELSE EXCLUDED.cve END,
  cwe = CASE WHEN findings.edited OR EXCLUDED.cwe = '' THEN findings.cwe ELSE EXCLUDED.cwe END,
  description = CASE WHEN findings.edited OR EXCLUDED.description = '' THEN findings.description ELSE EXCLUDED.description END,
  proof_of_concept = CASE WHEN findings.edited OR EXCLUDED.proof_of_concept = '' THEN findings.proof_of_concept ELSE EXCLUDED.proof_of_concept END,
  impact = CASE WHEN findings.edited OR EXCLUDED.impact = '' THEN findings.impact ELSE EXCLUDED.impact END,
  remediation = CASE WHEN findings.edited OR EXCLUDED.remediation = '' THEN findings.remediation ELSE EXCLUDED.remediation END
RETURNING *;

-- name: UpdateFinding :one
UPDATE findings SET
  title = $1, severity = $2, status = $3, cvss_score = $4, cvss_vector = $5, cve = $6, cwe = $7, target = $8,
  description = $9, proof_of_concept = $10, impact = $11, remediation = $12, edited = true
WHERE id = $13 AND flow_id = $14
RETURNING *;

-- name: ReviewFinding :one
-- Gives a finding that a subtask recorded the verdict of the result check, unless it already has
-- one or a person has edited it, and keeps the reason with its proof.
UPDATE findings SET
  status = @status,
  proof_of_concept = CASE WHEN proof_of_concept = '' THEN @note::text ELSE proof_of_concept || E'\n\n' || @note::text END
WHERE id = @id AND flow_id = @flow_id AND subtask_id = @subtask_id::bigint AND status = 'open' AND NOT edited
RETURNING *;

-- name: DeleteFinding :one
DELETE FROM findings
WHERE id = $1 AND flow_id = $2
RETURNING *;

-- name: GetFlowEvidence :many
-- Pages through every input of a user and every raw output of a tool in the flow.
SELECT e.source::int AS source, e.id::bigint AS id, e.body::text AS body FROM (
  SELECT 1 AS source, t.id, t.input AS body FROM tasks t WHERE t.flow_id = @flow_id
  UNION ALL
  SELECT 2, m.id, m.message FROM msglogs m WHERE m.flow_id = @flow_id AND m.type = 'input'
  UNION ALL
  SELECT 3, l.id, l.text FROM termlogs l WHERE l.flow_id = @flow_id
  UNION ALL
  SELECT 4, s.id, s.result FROM searchlogs s WHERE s.flow_id = @flow_id
  UNION ALL
  SELECT 5, c.id, c.result FROM toolcalls c
  WHERE c.flow_id = @flow_id AND (c.name = ANY(@tools::text[]) OR starts_with(c.name, 'mcp__'))
) e
WHERE (e.source, e.id) > (@after_source::int, @after_id::bigint)
ORDER BY e.source, e.id
LIMIT @page_size;

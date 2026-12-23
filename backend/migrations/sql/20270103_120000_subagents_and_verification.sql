-- +goose Up
-- +goose StatementBegin
CREATE TYPE MSGCHAIN_TYPE_NEW AS ENUM (
  'primary_agent',
  'reporter',
  'generator',
  'refiner',
  'reflector',
  'enricher',
  'adviser',
  'coder',
  'memorist',
  'searcher',
  'installer',
  'pentester',
  'summarizer',
  'tool_call_fixer',
  'assistant',
  'subagent',
  'verifier'
);

ALTER TABLE msgchains
  ALTER COLUMN type DROP DEFAULT,
  ALTER COLUMN type TYPE MSGCHAIN_TYPE_NEW USING type::text::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN type SET DEFAULT 'primary_agent';
ALTER TABLE agentlogs
  ALTER COLUMN initiator DROP DEFAULT,
  ALTER COLUMN initiator TYPE MSGCHAIN_TYPE_NEW USING initiator::text::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN initiator SET DEFAULT 'primary_agent',
  ALTER COLUMN executor DROP DEFAULT,
  ALTER COLUMN executor TYPE MSGCHAIN_TYPE_NEW USING executor::text::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN executor SET DEFAULT 'primary_agent';
ALTER TABLE vecstorelogs
  ALTER COLUMN initiator DROP DEFAULT,
  ALTER COLUMN initiator TYPE MSGCHAIN_TYPE_NEW USING initiator::text::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN initiator SET DEFAULT 'primary_agent',
  ALTER COLUMN executor DROP DEFAULT,
  ALTER COLUMN executor TYPE MSGCHAIN_TYPE_NEW USING executor::text::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN executor SET DEFAULT 'primary_agent';
ALTER TABLE searchlogs
  ALTER COLUMN initiator DROP DEFAULT,
  ALTER COLUMN initiator TYPE MSGCHAIN_TYPE_NEW USING initiator::text::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN initiator SET DEFAULT 'primary_agent',
  ALTER COLUMN executor DROP DEFAULT,
  ALTER COLUMN executor TYPE MSGCHAIN_TYPE_NEW USING executor::text::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN executor SET DEFAULT 'primary_agent';

DROP TYPE MSGCHAIN_TYPE;
ALTER TYPE MSGCHAIN_TYPE_NEW RENAME TO MSGCHAIN_TYPE;

CREATE TYPE PROMPT_TYPE_NEW AS ENUM (
  'primary_agent',
  'assistant',
  'pentester',
  'question_pentester',
  'coder',
  'question_coder',
  'installer',
  'question_installer',
  'searcher',
  'question_searcher',
  'memorist',
  'question_memorist',
  'adviser',
  'question_adviser',
  'generator',
  'subtasks_generator',
  'refiner',
  'subtasks_refiner',
  'reporter',
  'task_reporter',
  'reflector',
  'question_reflector',
  'enricher',
  'question_enricher',
  'toolcall_fixer',
  'input_toolcall_fixer',
  'summarizer',
  'image_chooser',
  'language_chooser',
  'flow_descriptor',
  'task_descriptor',
  'execution_logs',
  'full_execution_context',
  'short_execution_context',
  'tool_call_id_collector',
  'tool_call_id_detector',
  'question_execution_monitor',
  'question_task_planner',
  'task_assignment_wrapper',
  'subagent',
  'question_subagent',
  'verifier',
  'question_verifier'
);

ALTER TABLE prompts
  ALTER COLUMN type TYPE PROMPT_TYPE_NEW USING type::text::PROMPT_TYPE_NEW;

DROP TYPE PROMPT_TYPE;
ALTER TYPE PROMPT_TYPE_NEW RENAME TO PROMPT_TYPE;

-- NULL means that the installation's value applies.
ALTER TABLE flows ADD COLUMN verify_results BOOLEAN NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE flows DROP COLUMN verify_results;

DELETE FROM prompts WHERE type IN ('subagent', 'question_subagent', 'verifier', 'question_verifier');

CREATE TYPE PROMPT_TYPE_NEW AS ENUM (
  'primary_agent',
  'assistant',
  'pentester',
  'question_pentester',
  'coder',
  'question_coder',
  'installer',
  'question_installer',
  'searcher',
  'question_searcher',
  'memorist',
  'question_memorist',
  'adviser',
  'question_adviser',
  'generator',
  'subtasks_generator',
  'refiner',
  'subtasks_refiner',
  'reporter',
  'task_reporter',
  'reflector',
  'question_reflector',
  'enricher',
  'question_enricher',
  'toolcall_fixer',
  'input_toolcall_fixer',
  'summarizer',
  'image_chooser',
  'language_chooser',
  'flow_descriptor',
  'task_descriptor',
  'execution_logs',
  'full_execution_context',
  'short_execution_context',
  'tool_call_id_collector',
  'tool_call_id_detector',
  'question_execution_monitor',
  'question_task_planner',
  'task_assignment_wrapper'
);

ALTER TABLE prompts
  ALTER COLUMN type TYPE PROMPT_TYPE_NEW USING type::text::PROMPT_TYPE_NEW;

DROP TYPE PROMPT_TYPE;
ALTER TYPE PROMPT_TYPE_NEW RENAME TO PROMPT_TYPE;

CREATE TYPE MSGCHAIN_TYPE_NEW AS ENUM (
  'primary_agent',
  'reporter',
  'generator',
  'refiner',
  'reflector',
  'enricher',
  'adviser',
  'coder',
  'memorist',
  'searcher',
  'installer',
  'pentester',
  'summarizer',
  'tool_call_fixer',
  'assistant'
);

ALTER TABLE msgchains
  ALTER COLUMN type DROP DEFAULT,
  ALTER COLUMN type TYPE MSGCHAIN_TYPE_NEW USING (CASE WHEN type IN ('subagent', 'verifier') THEN 'primary_agent' ELSE type::text END)::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN type SET DEFAULT 'primary_agent';
ALTER TABLE agentlogs
  ALTER COLUMN initiator DROP DEFAULT,
  ALTER COLUMN initiator TYPE MSGCHAIN_TYPE_NEW USING (CASE WHEN initiator IN ('subagent', 'verifier') THEN 'primary_agent' ELSE initiator::text END)::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN initiator SET DEFAULT 'primary_agent',
  ALTER COLUMN executor DROP DEFAULT,
  ALTER COLUMN executor TYPE MSGCHAIN_TYPE_NEW USING (CASE WHEN executor IN ('subagent', 'verifier') THEN 'primary_agent' ELSE executor::text END)::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN executor SET DEFAULT 'primary_agent';
ALTER TABLE vecstorelogs
  ALTER COLUMN initiator DROP DEFAULT,
  ALTER COLUMN initiator TYPE MSGCHAIN_TYPE_NEW USING (CASE WHEN initiator IN ('subagent', 'verifier') THEN 'primary_agent' ELSE initiator::text END)::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN initiator SET DEFAULT 'primary_agent',
  ALTER COLUMN executor DROP DEFAULT,
  ALTER COLUMN executor TYPE MSGCHAIN_TYPE_NEW USING (CASE WHEN executor IN ('subagent', 'verifier') THEN 'primary_agent' ELSE executor::text END)::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN executor SET DEFAULT 'primary_agent';
ALTER TABLE searchlogs
  ALTER COLUMN initiator DROP DEFAULT,
  ALTER COLUMN initiator TYPE MSGCHAIN_TYPE_NEW USING (CASE WHEN initiator IN ('subagent', 'verifier') THEN 'primary_agent' ELSE initiator::text END)::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN initiator SET DEFAULT 'primary_agent',
  ALTER COLUMN executor DROP DEFAULT,
  ALTER COLUMN executor TYPE MSGCHAIN_TYPE_NEW USING (CASE WHEN executor IN ('subagent', 'verifier') THEN 'primary_agent' ELSE executor::text END)::MSGCHAIN_TYPE_NEW,
  ALTER COLUMN executor SET DEFAULT 'primary_agent';

DROP TYPE MSGCHAIN_TYPE;
ALTER TYPE MSGCHAIN_TYPE_NEW RENAME TO MSGCHAIN_TYPE;
-- +goose StatementEnd

-- +goose Up
-- +goose StatementBegin
CREATE TYPE CONTEXT_PRESET AS ENUM ('compact', 'balanced', 'extended');

-- NULL means that the installation's value applies.
ALTER TABLE flows
  ADD COLUMN time_budget_seconds  INTEGER        NULL CHECK (time_budget_seconds >= 0),
  ADD COLUMN subtasks_per_task    INTEGER        NULL CHECK (subtasks_per_task BETWEEN 1 AND 50),
  ADD COLUMN concurrent_subagents INTEGER        NULL CHECK (concurrent_subagents BETWEEN 0 AND 8),
  ADD COLUMN context_preset       CONTEXT_PRESET NULL;

ALTER TABLE tasks
  ADD COLUMN work_seconds DOUBLE PRECISION NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE tasks DROP COLUMN work_seconds;

ALTER TABLE flows
  DROP COLUMN time_budget_seconds,
  DROP COLUMN subtasks_per_task,
  DROP COLUMN concurrent_subagents,
  DROP COLUMN context_preset;

DROP TYPE CONTEXT_PRESET;
-- +goose StatementEnd

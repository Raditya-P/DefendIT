-- +goose Up
-- +goose StatementBegin
-- A summarized result is a model's account of the output, so it vouches for no exact value.
ALTER TABLE toolcalls ADD COLUMN IF NOT EXISTS summarized BOOLEAN NOT NULL DEFAULT false;

CREATE INDEX IF NOT EXISTS toolcalls_search_idx ON toolcalls USING GIN ((args::text || ' ' || result) gin_trgm_ops);
CREATE INDEX IF NOT EXISTS toolcalls_flow_id_id_idx ON toolcalls(flow_id, id DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS toolcalls_flow_id_id_idx;
DROP INDEX IF EXISTS toolcalls_search_idx;
ALTER TABLE toolcalls DROP COLUMN summarized;
-- +goose StatementEnd

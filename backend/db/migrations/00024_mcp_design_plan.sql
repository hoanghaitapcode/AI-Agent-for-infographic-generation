-- +goose Up
-- Reconcile databases that already applied the former MCP migration 00021.
ALTER TABLE public.mcp_requests ADD COLUMN IF NOT EXISTS design_plan JSONB;

-- +goose Down
-- Preserve existing plans; the former MCP migration may have created this column.
SELECT 1;

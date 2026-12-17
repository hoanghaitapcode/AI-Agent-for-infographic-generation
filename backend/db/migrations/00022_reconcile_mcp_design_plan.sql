-- +goose Up
-- Some databases already recorded version 21 without its schema change.
-- Keep existing requests compatible by leaving their plans nullable.
ALTER TABLE public.mcp_requests ADD COLUMN IF NOT EXISTS design_plan JSONB;

-- +goose Down
-- Version 21 owns the column. Keep stored plans when rolling back this repair.
SELECT 1;

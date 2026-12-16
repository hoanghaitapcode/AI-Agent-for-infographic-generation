-- +goose Up
-- NULL is reserved for legacy requests and the generate_infographic tool.
ALTER TABLE public.mcp_requests ADD COLUMN design_plan JSONB;

-- +goose Down
ALTER TABLE public.mcp_requests DROP COLUMN design_plan;

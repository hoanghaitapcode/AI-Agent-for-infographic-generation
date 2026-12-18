-- +goose Up
CREATE TABLE IF NOT EXISTS public.mcp_png_fingerprints (
    version_id uuid NOT NULL REFERENCES public.image_versions(id) ON DELETE CASCADE,
    -- A converted JPEG has the same PNG for every version sharing its asset.
    -- A rendered canvas depends on its snapshot and matches only that version.
    source_asset_id uuid REFERENCES public.assets(id) ON DELETE CASCADE,
    content_hash text NOT NULL,
    PRIMARY KEY (version_id, content_hash)
);
CREATE INDEX IF NOT EXISTS mcp_png_fingerprints_source ON public.mcp_png_fingerprints (source_asset_id, content_hash)
WHERE source_asset_id IS NOT NULL;
ALTER TABLE public.mcp_png_fingerprints ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.mcp_png_fingerprints FROM anon, authenticated;

-- +goose Down
-- Preserve fingerprints from databases that used the former migration 00023.
SELECT 1;

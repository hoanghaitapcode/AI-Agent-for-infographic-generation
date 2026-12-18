-- +goose Up
ALTER TABLE public.documents ADD COLUMN last_style_id text NOT NULL DEFAULT '';
ALTER TABLE public.generation_batches ADD COLUMN style_id text NOT NULL DEFAULT '';

-- +goose Down
-- +goose StatementBegin
DO $guard$
BEGIN
    IF EXISTS (SELECT 1 FROM public.documents WHERE last_style_id <> '')
       OR EXISTS (SELECT 1 FROM public.generation_batches WHERE style_id <> '') THEN
        RAISE EXCEPTION 'Refusing to drop saved visual styles';
    END IF;
END $guard$;
-- +goose StatementEnd
ALTER TABLE public.generation_batches DROP COLUMN style_id;
ALTER TABLE public.documents DROP COLUMN last_style_id;

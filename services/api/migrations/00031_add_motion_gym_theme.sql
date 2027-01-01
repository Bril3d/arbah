-- +goose Up
-- +goose StatementBegin
ALTER TABLE public.store_theme_selections
    DROP CONSTRAINT IF EXISTS store_theme_selections_key_valid,
    ADD CONSTRAINT store_theme_selections_key_valid
        CHECK (active_theme_key IN ('moto', 'pulse', 'volt', 'atelier', 'maison', 'motion'));

ALTER TABLE public.store_theme_configs
    DROP CONSTRAINT IF EXISTS store_theme_configs_key_valid,
    ADD CONSTRAINT store_theme_configs_key_valid
        CHECK (theme_key IN ('moto', 'pulse', 'volt', 'atelier', 'maison', 'motion'));

ALTER TABLE public.store_theme_preview_sessions
    DROP CONSTRAINT IF EXISTS store_theme_preview_sessions_key_valid,
    ADD CONSTRAINT store_theme_preview_sessions_key_valid
        CHECK (theme_key IN ('moto', 'pulse', 'volt', 'atelier', 'maison', 'motion'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE public.store_theme_selections SET active_theme_key = 'pulse' WHERE active_theme_key = 'motion';
DELETE FROM public.store_theme_preview_sessions WHERE theme_key = 'motion';
DELETE FROM public.store_theme_configs WHERE theme_key = 'motion';

ALTER TABLE public.store_theme_preview_sessions
    DROP CONSTRAINT IF EXISTS store_theme_preview_sessions_key_valid,
    ADD CONSTRAINT store_theme_preview_sessions_key_valid
        CHECK (theme_key IN ('moto', 'pulse', 'volt', 'atelier', 'maison'));

ALTER TABLE public.store_theme_configs
    DROP CONSTRAINT IF EXISTS store_theme_configs_key_valid,
    ADD CONSTRAINT store_theme_configs_key_valid
        CHECK (theme_key IN ('moto', 'pulse', 'volt', 'atelier', 'maison'));

ALTER TABLE public.store_theme_selections
    DROP CONSTRAINT IF EXISTS store_theme_selections_key_valid,
    ADD CONSTRAINT store_theme_selections_key_valid
        CHECK (active_theme_key IN ('moto', 'pulse', 'volt', 'atelier', 'maison'));
-- +goose StatementEnd

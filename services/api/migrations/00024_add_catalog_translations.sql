-- +goose Up
-- +goose StatementBegin
-- Optional merchant-authored multilingual translations stored as locale-keyed JSONB objects.
-- Preserves all existing rows (default '{}'::jsonb) and inherits existing FORCE RLS policies
-- on public.categories and public.products without introducing extra joins or columns per locale.
--
-- Expected shape:
--   categories.translations: { "fr": { "name": "...", "description": "..." }, "ar": { ... } }
--   products.translations:   { "fr": { "name": "...", "description": "...", "short_description": "...", "seo_title": "...", "seo_description": "..." }, "ar": { ... } }
-- Language-independent fields (SKU, price, stock, weight, media, IDs) must never be placed here.
ALTER TABLE public.categories
    ADD COLUMN translations JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT categories_translations_object
        CHECK (jsonb_typeof(translations) = 'object');

ALTER TABLE public.products
    ADD COLUMN translations JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT products_translations_object
        CHECK (jsonb_typeof(translations) = 'object');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.products
    DROP CONSTRAINT IF EXISTS products_translations_object,
    DROP COLUMN IF EXISTS translations;

ALTER TABLE public.categories
    DROP CONSTRAINT IF EXISTS categories_translations_object,
    DROP COLUMN IF EXISTS translations;
-- +goose StatementEnd

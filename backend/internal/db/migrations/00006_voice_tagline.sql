-- +goose Up
-- A few words that say what a voice is like, such as "Friendly guide". Shown beside its name.
ALTER TABLE voices ADD COLUMN tagline text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE voices DROP COLUMN tagline;

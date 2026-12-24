-- +goose Up
-- Telegram tells us who someone is, but not their email address.
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;

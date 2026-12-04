-- +goose Up
ALTER TABLE users
    ADD COLUMN theme TEXT NOT NULL DEFAULT 'dark' CHECK (theme IN ('dark', 'graphite', 'board', 'light')),
    ADD COLUMN accent TEXT NOT NULL DEFAULT 'amber' CHECK (accent IN ('amber', 'mint', 'blue', 'pink', 'lime', 'mono')),
    ADD COLUMN font TEXT NOT NULL DEFAULT 'inter' CHECK (font IN ('inter', 'golos', 'plex')),
    ADD COLUMN text_size TEXT NOT NULL DEFAULT 'normal' CHECK (text_size IN ('normal', 'large'));

-- +goose Down
ALTER TABLE users
    DROP COLUMN theme,
    DROP COLUMN accent,
    DROP COLUMN font,
    DROP COLUMN text_size;

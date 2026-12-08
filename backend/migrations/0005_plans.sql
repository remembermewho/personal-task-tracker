-- +goose Up
ALTER TABLE users ALTER COLUMN plan DROP DEFAULT;

UPDATE users SET plan = CASE WHEN role = 'admin' THEN 'unlimited' ELSE 'plus' END;

ALTER TABLE users
    ALTER COLUMN plan SET DEFAULT 'basic',
    ADD CONSTRAINT users_plan_check CHECK (plan IN ('basic', 'plus', 'unlimited')),
    ADD COLUMN plan_expires_at TIMESTAMPTZ,
    ADD COLUMN plan_warned_at TIMESTAMPTZ;

CREATE INDEX users_plan_expires_at_idx ON users (plan_expires_at) WHERE plan_expires_at IS NOT NULL;

-- +goose Down
DROP INDEX users_plan_expires_at_idx;

ALTER TABLE users
    DROP CONSTRAINT users_plan_check,
    DROP COLUMN plan_expires_at,
    DROP COLUMN plan_warned_at,
    ALTER COLUMN plan SET DEFAULT 'free';

UPDATE users SET plan = 'free';

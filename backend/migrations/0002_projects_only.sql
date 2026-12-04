-- +goose Up
ALTER TABLE projects ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;

UPDATE projects p SET user_id = sp.owner_id FROM spaces sp WHERE sp.id = p.space_id;

INSERT INTO projects (space_id, user_id, name, position, created_at)
SELECT sp.id, sp.owner_id, sp.name, 1, sp.created_at
FROM spaces sp
WHERE NOT EXISTS (SELECT 1 FROM projects p WHERE p.space_id = sp.id);

UPDATE projects p SET position = ordered.position
FROM (
    SELECT id, row_number() OVER (PARTITION BY user_id ORDER BY is_inbox DESC, space_id, position, id) - 1 AS position
    FROM projects
) ordered
WHERE ordered.id = p.id;

ALTER TABLE tasks DROP COLUMN goal_id;
ALTER TABLE projects DROP COLUMN space_id;
ALTER TABLE projects ALTER COLUMN user_id SET NOT NULL;
DROP TABLE goals;
DROP TABLE space_members;
DROP TABLE spaces;

CREATE INDEX projects_user_id_idx ON projects (user_id);
CREATE UNIQUE INDEX projects_inbox_idx ON projects (user_id) WHERE is_inbox;

-- +goose Down
CREATE TABLE spaces (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL,
    owner_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE space_members (
    space_id BIGINT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'owner' CHECK (role IN ('owner')),
    PRIMARY KEY (space_id, user_id)
);

CREATE INDEX space_members_user_id_idx ON space_members (user_id);

CREATE TABLE goals (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    space_id BIGINT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    due_date DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX goals_space_id_idx ON goals (space_id);

INSERT INTO spaces (name, owner_id) SELECT 'Личное', id FROM users ORDER BY id;
INSERT INTO space_members (space_id, user_id) SELECT id, owner_id FROM spaces;

ALTER TABLE projects ADD COLUMN space_id BIGINT REFERENCES spaces (id) ON DELETE CASCADE;
UPDATE projects p SET space_id = sp.id FROM spaces sp WHERE sp.owner_id = p.user_id;
ALTER TABLE projects ALTER COLUMN space_id SET NOT NULL;
ALTER TABLE projects DROP COLUMN user_id;
CREATE INDEX projects_space_id_idx ON projects (space_id);

ALTER TABLE tasks ADD COLUMN goal_id BIGINT REFERENCES goals (id) ON DELETE SET NULL;
CREATE INDEX tasks_goal_id_idx ON tasks (goal_id);

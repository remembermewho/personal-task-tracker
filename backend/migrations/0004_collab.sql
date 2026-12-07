-- +goose Up
ALTER TABLE projects ADD COLUMN is_shared BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE projects ADD CONSTRAINT projects_inbox_personal CHECK (NOT (is_inbox AND is_shared));

CREATE TABLE project_members (
    project_id BIGINT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('owner', 'member')),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, user_id)
);

CREATE INDEX project_members_user_id_idx ON project_members (user_id);
CREATE UNIQUE INDEX project_members_owner_idx ON project_members (project_id) WHERE role = 'owner';

INSERT INTO project_members (project_id, user_id, role, joined_at)
SELECT id, user_id, 'owner', created_at FROM projects;

CREATE TABLE project_invites (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id BIGINT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    created_by BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX project_invites_active_idx ON project_invites (project_id) WHERE revoked_at IS NULL;

ALTER TABLE tasks
    ADD COLUMN assignee_id BIGINT REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN created_by BIGINT REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN edited_by BIGINT REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN edited_at TIMESTAMPTZ,
    ADD COLUMN status_changed_by BIGINT REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN status_changed_at TIMESTAMPTZ;

UPDATE tasks t SET created_by = p.user_id FROM projects p WHERE p.id = t.project_id;

CREATE INDEX tasks_assignee_id_idx ON tasks (assignee_id) WHERE assignee_id IS NOT NULL;

ALTER TABLE reminders ADD COLUMN user_id BIGINT REFERENCES users (id) ON DELETE CASCADE;
UPDATE reminders r SET user_id = p.user_id FROM tasks t JOIN projects p ON p.id = t.project_id WHERE t.id = r.task_id;
ALTER TABLE reminders ALTER COLUMN user_id SET NOT NULL;
CREATE INDEX reminders_user_id_idx ON reminders (user_id);

ALTER TABLE users
    ADD COLUMN notify_assigned BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN notify_done BOOLEAN NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE users
    DROP COLUMN notify_assigned,
    DROP COLUMN notify_done;

DELETE FROM reminders r USING tasks t, projects p
WHERE t.id = r.task_id AND p.id = t.project_id AND r.user_id <> p.user_id;
ALTER TABLE reminders DROP COLUMN user_id;

ALTER TABLE tasks
    DROP COLUMN assignee_id,
    DROP COLUMN created_by,
    DROP COLUMN edited_by,
    DROP COLUMN edited_at,
    DROP COLUMN status_changed_by,
    DROP COLUMN status_changed_at;

DROP TABLE project_invites;
DROP TABLE project_members;

ALTER TABLE projects DROP CONSTRAINT projects_inbox_personal;
ALTER TABLE projects DROP COLUMN is_shared;

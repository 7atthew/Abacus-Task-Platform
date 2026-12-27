CREATE TABLE task_assignees (
    task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    person_id UUID NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, person_id)
);

CREATE INDEX task_assignees_person_id_idx ON task_assignees (person_id);

INSERT INTO task_assignees (task_id, person_id)
SELECT id, assignee_id FROM tasks WHERE assignee_id IS NOT NULL;

ALTER TABLE tasks DROP COLUMN assignee_id;

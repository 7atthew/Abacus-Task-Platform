-- The board no longer has accounts. People are just names to put on tasks.
DROP TABLE sessions;

ALTER TABLE users RENAME TO people;
ALTER TABLE people RENAME COLUMN full_name TO name;
ALTER TABLE people DROP COLUMN email, DROP COLUMN role, DROP COLUMN password_hash;
DROP TYPE user_role;

-- Names now have to be unique, so number any repeats.
UPDATE people SET name = left(people.name, 90) || ' ' || repeats.position
FROM (SELECT id, row_number() OVER (PARTITION BY lower(name) ORDER BY created_at, id) AS position FROM people) AS repeats
WHERE people.id = repeats.id AND repeats.position > 1;

CREATE UNIQUE INDEX people_name_lower_idx ON people (lower(name));

-- An index into the frontend's palette, chosen when a name is added.
ALTER TABLE people ADD COLUMN colour SMALLINT NOT NULL DEFAULT 0;
UPDATE people SET colour = (numbered.position - 1) % 8
FROM (SELECT id, row_number() OVER (ORDER BY created_at, id) AS position FROM people) AS numbered
WHERE people.id = numbered.id;

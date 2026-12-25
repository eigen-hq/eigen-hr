-- From when somebody is wanted and how many, and which lead asked for them: until who looks after people
-- publishes it, their job is a draft that waits for a yes.
ALTER TABLE jobs ADD COLUMN start TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN seats INTEGER NOT NULL DEFAULT 1;
ALTER TABLE jobs ADD COLUMN asked TEXT NOT NULL DEFAULT '';

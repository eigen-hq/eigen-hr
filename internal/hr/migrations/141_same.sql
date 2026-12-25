-- The first sickness with the same illness, by the person's own word. Never
-- which illness. Empty: nobody has said so.
ALTER TABLE absences ADD COLUMN same_as TEXT NOT NULL DEFAULT '';

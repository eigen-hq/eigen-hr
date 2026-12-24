-- Why nothing was read out of an application yet: no-words, no-model, later
-- or refused. Empty: it was read, or is about to be.
ALTER TABLE applicants ADD COLUMN unread TEXT NOT NULL DEFAULT '';

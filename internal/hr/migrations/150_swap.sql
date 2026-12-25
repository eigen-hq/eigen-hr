-- A shift offered for one of a colleague's: its id. Only the two of them see
-- it, and who leads the team once both said yes.
ALTER TABLE shifts ADD COLUMN swap TEXT NOT NULL DEFAULT '';

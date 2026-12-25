-- Whoever decided on a leave asks for days of it back: which, why, who and
-- when. Empty: nobody asks. Agreed leave holds, so the person decides.
ALTER TABLE absences ADD COLUMN wanted TEXT NOT NULL DEFAULT '';

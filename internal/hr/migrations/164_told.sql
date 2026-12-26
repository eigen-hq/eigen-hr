-- What the payroll was told about who came, left or has other terms, as fingerprints: what is new since goes along with
-- the next month. Empty: handed over before the app kept it.
ALTER TABLE months ADD COLUMN told TEXT NOT NULL DEFAULT '';
-- How the payroll knew this month before a later one told it more. Whoever takes that one back puts this back too.
ALTER TABLE months ADD COLUMN was TEXT NOT NULL DEFAULT '[]';

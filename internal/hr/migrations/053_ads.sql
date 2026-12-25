-- What a job ad needs to be found: pay as numbers, where the work is, and until when it runs.
ALTER TABLE jobs ADD COLUMN pay_from INTEGER NOT NULL DEFAULT 0; -- cents; pay keeps what is said beside the range
ALTER TABLE jobs ADD COLUMN pay_to INTEGER NOT NULL DEFAULT 0;
ALTER TABLE jobs ADD COLUMN pay_per TEXT NOT NULL DEFAULT '';    -- hour, month, year
ALTER TABLE jobs ADD COLUMN street TEXT NOT NULL DEFAULT '';     -- where the work is; empty: the company's address
ALTER TABLE jobs ADD COLUMN town TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN until TEXT NOT NULL DEFAULT '';      -- the last day to apply; empty: until someone is found

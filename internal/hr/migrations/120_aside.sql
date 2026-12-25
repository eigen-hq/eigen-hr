-- An account of nobody who is employed here: the IT's, the tax adviser's, a partner's. It gets no file,
-- nobody is asked about it, and colleagues do not see it among them.
ALTER TABLE people ADD COLUMN aside INTEGER NOT NULL DEFAULT 0;

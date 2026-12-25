-- What a draft of a contract was written from, as the fingerprint of the words the app had for it. Once they come out
-- differently, the draft no longer says what holds.
ALTER TABLE papers ADD COLUMN basis TEXT NOT NULL DEFAULT '';

-- Terms that go take the draft about them along, and a draft the card that asks whether to send it, also when it is
-- the history that takes them back.
DELETE FROM papers WHERE state = 'draft' AND kind IN ('contract', 'change') AND terms <> '' AND terms NOT IN (SELECT id FROM terms);
CREATE TRIGGER terms_drafts_d AFTER DELETE ON terms
  BEGIN DELETE FROM papers WHERE terms = OLD.id AND state = 'draft'; END;
CREATE TRIGGER papers_cards_d AFTER DELETE ON papers
  BEGIN UPDATE proposal SET state = 'gone', decided_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now') WHERE ref = 'paper/' || OLD.id AND state IN ('open', 'later', 'timed', 'failed'); END;

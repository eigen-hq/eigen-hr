-- What counts between people stays, also against an undo: the words someone
-- got or agreed to, and time that stands on an invoice. Only what the law
-- wants gone goes (kit_now.forget).
CREATE TRIGGER papers_sent_u BEFORE UPDATE OF words, title, file, person ON papers
  WHEN OLD.sent <> '' AND NEW.sent <> '' AND (NEW.words <> OLD.words OR NEW.title <> OLD.title OR NEW.file <> OLD.file OR NEW.person <> OLD.person)
  BEGIN SELECT RAISE(ABORT, 'this paper went out'); END;
CREATE TRIGGER papers_sent_d BEFORE DELETE ON papers
  WHEN OLD.sent <> '' AND (SELECT forget FROM kit_now) = 0
  BEGIN SELECT RAISE(ABORT, 'this paper went out'); END;
CREATE TRIGGER bookings_billed_u BEFORE UPDATE OF minutes, project, person, day ON bookings
  WHEN OLD.invoice <> '' AND NEW.invoice <> '' AND (NEW.minutes <> OLD.minutes OR NEW.project <> OLD.project OR NEW.person <> OLD.person OR NEW.day <> OLD.day)
  BEGIN SELECT RAISE(ABORT, 'this time is on an invoice'); END;
CREATE TRIGGER bookings_billed_d BEFORE DELETE ON bookings
  WHEN OLD.invoice <> '' AND (SELECT forget FROM kit_now) = 0
  BEGIN SELECT RAISE(ABORT, 'this time is on an invoice'); END;

-- Whether what came from outside is really from who it says: empty, form
-- (sent in over the page once more) or mail (the mail server could not
-- confirm the sender).
ALTER TABLE applicants ADD COLUMN unsure TEXT NOT NULL DEFAULT '';
ALTER TABLE remarks ADD COLUMN unsure TEXT NOT NULL DEFAULT '';

-- How a paper reached the person and who said yes to which words: JSON, see
-- hr.Proof.
ALTER TABLE papers ADD COLUMN proof TEXT NOT NULL DEFAULT '';

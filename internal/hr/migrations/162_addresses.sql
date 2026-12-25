-- A yes is for what the card says. When the address on it changes, a card that names the new one takes its place, and
-- a yes to the old one points there; with no address to go to or none on it, it only goes. It hangs on the tables and
-- not on an operation, so that it holds for an undo and for what comes from the platform too.
CREATE VIEW moved_address AS SELECT '' AS ref, '' AS was, '' AS "to" WHERE 0;
CREATE TRIGGER moved_address_i INSTEAD OF INSERT ON moved_address
  BEGIN
    INSERT INTO proposal (op, input, kind, title, why, without, ref, for_sub, talk, rank, state, by_sub, at, first)
      SELECT op, input, kind, replace(title, NEW.was, NEW."to"),
        trim(why || ' ' || char(57344) || 'Die Adresse ist neu, bisher war es ' || NEW.was || '.' || char(57345) || 'The address is new, it was ' || NEW.was || ' before.' || char(57346)),
        without, ref, for_sub, talk, rank, 'renewed', by_sub, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), iif(first = 0, id, first)
      FROM proposal WHERE state IN ('open', 'later', 'timed', 'failed') AND NEW.was <> '' AND NEW."to" <> '' AND instr(title, NEW.was)
        AND iif(NEW.ref = '', op IN ('handOverMonth', 'tellPayroll', 'tellPayrollOfChild', 'askPayrollOffice', 'sendMailAgain'), ref = NEW.ref OR ref IN (SELECT 'paper/' || id FROM papers WHERE person = substr(NEW.ref, 8)));
    UPDATE proposal SET state = 'gone', decided_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
      WHERE state IN ('open', 'later', 'timed', 'failed') AND iif(NEW.was = '', op = 'handOverMonth' AND NEW.ref = '', instr(title, NEW.was))
        AND iif(NEW.ref = '', op IN ('handOverMonth', 'tellPayroll', 'tellPayrollOfChild', 'askPayrollOffice', 'sendMailAgain'), ref = NEW.ref OR ref IN (SELECT 'paper/' || id FROM papers WHERE person = substr(NEW.ref, 8)));
    UPDATE proposal SET state = 'open' WHERE state = 'renewed';
  END;
CREATE TRIGGER settings_address_u AFTER UPDATE ON settings
  WHEN NEW.key = 'company' AND coalesce(json_extract(OLD.value, '$.adviser'), '') <> coalesce(json_extract(NEW.value, '$.adviser'), '')
  BEGIN INSERT INTO moved_address VALUES ('', coalesce(json_extract(OLD.value, '$.adviser'), ''), coalesce(json_extract(NEW.value, '$.adviser'), '')); END;
CREATE TRIGGER applicants_address_u AFTER UPDATE OF mail ON applicants WHEN OLD.mail <> NEW.mail
  BEGIN INSERT INTO moved_address VALUES ('applicant/' || NEW.id, OLD.mail, NEW.mail); END;
-- Where mail to somebody goes: their address at work once they have an account, before that their own. The invitation to
-- the account went where its card said, so a new account only moves their papers.
CREATE TRIGGER people_address_u AFTER UPDATE OF sub, mail, own_mail ON people
  WHEN iif(OLD.sub = '' OR OLD.mail = '', iif(OLD.own_mail <> '', OLD.own_mail, OLD.mail), OLD.mail) <> iif(NEW.sub = '' OR NEW.mail = '', iif(NEW.own_mail <> '', NEW.own_mail, NEW.mail), NEW.mail)
  BEGIN INSERT INTO moved_address VALUES (iif(OLD.sub = NEW.sub, 'person/', 'papers/') || NEW.id, iif(OLD.sub = '' OR OLD.mail = '', iif(OLD.own_mail <> '', OLD.own_mail, OLD.mail), OLD.mail), iif(NEW.sub = '' OR NEW.mail = '', iif(NEW.own_mail <> '', NEW.own_mail, NEW.mail), NEW.mail)); END;

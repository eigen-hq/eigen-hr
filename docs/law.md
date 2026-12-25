# The law in here

What the app takes from German employment law, where it stands in the code, and what is about to
change. Checked in December 2026. This is not legal advice; a company with a works council or a
collective agreement has rules of its own on top, which the app does not know.

| What | The rule | In the code |
|---|---|---|
| Leave | Four weeks a year at least, by working days. The full claim after six months, a twelfth for each full month before that and in the year someone leaves in the first half (BUrlG 3 to 5) | `law/leave.go` |
| Leave lapses | At the end of the year, or on 31 March where it was carried over, and only for who was told in time, one by one (BUrlG 7, BAG 9 AZR 541/15). The app tells everyone in January and October. After a long sickness: 15 months | `law/leave.go`, `hr/round.go` |
| Sick on leave | Days with a doctor's word come back (BUrlG 9) | `law/sick.go` |
| Sick pay | Six weeks, not in the first four weeks of a job (EFZG 3). A doctor's word from the fourth calendar day (EFZG 5); a company may ask for it earlier | `law/sick.go` |
| Coming back | More than six weeks sick within twelve months: the company has to offer a talk (SGB IX 167). The app drafts the letter | `law/sick.go` |
| Working time | Eight hours a day, ten if it evens out over 24 weeks; a break of 30 minutes over six hours, 45 over nine; eleven hours of rest (ArbZG 3 to 5). Stricter under 18 (JArbSchG) | `law/time.go` |
| Writing it down | Companies have to record working time (BAG 1 ABR 22/21); in which form is theirs to choose | `hr/time.go` |
| Contracts | What has to be in one: NachwG 2. Open ended ones hold in text form. A fixed term holds only with both signatures by hand before the first day (TzBfG 14) | `hr/papers.go` |
| Minimum wage | 14.60 € an hour from 2027 (MiLoG 1), by the month for 52 weeks over twelve months. The app says ten weeks ahead who falls below it and raises them with one press. Not for apprentices, interns and people under 18, who have rules of their own (MiLoG 22): look at those yourself | `law/pay.go`, `hr/pay.go` |
| Notice | By how long the job has lasted (BGB 622), only on paper with a signature by hand (BGB 623). The app enters a last day, it never gives notice | `law/notice.go` |
| End of a job | Who leaves is told to register as looking for work, three months before or at once (SGB III 38) | `hr/round.go` |
| Trades with extra duties | Building, hospitality, haulage and logistics, cleaning, security, events, and from 30 December 2025 hairdressing and beauty (SchwarzArbG 2a): new people are registered before their first hour (SGB IV 28a (4)), the terms of work are on paper (NachwG 2 (1) sentence 6), everyone carries an ID and is told so in writing, and hours are noted within seven days (MiLoG 17), as for every minijob anywhere. One switch for all of it | `law/proofs.go`, `hr/trade.go` |
| Work with open food | The health office's instruction before the first day, at the first job no older than three months; it does not run out. The company repeats it every two years and keeps the proof at the place of work (IfSG 42, 43) | `law/proofs.go` |
| First aid | One person from two people on; over twenty 5 percent in shops and offices, 10 percent elsewhere. Again after two years (DGUV Vorschrift 1, 26) | `law/proofs.go` |
| Safety briefing | Before the first work and yearly (ArbSchG 12, DGUV Vorschrift 1, 4), under 18 every half year (JArbSchG 29). Held in person; who was there says that they understood it | `hr/briefings.go` |
| Permission to work | Everyone new hears the same question. A copy stays while the job lasts; if the job ends before the permit does, the immigration office hears of it within four weeks (AufenthG 4a (5)). An extension applied for in time keeps the old permit alive (AufenthG 81 (4)) | `law/proofs.go`, `hr/proofs_today.go` |
| Under 18 | The doctor's paper before the first day and a second one within the first year (JArbSchG 32, 33) | `law/proofs.go` |
| Practices, homes, day nurseries | Proof of measles protection from who was born after 1970 (IfSG 20 (8), (9)) | `law/proofs.go` |
| Drivers | Who lets someone drive answers for their licence (StVG 21). A look at the original twice a year is custom, not law. Code 95 every five years (BKrFQG 5) | `law/proofs.go` |
| Telling people | The privacy notice (GDPR 13) and who takes complaints (AGG 12, 13), as texts to read and confirm | `hr/drafts.go` |
| Headcounts | More than 10: protection against dismissal, part time counts in part (KSchG 23). More than 15: fewer hours, in parental leave too (TzBfG 8, BEEG 15). 20 jobs: one for someone with a severe disability (SGB IX 154 to 163). More than 45: fewer hours for a while (TzBfG 9a). 50: a place for reports (HinSchG 12) and a safety officer (SGB VII 22 as of 29 May 2026). Said once, when a company comes near | `law/proofs.go` |
| Applicants | No grades, no ranking, no automatic no (EU AI Act annex III, GDPR article 22). Duties for such systems apply from 2 December 2027 | `ops/read.go` |

## How long it keeps what

| What | Until |
|---|---|
| An application after a no | Six months (AGG 15, ArbGG 61b); 24 months if the applicant agreed |
| Working time | The end of the second year after (ArbZG 16) |
| The file of someone who left | The end of the third year after (BGB 195, 199); what the payroll rests on six years (EStG 41) |
| Permission to work, measles, the doctor's paper of someone young | Four weeks after the last day, the last one at 18 (AufenthG 4a (5), JArbSchG 41) |
| A photo of a proof nobody said yes to | Two days |
| An uploaded list of staff | Until everyone is entered, at most until the next night |

When something goes, it goes from the history too. Mails with applications stay in the mailbox they
came to: that is the company's mailbox, and the app deletes nothing there.

## Plans that are not law yet

| Plan | What to change once it is |
|---|---|
| Electronic recording of working time (draft of June 2026) | Nothing: the app does it already |
| A doctor's word from the first day | The default of `doctorOn` in the settings |
| Fixed terms in text form, up to four years (draft of 18 November 2026) | `hr/papers.go` asks for paper; `hr/today.go` says why |
| First aid again after three years instead of two: the new DGUV Vorschrift 1, from about April 2027, one accident insurer after the other | `firstaid` in `law/proofs.go`, once yours has it |

## Numbers that change every year

The minimum wage is a line in `internal/law/pay.go`; the next one is known in the summer before.
Public holidays are worked out by state, Easter included.

## For DATEV

The file for LODAS follows its published format. The one for Lohn und Gehalt rests on the usual import
description (personnel number, day, key, wage type, hours, days): a payroll office has to confirm it
once before the first real month.

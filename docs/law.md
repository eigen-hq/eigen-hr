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
| Shift plans | A plan gives nobody more than ten hours a day, 48 a week or six days in a row, less than eleven hours of rest, or a Sunday beyond the 37 that leave fifteen free (ArbZG 3 to 5, 11). Under 18: eight hours, forty a week on five days, twelve hours of rest, six to twenty o'clock, no Sundays and holidays (JArbSchG 8, 13 to 18). What the law forbids is refused by hand too; long weeks and days in a row are asked about once. Whether your trade may work on Sundays at all (ArbZG 9, 10) the app does not know | `law/plan.go`, `shiftplan/shiftplan.go` |
| Telling people in time | Who works on call need not come when told less than four days ahead (TzBfG 12). The app takes that as the day for every plan | `law/plan.go`, `shiftplan/due.go` |
| Few hours | A mini job is never planned beyond the hours agreed (SGB IV 8), a student not beyond twenty a week (SGB V 6) | `shiftplan/shiftplan.go` |
| Hours of a plan | A plan spreads the hours of the contract over its shifts. It makes them neither more nor fewer, and a shift missed for sickness, leave or a holiday counts as worked (EFZG 2, 4) | `shiftplan/due.go` |
| Writing it down | Companies have to record working time (BAG 1 ABR 22/21); in which form is theirs to choose | `hr/time.go` |
| Contracts | What has to be in one: NachwG 2. Open ended ones hold in text form. A fixed term holds only with both signatures by hand before the first day (TzBfG 14) | `hr/papers.go` |
| Minimum wage | 14.60 € an hour from 2027 (MiLoG 1), by the month for 52 weeks over twelve months. The app says ten weeks ahead who falls below it and raises them with one press. Not for apprentices, interns and people under 18, who have rules of their own (MiLoG 22): look at those yourself | `law/pay.go`, `hr/pay.go` |
| Notice | By how long the job has lasted (BGB 622), only on paper with a signature by hand (BGB 623). The app enters a last day, it never gives notice | `law/notice.go` |
| End of a job | Who leaves is told to register as looking for work, three months before or at once (SGB III 38) | `hr/round.go` |
| Applicants | No grades, no ranking, no automatic no (EU AI Act annex III, GDPR article 22). Duties for such systems apply from 2 December 2027 | `ops/read.go` |

## How long it keeps what

| What | Until |
|---|---|
| An application after a no | Six months (AGG 15, ArbGG 61b); 24 months if the applicant agreed |
| Working time | The end of the second year after (ArbZG 16) |
| The file of someone who left | The end of the third year after (BGB 195, 199); what the payroll rests on six years (EStG 41) |
| An uploaded list of staff | Until everyone is entered, at most until the next night |

When something goes, it goes from the history too. Mails with applications stay in the mailbox they
came to: that is the company's mailbox, and the app deletes nothing there.

## Plans that are not law yet

| Plan | What to change once it is |
|---|---|
| Electronic recording of working time (draft of June 2026) | Nothing: the app does it already |
| A doctor's word from the first day | The default of `doctorOn` in the settings |
| Fixed terms in text form, up to four years (draft of 18 November 2026) | `hr/papers.go` asks for paper; `hr/today.go` says why |

## Numbers that change every year

The minimum wage is a line in `internal/law/pay.go`; the next one is known in the summer before.
Public holidays are worked out by state, Easter included.

## For DATEV

The file for LODAS follows its published format. The one for Lohn und Gehalt rests on the usual import
description (personnel number, day, key, wage type, hours, days): a payroll office has to confirm it
once before the first real month.

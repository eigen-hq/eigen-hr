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
| A child | At home six weeks before the birth and eight after it, twelve for twins, a child that came early or has a disability; days lost before an early birth are added (MuSchG 3). Until then eight and a half hours a day at most, not between 20 and 6, not on Sundays (MuSchG 4 to 6). The company tells the state's authority at once and offers a talk (MuSchG 10, 27). Leave goes on growing (MuSchG 24). The payroll office works out the top-up and claims it back (MuSchG 20, AAG 1) | `law/family.go`, `hr/family.go` |
| A loss | Two weeks at home from the 13th week, six from the 17th, eight from the 20th, unless she would rather work (MuSchG 3 (5)); from the 24th a birth. The app takes back what it prepared and keeps only the day until which she is protected | `law/family.go`, `hr/family.go` |
| No notice | In a pregnancy, until four months after the birth and after a loss from the 13th week on (MuSchG 17), around parental leave (BEEG 18) and care leave (PflegeZG 5). `endJob` by the company stops there, unless the authority allowed it | `hr/family.go` |
| Parental leave | Up to three years for each parent, 24 months of them until the eighth birthday, in three sections; asked seven weeks ahead, thirteen after the third birthday. Nobody has to agree. Asked too late, it holds from the day the notice reaches to (BEEG 15, 16) | `law/family.go` |
| Other hours | For good with more than 15 people (TzBfG 8), for a time with more than 45 (TzBfG 9a): asked three months ahead, answered a month before, silence is a yes. During parental leave 15 to 32 hours, asked seven weeks ahead (BEEG 15). Everyone else gets an answer with a reason within a month (TzBfG 7 (3)). Apprentices and interns do not count as heads | `law/family.go`, `hr/wishes.go` |
| A sick child | At home without a yes (SGB V 45, BGB 275). The insurer pays for so many days a year, twice as many for who is alone with a child. The company pays first for as many days as the rules say and the contract repeats (BGB 616), an apprentice's for six weeks (BBiG 19) | `law/family.go`, `hr/family.go` |
| Care | Ten working days at once for a close relative (PflegeZG 2). Up to six months with more than 15 people, everyone counted, ten working days ahead (PflegeZG 3); in smaller companies, and with some hours of work, it needs a yes. Only days at short notice are paid (BGB 616), a planned leave is not. Family care time over two years (FPfZG) is a wish here | `hr/family.go` |
| Applicants | No grades, no ranking, no automatic no (EU AI Act annex III, GDPR article 22). Duties for such systems apply from 2 December 2027 | `ops/read.go` |

## How long it keeps what

| What | Until |
|---|---|
| An application after a no | Six months (AGG 15, ArbGG 61b); 24 months if the applicant agreed |
| Working time | The end of the second year after (ArbZG 16) |
| The file of someone who left | The end of the third year after (BGB 195, 199); what the payroll rests on six years (EStG 41) |
| A wish that was answered | Three years after the end of the year it was for, like claims from work (BGB 195) |
| A child someone told of | Its eighth birthday, when parental leave is over for good (BEEG 15 (2)). After a loss: only that it ended, until nobody may give notice for it any more, 30 days at least |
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
Public holidays are worked out by state, Easter included. The days with a sick child the insurer pays
for are `ChildSickDays` in `internal/law/family.go`: 15 and 35 in 2026, 10 and 25 from 2027 on.

## For DATEV

The file for LODAS follows its published format. The one for Lohn und Gehalt rests on the usual import
description (personnel number, day, key, wage type, hours, days): a payroll office has to confirm it
once before the first real month.

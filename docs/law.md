# The law in here

What the app takes from German employment law, where it stands in the code, and what is about to
change. Checked on 25 December 2026, the authorities
below on 26 December. This is not legal advice; a company with a works council or a
collective agreement has rules of its own on top, which the app does not know.

| What | The rule | In the code |
|---|---|---|
| Leave | Four weeks a year at least, by working days, more under 18 by age (BUrlG 3, JArbSchG 19). The full claim after six months, a twelfth for each full month before that and in the year someone leaves in the first half (BUrlG 4, 5). What the contract gives above the law goes by twelfths in both years, as the contract words say | `law/leave.go` |
| Severe disability | One working week more, by twelfths when it begins or ends in the year (SGB IX 208). Nobody is asked: who says so enters it, and only they and who looks after people see it | `law/leave.go`, `hr/severe.go` |
| Leave lapses | At the end of the year, or on 31 March where it was carried over, and only for who was told in time, one by one (BUrlG 7, BAG 9 AZR 541/15). The app writes within a week after the leave arises, so also soon after a first day, and again in autumn. Sick all along: 15 months after the year, with or without that word | `law/leave.go`, `hr/round.go` |
| Maternity protection, parental leave | What was left before it stays until the end of the year after the one in which it ended (MuSchG 24, BEEG 17 (2)) | `law/leave.go` |
| Leave in parental leave | A company may cut a twelfth for each full month, but only by telling the person (BEEG 17 (1)). The app does not cut by itself | nowhere yet |
| Closing days | Leave for everyone at once, less what a person is free to choose: courts leave about two fifths of the year's leave to them (BAG 1 ABR 79/79). Who has too little leave takes overtime off, or says yes to days without pay; without a yes the company pays (BGB 615) | `hr/closing.go` |
| Special leave | Paid for a time that does not matter much; the law names no days (BGB 616). The usual ones are in the settings | `hr/special.go` |
| Sick on leave | Days with a doctor's word come back (BUrlG 9) | `law/sick.go` |
| Agreed leave | Holds for both sides. The company cannot take a yes back or call somebody in from their leave, not even by an agreement made before (BUrlG 1, 13, BAG 9 AZR 405/99). It can only ask, and the app asks for it: `askForDaysBack` | `hr/wanted.go` |
| Work on a day of leave | Leave is being free from work and paid (BUrlG 1), so a day somebody worked on is not taken as leave. It comes back at once when the company entered it or planned them in, otherwise whoever decides on their leave is asked | `hr/worked.go` |
| Sick pay | Six weeks, not in the first four weeks of a job (EFZG 3), and never beyond the last day of the job, unless the company gave notice because of the sickness (EFZG 8). The same illness again goes on with the six weeks it began, until half a year without it or a year since it first began has passed (EFZG 3 (1)). Whether it is the same only the person says, in the app never which; who leads them does not see it. Nobody has said so: the app says "at most until then" and leaves the rest to the payroll office. Nobody is sick and at work on one day: confirmed hours are not covered up, and hours worked on a day away are neither overtime nor missing. A doctor's word when it lasts more than three days, on the next working day (EFZG 5); a company may ask for it earlier | `law/sick.go` |
| A cure or rehab | Approved by a social insurer, or ordered by a doctor for who is privately insured, and in an institution: a right, with pay for up to six weeks as with a sickness (EFZG 9), and no leave is spent on it (BUrlG 10). Leave that lies in it comes back. The approval is shown and not kept, as it often says what it is for | `hr/cure.go` |
| Back before the doctor's note ends | The note says how long it will probably take (EFZG 5 (1)) and forbids nobody to work. Who works is insured (SGB VII 2 (1) no. 1), and nobody may ask them to: the app says so to both | `hr/back.go` |
| Coming back | More than six weeks sick within twelve months: the company has to offer a talk (SGB IX 167). The app drafts the letter | `law/sick.go` |
| Working time | Eight hours a day, ten if it evens out over 24 weeks; a break of 30 minutes over six hours, 45 over nine; eleven hours of rest; a day off within two weeks for a Sunday, within eight for a holiday, the day itself counted (ArbZG 3 to 5, 11). Under 18: eight hours, five days, 40 hours a week (JArbSchG 8, 15) | `law/time.go`, `hr/terms.go` |
| Shift plans | A plan gives nobody more than ten hours a day, 48 a week or six days in a row, less than eleven hours of rest, or a Sunday beyond the 37 that leave fifteen free (ArbZG 3 to 5, 11). Under 18: eight hours, forty a week on five days, twelve hours of rest, six to twenty o'clock, no Sundays and holidays (JArbSchG 8, 13 to 18). What the law forbids is refused by hand too, and for both sides of a swap; long weeks and days in a row are asked about once. Whether your trade may work on Sundays at all (ArbZG 9, 10) the app does not know | `law/plan.go`, `shiftplan/shiftplan.go` |
| Telling people in time | Who works on call need not come when told less than four days ahead (TzBfG 12). The app takes that as the day for every plan | `law/plan.go`, `shiftplan/due.go` |
| Few hours | A mini job is never planned beyond the hours agreed (SGB IV 8), a student not beyond twenty a week (SGB V 6) | `shiftplan/shiftplan.go` |
| Hours of a plan | A plan spreads the hours of the contract over its shifts. It makes them neither more nor fewer, and a shift missed for sickness, leave or a holiday counts as worked (EFZG 2, 4) | `shiftplan/due.go` |
| Working from home | No law gives a right to it. The company says where the work is done, as far as the contract leaves that open (GewO 106); the two of them agree on it. The app only shows who is where. It is work: hours, leave and pay stay as they are | `hr/home.go` |
| Writing it down | Companies have to record working time (BAG 1 ABR 22/21); in which form is theirs to choose | `hr/time.go` |
| Hours to hand over | For every Minijob, and in the trades with extra duties, customs may ask to see the begin, end and length of each day, in German and for up to two years back (MiLoG 17 (1) and (2)). The app gives them as a table, with the days that are still open marked as such | `hr/timesheet.go` |
| Clock and forgotten ends | Eleven hours of rest (ArbZG 5) leave a day at most thirteen long: after fourteen the app takes the end as forgotten, proposes the usual one and asks, from the next day on whoever leads them too. A break the law wants and nobody pressed is asked for, never taken off by itself. Nobody is proven by finger or face (GDPR article 9) | `hr/hours.go`, `hr/clock.go` |
| Hours account | In a mini job, hours above the agreed ones are made up for within twelve calendar months (MiLoG 2 (2)): the app says so a month before. Who was there and got no work owes no hours for it (BGB 615) | `hr/hours.go` |
| Contracts | What has to be in one: NachwG 2. Open ended ones hold in text form. A fixed term holds only when both sign by hand, or with a qualified electronic signature, before the first day (TzBfG 14 (4), BGB 126a); the app asks for paper, which everyone has. An internship is written down and signed (NachwG 2 (1a)); under 18 the parents sign too. Who offers a contract is bound to it until the other could answer (BGB 145, 147): a paper nobody has agreed to can be taken back here, and the app says that a talk belongs to it. A change says only what is new, with everyone at the latest on the day it begins (NachwG 3). Less pay, less leave and other hours hold only once both agree (BGB 311 (1)); on its own the company could only give notice and offer the new terms with it (KSchG 2). The app says so before new terms are entered. Whoever has been here for years without a written contract gets a whole one that writes down what holds today: since August 2022 the company owed it unasked, all of it within a month of the first day (NachwG 2 (1)), whoever came before gets it on asking, what matters most within seven days and the rest within a month (NachwG 5) | `hr/papers.go`, `moved` in `hr/terms.go` |
| Fixed terms | Without a reason: two years, three extensions, no job here before, and an extension changes nothing else (TzBfG 14 (2)). The app says so before the terms are entered, with the one change that mends it; a reason written down lifts it. The trial period fits the length: a quarter of it, six months at most (TzBfG 15 (3); courts name no share, so the quarter is our caution) | `law/notice.go`, `hr/advice.go` |
| Apprentices | A trial of one to four months, no notice in it, only a grave reason or the apprentice's own four weeks after it (BBiG 20, 22). The least pay rises every year (BBiG 17). Contract words of their own (BBiG 11). Nobody is told to register as looking for work (SGB III 38) | `law/notice.go`, `hr/trainee.go` |
| Minimum wage | 14.60 € an hour from 2027 (MiLoG 1). The app says ten weeks ahead who falls below it and raises them with one press. Before a hiring, a lead's wish for one and in an ad it goes by the wage of the first day of work. By the month it counts 261 working days a year: the ministry looks at the hours really worked, and 52 weeks are a little too few. Whether a steady salary needs that is open; the difference is ten euros at 40 hours. Not for apprentices, interns and people under 18, who have rules of their own (MiLoG 22). Minimum wages of single trades the app does not know | `law/pay.go`, `hr/pay.go` |
| Minijob | 603 € a month in 2026, 633 € from 2027 (SGB IV 8 (1a)). When a raise, the hours agreed or the hours of the year go over it, the app says so and offers fewer hours or no Minijob any more | `law/numbers.go`, `hr/advice.go` |
| Notice | By how long the job has lasted (BGB 622), only on paper with a signature by hand (BGB 623). The app enters a last day, it never gives notice | `law/notice.go` |
| End of a job | Who leaves is told to register as looking for work, three months before or at once (SGB III 38) | `hr/round.go` |
| A child | At home six weeks before the birth and eight after it, twelve for twins, a child that came early or has a disability; days lost before an early birth are added (MuSchG 3). Until then eight and a half hours a day at most, not between 20 and 6, on Sundays only where she takes the shift herself, and no more than the hours agreed on the average of the month (MuSchG 4 to 6). The shift plan keeps to that by itself, takes the shifts back that no longer fit and leaves the hours as if worked. Whoever may not know why reads the same as of anyone who entered times of their own (GDPR 9). The company tells the state's authority at once and offers a talk (MuSchG 10, 27). Leave goes on growing (MuSchG 24). The payroll office works out the top-up and claims it back (MuSchG 20, AAG 1). She should tell as soon as she knows (MuSchG 15), but nothing happens if she waits: `lookAtChild` works all dates out for her alone and keeps nothing | `law/family.go`, `hr/family.go` |
| A loss | Two weeks at home from the 13th week, six from the 17th, eight from the 20th, unless she would rather work (MuSchG 3 (5)); from the 24th a birth. The app takes back what it prepared and keeps only the day until which she is protected | `law/family.go`, `hr/family.go` |
| No notice | In a pregnancy, until four months after the birth and after a loss from the 13th week on (MuSchG 17), around parental leave (BEEG 18) and care leave (PflegeZG 5). `endJob` by the company stops there, unless the authority allowed it | `hr/family.go` |
| Parental leave | Up to three years for each parent, 24 months of them until the eighth birthday, in three sections; asked seven weeks ahead, thirteen after the third birthday. Nobody has to agree. Asked too late, it holds from the day the notice reaches to. When the child comes on another day than expected, a leave asked for from the birth or from the end of the protection moves along (BEEG 15, 16). It protects from a notice from the asking on, but eight weeks before it begins at the earliest, fourteen after the third birthday (BEEG 18 (1)): the app names the week in which both are safe, reminds then, and still takes it sooner | `law/family.go` |
| Parental allowance | Not the company but the state pays during parental leave: from two months on for each parent, up to the 14th month of the child's life, paid back for three months only (BEEG 4, 7). Both parents get it in full at the same time in one of the first twelve months only, for births from 1 April 2024, with exceptions for twins, a very early birth and a disability (BEEG 4 (6)). The app says so to who asks for themself, and works out no sum | `hr/familywords.go` |
| Other hours | For good with more than 15 people (TzBfG 8), for a time with more than 45 (TzBfG 9a): asked three months ahead, answered a month before, silence is a yes. During parental leave 15 to 32 hours, asked seven weeks ahead (BEEG 15). Everyone else gets an answer with a reason within a month (TzBfG 7 (3)). Apprentices and interns do not count as heads | `law/family.go`, `hr/wishes.go` |
| A sick child | At home without a yes (SGB V 45, BGB 275). The insurer pays for so many days a year, twice as many for who is alone with a child. The company pays first for as many days as the rules say and the contract repeats (BGB 616), an apprentice's for six weeks (BBiG 19). Leave it falls into is used up: only one's own illness gives days back (BUrlG 9, LAG Berlin-Brandenburg 11 Sa 1475/10), so days somebody is off anyway are not entered | `law/family.go`, `hr/family.go` |
| Care | Ten working days at once for a close relative (PflegeZG 2). Up to six months with more than 15 people, everyone counted, ten working days ahead (PflegeZG 3); in smaller companies, and with some hours of work, it needs a yes. Only days at short notice are paid (BGB 616), a planned leave is not. Family care time over two years (FPfZG) is a wish here | `hr/family.go` |
| What a raise costs | The sums are before tax. The company pays about half of the insurance on top (SGB V 249, SGB XI 58, SGB VI 168, SGB III 346), mostly about a fifth of the pay. How much exactly hangs on the insurer, the ceilings and the kind of job: the app says so and works nothing out | `sum` in `hr/raise.go` |
| Payslips | Everyone gets theirs in writing with every pay (GewO 108); a mailbox of one's own that one can read and print from is enough, whoever cannot reach it gets paper (BAG 9 AZR 48/24). The app hands out what the payroll office made and works nothing out itself | `hr/payslips.go`, `law/payslips.go` |
| A pay round | Part time gets at least its share of a raise in euros (TzBfG 4). The new pay has to be with everyone in writing on the day it begins at the latest, and they are asked to say they have it (NachwG 3 and 2). Less pay needs both, so a round only goes up. Leaving someone out of a raise for all takes a reason, and with a works council the way a raise is spread is its business too (BetrVG 87): the app does not know either | `hr/raise.go` |
| Confirmations | What a letter says is what its purpose needs, not more (GDPR 5); who leaves gets the leave taken this year in writing (BUrlG 6), so the next company does not grant it twice. A reference is a draft for a person to finish: without the tasks and their word it goes nowhere, and what the app sends is only to read ahead, since it counts on paper, signed (GewO 109 (1); with their consent also in electronic form, (3)) | `hr/confirm.go`, `hr/papers.go` |
| One's own data | A copy of everything about oneself, in a common electronic format, within a month, without what is about others (GDPR 12, 15, 20; BetrVG 83 for the file) | `hr/archive.go` |
| Deleted on request | What nobody needs goes at once, from the talks, the cards and the history too (GDPR 17 (1)). What a law asks for or a claim may need stays, and the answer says which law and until when (GDPR 17 (3) b and e, 12 (4)); it is there within a month (GDPR 12 (3)). A warning goes once somebody has left, unless a claim hangs on it (LAG Baden-Württemberg 28 July 2023, 9 Sa 73/21; LAG Niedersachsen 4 April 2025, 14 SLa 724/24, comes to the same from BGB 242 and 1004). While the job goes on it goes when it no longer matters (BAG 2 AZR 782/11): a person decides, the app has no fixed time for it | `hr/lots.go`, `hr/forget_person.go` |
| Who looked into a file | Someone may ask on which days and what for their data was looked at, by name only where nothing else helps (CJEU C-579/21). So the day and what was opened are written down for a year, the person reads them without the name, who looks after people with it | `hr/looks.go` |
| The calendar on the phone | An address that needs no sign-in tells only what its purpose needs (GDPR 5, 25, 32): when someone works, and that they are off, in the same word for every reason. Days of sickness, for a child, a birth or care are not in it, for a lead neither | `hr/feed.go`, the address in the kit |
| Job ads | Meant for everyone (AGG 7, 11). The pay or its range before the first talk, and no question about what someone earned before (EU 2023/970, article 5; Germany has not made it a law of its own yet) | `hr/ads.go`, `hr/jobs.go` |
| Trades with extra duties | Building, hospitality, haulage and logistics, cleaning, security, events, and from 30 December 2025 hairdressing and beauty (SchwarzArbG 2a): new people are registered before their first hour (SGB IV 28a (4)), the terms of work are on paper (NachwG 2 (1) sentence 6), everyone carries an ID and is told so in writing, and hours are noted within seven days (MiLoG 17), as for every minijob anywhere. One switch for all of it | `law/proofs.go`, `hr/trade.go` |
| Work with open food | The health office's instruction before the first day, at the first job no older than three months; it does not run out. The company repeats it every two years and keeps the proof at the place of work (IfSG 42, 43) | `law/proofs.go` |
| First aid | One person from two people on; over twenty 5 percent in shops and offices, 10 percent elsewhere. Again after two years (DGUV Vorschrift 1, 26) | `law/proofs.go` |
| A first aid | Every one is written down, small ones too: when, where, what happened, what was hurt, who helped and who saw it. Health data, kept from others (DGUV Vorschrift 1, 24 (6)). Who cannot work beyond the day sees an accident doctor (24 (4)) | `hr/accident.go`, `hr/accidentwords.go` |
| Reporting an accident | Killed, or unable to work for more than three days: to the accident insurer within three days after the company knew (SGB VII 193 (1), (4)). Calendar days, the day of the accident not counted, weekends counted. Whether a last day on a weekend moves on the commentaries do not agree on, so the app names the earlier one. A way to work counts too (SGB VII 8 (2)). A deadly or mass accident is told at once by phone: the app says so and does no more. What the report says: UVAV 3 and 4, electronic at the latest from 2028 (UVAV 7). A person enters it on the insurer's page, the app sends nothing | `law/accident.go`, `hr/accidentwords.go` |
| An accident of somebody from outside | A driver, a customer: the first aid is written down all the same (DGUV Vorschrift 1, 24 (6)), under their own name and company. The accident insurer hears it from whoever employs the person (SGB VII 193 (1)), of a customer or visitor as a rule from nobody. What the company may have to answer for, its liability insurance has to know within a week (VVG 104 (1)). Whoever wrote it down and who looks after people read it | `hr/accident.go`, `outsideWords` in `hr/accidentwords.go` |
| Reading that report | Whoever got hurt has a right to what it says, and is told of it (SGB VII 193 (4), UVAV 6 (1)): by mail once it went out | `hr/accidentwords.go`, `ops/accident.go` |
| After an accident | A company checks whether what it does for safety works, and changes it (ArbSchG 3 (1)): one question to the lead, and the answer becomes a point of the safety briefing | `hr/accident.go` |
| Education leave | Paid days for a course the state recognizes, by the law of the state somebody works in: how many, after which time in the job, how long ahead, how many people have to work there, what an apprentice has, until when an answer is due and whether silence is a yes. All fourteen laws and Saxony's from 1 January 2027 were read at the source on 25 December 2026, but for three where the app says "ask", counts nothing and never takes silence for a yes: Lower Saxony (a new law is before the parliament, Drs. 19/9709), Saxony-Anhalt (being written anew in 2026, state unknown) and Saarland (read in the sheet of the Arbeitskammer only). Bavaria has none, so the way does not show there. The company may say no when work cannot do without, when agreed leave of others comes first, or when it has given its share this year | `law/education.go`, `hr/course.go` |
| The yearly talk | No marks, no comparison, no sick days, and no model says anything about a person: judging people at work is a high risk use (EU AI Act annex III no. 4) and nobody is judged by a machine alone (GDPR 22). The app lays out facts both know, worked out by rules. A model only sorts what the two said into points, each has to rest on words that were said, and it counts when both said yes. What they talk about is read by the two of them; who looks after people sees when it was and what the company is asked for (GDPR 5) | `hr/talk.go`, `ops/growth.go` |
| Safety briefing | Before the first work and yearly (ArbSchG 12, DGUV Vorschrift 1, 4), under 18 every half year (JArbSchG 29). Held in person; who was there says that they understood it. When a day is named for something new, who starts later still hears it before the first work | `hr/briefings.go` |
| Permission to work | Everyone new hears the same question. A copy stays while the job lasts; if the job ends before the permit does, the immigration office hears of it within four weeks (AufenthG 4a (5)). An extension applied for in time keeps the old permit alive (AufenthG 81 (4)) | `law/proofs.go`, `hr/proofs_today.go` |
| Under 18 | The doctor's paper before the first day and a second one within the first year (JArbSchG 32, 33). The parents sign the contract too (BGB 107, 108, BBiG 11 (2)): said before the hiring and with it | `law/proofs.go`, `hr/arrive.go` |
| Practices, homes, day nurseries | Proof of measles protection from who was born after 1970 (IfSG 20 (8), (9)) | `law/proofs.go` |
| Drivers | Who lets someone drive answers for their licence (StVG 21). A look at the original twice a year is custom, not law. Code 95 every five years (BKrFQG 5) | `law/proofs.go` |
| Telling people | The privacy notice (GDPR 13) and who takes complaints (AGG 12, 13), as texts to read and confirm | `hr/drafts.go` |
| Headcounts | More than 10: protection against dismissal, part time counts in part (KSchG 23). More than 15: fewer hours, in parental leave too (TzBfG 8, BEEG 15). 20 jobs: one for someone with a severe disability (SGB IX 154 to 163). More than 45: fewer hours for a while (TzBfG 9a). 50: a place for reports (HinSchG 12) and a safety officer (SGB VII 22 as of 29 May 2026). Said once, when a company comes near | `law/proofs.go` |
| Applicants | No grades, no ranking, no automatic no (EU AI Act annex III, GDPR article 22). Duties for such systems apply from 2 December 2027 | `ops/read.go` |
| Trial days before a job | Getting to know each other without a duty to work is no employment and costs no pay; whoever is told what to do and when works and is paid, whatever was agreed (BGB 611a, 612, 138; LAG Rheinland-Pfalz 2 Sa 87/07). Whoever does work of even small value is insured against accidents (SGB VII 2 (2); BSG B 2 U 1/18 R). Who only looks around is so only where the insurer's rules cover visitors (SGB VII 3; BSG B 2 U 13/20 R). The app says it in three sentences where the lead chooses a trial day | `trialWord` in `hr/meet.go` |
| Public holidays | By state. 15 August in Bavaria holds in most towns, not in all: a yes or no in the settings, shown there only. 8 August in Augsburg follows from the town of the company | `civil/holidays.go` |

## How long it keeps what

| What | Until |
|---|---|
| An application after a no | Eight months, see below, and the same for somebody a lead wanted hired; 24 months if the applicant agreed. One nobody answered counts from the day the job closed, or after a year without a word. The dates of interviews go with it, and the link an applicant has ends with the decision |
| Working time | The end of the second year after (ArbZG 16). What it left on the hours account stays as a number |
| The days someone was ill or at a cure, or their child was ill | The end of the third year after: the law names no time, claims over them are over by then (BGB 195, 199), and health data stays no longer than it is needed (GDPR 5 and 9). What the payroll office was told about a month stays with them |
| The record of an accident at work, and what was reported about it | Five years after its day (DGUV Vorschrift 1, 24 (6)), also when someone left before that |
| The file of someone who left | The end of the third year after (BGB 195, 199) |
| What the pay rests on: terms, absences, months, extras, the details for the payroll | The end of the sixth year after (EStG 41, AO 147). Why someone was away goes with the file. The name goes with the last of it, or with the last payslip |
| A wish that was answered | Three years after the end of the year it was for, like claims from work (BGB 195) |
| What someone wrote down before a talk | A year, 15 months for a talk that has no day yet. Nobody else reads it unless they let the other one |
| What two people agreed on in a talk, a course with its recognition | The end of the third year after (BGB 195, 199) |
| A child someone told of | Its eighth birthday, when parental leave is over for good (BEEG 15 (2)). After a loss: only that it ended, until nobody may give notice for it any more, 30 days at least |
| PINs for the clock | Three days after someone's last day; which presses a clock has sent, three days |
| Single days at home | Until the day is over. Weekdays at home until someone changes them or leaves |
| The address of a calendar on the phone | Until a new one, until it is switched off, at most until the last day |
| Payslips | The end of the eighth year after (AO 147), whether their person is still here or has left |
| Confirmations that were asked for, questions to HR that were answered | A year; the letter itself stays with the file. A house rule stays until someone takes it back |
| Permission to work, measles, the doctor's paper of someone young | Four weeks after the last day, the last one at 18 (AufenthG 4a (5), JArbSchG 41) |
| A photo of a proof nobody said yes to | Two days |
| An uploaded list of staff | Until everyone is entered, at most until the next night |
| Who looked into a file | A year |
| Talks with the assistant, cards it made | Six months after the last word; a card a year after it was decided |
| What the history says about a change | Three years. After that it only says that somebody changed something |

The app holds no other booking receipts, which a company keeps for eight years too: they are at the payroll office.

When something goes, it goes from the history too. Mails with applications stay in the mailbox they
came to: that is the company's mailbox, and the app deletes nothing there.

**Why eight months.** Who was turned down has two months to complain (AGG 15) and then three to go to
court (ArbGG 61b), so six were enough. The Bundestag passed a reform in the week of 18 December 2026
that makes the two months four. Certain: the vote and the four months. Not certain: the Bundesrat has
not spoken, the day it comes into force is expected early in 2027, and we found no rule for a no that
was said before. So eight months hold for every no from now on.

## Whom a pregnancy is told to

The company tells its state's authority at once (MuSchG 27 (1)). `law/safety.go` knows the address of
every one, from the [list of the federal ministry for families](https://www.bmbfsfj.bund.de/bmbfsfj/themen/familie/familienleistungen/aufsichtsbehoerden-fuer-mutterschutz-und-kuendigungsschutz-informationen-der-laender-73648)
as it stood on 23 January 2026. Where a state has several and the town does not settle it, a person
picks one; the app does not guess. Four states have a form of their own online, which the app offers
first:

| State | The form | Who leads to it |
|---|---|---|
| Baden-Württemberg | [service-bw.de](https://www.service-bw.de/zufi/leistungen/1086) | The Regierungspräsidien, on their page about maternity protection |
| Bavaria | [bayernportal.de](https://www.bayernportal.de/dokumente/leistung/7622824562138) | gewerbeaufsicht.bayern.de |
| Hesse | [portal-civ-hel.ekom21.de](https://portal-civ-hel.ekom21.de/civ-hel.public/start.html?oe=00.00.HE.HMSI.III.MUS&mode=cc&cc_key=Mutterschutzanzeige) | The federal list of public services, L100001/9838695 |
| North Rhine-Westphalia | [arbeitsschutz.nrw.de](https://www.arbeitsschutz.nrw.de/antraege-formulare-hinweise/mitteilung-ueber-die-beschaeftigung-einer-schwangeren-oder-stillenden) | komnet.nrw.de, dialog 1007 |

We know of no such form in the other states. There it is the letter, with the address on it.

## Plans that are not law yet

As of 25 December 2026.

| Plan | Where it stands | What to change once it is law |
|---|---|---|
| Fixed terms in text form | A bill of the government, BT-Drs. 21/10013 of 21 December 2026: up to four years and six extensions without a reason, once also after an earlier job here, for terms that begin by the end of 2030 | `CheckFixed` in `law/notice.go`; `onPaper` in `hr/papers.go`; the words in `hr/advice.go` |
| A limit by the week, electronic recording of working time | The draft of June 2026 was withdrawn, there is none now | `law/time.go`. The recording is done already |
| A doctor's word from the first day | Talked about, no draft found | The default of `doctorOn` in the settings |
| Pay transparency | The time the EU gave ran out on 7 June 2026 (directive 2023/970). No public draft; announced for early 2027 | A pay range in every job. Our contracts forbid nobody to talk about their pay |
| No data protection officer for small companies | The cabinet wants it from 2028; until then the duty holds from 20 people on (BDSG 38) | Nothing here |
| Pensions | A draft of the ministry of 27 November 2026, being reworked. Contracts name no age | `Retires` in `law/numbers.go` |
| First aid again after three years instead of two | The new DGUV Vorschrift 1, from about April 2027, one accident insurer after the other | `firstaid` in `law/proofs.go`, once yours has it |

Passed, but not in force yet: part-time sick notes of 25, 50 or 75 percent (SGB V 44c), from 1 January
2028 and only when the company agrees. The app knows whole days so far.

## Numbers that change every year

They are lines in one table, `internal/law/numbers.go`: the minimum wage, what follows from it for
Minijobs, the upper end of the Midijob, the least pay of apprentices and the days for a sick child,
each with its source. The minimum wage is known in the summer before, the pay of apprentices in
autumn. Ages for a full pension are below it. Public holidays are worked out by state, Easter included.

## For DATEV

The file for LODAS follows its published format. The one for Lohn und Gehalt rests on the usual import
description (personnel number, day, key, wage type, hours, days): a payroll office has to confirm it
once before the first real month.

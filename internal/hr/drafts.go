package hr

import (
	"cmp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/law"
)

// tradeText is what a line of work is called.
var tradeText = map[string]Text{
	"food": {"Bäckerei, Metzgerei, Lebensmittel", "Bakery, butcher, food"}, "hospitality": {"Café, Restaurant, Hotel", "Café, restaurant, hotel"}, "shop": {"Laden", "Shop"},
	"craft": {"Werkstatt und Handwerk", "Workshop and crafts"}, "building": {"Bau", "Construction"}, "care": {"Pflege, Praxis, Kita", "Care, practice, nursery"},
	"logistics": {"Transport, Lager, Lieferdienst", "Transport, warehouse, delivery"}, "cleaning": {"Gebäudereinigung", "Cleaning"}, "beauty": {"Friseur und Kosmetik", "Hair and beauty"},
	"security": {"Sicherheitsdienst", "Security"}, "events": {"Messebau, Schausteller", "Trade fairs, fairgrounds"}, "office": {"Büro", "Office"}, "other": {"Etwas anderes", "Something else"},
}

// proofText is what a kind of proof is called, why the company needs it, and
// what the person is asked for.
var proofText = map[string]struct{ Name, Why, Ask Text }{
	"hygiene": {Text{"Bescheinigung vom Gesundheitsamt", "Certificate from the health office"},
		Text{"Wer mit offenen Lebensmitteln arbeitet, braucht sie vor dem ersten Tag. Die Kontrolle fragt danach.", "Whoever works with open food needs it before the first day. The inspector asks for it."},
		Text{"Das ist das Blatt von der Hygiene-Belehrung. Ein Foto reicht. Findest du es nicht, frag beim Gesundheitsamt nach einer Zweitschrift. Hattest du noch nie eine Belehrung, mach sie dort, bevor du das erste Mal mit Lebensmitteln arbeitest. Oft geht das online. An dem Tag darf das Blatt höchstens drei Monate alt sein.", "It is the sheet from the hygiene instruction. A photo is enough. If you cannot find it, ask the health office for a copy. If you never had the instruction, take it there before you work with food for the first time, often online. The sheet may be three months old at most on that day."}},
	"measles": {Text{"Masernschutz", "Measles protection"},
		Text{"In Praxen, Kitas und Heimen braucht ihn vor dem ersten Tag, wer nach 1970 geboren ist.", "In practices, nurseries and homes whoever was born after 1970 needs it before the first day."},
		Text{"Ein Foto aus dem Impfpass oder ein Zettel vom Arzt reicht. Das sieht nur, wer sich um Personal kümmert.", "A photo of the vaccination record or a doctor's note is enough. Only who looks after people sees it."}},
	"firstaid": {Text{"Erste Hilfe", "First aid"},
		Text{"Schon ab zwei Leuten muss jemand Erste Hilfe können. Den Kurs zahlt die Berufsgenossenschaft, nach zwei Jahren wird er aufgefrischt.", "From two people on someone has to know first aid. The accident insurer pays the course, and it is refreshed after two years."},
		Text{"Dein Kurs muss aufgefrischt werden, das dauert einen Tag und zählt als Arbeitszeit. Mach danach ein Foto von der neuen Bescheinigung.", "Your course has to be refreshed. It takes a day and counts as working time. Take a photo of the new certificate afterwards."}},
	"licence": {Text{"Führerschein", "Driving licence"},
		Text{"Fährt jemand mit eurem Auto ohne gültigen Führerschein, haftet auch die Firma. Zweimal im Jahr kurz ansehen genügt.", "If someone drives your car without a valid licence, the company is liable too. A short look twice a year is enough."},
		Text{"Zeig ihn kurz deiner Leitung.", "Show it to who leads you."}},
	"forklift": {Text{"Staplerschein", "Forklift licence"},
		Text{"Den Stapler darf nur fahren, wer ausgebildet ist.", "Only who is trained may drive the forklift."},
		Text{"Ein Foto reicht.", "A photo is enough."}},
	"driver": {Text{"Schlüsselzahl 95 für Berufskraftfahrer", "Code 95 for professional drivers"},
		Text{"Alle fünf Jahre sind 35 Stunden Weiterbildung nötig. Ohne sie darf niemand gewerblich Lkw oder Bus fahren.", "35 hours of training are needed every five years. Without them nobody may drive a lorry or bus for a living."},
		Text{"Fünf Kurstage passen nicht in die letzte Woche. Fang bald an und mach ein Foto vom neuen Nachweis.", "Five days of courses do not fit into the last week. Start soon and take a photo of the new proof."}},
	"right": {Text{"Erlaubnis zu arbeiten", "Permission to work"},
		Text{"Wer keinen Pass aus der EU hat, braucht oft eine Erlaubnis, und die Firma muss sie gesehen haben. Alle Neuen hören dieselbe Frage.", "Without an EU passport many need a permit, and the company has to have seen it. Everyone who is new hears the same question."},
		Text{"Stell den Antrag auf Verlängerung, bevor sie endet. Dann gilt die alte weiter, bis entschieden ist, und du kannst ganz normal arbeiten. Mach ein Foto von der neuen Erlaubnis oder von der Bescheinigung über den Antrag.", "Apply for the extension before it ends. Then the old one goes on until it is decided, and you can keep working as usual. Take a photo of the new permit or of the paper about your application."}},
	"youth": {Text{"Untersuchung für junge Leute", "Check-up for young people"},
		Text{"Wer unter 18 anfängt, war vorher bei der Ärztin oder beim Arzt und nach einem Jahr noch einmal.", "Whoever starts under 18 has seen a doctor before, and again after a year."},
		Text{"Mach bei deiner Ärztin oder deinem Arzt einen Termin für die Untersuchung nach dem Jugendarbeitsschutzgesetz. Sie kostet nichts, und du hast dafür frei. Ein Foto vom Zettel für die Firma reicht.", "Make an appointment with your doctor for the check-up for young workers. It costs nothing and you get time off for it. A photo of the sheet for the company is enough."}},
	"training": {Text{"Fortbildung", "Training"}, Text{"Zertifikate, die ihr für eure Arbeit braucht.", "Certificates you need for your work."}, Text{"Mach ein Foto vom neuen Nachweis.", "Take a photo of the new proof."}},
	"own":      {Text{"Nachweis", "Proof"}, Text{"Was ihr sonst noch vorzeigen müsst.", "Whatever else you have to show."}, Text{"Mach ein Foto vom neuen Nachweis.", "Take a photo of the new proof."}},
}

// ProofName is what a kind of proof is called.
func ProofName(kind string) Text { return proofText[kind].Name }

// mayText is what a proof lets someone do: all a lead gets to know of it.
var mayText = map[string]Text{
	"licence": {"Darf Auto fahren", "May drive"}, "forklift": {"Darf Stapler fahren", "May drive the forklift"}, "driver": {"Darf Lkw fahren", "May drive lorries"}, "firstaid": {"Kann Erste Hilfe", "Knows first aid"},
}

// draftText is what a text the app drafts is called and good for.
var draftText = map[string]struct {
	Name, Why Text
	Held      bool
	Every     int
}{
	"safety":  {Text{"Sicher arbeiten", "Working safely"}, Text{"Einmal im Jahr zeigt die Leitung allen, worauf es ankommt, und Neuen vor der ersten Arbeit. Ich lege die Stichpunkte für eure Arbeit bereit.", "Once a year the lead shows everyone what matters, and whoever is new before the first work. I have the points for your work ready."}, true, 12},
	"hygiene": {Text{"Sauber arbeiten mit Lebensmitteln", "Clean work with food"}, Text{"Alle zwei Jahre lesen und bestätigen, wann man nicht an Lebensmittel darf.", "Read and confirm every two years when one may not handle food."}, false, 24},
	"privacy": {Text{"Was wir über dich speichern", "What we keep about you"}, Text{"Jeder hat das Recht zu wissen, was die Firma über ihn weiß. Der Text ist mit euren Angaben ausgefüllt.", "Everyone has the right to know what the company knows about them. The text is filled in with your details."}, false, 0},
	"equal":   {Text{"Wenn dich jemand schlecht behandelt", "If someone treats you badly"}, Text{"Jede Firma muss sagen, an wen man sich wenden kann.", "Every company has to say who to turn to."}, false, 0},
	"idcard":  {Text{"Ausweis bei der Arbeit", "Your ID at work"}, Text{"In eurer Branche kontrolliert der Zoll. Alle müssen ihren Ausweis dabeihaben und das unterschrieben haben. Bei Neuen steht es im Vertrag, für die anderen druckst du es einmal aus.", "Customs checks your trade. Everyone has to carry an ID and have signed that they know. For new people it is in the contract, for the others print it once."}, false, 0},
	"report":  {Text{"Wenn dir etwas Unrechtes auffällt", "If you notice something wrong"}, Text{"Ab fünfzig Leuten braucht ihr jemanden, bei dem man Verstöße vertraulich melden kann.", "From fifty people on you need someone to whom wrongdoing can be reported in confidence."}, false, 0},
	"house":   {Text{"Hausregeln", "House rules"}, Text{"Handy, Rauchen, Pausen, Schlüssel: einmal gesagt, und niemand muss raten.", "Phones, smoking, breaks, keys: said once, and nobody has to guess."}, false, 0},
}

// briefWhy is the reason under a briefing in the overview.
func briefWhy(b Briefing) Text { return draftText[b.Key].Why }

// Draft is a text the app has ready, filled in with what the rules know.
type Draft struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Words string `json:"words"`
	Held  bool   `json:"held"`
	Every int    `json:"every,omitempty"`
	Why   Text   `json:"why"`
}

// Draft fills in one of the texts, in the language the company writes in.
// contact is who takes complaints and questions: left out, who asks.
func (d *Do) Draft(key, contact string) (Draft, error) {
	lead, err := d.IsLead()
	if err != nil {
		return Draft{}, err
	}
	if !d.By.HR && !lead {
		return Draft{}, errNotYours
	}
	x, ok := draftText[key]
	if !ok {
		return Draft{}, notFound("Diesen Entwurf", "This draft")
	}
	s, err := d.Settings()
	if err != nil {
		return Draft{}, err
	}
	w, err := d.watch()
	if err != nil {
		return Draft{}, err
	}
	if contact == "" {
		if contact = d.By.ID; !d.By.HR && len(s.HR) > 0 {
			contact = s.HR[0]
		}
	}
	who := Person{}
	if contact != "" {
		if who, err = d.person(contact); err != nil {
			return Draft{}, err
		}
	}
	return Draft{Key: key, Title: x.Name.In(s.Lang), Words: strings.TrimSpace(draftWords(key, s, w, who).In(s.Lang)), Held: x.Held, Every: x.Every, Why: x.Why}, nil
}

func draftWords(key string, s Settings, w Watch, who Person) Text {
	gap := "________________"
	company := cmp.Or(s.Company, gap)
	at := strings.Trim(company+", "+s.Street+", "+s.Town, ", ")
	name := cmp.Or(who.Name, gap)
	if who.Mail != "" {
		name += " (" + who.Mail + ")"
	}
	fill := strings.NewReplacer("{company}", company, "{at}", at, "{name}", name, "{first}", cmp.Or(first(who.Name), gap)).Replace
	var t Text
	switch key {
	case "safety":
		t = safety(w.Trades)
	default:
		t = drafts[key]
	}
	return Text{fill(t.DE), fill(t.EN)}
}

var drafts = map[string]Text{
	// Sections 42 and 43 IfSG; the signs are those of the health offices' sheet.
	"hygiene": {`Du arbeitest mit Lebensmitteln, die andere essen. Bist du krank, können sie es auch werden.

## Arbeite nicht mit Lebensmitteln, wenn du

- **Durchfall** hast, auch ohne Fieber, oder dich **übergeben** musst
- **hohes Fieber** hast, mit starken Kopf-, Bauch- oder Gelenkschmerzen
- eine **gelbe Haut** oder gelbe Augen bekommst
- **Wunden** oder offene Stellen an der Haut hast, die rot sind, nässen oder eitern

Das Gesetz verbietet die Arbeit auch, solange jemand Salmonellen, Shigellen, bestimmte Coli-Bakterien (EHEC) oder Cholera-Erreger ausscheidet, selbst wenn es ihm gut geht, und bei Typhus, Paratyphus sowie Hepatitis A und E.

## Sag sofort Bescheid

Merkst du so etwas, vor der Arbeit oder mittendrin, sag es gleich deiner Leitung. Das ist Pflicht. Es genügt: „Ich darf gerade nicht mit Lebensmitteln arbeiten.“ Geh zur Ärztin oder zum Arzt und sag dort, wo du arbeitest.

## Jeden Tag

- Hände waschen: vor der Arbeit, nach der Toilette, nach rohem Fleisch, Ei und Müll
- Kleine Wunden mit einem wasserdichten Pflaster abdecken
- Saubere Arbeitskleidung, Haare zusammen, kein Schmuck an den Händen
- Nicht über Lebensmitteln husten oder niesen`,
		`You work with food that others eat. If you are ill, they can become ill too.

## Do not work with food if you

- have **diarrhoea**, even without a fever, or have to **vomit**
- have a **high fever** with strong headache, stomach ache or aching joints
- get **yellow skin** or yellow eyes
- have **wounds** or open skin that is red, weeping or festering

The law also forbids the work while someone sheds salmonella, shigella, certain coli bacteria (EHEC) or cholera, even if they feel well, and with typhoid, paratyphoid and hepatitis A and E.

## Say so at once

If you notice anything like this, before or during work, tell who leads you right away. It is a duty. It is enough to say: “I may not work with food right now.” See a doctor and tell them where you work.

## Every day

- Wash your hands: before work, after the toilet, after raw meat, egg and rubbish
- Cover small wounds with a waterproof plaster
- Clean work clothes, hair tied back, no jewellery on the hands
- Do not cough or sneeze over food`},
	// Article 13 GDPR: who, what for, on what ground, to whom, how long, which
	// rights, whether one has to, and whether a machine decides. The times are
	// those of forget.go.
	"privacy": {`Verantwortlich ist {at}. Fragen beantwortet {name}.

## Was wir speichern und wofür

- **Name, Anschrift, Geburtstag, Telefon:** für deinen Vertrag und damit wir dich erreichen.
- **Bank, Steuer, Sozialversicherung, Krankenkasse:** damit dein Gehalt stimmt und pünktlich kommt.
- **Arbeitszeit, Urlaub, Krankheitstage:** weil das Gesetz es verlangt und damit immer jemand da ist. Welche Krankheit du hast, speichern wir nicht.
- **Nachweise und Bestätigungen,** zum Beispiel für Hygiene, Sicherheit oder eine Arbeitserlaubnis: weil wir sie vorzeigen müssen.
- **Unfälle bei der Arbeit,** auch kleine: weil wir jede Erste Hilfe aufschreiben müssen. Was verletzt war, sehen nur du und wer sich um Personal kümmert, und deine Leitung, wenn sie es selbst aufgeschrieben hat.

Das dürfen wir, weil es für deinen Vertrag nötig ist, weil ein Gesetz es verlangt oder weil die Firma einen guten Grund hat, zum Beispiel einen Plan, der aufgeht (Artikel 6 Absatz 1 Buchstaben b, c und f DSGVO, bei Angaben zur Gesundheit Artikel 9 Absatz 2 Buchstabe b).

## Wer es sieht

- Wer sich bei uns um Personal kümmert, sieht deine Akte.
- Deine Leitung sieht, wann du arbeitest und wann du weg bist, nicht dein Gehalt.
- Alle anderen sehen nur, ob du da bist.
- Nach draußen geht, was nötig ist: an das Lohnbüro, die Krankenkasse, das Finanzamt, die Rentenversicherung, die Berufsgenossenschaft und die Bank. Wer unsere Computer betreibt, arbeitet nach unseren Anweisungen.

## Wie lange

Arbeitszeiten löschen wir nach dem Ende des zweiten Jahres danach. Was zu einem Unfall aufgeschrieben wurde, bleibt fünf Jahre. Deine Akte löschen wir drei Jahre nach dem Ende des Jahres, in dem du gehst. Was Steuer und Sozialversicherung brauchen, bleibt beim Lohnbüro, so lange das Gesetz es verlangt.

## Wer entscheidet

Klaren Urlaubswünschen sagt unser Programm nach festen Regeln sofort zu. Ein Nein kommt immer von einem Menschen. Texte und Fotos, die du hochlädst, kann ein KI-Modell lesen. Es entscheidet nichts über dich.

## Was du verlangen kannst

Du darfst jederzeit wissen, was wir über dich haben, und eine Kopie bekommen. Du kannst Falsches berichtigen und Unnötiges löschen lassen, die Nutzung einschränken, deine Daten mitnehmen und widersprechen, wo wir uns auf unseren guten Grund berufen. Und du kannst dich bei der Datenschutzbehörde deines Bundeslandes beschweren.

Einen Teil der Angaben musst du uns geben. Ohne sie können wir dich nicht anstellen und bezahlen.`,
		`Responsible is {at}. {name} answers questions.

## What we keep and what for

- **Name, address, date of birth, phone:** for your contract and so we can reach you.
- **Bank, tax, social security, health insurance:** so your pay is right and on time.
- **Working time, leave, sick days:** because the law asks for it and so someone is always there. We do not keep which illness you have.
- **Proofs and confirmations,** such as for hygiene, safety or a work permit: because we have to be able to show them.
- **Accidents at work,** small ones too: because we have to write down every first aid. Only you and who looks after people see what was hurt, and who leads you if they wrote it down themselves.

We may do so because your contract needs it, because a law asks for it, or because the company has a good reason, such as a plan that works (article 6 (1) b, c and f GDPR, for health article 9 (2) b).

## Who sees it

- Who looks after people here sees your file.
- Who leads you sees when you work and when you are away, not your pay.
- Everyone else only sees whether you are here.
- What has to goes out: to the payroll office, the health insurance, the tax office, the pension insurance, the accident insurer and the bank. Who runs our computers works on our instructions.

## How long

We delete working time after the end of the second year after. What was written down about an accident stays five years. We delete your file three years after the end of the year you leave in. What tax and social security need stays with the payroll office as long as the law asks.

## Who decides

Our program agrees to clear wishes for leave at once, by fixed rules. A no always comes from a person. An AI model may read texts and photos you upload. It decides nothing about you.

## What you can ask for

You may know at any time what we have about you and get a copy. You can have wrong things corrected and needless ones deleted, limit what we do with them, take your data with you, and object where we rely on our good reason. And you can complain to the data protection authority of your state.

Some details you have to give us. Without them we cannot employ and pay you.`},
	// Sections 12 (5), 13, 15 (4) and 16 AGG, section 61b (1) ArbGG.
	"equal": {`Niemand darf bei uns schlechter behandelt werden, weil er oder sie eine bestimmte Herkunft, Hautfarbe, Religion oder Überzeugung hat, wegen des Geschlechts, einer Behinderung, des Alters oder der sexuellen Identität. Das gilt für alle: Leitung, Kolleginnen und Kollegen, Kundschaft. Auch sexuelle Belästigung gehört dazu.

## An wen du dich wenden kannst

**{name}** nimmt Beschwerden entgegen. Schreib, ruf an oder komm vorbei. {first} prüft jede Beschwerde und sagt dir, was dabei herausgekommen ist. Geht es um {first} selbst, wende dich an die Geschäftsführung.

Dir darf daraus kein Nachteil entstehen, auch nicht, wenn du jemand anderem hilfst.

## Fristen, die du kennen solltest

- Willst du Geld als Ausgleich, musst du das innerhalb von **zwei Monaten** schriftlich verlangen.
- Eine Klage beim Arbeitsgericht muss innerhalb von **drei Monaten** danach dort sein.

Das ganze Gesetz: [Allgemeines Gleichbehandlungsgesetz](https://www.gesetze-im-internet.de/agg/) und [§ 61b Arbeitsgerichtsgesetz](https://www.gesetze-im-internet.de/arbgg/__61b.html). Kostenlos berät dich auch die [Antidiskriminierungsstelle des Bundes](https://www.antidiskriminierungsstelle.de).`,
		`Nobody here may be treated worse because of where they come from, the colour of their skin, their religion or belief, their sex, a disability, their age or their sexual identity. That holds for everyone: leads, colleagues, customers. Sexual harassment is part of it too.

## Who you can turn to

**{name}** takes complaints. Write, call or drop by. {first} looks into every complaint and tells you what came of it. If it is about {first}, turn to the management.

You may not suffer for it, nor for helping someone else.

## Time limits you should know

- If you want money as compensation, you have to ask for it in writing within **two months**.
- A claim has to reach the labour court within **three months** after that.

The whole law, in German: [Allgemeines Gleichbehandlungsgesetz](https://www.gesetze-im-internet.de/agg/) and [section 61b Arbeitsgerichtsgesetz](https://www.gesetze-im-internet.de/arbgg/__61b.html). The [Federal Anti-Discrimination Agency](https://www.antidiskriminierungsstelle.de) gives free advice too.`},
	// Section 2a (1) and (2) SchwarzArbG.
	"idcard": {`In unserer Branche schaut der Zoll unangemeldet vorbei. Deshalb musst du bei der Arbeit immer deinen **Personalausweis, Pass oder ein Ersatzpapier dafür** dabeihaben und auf Verlangen zeigen. So steht es in § 2a des Schwarzarbeitsbekämpfungsgesetzes.

Ein Foto auf dem Handy reicht nicht. Wer den Ausweis nicht dabeihat, kann selbst ein Bußgeld bekommen.`,
		`Customs visits our trade unannounced. So you always have to carry your **identity card, passport or a paper that stands in for it** at work and show it when asked. Section 2a of the German act against undeclared work says so.

A photo on the phone is not enough. Whoever does not carry it can be fined themselves.`},
	// Sections 7, 8, 12, 17 and 36 HinSchG.
	"report": {`Siehst du bei uns etwas, das gegen ein Gesetz verstößt, zum Beispiel Betrug, Gefahr für Menschen oder verschwiegene Unfälle, dann sag es.

**{name}** nimmt Meldungen entgegen, schriftlich, am Telefon oder im Gespräch. Wer du bist, bleibt vertraulich. Nach spätestens sieben Tagen bekommst du eine Bestätigung, nach drei Monaten hörst du, was daraus geworden ist.

Du kannst dich stattdessen auch an die Meldestelle beim [Bundesamt für Justiz](https://www.bundesjustizamt.de) wenden. Wer ehrlich meldet, darf dafür nicht benachteiligt werden.`,
		`If you see something here that breaks a law, such as fraud, danger to people or accidents kept quiet, say so.

**{name}** takes reports in writing, by phone or in a talk. Who you are stays confidential. Within seven days you get a confirmation, after three months you hear what came of it.

You can also turn to the reporting office at the [Federal Office of Justice](https://www.bundesjustizamt.de) instead. Whoever reports honestly may not suffer for it.`},
	"house": {`- **Handy:** in der Pause gern, bei der Arbeit bleibt es in der Tasche.
- **Rauchen:** nur draußen und in der Pause.
- **Alkohol und Drogen:** nicht bei der Arbeit und nicht davor.
- **Zu spät?** Ruf an, sobald du es weißt.
- **Schlüssel und Kassencode:** gib sie niemandem weiter. Ist etwas weg, sag es sofort, dann passiert nichts Schlimmeres.
- **Etwas kaputt?** Sag Bescheid. Niemand bekommt Ärger, weil er es meldet.
- **Fotos:** keine von Gästen oder Kolleginnen und Kollegen ohne ihr Ja.`,
		`- **Phones:** in the break with pleasure, at work they stay in the pocket.
- **Smoking:** only outside and in the break.
- **Alcohol and drugs:** not at work and not before.
- **Late?** Call as soon as you know.
- **Keys and till codes:** do not pass them on. If something is gone, say so at once, then nothing worse happens.
- **Something broken?** Say so. Nobody gets into trouble for reporting it.
- **Photos:** none of guests or colleagues without their yes.`},
}

// hazards are the points of the safety briefing that belong to a line of work.
var hazards = map[string]Text{
	"food": {`- **Teigmaschinen:** nie hineingreifen, solange sie laufen. Das Gitter bleibt zu. Weite Ärmel, Ketten und Handschuhe werden eingezogen.
- **Ofen und Bleche:** immer mit Handschuhen, laut ansagen, wenn du mit Heißem hinter jemandem gehst.
- **Messer und Schneidemaschine:** nicht in der Spüle liegen lassen, den Schutz benutzen, zum Reinigen Stecker ziehen.
- **Mehlstaub:** langsam schütten, nicht mit Druckluft wegblasen, absaugen. Husten oder Schnupfen bei der Arbeit früh sagen.`,
		`- **Dough machines:** never reach in while they run. The guard stays shut. Wide sleeves, chains and gloves get pulled in.
- **Oven and trays:** always with gloves, call out when you pass behind someone with something hot.
- **Knives and slicers:** do not leave them in the sink, use the guard, pull the plug to clean.
- **Flour dust:** pour slowly, do not blow it away with compressed air, vacuum it. Say early if you cough or sneeze at work.`},
	"hospitality": {`- **Heißes Fett und Dampf:** nichts Nasses hinein, Deckel vom Körper weg öffnen. Brennendes Fett nie mit Wasser löschen, Deckel oder Löschdecke drauf.
- **Messer und Schneidemaschine:** den Schutz benutzen, nicht in der Spüle liegen lassen.
- **Reinigungsmittel:** nie mischen, nie in Getränkeflaschen füllen, Handschuhe und Brille tragen.
- **Schwierige Gäste:** nicht allein klären, Hilfe holen.`,
		`- **Hot fat and steam:** nothing wet into it, open lids away from you. Never put water on burning fat, use a lid or a fire blanket.
- **Knives and slicers:** use the guard, do not leave them in the sink.
- **Cleaning agents:** never mix, never fill into drink bottles, wear gloves and goggles.
- **Difficult guests:** do not sort it out alone, get help.`},
	"shop": {`- **Leitern:** nur sichere Tritte, nie auf Kisten oder Stühle steigen.
- **Kartons öffnen:** Sicherheitsmesser, vom Körper weg schneiden.
- **Überfall oder Diebstahl:** Geld herausgeben, niemandem nachlaufen, danach 110.`,
		`- **Ladders:** only safe steps, never climb on boxes or chairs.
- **Opening boxes:** safety knives, cut away from you.
- **Robbery or theft:** hand over the money, do not run after anyone, then call 110.`},
	"craft": {`- **Maschinen:** Schutz bleibt dran. Vor dem Einstellen aus und Stecker raus. Keine Handschuhe an Bohrern und Sägen.
- **Augen und Ohren:** Brille beim Schleifen und Bohren, Gehörschutz bei Lärm.
- **Gefahrstoffe:** auf das Etikett schauen, lüften, nie umfüllen.`,
		`- **Machines:** guards stay on. Off and unplugged before setting them up. No gloves at drills and saws.
- **Eyes and ears:** goggles for grinding and drilling, ear protection when it is loud.
- **Dangerous substances:** look at the label, air the room, never refill.`},
	"building": {`- **Absturz:** erst Geländer oder Gerüst, dann arbeiten. Am Gerüst ändert nur der Gerüstbauer etwas.
- **Helm und Schuhe:** immer, auch für fünf Minuten.
- **Strom:** nur über den Verteiler mit Schutzschalter, kaputte Kabel sofort weg.
- **Gruben:** nie ungesichert hinein. Staub nass binden oder absaugen, Maske tragen.`,
		`- **Falls:** first the railing or scaffold, then the work. Only the scaffolder changes the scaffold.
- **Helmet and shoes:** always, even for five minutes.
- **Power:** only through the distributor with a breaker, broken cables out at once.
- **Trenches:** never enter one that is not secured. Bind dust with water or vacuum it, wear a mask.`},
	"care": {`- **Heben:** Hilfsmittel nehmen oder zu zweit.
- **Nadeln und Klingen:** sofort in den Behälter, nie zurück in die Kappe. Nach einem Stich gleich melden.
- **Ansteckung:** Hände desinfizieren, Handschuhe wechseln, Schutzkleidung bei Verdacht.
- **Aggression:** Abstand, Hilfe holen, danach darüber reden.`,
		`- **Lifting:** use aids, or lift in pairs.
- **Needles and blades:** straight into the container, never back into the cap. Report a needle prick at once.
- **Infection:** disinfect hands, change gloves, protective clothes if in doubt.
- **Aggression:** keep a distance, get help, talk about it afterwards.`},
	"logistics": {`- **Stapler:** nur wer den Auftrag hat, immer angeschnallt, Wege frei, niemand fährt auf den Gabeln mit.
- **Ladung:** jede sichern, auch auf kurzen Wegen.
- **Fahren:** Pausen einhalten, Handy weg, beim Rückwärtsfahren einweisen lassen.
- **Weste und Schuhe:** wo gefahren wird, immer.`,
		`- **Forklift:** only who is told to, always belted in, paths clear, nobody rides on the forks.
- **Loads:** secure every one, on short trips too.
- **Driving:** take breaks, phone away, have someone guide you when reversing.
- **Vest and shoes:** always where vehicles move.`},
	"cleaning": {`- **Reinigungsmittel:** nie mischen, richtig verdünnen, Handschuhe tragen, lüften.
- **Nasse Böden:** Schild aufstellen, von hinten nach vorn arbeiten.
- **Leitern und Fenster:** nur mit sicherem Stand, nie auf die Fensterbank steigen.
- **Müll:** Säcke nicht drücken, darin können Scherben oder Nadeln sein.`,
		`- **Cleaning agents:** never mix, dilute as told, wear gloves, air the room.
- **Wet floors:** put up a sign, work from the back to the front.
- **Ladders and windows:** only with a safe stand, never climb onto the sill.
- **Rubbish:** do not press the bags, there may be glass or needles in them.`},
	"beauty": {`- **Hände:** Handschuhe beim Färben und Waschen, regelmäßig eincremen. Rote, rissige Haut früh sagen.
- **Färben und Blondieren:** am gut gelüfteten Platz mischen.
- **Scheren und Klingen:** nicht in die Tasche stecken, Klingen in den Behälter.`,
		`- **Hands:** gloves for colouring and washing, use hand cream. Say early if your skin is red or cracked.
- **Colour and bleach:** mix them where the air is good.
- **Scissors and blades:** not into the pocket, blades into the container.`},
	"security": {`- **Eigene Sicherheit zuerst:** beobachten und melden, nicht allein eingreifen.
- **Rundgänge:** Funk oder Telefon dabei, Zeiten absprechen, wann man sich meldet.
- **Danach reden:** nach Bedrohung oder Gewalt immer melden und Hilfe annehmen.`,
		`- **Your own safety first:** watch and report, do not step in alone.
- **Rounds:** carry a radio or phone, agree when to check in.
- **Talk afterwards:** always report threats or violence, and accept help.`},
	"events": {`- **Auf- und Abbau:** Helm und Sicherheitsschuhe, niemand steht unter schwebenden Lasten.
- **Leitern und Gerüste:** vor dem Benutzen prüfen, nur mit sicherem Stand.
- **Strom:** Kabel abdecken, kaputte sofort aussortieren.`,
		`- **Setting up and taking down:** helmet and safety shoes, nobody stands under hanging loads.
- **Ladders and scaffolds:** check them before use, only with a safe stand.
- **Power:** cover cables, sort out broken ones at once.`},
	"office": {`- **Sitzen:** Füße auf dem Boden, Bildschirm auf Augenhöhe, jede Stunde kurz aufstehen.
- **Kabel und Taschen:** nicht im Weg liegen lassen.`,
		`- **Sitting:** feet on the floor, screen at eye level, get up for a moment every hour.
- **Cables and bags:** do not leave them in the way.`},
}

// safety puts the points of the yearly briefing together: what holds
// everywhere, what belongs to the work, and the questions that show whether it
// was understood.
func safety(trades []string) Text {
	own := Text{}
	for _, t := range law.Trades {
		if h, ok := hazards[t.Key]; ok && slices.Contains(trades, t.Key) {
			own.DE += h.DE + "\n"
			own.EN += h.EN + "\n"
		}
	}
	if own.DE != "" {
		own = Text{"## Bei eurer Arbeit\n\n" + own.DE + "\n", "## In your work\n\n" + own.EN + "\n"}
	}
	return Text{`## Wenn etwas passiert

- **Hinaus:** den Fluchtweg bis zum Sammelpunkt einmal zusammen gehen.
- **Feuer:** Wo hängt der nächste Feuerlöscher? Menschen zuerst, dann 112.
- **Verletzt:** Wo ist der Verbandkasten, und wer kann Erste Hilfe?
- **Melden:** Jeder Unfall wird gleich gesagt und aufgeschrieben, auch ein kleiner Schnitt.

` + own.DE + `## Überall

- **Rutschen und stolpern:** Nasses sofort wischen, Wege frei halten, feste Schuhe.
- **Heben:** aus den Knien, nah am Körper, Schweres zu zweit.
- **Kaputte Geräte:** Stecker raus, Zettel dran, Bescheid sagen. Niemand repariert selbst.

## Weißt du das?

- Wo gehst du hinaus, wenn es hier brennt?
- Was machst du, wenn sich jemand schneidet?
- Was war in letzter Zeit knapp, und was stört dich?`,
		`## If something happens

- **Out:** walk the escape route to the meeting point together once.
- **Fire:** Where is the nearest extinguisher? People first, then call 112.
- **Injured:** Where is the first aid kit, and who knows first aid?
- **Report:** Every accident is told and written down at once, a small cut too.

` + own.EN + `## Everywhere

- **Slips and trips:** wipe up wet spots at once, keep paths clear, sturdy shoes.
- **Lifting:** from the knees, close to the body, heavy things in pairs.
- **Broken tools:** plug out, a note on it, say so. Nobody repairs them themselves.

## Do you know?

- Which way would you leave if there was a fire here?
- What do you do if someone cuts themselves?
- What was a close call lately, and what bothers you?`}
}

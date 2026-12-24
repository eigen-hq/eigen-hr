package roster

import (
	"regexp"
	"strings"
)

// Fields of a person in a list, by the names used in Person's making.
const (
	Name     = "name"
	First    = "first"
	Last     = "last"
	Start    = "start"
	End      = "end"
	Until    = "until"
	Trial    = "trial"
	Born     = "born"
	Title    = "title"
	Team     = "team"
	Lead     = "lead"
	Hours    = "hours"
	Monthly  = "monthlyHours"
	Share    = "share" // of a full week
	Days     = "days"
	Leave    = "leave"
	Left     = "left"
	Overtime = "overtime"
	Pay      = "pay"
	Hourly   = "hourly"
	Yearly   = "yearly"
	Kind     = "kind"
	Mail     = "mail"
	OwnMail  = "ownMail"
	Phone    = "phone"
	Street   = "street"
	House    = "house"
	Postcode = "postcode"
	Town     = "town"
	Number   = "number"
	IBAN     = "iban"
	TaxID    = "taxId"
	SocialNo = "socialNo"
	Insurer  = "insurer"
)

// All is what a column can be, with a word on each for whoever sorts columns.
var All = map[string]string{
	Name: "full name", First: "given name", Last: "family name", Start: "first day of work", End: "last day of work", Until: "end of a fixed term", Trial: "end of the trial period", Born: "date of birth",
	Title: "what they do", Team: "team or department", Lead: "who leads them, by name", Hours: "hours of work a week", Monthly: "hours of work a month", Share: "part of a full week, in percent", Days: "days of work a week",
	Leave: "days of leave a year", Left: "days of leave they still have", Overtime: "balance of the time account in hours", Pay: "gross pay a month", Hourly: "gross pay an hour", Yearly: "gross pay a year", Kind: "kind of contract or employment",
	Mail: "mail address at work", OwnMail: "private mail address", Phone: "phone number", Street: "street, with or without the house number", House: "house number alone", Postcode: "postcode alone", Town: "town, with or without the postcode",
	Number: "personnel number", IBAN: "bank account", TaxID: "tax id", SocialNo: "social security number", Insurer: "health insurance",
}

// names is how lists call the columns, folded: small letters without blanks,
// dots and accents.
var names = map[string]string{}

func init() {
	for f, words := range map[string]string{
		Name:     "name vollername vorundnachname vorundzuname nameundvorname namevorname vornamename nachnamevorname mitarbeiter mitarbeitername mitarbeiterin mitarbeiterinnen arbeitnehmer arbeitnehmername beschaeftigter person fullname employee employeename staff",
		First:    "vorname vornamen rufname firstname givenname forename",
		Last:     "nachname familienname zuname lastname surname familyname",
		Start:    "eintritt eintrittsdatum eintrittam eintrittstag ersteintritt ersteintrittsdatum beginn beginndatum arbeitsbeginn beschaeftigungsbeginn beschaeftigtseit beschaeftigtab vertragsbeginn erstertag ersterarbeitstag start startdatum startdate hiredate dateofhire hired joined joindate firstday seit dabeiseit angestelltseit imunternehmenseit since",
		End:      "austritt austrittsdatum austrittam letztertag letzterarbeitstag beschaeftigungsende leavingdate exitdate lastday enddate terminationdate",
		Until:    "befristetbis befristung befristungsende befristungbis vertragsende endebefristung fixedtermend contractend fixeduntil",
		Trial:    "probezeitbis probezeitende endeprobezeit endederprobezeit probationend trialend",
		Born:     "geburtsdatum geburtstag geboren geborenam gebdatum geb gebam dateofbirth birthday birthdate born dob",
		Title:    "position funktion taetigkeit taetigkeitsbezeichnung aufgabe beruf berufsbezeichnung stelle stellenbezeichnung jobtitel rolle jobtitle title role job",
		Team:     "team abteilung bereich filiale standort kostenstelle kostenstellenbezeichnung department division unit branch",
		Lead:     "vorgesetzter vorgesetzte vorgesetzter vorgesetzer vorgesetztername teamleitung leitung teamleiter fuehrungskraft berichtetan manager supervisor lead reportsto linemanager",
		Hours:    "stunden stundenwoche stundenprowoche stundenjewoche wochenstunden woechentlichestunden woechentlichearbeitszeit wochenarbeitszeit arbeitszeit arbeitszeitwoche regelarbeitszeit sollstunden vertragsstunden arbeitsstunden stdwoche stdprowoche wochenstd hwoche hoursweek hoursperweek weeklyhours hours contracthours",
		Monthly:  "monatsstunden stundenmonat stundenpromonat stundenjemonat monatlichearbeitszeit monthlyhours hourspermonth",
		Share:    "umfang beschaeftigungsgrad beschaeftigungsumfang arbeitszeitanteil teilzeitfaktor teilzeitgrad fte pensum workload",
		Days:     "tage tagewoche tageprowoche tagejewoche arbeitstage arbeitstagewoche arbeitstageprowoche arbeitstagejewoche wochentage dayswee daysperweek workdays workingdays",
		Leave:    "urlaub urlaubstage urlaubstagejahr urlaubstageprojahr urlaubstageimjahr urlaubsanspruch jahresurlaub anspruchurlaub urlaubjahr urlaubprojahr leave annualleave holidayentitlement leaveentitlement vacationdays leavedays",
		Left:     "resturlaub resturlaubstage urlaubrest resturlaubaktuell nochoffenerurlaub offenerurlaub urlaubssaldo urlaubskonto verbleibenderurlaub remainingleave leaveleft leavebalance remainingholiday vacationbalance",
		Overtime: "ueberstunden ueberstundensaldo zeitkonto stundenkonto zeitsaldo stundensaldo gleitzeitsaldo gleitzeitkonto arbeitszeitkonto mehrarbeit plusstunden overtime timebalance overtimebalance flexbalance",
		Pay:      "gehalt bruttogehalt monatsgehalt gehaltbrutto gehaltmonat gehaltpromonat monatsbrutto bruttomonat bruttoprmonat bruttopromonat brutto bruttolohn monatslohn lohn grundgehalt entgelt monatsentgelt verguetung bezuege salary monthlysalary grosssalary monthlypay pay grosspay",
		Hourly:   "stundenlohn lohnstunde lohnprostunde lohnjestunde stundensatz bruttostundenlohn hourlywage hourlyrate hourlypay wage",
		Yearly:   "jahresgehalt jahresbrutto bruttojahresgehalt gehaltjahr gehaltprojahr annualsalary yearlysalary salaryperyear",
		Kind:     "vertragsart vertrag art artdervertrags artderbeschaeftigung beschaeftigungsart beschaeftigungsverhaeltnis anstellungsart anstellung status mitarbeiterart contracttype contract employmenttype type",
		Mail:     "email mail mailadresse emailadresse emaildienstlich dienstlicheemail emailgeschaeftlich firmenemail emailarbeit workemail emailaddress",
		OwnMail:  "emailprivat privateemail privatemail mailprivat privatemailadresse privateemailadresse personalemail",
		Phone:    "telefon telefonnummer telefonprivat tel mobil mobilnummer mobiltelefon handy handynummer rufnummer phone phonenumber mobile cell",
		Street:   "strasse strassehausnummer strassehausnr strasseundhausnummer strassenr strasseundnr anschrift adresse street streetaddress address addressline",
		House:    "hausnummer hausnr housenumber",
		Postcode: "plz postleitzahl postcode zip zipcode postalcode",
		Town:     "ort wohnort stadt plzort plzundort plzwohnort postleitzahlort town city",
		Number:   "personalnummer personalnr persnr pnr mitarbeiternummer mitarbeiternr manr nr nummer employeenumber employeeid staffid payrollnumber id",
		IBAN:     "iban bankverbindung konto kontonummer bankaccount",
		TaxID:    "steuerid steueridnr steueridentifikationsnummer steuerliceidnr steuerlicheidentifikationsnummer steueridentnr idnr identifikationsnummer taxid taxnumber",
		SocialNo: "svnummer svnr sozialversicherungsnummer sozialversicherungsnr rentenversicherungsnummer rvnummer versicherungsnummer socialsecuritynumber ssn",
		Insurer:  "krankenkasse kasse krankenversicherung kvkasse healthinsurance healthinsurer insurer",
	} {
		for w := range strings.FieldsSeq(words) {
			names[w] = f
		}
	}
}

var folding = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "é", "e", "è", "e", "á", "a", "à", "a", "ó", "o", "í", "i", "ş", "s", "š", "s", "ć", "c", "č", "c", "ç", "c", "ğ", "g", "ı", "i", "ł", "l", "ñ", "n", "ø", "o", "å", "a", "ê", "e", "ô", "o", "ž", "z")

var noLetter = regexp.MustCompile(`[^a-z0-9]+`)

// Fold makes two ways to write a word the same: small, without accents,
// blanks and signs.
func Fold(s string) string {
	return noLetter.ReplaceAllString(folding.Replace(strings.ToLower(s)), "")
}

var inBrackets = regexp.MustCompile(`\([^)]*\)|\[[^\]]*\]`)

// Field is what a column of this name holds; empty: no idea.
func Field(head string) string {
	if len(head) > 60 {
		return ""
	}
	// "Gehalt (EUR)", "Stunden [Woche]", "Urlaub/Jahr", "Eintritt:"
	if f := names[Fold(head)]; f != "" {
		return f
	}
	short := inBrackets.ReplaceAllString(head, "")
	for _, cut := range []string{" in ", " € ", "€", " EUR", "*"} {
		short, _, _ = strings.Cut(short, cut)
	}
	return names[Fold(short)]
}

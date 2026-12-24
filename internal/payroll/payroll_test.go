package payroll

import (
	"bytes"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

func month() Month {
	return Month{First: civil.Must("2027-01-01"), Rows: []Row{
		{Number: "101", Name: "Jörg Müller", Due: 9600, Worked: 9000, Leave: 2, Sick: 1, Away: []Away{
			{Kind: "leave", From: civil.Must("2026-12-28"), To: civil.Must("2027-01-05")},
			{Kind: "sick", From: civil.Must("2027-01-20"), To: civil.Must("2027-01-20")}}},
		{Number: "102", Name: "=cmd;x", Hourly: true, Worked: 2430, Sunday: 240},
	}}
}

func TestLODAS(t *testing.T) {
	got := string(month().LODAS(Setup{Adviser: "70714", Client: "88", Hours: "100", Sunday: "205"}))
	for _, want := range []string{"Ziel=LODAS\r\n", "BeraterNr=70714\r\n", "1;01.01.2027;2,00;101;;71;\r\n", "1;01.01.2027;1,00;101;;72;\r\n", "1;01.01.2027;40,50;102;100;01;\r\n", "1;01.01.2027;4,00;102;205;01;\r\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in\n%s", want, got)
		}
	}
}

func TestLuG(t *testing.T) {
	got := string(month().LuG(Setup{Adviser: "70714", Client: "88", Hours: "100"}))
	if !strings.HasPrefix(got, "70714;88;01/2027\r\n101;01;U;;;1,00\r\n") || strings.Contains(got, "101;28;") || !strings.Contains(got, "101;20;K;;;1,00\r\n") || !strings.Contains(got, "102;01;;100;40,50;\r\n") {
		t.Errorf("got\n%s", got)
	}
}

func TestTable(t *testing.T) {
	got := month().Table()
	if !bytes.Contains(got, []byte("101;Jörg Müller;01/2027;160,00;150,00;0,00;2,00;1,00")) || !bytes.Contains(got, []byte(`;"'=cmd;x";`)) {
		t.Errorf("got\n%s", got)
	}
	if m := (Setup{Adviser: "12", Client: ""}).Missing(); len(m) != 2 {
		t.Errorf("missing %v", m)
	}
}

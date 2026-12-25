package ops

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-kit/who"
)

// What a model reads off a proof counts only where it stands there, and a file
// only for whoever it belongs to.
func TestReadAProof(t *testing.T) {
	s := open(t)
	put := func(sub, words string) int64 {
		t.Helper()
		f, err := s.k.Files.Put(who.With(t.Context(), who.Person{Sub: sub, Name: sub}), "kurs.txt", strings.NewReader(words))
		if err != nil {
			t.Fatal(err)
		}
		return f.ID
	}
	type read struct {
		Kind, Name, Issued, Until string
		Unread                    bool
		Notes                     []string
	}
	see := func(answer string, in m) (r read) {
		t.Helper()
		s.k.AI.URL, s.k.AI.HTTP = "http://model.test/v1", &http.Client{Transport: answers(answer)}
		s.as("ben.krueger", "readProof", in, &r)
		return r
	}
	was := time.Now().AddDate(0, 0, -40)
	on, iso := was.Format("02.01.2006"), was.Format(time.DateOnly)
	file := put("ben", "Erste Hilfe\nBen Krüger, geboren am 11.07.2003, hat am "+on+" an einem Kurs teilgenommen.")
	for _, c := range []struct {
		answer string
		want   read
	}{
		{`{"kind":"firstaid","name":"Ben Krüger","issued":"` + on + `"}`, read{Kind: "firstaid", Name: "Ben Krüger", Issued: iso}},
		{`{"kind":"firstaid","name":"Ben Krüger","issued":"01.02.2020","until":"01.02.2099"}`, read{Kind: "firstaid", Name: "Ben Krüger", Unread: true}}, // made up
		{`{"kind":"firstaid","issued":"11.07.2003"}`, read{Kind: "firstaid", Unread: true}},                                                              // the day he was born
	} {
		r := see(c.answer, m{"file": file})
		if r.Notes = nil; r.Kind != c.want.Kind || r.Name != c.want.Name || r.Issued != c.want.Issued || (r.Until == "") != c.want.Unread || r.Unread != c.want.Unread {
			t.Errorf("%s: %+v", c.answer, r)
		}
	}
	if r := see(`{"kind":"firstaid","name":"Kim Klein","issued":"`+on+`"}`, m{"file": put("ben", "Kim Klein, "+on)}); len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "Kim Klein") {
		t.Errorf("someone else's paper: %+v", r)
	}
	// Without a model there are two fields to fill in.
	s.k.AI.URL = ""
	var r read
	if s.as("ben.krueger", "readProof", m{"file": file}, &r); !r.Unread {
		t.Errorf("%+v", r)
	}
	for op, in := range map[string]m{"readProof": {"file": file}, "keepProof": {"file": file, "kind": "firstaid", "issued": iso}, "giveBriefing": {"file": file, "title": "Kurs"}} {
		user := "tom.brandt"
		if op == "giveBriefing" {
			user = "lena.vogt"
		}
		if c, b := s.as(user, op, in, nil); c != 404 {
			t.Errorf("%s with someone else's file: %d %s", op, c, b)
		}
	}
	s.as("ben.krueger", "keepProof", m{"file": file, "kind": "firstaid", "issued": iso}, &m{})
	n := 0
	if _ = s.k.DB.Reader(t.Context()).QueryRowContext(t.Context(), `SELECT count(*) FROM x_lists`).Scan(&n); n != 1 { // the one nobody said yes to
		t.Errorf("%d uploads wait to be deleted", n)
	}
}

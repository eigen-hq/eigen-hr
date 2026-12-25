package pdf_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/letter"
	"github.com/eigen-hq/eigen-hr/internal/pdf"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == pdf.Command {
		if pdf.Main(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func paper(t *testing.T, words string) []byte {
	b, err := letter.PDF(letter.Sheet{Lang: "de", Company: "Bäckerei Krume GmbH", Street: "Beispielweg 12", Town: "10999 Berlin", Day: "Berlin, 3. November 2026", Title: "Bestätigung", Words: words, Sign: []string{"Rita Sommer", "Personal"}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// What the app writes can be read again with every letter of a name, taken apart and put together.
func TestCutAndJoin(t *testing.T) {
	ctx := context.Background()
	two, err := pdf.Join(ctx, [][]byte{paper(t, "Łukasz Öztürk"), paper(t, "**Ștefan** Nguyễn\n\n- eins\n- zwei")})
	if err != nil {
		t.Fatal(err)
	}
	files := [][]byte{two, paper(t, "Mia Ağaoğlu")}
	parts, err := pdf.Cut(ctx, files, "", [][]int{{0, 2}, {1}})
	if err != nil {
		t.Fatal(err)
	}
	read, err := pdf.Pages(ctx, parts, "")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][]string{{"Łukasz Öztürk", "Mia Ağaoğlu"}, {"Ștefan Nguyễn"}} {
		got := read[i]
		if len(got) != len(want) {
			t.Fatalf("part %d: %d pages", i, len(got))
		}
		for k := range want {
			if !strings.Contains(got[k], want[k]) || !strings.Contains(got[k], "Bäckerei Krume GmbH") {
				t.Errorf("part %d, page %d reads %q", i, k, got[k])
			}
		}
	}
	if pic, err := pdf.Picture(ctx, two, 1); err != nil || !strings.HasPrefix(string(pic), "\xff\xd8") {
		t.Errorf("a picture of a page: %v", err)
	}
	if _, err := pdf.Pages(ctx, [][]byte{[]byte("no PDF")}, ""); err == nil {
		t.Error("a text was read as a PDF")
	}
}

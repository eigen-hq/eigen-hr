// Package pdf takes PDFs apart and puts them together: the words of each page, a cut into one file
// per person, several files as one to print, and a page as a picture for the phone. Like kit/scan it
// works with PDFium in a WebAssembly sandbox and in a process of its own, because the files come
// from outside.
package pdf

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/eigen-hq/eigen-kit/scan"
)

// Command is the argument that turns the program into the worker.
const Command = "cut-pdf"

// MaxPages is the most a file may have: payslips of 150 people, two pages each, with room to spare.
const MaxPages = 500

var (
	ErrLocked = errors.New("the PDF is locked with a password")
	ErrLong   = errors.New("the PDF has too many pages")
)

type request struct {
	Do       string // pages, cut, join or picture
	Files    [][]byte
	Password string
	Parts    [][]int
	Page     int
}

type answer struct {
	Pages [][]string
	Files [][]byte
	Error string
}

// Pages is the text of every page of every file, in reading order.
func Pages(ctx context.Context, files [][]byte, password string) ([][]string, error) {
	a, err := ask(ctx, request{Do: "pages", Files: files, Password: password})
	return a.Pages, err
}

// Cut makes one PDF out of each list of pages. They are counted from 0 through all files. What
// comes out has no password.
func Cut(ctx context.Context, files [][]byte, password string, parts [][]int) ([][]byte, error) {
	a, err := ask(ctx, request{Do: "cut", Files: files, Password: password, Parts: parts})
	return a.Files, err
}

// Join puts PDFs one after the other into one.
func Join(ctx context.Context, files [][]byte) ([]byte, error) {
	return one(ask(ctx, request{Do: "join", Files: files}))
}

// Picture is one page as a JPEG, sharp enough to zoom into on a phone.
func Picture(ctx context.Context, file []byte, page int) ([]byte, error) {
	return one(ask(ctx, request{Do: "picture", Files: [][]byte{file}, Page: page}))
}

func one(a answer, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	return a.Files[0], nil
}

// slots keeps a small machine from drawing for everybody at once on payday.
var slots = make(chan struct{}, 2)

func ask(ctx context.Context, r request) (a answer, err error) {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return a, ctx.Err()
	}
	self, err := os.Executable()
	if err != nil {
		return a, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var in, out bytes.Buffer
	if err := gob.NewEncoder(&in).Encode(r); err != nil {
		return a, err
	}
	cmd := exec.CommandContext(ctx, self, Command)
	cmd.Env = []string{"PDF_CACHE=" + scan.CacheDir, "GOMEMLIMIT=300MiB"}
	cmd.Stdin, cmd.Stdout = &in, &out
	if err := cmd.Run(); err != nil {
		return a, fmt.Errorf("%s of a PDF: %w", r.Do, err)
	}
	if err := gob.NewDecoder(&out).Decode(&a); err != nil {
		return a, fmt.Errorf("%s of a PDF: %w", r.Do, err)
	}
	for _, e := range []error{ErrLocked, ErrLong} {
		if a.Error == e.Error() {
			return a, e
		}
	}
	if a.Error != "" {
		return a, errors.New(a.Error)
	}
	return a, nil
}

// Main is the worker: one request in, one answer out.
func Main(in io.Reader, out io.Writer) error {
	var r request
	if err := gob.NewDecoder(in).Decode(&r); err != nil {
		return err
	}
	a, err := work(r)
	if err != nil {
		a = answer{Error: err.Error()}
	}
	return gob.NewEncoder(out).Encode(a)
}

type worker struct {
	pdfium.Pdfium
	all []place
}

// place is where a page lies.
type place struct {
	doc references.FPDF_DOCUMENT
	at  int
}

func work(r request) (a answer, err error) {
	conf := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if c, err := wazero.NewCompilationCacheWithDir(scan.CacheDir); err == nil {
		conf = conf.WithCompilationCache(c)
	}
	pool, err := webassembly.Init(webassembly.Config{MaxIdle: 1, MaxTotal: 1, RuntimeConfig: conf})
	if err != nil {
		return a, err
	}
	i, err := pool.GetInstance(time.Minute)
	if err != nil {
		return a, err
	}
	w := &worker{Pdfium: i}
	for _, f := range r.Files {
		from := len(w.all)
		if err := w.open(f, r.Password); err != nil {
			return a, err
		}
		if r.Do == "pages" {
			a.Pages = append(a.Pages, w.words(w.all[from:]))
		}
	}
	switch r.Do {
	case "cut":
		for _, p := range r.Parts {
			b, err := w.save(p)
			if err != nil {
				return a, err
			}
			a.Files = append(a.Files, b)
		}
	case "join":
		every := make([]int, len(w.all))
		for i := range every {
			every[i] = i
		}
		b, err := w.save(every)
		return answer{Files: [][]byte{b}}, err
	case "picture":
		b, err := w.picture(r.Page)
		return answer{Files: [][]byte{b}}, err
	}
	return a, nil
}

func (w *worker) open(file []byte, password string) error {
	ask := requests.OpenDocument{File: &file}
	if password != "" {
		ask.Password = &password
	}
	d, err := w.OpenDocument(&ask)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "password") {
			err = ErrLocked
		}
		return err
	}
	n, err := w.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.Document})
	if err != nil {
		return err
	}
	if len(w.all)+n.PageCount > MaxPages {
		return ErrLong
	}
	for k := range n.PageCount {
		w.all = append(w.all, place{d.Document, k})
	}
	return nil
}

func (p place) page() requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: p.doc, Index: p.at}}
}

func (w *worker) words(pages []place) []string {
	out := make([]string, len(pages))
	for k, p := range pages {
		if t, err := w.GetPageText(&requests.GetPageText{Page: p.page()}); err == nil { // else a person looks at it
			out[k] = strings.ReplaceAll(t.Text, "\r\n", "\n")
		}
	}
	return out
}

// save writes pages into a new document.
func (w *worker) save(pages []int) ([]byte, error) {
	d, err := w.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
	if err != nil {
		return nil, err
	}
	defer func() { _, _ = w.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.Document}) }()
	for at, k := range pages {
		if k < 0 || k >= len(w.all) {
			return nil, errNoPage
		}
		if _, err := w.FPDF_ImportPagesByIndex(&requests.FPDF_ImportPagesByIndex{Source: w.all[k].doc, Destination: d.Document, PageIndices: []int{w.all[k].at}, Index: at}); err != nil {
			return nil, err
		}
	}
	s, err := w.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{Document: d.Document})
	if err != nil {
		return nil, err
	}
	return *s.FileBytes, nil
}

var errNoPage = errors.New("no such page")

func (w *worker) picture(page int) ([]byte, error) {
	if page < 0 || page >= len(w.all) {
		return nil, errNoPage
	}
	pic, err := w.RenderPageInPixels(&requests.RenderPageInPixels{Page: w.all[page].page(), Width: 1654, Height: 2339})
	if err != nil {
		return nil, err
	}
	defer pic.Cleanup()
	var b bytes.Buffer
	err = jpeg.Encode(&b, pic.Result.Image, &jpeg.Options{Quality: 85})
	return b.Bytes(), err
}

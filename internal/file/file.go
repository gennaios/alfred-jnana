package file

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path/filepath"
	"strings"

	fitz "github.com/gen2brain/go-fitz"
)

type Bookmark struct {
	Title       string
	Section     string
	Destination string
	Page        int
}

type BookmarkItem = Bookmark

type File struct {
	Path        string
	Title       string
	Creator     string
	Subject     string
	Publisher   string
	Description string
	Language    string
	doc         *fitz.Document
}

func (f *File) Init(path string) error {
	f.Path = path
	ext := strings.ToLower(filepath.Ext(path))

	if ext == ".epub" {
		return f.initEpubMetadata(path)
	}

	doc, err := fitz.New(path)
	if err != nil {
		return err
	}
	f.doc = doc
	meta := doc.Metadata()
	f.Title = strings.TrimSpace(meta["title"])
	f.Creator = strings.TrimSpace(meta["author"])
	f.Subject = strings.TrimSpace(meta["subject"])
	return nil
}

func (f *File) Close() {
	if f.doc != nil {
		_ = f.doc.Close()
		f.doc = nil
	}
}

func (f *File) Bookmarks() ([]*Bookmark, error) {
	if f.doc == nil {
		doc, err := fitz.New(f.Path)
		if err != nil {
			return nil, err
		}
		defer doc.Close()
		f.doc = doc
	}

	toc, err := f.doc.ToC()
	if err != nil {
		return nil, err
	}

	var items []*Bookmark
	for _, entry := range toc {
		page := entry.Page
		if page < 1 {
			page = 1
		}
		items = append(items, &Bookmark{
			Title:       strings.TrimSpace(entry.Title),
			Section:     "",
			Destination: itoa(page),
			Page:        page,
		})
	}
	return items, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + (n % 10))
		n /= 10
	}
	return string(buf[i:])
}

func TrimMetadata(vals []string) []string {
	var out []string
	for _, v := range vals {
		t := strings.TrimSpace(v)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (f *File) initEpubMetadata(path string) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, zf := range r.File {
		if strings.HasSuffix(strings.ToLower(zf.Name), ".opf") {
			rc, err := zf.Open()
			if err != nil {
				return err
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				return err
			}
			f.parseOPF(data)
			return nil
		}
	}
	return nil
}

type opfPackage struct {
	Metadata struct {
		Title       []string `xml:"title"`
		Creator     []string `xml:"creator"`
		Subject     []string `xml:"subject"`
		Publisher   []string `xml:"publisher"`
		Description []string `xml:"description"`
		Language    []string `xml:"language"`
	} `xml:"metadata"`
}

func (f *File) parseOPF(data []byte) {
	var pkg opfPackage
	if err := xml.Unmarshal(data, &pkg); err != nil {
		return
	}
	if len(pkg.Metadata.Title) > 0 {
		f.Title = strings.TrimSpace(pkg.Metadata.Title[0])
	}
	if len(pkg.Metadata.Creator) > 0 {
		f.Creator = strings.Join(TrimMetadata(pkg.Metadata.Creator), ", ")
	}
	if len(pkg.Metadata.Subject) > 0 {
		f.Subject = strings.Join(TrimMetadata(pkg.Metadata.Subject), ", ")
	}
	if len(pkg.Metadata.Publisher) > 0 {
		f.Publisher = strings.TrimSpace(pkg.Metadata.Publisher[0])
	}
	if len(pkg.Metadata.Description) > 0 {
		f.Description = strings.TrimSpace(pkg.Metadata.Description[0])
	}
	if len(pkg.Metadata.Language) > 0 {
		f.Language = strings.TrimSpace(pkg.Metadata.Language[0])
	}
}

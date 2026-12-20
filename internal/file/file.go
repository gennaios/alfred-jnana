package file

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"path/filepath"
	"strconv"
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
	if strings.EqualFold(filepath.Ext(f.Path), ".epub") {
		if items, err := f.epubBookmarks(); err == nil && len(items) > 0 {
			return items, nil
		}
	}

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
			Destination: strconv.Itoa(page),
			Page:        page,
		})
	}
	return items, nil
}

type ncxDoc struct {
	NavMap struct {
		NavPoints []ncxNavPoint `xml:"navPoint"`
	} `xml:"navMap"`
}

type ncxNavPoint struct {
	NavLabel struct {
		Text string `xml:"text"`
	} `xml:"navLabel"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Children []ncxNavPoint `xml:"navPoint"`
}

func flattenNavPoints(points []ncxNavPoint, baseDir string, section string, out *[]*Bookmark) {
	for _, np := range points {
		title := strings.TrimSpace(np.NavLabel.Text)
		src := strings.TrimSpace(np.Content.Src)
		dest := src
		if src != "" && baseDir != "" {
			// Preserve fragment (#id) if present while resolving relative path
			if hashIdx := strings.IndexByte(src, '#'); hashIdx >= 0 {
				filePart := path.Clean(path.Join(baseDir, src[:hashIdx]))
				dest = filePart + src[hashIdx:]
			} else {
				dest = path.Clean(path.Join(baseDir, src))
			}
		}
		if title != "" && dest != "" {
			*out = append(*out, &Bookmark{
				Title:       title,
				Section:     section,
				Destination: dest,
				Page:        1,
			})
		}
		nextSection := section
		if title != "" {
			nextSection = title
		}
		if len(np.Children) > 0 {
			flattenNavPoints(np.Children, baseDir, nextSection, out)
		}
	}
}

type navXhtmlDoc struct {
	Body struct {
		Navs []struct {
			Type string `xml:"type,attr"`
			Role string `xml:"role,attr"`
			Ol   *navOl `xml:"ol"`
		} `xml:"nav"`
	} `xml:"body"`
}

type navOl struct {
	Lis []navLi `xml:"li"`
}

type navLi struct {
	A   *struct {
		Href     string `xml:"href,attr"`
		InnerXML string `xml:",innerxml"`
	} `xml:"a"`
	Span *struct {
		Value string `xml:",chardata"`
	} `xml:"span"`
	Ol *navOl `xml:"ol"`
}

func stripXMLTags(raw string) string {
	if !strings.ContainsAny(raw, "<>") {
		return strings.TrimSpace(raw)
	}
	var b strings.Builder
	b.Grow(len(raw))
	inTag := false
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteByte(raw[i])
			}
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func flattenNavOl(ol *navOl, baseDir string, section string, out *[]*Bookmark) {
	if ol == nil {
		return
	}
	for _, li := range ol.Lis {
		var title, href string
		if li.A != nil {
			title = stripXMLTags(li.A.InnerXML)
			href = strings.TrimSpace(li.A.Href)
		} else if li.Span != nil {
			title = strings.TrimSpace(li.Span.Value)
		}
		dest := href
		if href != "" && baseDir != "" {
			if hashIdx := strings.IndexByte(href, '#'); hashIdx >= 0 {
				filePart := path.Clean(path.Join(baseDir, href[:hashIdx]))
				dest = filePart + href[hashIdx:]
			} else {
				dest = path.Clean(path.Join(baseDir, href))
			}
		}
		if title != "" && dest != "" {
			*out = append(*out, &Bookmark{
				Title:       title,
				Section:     section,
				Destination: dest,
				Page:        1,
			})
		}
		nextSection := section
		if title != "" {
			nextSection = title
		}
		if li.Ol != nil {
			flattenNavOl(li.Ol, baseDir, nextSection, out)
		}
	}
}

func (f *File) epubBookmarks() ([]*Bookmark, error) {
	r, err := zip.OpenReader(f.Path)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	var items []*Bookmark
	for _, zf := range r.File {
		lower := strings.ToLower(zf.Name)
		if strings.HasSuffix(lower, ".ncx") {
			rc, err := zf.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				continue
			}
			var doc ncxDoc
			if xml.Unmarshal(data, &doc) == nil && len(doc.NavMap.NavPoints) > 0 {
				baseDir := path.Dir(zf.Name)
				if baseDir == "." {
					baseDir = ""
				}
				flattenNavPoints(doc.NavMap.NavPoints, baseDir, "", &items)
				if len(items) > 0 {
					return items, nil
				}
			}
		}
	}

	for _, zf := range r.File {
		lower := strings.ToLower(zf.Name)
		if strings.Contains(lower, "nav") && (strings.HasSuffix(lower, ".xhtml") || strings.HasSuffix(lower, ".html")) {
			rc, err := zf.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				continue
			}
			var doc navXhtmlDoc
			if xml.Unmarshal(data, &doc) == nil {
				baseDir := path.Dir(zf.Name)
				if baseDir == "." {
					baseDir = ""
				}
				for _, nav := range doc.Body.Navs {
					if nav.Type == "toc" || strings.Contains(nav.Role, "doc-toc") || nav.Type == "" {
						flattenNavOl(nav.Ol, baseDir, "", &items)
						if len(items) > 0 {
							return items, nil
						}
					}
				}
			}
		}
	}

	return nil, nil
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

func (f *File) initEpubMetadata(epubPath string) error {
	r, err := zip.OpenReader(epubPath)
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

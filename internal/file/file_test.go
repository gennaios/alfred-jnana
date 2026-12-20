package file

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestEpubBookmarksNCXDestination(t *testing.T) {
	tmpDir := t.TempDir()
	epubPath := filepath.Join(tmpDir, "sample.epub")

	f, err := os.Create(epubPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)

	ncxXML := `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="np1" playOrder="1">
      <navLabel><text>Introduction</text></navLabel>
      <content src="Text/intro.xhtml#sec1"/>
    </navPoint>
  </navMap>
</ncx>`

	w, err := zw.Create("OEBPS/toc.ncx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(ncxXML)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	bf := File{}
	if err := bf.Init(epubPath); err != nil {
		t.Fatal(err)
	}
	defer bf.Close()

	bms, err := bf.Bookmarks()
	if err != nil {
		t.Fatal(err)
	}
	if len(bms) != 1 {
		t.Fatalf("expected 1 bookmark, got %d", len(bms))
	}
	if bms[0].Destination != "OEBPS/Text/intro.xhtml#sec1" {
		t.Fatalf("expected destination 'OEBPS/Text/intro.xhtml#sec1', got %q", bms[0].Destination)
	}
}

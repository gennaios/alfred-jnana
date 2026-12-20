package main

import (
	"encoding/json"
	"io/ioutil"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/deanishe/awgo"
	"github.com/docopt/docopt-go"
)

var (
	usage = `jnana [command] [<query>...]

usage:
    jnana bmf <file> <query>
    jnana epub [<query>]
    jnana -h

options:
    -h --help          Show this message and exit.
    --version          Show workflow version and exit.

commands:
    epub	Bookmarks for EPUB in calibre
`

	wf         *aw.Workflow
	dbFileName = "jnana.db"
)

var options struct {
	// commands
	Bmf  bool
	Epub bool

	// parameters
	File  string
	Query string
}

func init() {
	// Create a new Workflow using default settings.
	wf = aw.New()
}

// initDatabase: initialize SQLite database
func initDatabaseForReading2(dbFile string) Database2 {
	db := Database2{}
	db.InitForReading2(dbFile)
	return db
}

func calibreEpubFile2() string {
	usr, _ := user.Current()
	var path string
	calibreJsonFile := "~/Library/Preferences/calibre/viewer.json"
	path = filepath.Join(usr.HomeDir, calibreJsonFile[2:])

	fileBytes, err := ioutil.ReadFile(path)
	if err != nil {
		wf.FatalError(err)
	}
	var jsonData map[string][]string
	// JSON unmarshal returns some BOOL error
	_ = json.Unmarshal(fileBytes, &jsonData)
	return jsonData["viewer_open_history"][0]
}

func bookmarksForFileEpub2(query string) {
	epub := calibreEpubFile2()
	if query != "" {
		// TODO: should already know file if filtered
		bookmarksForFileFiltered2(epub, query)
	}
}

// Bookmarks filtered for file, from database or imported, return results
func bookmarksForFileFiltered2(file string, query string) {
	dbFile := filepath.Join(wf.DataDir(), dbFileName)
	db := initDatabaseForReading2(dbFile)

	bookmarks, err := db.BookmarksForFileFiltered2(file, query)

	if err == nil {
		returnBookmarksForFileFiltered2(file, bookmarks)
	} else {
		wf.FatalError(err)
	}
}

func returnBookmarksForFileFiltered2(file string, bookmarks []*bookmarks.SearchAllResult2) {
	var icon *aw.Icon

	if strings.HasSuffix(file, "pdf") {
		var subtitle string
		icon = &aw.Icon{Value: "com.adobe.pdf", Type: aw.IconTypeFileType}

		for i := range bookmarks {
			if bookmarks[i].Section != "" {
				subtitle = "Page " + bookmarks[i].Destination + ". " + bookmarks[i].Section
			} else {
				subtitle = "Page " + bookmarks[i].Destination
			}

			wf.NewItem(bookmarks[i].Title).
				Subtitle(subtitle).
				UID(strconv.FormatInt(bookmarks[i].ID, 10)).
				Icon(icon).
				Arg(bookmarks[i].Destination)
		}
	} else {
		icon = &aw.Icon{Value: "org.idpf.epub-container", Type: aw.IconTypeFileType}

		for i := range bookmarks {
			wf.NewItem(bookmarks[i].Title).
				Subtitle(bookmarks[i].Section).
				UID(strconv.FormatInt(bookmarks[i].ID, 10)).
				Icon(icon).
				Arg(bookmarks[i].Destination)
		}
	}
	wf.SendFeedback()
}

func runCommand() {
	// show options for debug
	//fmt.Println(options)

	// normalize white space, remove dupes
	query := strings.Join(strings.Fields(strings.TrimSpace(options.Query)), " ")

	switch true {
	case options.Bmf:
		bookmarksForFileFiltered2(options.File, query)
	case options.Epub:
		bookmarksForFileEpub2(query)
	}
}

// workflow start
func run() {
	parser := &docopt.Parser{
		HelpHandler:  docopt.PrintHelpOnly,
		OptionsFirst: true,
	}
	args, _ := parser.ParseArgs(usage, nil, wf.Version())
	err := args.Bind(&options)
	if err != nil {
		wf.FatalError(err)
	}

	runCommand()
}

func main() {
	wf.Run(run)
}

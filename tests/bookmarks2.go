package main

import (
	"crawshaw.io/sqlite"
	"fmt"
	"log"
	"strings"
)

type Database2 struct {
	conn *sqlite.Conn
}

type SearchAllResult2 struct {
	ID          int64
	Title       string
	Section     string
	Destination string
	FileID      string
	Path        string
	Name        string
}

// Init: open SQLite database connection, for reading, doesn't create tables etc
func (db *Database2) InitForReading2(dbFilePath string) {
	var err error
	db.conn, err = sqlite.OpenConn(dbFilePath, sqlite.SQLITE_OPEN_READONLY+sqlite.SQLITE_OPEN_SHAREDCACHE)
	if err != nil {
		log.Println("Open unexpected error:", err)
	}
}

func (db *Database2) GetFileId(file string) (int64, error) {
	var fileId int64 = 0

	stmt, _, err := db.conn.PrepareTransient(`SELECT id FROM file WHERE path = $path`)
	if err != nil {
		fmt.Println(err)
		return 0, err
	}
	stmt.SetText("$path", file)

	for {
		if hasRow, err := stmt.Step(); err != nil {
			log.Println(err)
		} else if !hasRow {
			break
		}

		typ := stmt.ColumnType(0)
		if typ != sqlite.SQLITE_INTEGER {
			log.Println(`ColumnType(0)=%q, want %q`, typ, sqlite.SQLITE_INTEGER)
		}
		fileId = stmt.ColumnInt64(0)
	}
	_ = stmt.Finalize()
	return fileId, err
}

func (db *Database2) BookmarksForFileFiltered2(file string, query string) ([]*bookmarks.SearchAllResult2, error) {
	var results []*bookmarks.SearchAllResult2
	queryString := stringForSQLite2(query)

	fileId, err := db.GetFileId(file)
	if fileId == 0 {
		return results, err
	}

	stmt, err := db.conn.Prepare("SELECT bookmark.id, bookmark.title, bookmark.section, bookmark.destination FROM bookmark JOIN bookmark_search on bookmark.id = bookmark_search.rowid WHERE bookmark.file_id = $f1 AND bookmark_search MATCH '{title section}: " + *queryString + "' ORDER BY 'rank(bookmark_search)'")
	if err != nil {
		log.Println(err)
	}
	stmt.SetInt64("$f1", fileId)

	for {
		if hasRow, err := stmt.Step(); err != nil {
			return results, err
		} else if !hasRow {
			break
		}

		var r SearchAllResult2
		r.ID = stmt.ColumnInt64(0)

		val := stmt.ColumnText(1)
		if getVal := stmt.GetText("title"); getVal == val {
			r.Title = getVal
		}
		val = stmt.ColumnText(2)
		if getVal := stmt.GetText("section"); getVal == val {
			r.Section = getVal
		}
		val = stmt.ColumnText(3)
		if getVal := stmt.GetText("destination"); getVal == val {
			r.Destination = getVal
		}

		results = append(results, &r)
	}

	return results, err
}

// stringForSQLite: prepare string for SQLite FTS query
// replace '–*' with 'NOT *'
func stringForSQLite2(query string) *string {
	var queryArray []string
	queryOperators := []string{"and", "or", "not", "AND", "OR", "NOT"}

	slc := strings.Split(query, " ")
	for i := range slc {
		term := slc[i]
		if strings.HasPrefix(term, "-") {
			// exclude terms beginning with '-', change to 'NOT [term]'
			queryArray = append(queryArray, "NOT "+term[1:]+"*")
		} else if stringInSlice2(term, queryOperators) {
			// auto capitalize operators 'and', 'or', 'not'
			queryArray = append(queryArray, strings.ToUpper(term))
		} else if strings.Contains(term, ".") || strings.Contains(term, "-") {
			// quote terms containing dot
			queryArray = append(queryArray, "\""+term+"*\"")
		} else {
			// make all terms wildcard
			queryArray = append(queryArray, term+"*")
		}
	}
	s := strings.Join(queryArray, " ")
	return &s
}

// stringInSlice: Test if string is included in slice
func stringInSlice2(a string, list []string) bool {
	for i := range list {
		if list[i] == a {
			return true
		}
	}
	return false
}

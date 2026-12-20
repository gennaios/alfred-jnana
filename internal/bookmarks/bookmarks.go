package bookmarks

import (
	"database/sql"
	"os"
	"strconv"

	"jnana/internal/database"
	bookFile "jnana/internal/file"
	"jnana/internal/files"
	"jnana/internal/fulltext"
	"jnana/internal/util"
)

type Bookmark struct {
	ID          int64
	FileID      int64
	Title       sql.NullString
	Section     sql.NullString
	Destination string
}

type SearchAllResult struct {
	ID          int64
	Title       sql.NullString
	Section     sql.NullString
	Destination string
	FileID      string
	Path        string
	Name        string
}

// ForFile retrieves bookmarks for file, rehashing/re-parsing only when the file
// is new, moved, or has a changed size/modification time.
func ForFile(db *database.Database, file string) ([]*Bookmark, error) {
	fileRecord, changed, err := files.Get(db, file, true)
	if err != nil {
		return nil, err
	}

	bms, err := ListForFileID(db, fileRecord.ID)
	if err != nil {
		return nil, err
	}

	if changed || len(bms) == 0 {
		f := bookFile.File{}
		if err := f.Init(file); err != nil {
			return bms, err
		}
		defer f.Close()
		newBms, _ := f.Bookmarks()

		if len(bms) == 0 {
			bms, err = New(db, fileRecord.ID, newBms)
		} else if !bookmarksEqual(bms, newBms) {
			bms, err = Update(db, fileRecord.ID, bms, newBms)
			_ = util.Notification("Bookmarks updated.")
		}
	}
	return bms, err
}

// ListForFileID returns all bookmarks for a given file ID without opening a write path.
func ListForFileID(db *database.Database, fileID int64) ([]*Bookmark, error) {
	rows, err := db.Db.QueryContext(db.Ctx, `
		SELECT id, file_id, title, section, destination
		FROM bookmark
		WHERE file_id = ?
		ORDER BY id`, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Bookmark
	for rows.Next() {
		var b Bookmark
		if err := rows.Scan(&b.ID, &b.FileID, &b.Title, &b.Section, &b.Destination); err != nil {
			return nil, err
		}
		out = append(out, &b)
	}
	return out, rows.Err()
}

func ForFileFiltered(db *database.Database, file string, query string) ([]*SearchAllResult, error) {
	if file == "" {
		return nil, nil
	}
	fileRecord, err := files.GetFromPath(db, file)
	if err == sql.ErrNoRows {
		if _, statErr := os.Stat(file); statErr == nil {
			fileRecord, _, err = files.Get(db, file, false)
		} else {
			return nil, nil
		}
	}
	if err != nil {
		return nil, err
	}

	q := util.StringForSQLite(query)
	if q == "" {
		return nil, nil
	}

	rows, err := db.Db.QueryContext(db.Ctx, `
		SELECT bookmark.id, bookmark.title, bookmark.section, bookmark.destination
		FROM bookmark
		JOIN bookmark_search ON bookmark.id = bookmark_search.rowid
		WHERE bookmark.file_id = ?
		  AND bookmark_search MATCH ?
		ORDER BY bm25(bookmark_search, 10.0, 5.0, 0.0, 0.0, 0.0, 0.0, 0.0)
		LIMIT 200`, fileRecord.ID, "{title section} : ("+q+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*SearchAllResult
	fileIDStr := strconv.FormatInt(fileRecord.ID, 10)
	for rows.Next() {
		var r SearchAllResult
		r.FileID = fileIDStr
		if err := rows.Scan(&r.ID, &r.Title, &r.Section, &r.Destination); err != nil {
			return nil, err
		}
		results = append(results, &r)
	}
	return results, rows.Err()
}

func SearchAll(db *database.Database, query string) ([]*SearchAllResult, error) {
	q := util.StringForSQLite(query)
	if q == "" {
		return nil, nil
	}

	rows, err := db.Db.QueryContext(db.Ctx, `
		SELECT
			bookmark.id, bookmark.title, bookmark.section, bookmark.destination,
			bookmark.file_id, file.path, file.name
		FROM bookmark
		JOIN file ON bookmark.file_id = file.id
		JOIN bookmark_search ON bookmark.id = bookmark_search.rowid
		WHERE bookmark_search MATCH ?
		ORDER BY bm25(bookmark_search, 10.0, 5.0, 2.0, 1.0, 1.0, 1.0, 1.0)
		LIMIT 200`, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*SearchAllResult
	for rows.Next() {
		var r SearchAllResult
		if err := rows.Scan(&r.ID, &r.Title, &r.Section, &r.Destination, &r.FileID, &r.Path, &r.Name); err != nil {
			return nil, err
		}
		results = append(results, &r)
	}
	return results, rows.Err()
}

func New(db *database.Database, fileID int64, bms []*bookFile.Bookmark) ([]*Bookmark, error) {
	tx, err := db.Db.BeginTx(db.Ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(db.Ctx, `
		INSERT INTO bookmark (file_id, title, section, destination) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	for _, b := range bms {
		if _, err := stmt.ExecContext(db.Ctx, fileID, b.Title, b.Section, b.Destination); err != nil {
			return nil, err
		}
	}

	if err := fulltext.BookmarksCreate(db.Ctx, tx, fileID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ListForFileID(db, fileID)
}

func Update(db *database.Database, fileID int64, oldBms []*Bookmark, newBms []*bookFile.Bookmark) ([]*Bookmark, error) {
	tx, err := db.Db.BeginTx(db.Ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := fulltext.BookmarksDelete(db.Ctx, tx, fileID); err != nil {
		return nil, err
	}

	if len(oldBms) == len(newBms) {
		stmt, err := tx.PrepareContext(db.Ctx, `
			UPDATE bookmark SET title = ?, section = ?, destination = ? WHERE id = ?`)
		if err != nil {
			return nil, err
		}
		defer stmt.Close()

		for i := range oldBms {
			if _, err := stmt.ExecContext(db.Ctx, newBms[i].Title, newBms[i].Section, newBms[i].Destination, oldBms[i].ID); err != nil {
				return nil, err
			}
		}
	} else {
		if _, err := tx.ExecContext(db.Ctx, `DELETE FROM bookmark WHERE file_id = ?`, fileID); err != nil {
			return nil, err
		}
		stmt, err := tx.PrepareContext(db.Ctx, `
			INSERT INTO bookmark (file_id, title, section, destination) VALUES (?, ?, ?, ?)`)
		if err != nil {
			return nil, err
		}
		defer stmt.Close()

		for _, b := range newBms {
			if _, err := stmt.ExecContext(db.Ctx, fileID, b.Title, b.Section, b.Destination); err != nil {
				return nil, err
			}
		}
	}

	if err := fulltext.BookmarksCreate(db.Ctx, tx, fileID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ListForFileID(db, fileID)
}

func bookmarksEqual(a []*Bookmark, b []*bookFile.Bookmark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range b {
		if b[i].Title != a[i].Title.String ||
			b[i].Section != a[i].Section.String ||
			b[i].Destination != a[i].Destination {
			return false
		}
	}
	return true
}

package files

import (
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"jnana/internal/database"
	bookFile "jnana/internal/file"
	"jnana/internal/fulltext"
	"jnana/internal/util"

	"github.com/djherbis/times"
)

type File struct {
	ID           int64
	Path         string
	Name         string
	Format       int
	Size         int64
	Title        sql.NullString
	Creator      sql.NullString
	Subject      sql.NullString
	Publisher    sql.NullString
	Language     sql.NullString
	Description  sql.NullString
	DateCreated  time.Time
	DateModified time.Time
	DateAccessed sql.NullTime
	Hash         string
	Inode        sql.NullString
}

const fileSelectCols = `id, path, name, format, size, title, creator, subject, publisher, language, description, date_created, date_modified, date_accessed, hash, inode`

func scanFile(scanner interface{ Scan(dest ...any) error }) (*File, error) {
	var f File
	err := scanner.Scan(
		&f.ID, &f.Path, &f.Name, &f.Format, &f.Size,
		&f.Title, &f.Creator, &f.Subject, &f.Publisher,
		&f.Language, &f.Description,
		&f.DateCreated, &f.DateModified, &f.DateAccessed,
		&f.Hash, &f.Inode,
	)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func All(db *database.Database) ([]*File, error) {
	rows, err := db.Db.QueryContext(db.Ctx, `SELECT `+fileSelectCols+` FROM file`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*File
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func GetFromPath(db *database.Database, book string) (*File, error) {
	row := db.Db.QueryRowContext(db.Ctx, `SELECT `+fileSelectCols+` FROM file WHERE path = ? LIMIT 1`, book)
	return scanFile(row)
}

func GetFromHash(db *database.Database, hash string) (*File, error) {
	row := db.Db.QueryRowContext(db.Ctx, `SELECT `+fileSelectCols+` FROM file WHERE hash = ? LIMIT 1`, hash)
	return scanFile(row)
}

func GetFromInode(db *database.Database, inode string) (*File, error) {
	row := db.Db.QueryRowContext(db.Ctx, `SELECT `+fileSelectCols+` FROM file WHERE inode = ? LIMIT 1`, inode)
	return scanFile(row)
}

func inodeFromStat(info os.FileInfo) sql.NullString {
	if info == nil {
		return sql.NullString{}
	}
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		return sql.NullString{String: strconv.FormatUint(sys.Ino, 10), Valid: true}
	}
	return sql.NullString{}
}

func Get(db *database.Database, book string, check bool) (*File, bool, error) {
	changed := false

	file, err := GetFromPath(db, book)
	if errors.Is(err, sql.ErrNoRows) {
		stat, statErr := os.Stat(book)
		if statErr != nil {
			return nil, false, statErr
		}

		ino := inodeFromStat(stat)
		var computedHash string
		hashComputed := false
		ensureHash := func() (string, bool) {
			if !hashComputed {
				h, herr := util.FileHash(book)
				hashComputed = true
				if herr == nil {
					computedHash = h
				}
			}
			return computedHash, computedHash != ""
		}

		if ino.Valid {
			if candidate, ierr := GetFromInode(db, ino.String); ierr == nil && candidate != nil && candidate.ID != 0 {
				if local, offloaded := util.FileAvailableOrCloud(candidate.Path); !local && !offloaded {
					if moved, merr := applyRelocatedFile(db, candidate, book, stat, ino, ensureHash); merr != nil {
						return nil, false, merr
					} else {
						return moved, true, nil
					}
				}
			}
		}

		if h, ok := ensureHash(); ok {
			if candidate, herrLookup := GetFromHash(db, h); herrLookup == nil && candidate != nil && candidate.ID != 0 {
				if local, offloaded := util.FileAvailableOrCloud(candidate.Path); !local && !offloaded {
					if moved, merr := applyRelocatedFile(db, candidate, book, stat, ino, ensureHash); merr != nil {
						return nil, false, merr
					} else {
						return moved, true, nil
					}
				}
				_ = util.Notification("Dupe of: " + candidate.Path)
				file = candidate
				check = false
			} else {
				file, err = New(db, book)
				return file, true, err
			}
		} else {
			file, err = New(db, book)
			return file, true, err
		}
	} else if err != nil {
		return nil, false, err
	}

	if check && file != nil {
		stat, serr := os.Stat(book)
		if serr != nil {
			if _, offloaded := util.FileAvailableOrCloud(book); offloaded {
				return file, false, nil
			}
			return file, false, serr
		}
		modDate := stat.ModTime().UTC().Truncate(time.Second)
		ino := inodeFromStat(stat)
		metaChanged := stat.Size() != file.Size || !modDate.Equal(file.DateModified.UTC().Truncate(time.Second))
		inoChanged := ino.Valid && file.Inode.String != ino.String

		if metaChanged {
			newHash, herr := util.FileHash(book)
			if herr == nil {
				if newHash != file.Hash {
					changed = true
					file.Hash = newHash
				}
			}
			file.Size = stat.Size()
			file.DateModified = modDate
			if ino.Valid {
				file.Inode = ino
			}
			err = Update(db, *file)
		} else if inoChanged {
			file.Inode = ino
			err = Update(db, *file)
		}
	}
	return file, changed, err
}

func New(db *database.Database, book string) (*File, error) {
	stat, err := os.Stat(book)
	if err != nil {
		return nil, err
	}

	dateModified := stat.ModTime().UTC().Truncate(time.Millisecond)
	hash, err := util.FileHash(book)
	if err != nil {
		return nil, err
	}

	f := bookFile.File{}
	if err := f.Init(book); err != nil {
		return nil, err
	}
	defer f.Close()

	var dateCreated time.Time
	var dateAccessed sql.NullTime
	if t, err := times.Stat(book); err == nil {
		if t.HasBirthTime() {
			dateCreated = t.BirthTime().UTC().Truncate(time.Millisecond)
		}
		dateAccessed = sql.NullTime{Time: t.AccessTime().UTC().Truncate(time.Millisecond), Valid: true}
	}

	format := 1
	if strings.EqualFold(filepath.Ext(book), ".pdf") {
		format = 2
	}

	var inode sql.NullString
	if sys, ok := stat.Sys().(*syscall.Stat_t); ok {
		inode = sql.NullString{String: strconv.FormatUint(sys.Ino, 10), Valid: true}
	}

	tx, err := db.Db.BeginTx(db.Ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(db.Ctx, `
		INSERT INTO file (path, name, format, size, title, creator, subject, publisher, date_created, date_modified, date_accessed, hash, inode)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		book,
		filepath.Base(book),
		format,
		stat.Size(),
		nullStr(strings.TrimSpace(f.Title)),
		nullStr(strings.TrimSpace(f.Creator)),
		nullStr(strings.TrimSpace(f.Subject)),
		nullStr(strings.TrimSpace(f.Publisher)),
		dateCreated,
		dateModified,
		dateAccessed,
		hash,
		inode,
	)
	if err != nil {
		return nil, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := fulltext.FileCreate(db.Ctx, tx, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return GetFromPath(db, book)
}

func Recent(db *database.Database) ([]*File, error) {
	rows, err := db.Db.QueryContext(db.Ctx, `SELECT `+fileSelectCols+` FROM file ORDER BY date_accessed DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*File
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func Search(db *database.Database, query string) ([]*File, error) {
	q := util.StringForSQLite(query)
	if q == "" {
		return Recent(db)
	}

	rows, err := db.Db.QueryContext(db.Ctx, `
		SELECT file.id, file.path, file.name, file.format, file.title, file.creator, file.subject
		FROM file
		JOIN file_search ON file.id = file_search.rowid
		WHERE file_search MATCH ?
		ORDER BY bm25(file_search, 10.0, 2.0, 2.0, 2.0, 2.0, 2.0)
		LIMIT 200`, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*File
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.Path, &f.Name, &f.Format, &f.Title, &f.Creator, &f.Subject); err != nil {
			return nil, err
		}
		results = append(results, &f)
	}
	return results, rows.Err()
}

func Update(db *database.Database, file File) error {
	stat, err := os.Stat(file.Path)
	if err != nil {
		return err
	}

	var dateAccessed sql.NullTime
	if t, err := times.Stat(file.Path); err == nil {
		dateAccessed = sql.NullTime{Time: t.AccessTime().UTC(), Valid: true}
	}

	var inode sql.NullString
	if sys, ok := stat.Sys().(*syscall.Stat_t); ok {
		inode = sql.NullString{String: strconv.FormatUint(sys.Ino, 10), Valid: true}
	}

	tx, err := db.Db.BeginTx(db.Ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := fulltext.FileDelete(db.Ctx, tx, file.ID); err != nil {
		return err
	}
	if err := fulltext.BookmarksDelete(db.Ctx, tx, file.ID); err != nil {
		return err
	}

	_, err = tx.ExecContext(db.Ctx, `
		UPDATE file SET
			path = ?, name = ?, size = ?,
			title = ?, creator = ?, subject = ?, publisher = ?,
			date_modified = ?, date_accessed = ?, hash = ?, inode = ?
		WHERE id = ?`,
		file.Path, filepath.Base(file.Path), stat.Size(),
		file.Title, file.Creator, file.Subject, file.Publisher,
		file.DateModified, dateAccessed, file.Hash, inode,
		file.ID,
	)
	if err != nil {
		return err
	}

	if err := fulltext.FileCreate(db.Ctx, tx, file.ID); err != nil {
		return err
	}
	if err := fulltext.BookmarksCreate(db.Ctx, tx, file.ID); err != nil {
		return err
	}

	return tx.Commit()
}

func UpdateDateAccessed(db *database.Database, file *File) error {
	_, err := db.Db.ExecContext(db.Ctx, `UPDATE file SET date_accessed = ? WHERE id = ?`, time.Now().UTC(), file.ID)
	return err
}

func UpdateMetadata(db *database.Database, file *File) (bool, error) {
	if _, err := os.Stat(file.Path); err != nil {
		return false, err
	}
	update := false

	f := bookFile.File{}
	if err := f.Init(file.Path); err != nil {
		return false, err
	}

	if file.Title.String != f.Title && f.Title != "" {
		file.Title = nullStr(f.Title)
		update = true
	}
	if file.Creator.String != f.Creator && f.Creator != "" {
		file.Creator = nullStr(f.Creator)
		update = true
	}
	if strings.HasSuffix(file.Path, ".epub") && file.Publisher.String != f.Publisher && f.Publisher != "" {
		file.Publisher = nullStr(f.Publisher)
		update = true
	}

	if update {
		return true, Update(db, *file)
	}
	return false, nil
}

func GetCreators(oldCreators string) string {
	var newCreators []string

	oldCreators = strings.ReplaceAll(oldCreators, " and ", ", ")
	oldCreators = strings.ReplaceAll(oldCreators, " MA", "")
	oldCreators = strings.ReplaceAll(oldCreators, " MD", "")
	oldCreators = strings.ReplaceAll(oldCreators, ", Jr", " Jr")
	oldCreators = strings.ReplaceAll(oldCreators, "(EDT)", "")
	oldCreators = strings.ReplaceAll(oldCreators, "MBBS", "")
	oldCreators = strings.ReplaceAll(oldCreators, "PhD", "")
	oldCreators = strings.ReplaceAll(oldCreators, "PHD", "")

	if strings.Contains(oldCreators, ";") {
		academicCreators := util.StringSplitAny(oldCreators, ";")
		for _, c := range academicCreators {
			if strings.Contains(c, ",") {
				parts := strings.Split(c, ",")
				if len(parts) >= 2 {
					parts[0], parts[1] = parts[1], parts[0]
					c = strings.Join(parts, " ")
				}
			}
			if !util.StringContains(newCreators, c) {
				newCreators = append(newCreators, c)
			}
		}
	} else {
		newCreators = util.StringSplitAny(oldCreators, ",&")
	}

	space := regexp.MustCompile(`\s+`)
	for i := range newCreators {
		newCreators[i] = space.ReplaceAllString(strings.TrimSpace(newCreators[i]), " ")
	}
	return strings.Join(util.ArrayRemoveEmpty(newCreators), ", ")
}

func SetCreators(db *database.Database, file *File, newCreators string) error {
	if newCreators == file.Creator.String || newCreators == "" {
		return nil
	}
	newCreators = strings.ReplaceAll(newCreators, " and ", ", ")
	calibreMeta := "/Applications/calibre.app/Contents/MacOS/ebook-meta"
	if file.Format == 1 && util.FileExists(calibreMeta) {
		if err := exec.Command(calibreMeta, file.Path, "-a", strings.ReplaceAll(newCreators, ",", " & ")).Run(); err != nil {
			return err
		}
		file.Creator = nullStr(newCreators)
		if err := Update(db, *file); err != nil {
			return err
		}
		_ = util.Notification("Creators updated: " + file.Creator.String)
	}
	return nil
}

func UpdateISBN(file *File, isbn string) error {
	isbn = strings.TrimSpace(strings.ReplaceAll(isbn, "-", ""))
	if len(isbn) != 13 {
		return nil
	}
	calibreMeta := "/Applications/calibre.app/Contents/MacOS/ebook-meta"
	if file.Format == 1 && util.FileExists(calibreMeta) {
		if err := exec.Command(calibreMeta, file.Path, "--isbn="+isbn).Run(); err != nil {
			return err
		}
		return util.Notification("ISBN updated: " + isbn)
	}
	return nil
}

func UpdateSubject(db *database.Database, file *File, subject string) error {
	if subject == "" {
		return nil
	}
	s := bookFile.TrimMetadata(strings.Split(strings.ToLower(subject), ","))
	slices.Sort(s)
	s = slices.Compact(s)
	newSubject := strings.Join(s, ", ")
	if newSubject != file.Subject.String {
		file.Subject = nullStr(newSubject)
		return Update(db, *file)
	}
	return nil
}

func UpdateTitle(db *database.Database, file *File, newTitle string) error {
	if newTitle == file.Title.String || newTitle == "" {
		return nil
	}
	calibreMeta := "/Applications/calibre.app/Contents/MacOS/ebook-meta"
	if file.Format == 1 && util.FileExists(calibreMeta) {
		if err := exec.Command(calibreMeta, file.Path, "-t", strings.TrimSpace(newTitle)).Run(); err != nil {
			return err
		}
		file.Title = nullStr(newTitle)
		if err := Update(db, *file); err != nil {
			return err
		}
		_ = util.Notification("Title updated: " + file.Title.String)
	}
	return nil
}


func DeleteFile(db *database.Database, fileID int64) error {
	tx, err := db.Db.BeginTx(db.Ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := fulltext.BookmarksDelete(db.Ctx, tx, fileID); err != nil {
		return err
	}
	if err := fulltext.FileDelete(db.Ctx, tx, fileID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(db.Ctx, `DELETE FROM bookmark WHERE file_id = ?`, fileID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(db.Ctx, `DELETE FROM file WHERE id = ?`, fileID); err != nil {
		return err
	}
	return tx.Commit()
}


func applyRelocatedFile(
	db *database.Database,
	candidate *File,
	newPath string,
	stat os.FileInfo,
	ino sql.NullString,
	ensureHash func() (string, bool),
) (*File, error) {
	_ = util.Notification("File moved: " + candidate.Path)
	candidate.Path = newPath
	candidate.Size = stat.Size()
	candidate.DateModified = stat.ModTime().UTC().Truncate(time.Second)
	if ino.Valid {
		candidate.Inode = ino
	}
	if h, ok := ensureHash(); ok {
		candidate.Hash = h
	}
	if uerr := Update(db, *candidate); uerr != nil {
		return nil, uerr
	}
	return candidate, nil
}

func nullStr(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

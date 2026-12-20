//go:build sqlite3

package database

/*
#cgo CFLAGS: -DSQLITE_ENABLE_STAT4 -DSQLITE_ENABLE_DBSTAT_VTAB -DSQLITE_MAX_EXPR_DEPTH=0
*/
import "C"

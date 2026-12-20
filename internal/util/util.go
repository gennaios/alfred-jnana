package util

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gen2brain/beeep"
)

func FileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

func Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

func FileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func Notification(msg string) error {
	return beeep.Notify("jnana", msg, "")
}

func StringSplitAny(s string, seps string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return strings.ContainsRune(seps, r)
	})
}

func StringContains(slice []string, target string) bool {
	for _, item := range slice {
		if item == target {
			return true
		}
	}
	return false
}

func ArrayRemoveEmpty(slice []string) []string {
	var out []string
	for _, s := range slice {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func StringForSQLite(query string) string {
	terms := strings.Fields(strings.TrimSpace(query))
	if len(terms) == 0 {
		return ""
	}
	var out []string
	for _, term := range terms {
		switch {
		case strings.HasPrefix(term, "-") && len(term) > 1:
			out = append(out, "NOT "+strings.TrimPrefix(term, "-")+"*")
		case term == "AND" || term == "OR" || term == "NOT" || term == "and" || term == "or" || term == "not":
			out = append(out, strings.ToUpper(term))
		case strings.ContainsAny(term, ".-"):
			out = append(out, `"`+term+`"*`)
		default:
			out = append(out, term+"*")
		}
	}
	return fmt.Sprint(strings.Join(out, " "))
}

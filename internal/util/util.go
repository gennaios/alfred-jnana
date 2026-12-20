package util

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

// ICloudPlaceholderPath returns the macOS iCloud Drive placeholder path
// (<dir>/.<filename>.icloud) if path lives under Library/Mobile Documents.
func ICloudPlaceholderPath(path string) string {
	if !strings.Contains(path, "Library/Mobile Documents") {
		return ""
	}
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	if base == "" || strings.HasPrefix(base, ".") {
		return ""
	}
	return filepath.Join(dir, "."+base+".icloud")
}

// FileAvailableOrCloud reports whether path exists locally or has an iCloud
// placeholder when offloaded.
func FileAvailableOrCloud(path string) (local bool, offloaded bool) {
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return true, false
	}
	if placeholder := ICloudPlaceholderPath(path); placeholder != "" {
		if info, err := os.Stat(placeholder); err == nil && !info.IsDir() {
			return false, true
		}
	}
	return false, false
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

func sanitizeFTSToken(tok string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '"', '*', ':', '^', '(', ')', '{', '}', '[', ']', '+', '~', '?':
			return -1
		default:
			return r
		}
	}, tok)
	return strings.TrimSpace(cleaned)
}

func isFTSJoinOp(tok string) bool {
	return tok == "AND" || tok == "OR"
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
			neg := sanitizeFTSToken(strings.TrimPrefix(term, "-"))
			if neg != "" {
				esc := strings.ReplaceAll(neg, `"`, `""`)
				out = append(out, `NOT "`+esc+`"*`)
			}
		case term == "AND" || term == "OR" || term == "and" || term == "or":
			op := strings.ToUpper(term)
			if len(out) > 0 && !isFTSJoinOp(out[len(out)-1]) && out[len(out)-1] != "NOT" {
				out = append(out, op)
			}
		case term == "NOT" || term == "not":
			if len(out) == 0 || !isFTSJoinOp(out[len(out)-1]) {
				out = append(out, "NOT")
			}
		default:
			safe := sanitizeFTSToken(term)
			if safe != "" {
				esc := strings.ReplaceAll(safe, `"`, `""`)
				out = append(out, `"`+esc+`"*`)
			}
		}
	}
	// Trim any trailing standalone join or unary NOT operator
	for len(out) > 0 && (isFTSJoinOp(out[len(out)-1]) || out[len(out)-1] == "NOT") {
		out = out[:len(out)-1]
	}
	return fmt.Sprint(strings.Join(out, " "))
}

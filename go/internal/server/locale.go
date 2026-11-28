package server

import (
	"sort"
	"strconv"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

var (
	collMu sync.Mutex
	coll   = collate.New(language.Und)
)

// localeCompare approximates JavaScript's String.prototype.localeCompare (ICU root collation).
func localeCompare(a, b string) int {
	collMu.Lock()
	defer collMu.Unlock()
	return coll.CompareString(a, b)
}

func localeLess(a, b string) bool { return localeCompare(a, b) < 0 }

func itoa(i int) string { return strconv.Itoa(i) }

func sortStrings(s []string) { sort.Strings(s) }

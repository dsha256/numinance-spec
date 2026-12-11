package command

import (
	"strings"
)

// destructiveWords are the words a destructive step is spelled with in the task runners and database tools a template may
// call (rake db:reset, rails db:drop, artisan migrate:fresh, redis-cli flushall, dropdb, prisma migrate reset).
//
//nolint:gochecknoglobals // read-only table
var destructiveWords = map[string]bool{
	"reset": true, "drop": true, "dropdb": true, "truncate": true, "purge": true, "wipe": true, "destroy": true,
	"flushall": true, "flushdb": true, "nuke": true, "fresh": true, "rm": true, "rmdir": true, "shred": true, "mkfs": true,
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return r == ':' || r == '-' || r == '_' || r == '.' || r == '/' || r == '=' || r == ' '
	})
}

// Destructive reports whether a template literal or an allowed ENUM value spells a destructive step: one of its words, split at
// ':', '-', '_', '.', '/', '=' and spaces, is a destructive word. A literal it reports runs only when the template names it in
// destructive_steps; an ENUM value it reports is refused. It errs towards reporting: the owner names a false positive once.
func Destructive(s string) bool {
	for _, w := range words(s) {
		if destructiveWords[w] {
			return true
		}
	}
	return false
}

// DestructiveValue reports whether a slot value is a destructive step. A slot value is data at a fixed position of the
// template, so a test name such as test_reset_password is not refused; a value that is the whole step is: a destructive word,
// or a namespaced task (db:reset, migrate:fresh) one of whose segments is one.
func DestructiveValue(v string) bool {
	l := strings.ToLower(v)
	if destructiveWords[l] {
		return true
	}
	if !strings.Contains(l, ":") || strings.ContainsAny(l, "/.[]=,+ ") {
		return false
	}
	for seg := range strings.SplitSeq(l, ":") {
		for _, w := range strings.FieldsFunc(seg, func(r rune) bool { return r == '-' || r == '_' }) {
			if destructiveWords[w] {
				return true
			}
		}
	}
	return false
}

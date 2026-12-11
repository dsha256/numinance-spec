package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const memoryProposeUsage = `usage: numi memory propose --file FILE [flags]

Checks one repository memory entry and places it, as .numinance/memory/<id>.md, in a checkout that is on a branch of its own,
so that a pull request carries it. Memory changes only by pull request: the command refuses a checkout that is on the base
branch, never commits and never pushes. An entry that names anything but id, created, expires, confirmed and confirmed_by
(a capability, a grant, a policy, a trust class) is invalid, and so is one that confirms itself. Exits 3 when the entry is
invalid and 6 when the checkout is on the base branch.

  --file FILE       the entry: a front matter, then the body
  --repo DIR        the checkout (default .)
  --base BRANCH     the branch pull requests merge into (default main)
  --ttl-days N      the lifetime of an entry in days (default 90, at most 365)
`

// proposeMemory is "numi memory propose": args are the arguments after "propose".
func proposeMemory(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("numi memory propose", flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	file := fl.String("file", "", "")
	repo := fl.String("repo", ".", "")
	base := fl.String("base", "main", "")
	ttlDays := fl.Int("ttl-days", memoryDefaultTTL, "")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprint(stdout, memoryProposeUsage)
			return ExitOK
		}
		_, _ = fmt.Fprintf(stderr, "numi memory propose: %s\n%s", clean(err.Error(), maxMessageRunes), memoryProposeUsage)
		return ExitUsage
	}
	if *file == "" || fl.NArg() != 0 || *base == "" || *ttlDays < 1 || *ttlDays > memoryMaxTTL {
		_, _ = fmt.Fprintf(stderr, "numi memory propose: --file is required, and a lifetime is 1 to %d days\n%s", memoryMaxTTL, memoryProposeUsage)
		return ExitUsage
	}
	name, err := placeMemoryProposal(*repo, *file, *base, time.Duration(*ttlDays)*24*time.Hour, time.Now().UTC())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "numi memory propose: %s\n", printable(err))
		return exitOf(err)
	}
	_, _ = fmt.Fprintf(stdout, "placed %s: commit it on this branch and open a pull request into %s; numi memory list shows it once it merges\n", quote(name), quote(*base))
	return ExitOK
}

// placeMemoryProposal checks the entry in file and writes it under the memory directory of repo, which must be on a branch
// other than base.
func placeMemoryProposal(repo, file, base string, ttl time.Duration, now time.Time) (string, error) {
	b, err := readBounded(file, memoryMaxEntryBytes)
	if err != nil || len(b) > memoryMaxEntryBytes {
		return "", safeErrorf(KindInvalid, "the entry cannot be read, or is over %d bytes", memoryMaxEntryBytes)
	}
	row := parseMemoryRow(memoryRow{File: filepath.Base(file)}, b, ttl, now)
	switch {
	case row.State == "invalid":
		return "", safeErrorf(KindInvalid, "the entry is invalid: %s", row.Reason)
	case row.State == "expired":
		return "", safeErrorf(KindInvalid, "the entry is already expired")
	case row.ConfirmedBy != "":
		return "", safeErrorf(KindInvalid, "a proposal does not confirm itself; a human confirms by a pull request")
	}
	branch, err := currentBranch(repo)
	if err != nil {
		return "", err
	}
	if err := refuseBaseBranch(repo, branch, base); err != nil {
		return "", err
	}
	dir, err := memoryDirForWrite(repo)
	if err != nil {
		return "", err
	}
	name := row.ID + ".md"
	target := filepath.Join(dir, name)
	if st, err := os.Lstat(target); err == nil {
		if !st.Mode().IsRegular() {
			return "", safeErrorf(KindInvalid, "%s is not a regular file", quote(target))
		}
		// An update replaces a regular file; the create below then follows nothing.
		if err := os.Remove(target); err != nil {
			return "", safeErrorf(KindUnavailable, "%s cannot be replaced", quote(target))
		}
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the target is under a directory checked above to hold no link
	if err != nil {
		return "", safeErrorf(KindUnavailable, "%s cannot be written", quote(target))
	}
	_, werr := f.Write(b)
	if cerr := f.Close(); werr != nil || cerr != nil {
		return "", safeErrorf(KindUnavailable, "%s cannot be written", quote(target))
	}
	return name, nil
}

// memoryDirForWrite returns the memory directory of repo, creating it, after checking with Lstat that .numinance and the
// memory directory are real directories: a link there could aim the write at another path of the checkout, a policy
// directory for one.
func memoryDirForWrite(repo string) (string, error) {
	cur := repo
	for _, part := range []string{".numinance", "memory"} {
		cur = filepath.Join(cur, part)
		st, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(cur, 0o750); err != nil {
				return "", safeErrorf(KindUnavailable, "%s cannot be created", quote(cur))
			}
			continue
		}
		if err != nil || !st.IsDir() {
			return "", safeErrorf(KindInvalid, "%s is not a directory", quote(cur))
		}
	}
	return cur, nil
}

// refuseBaseBranch refuses a checkout that is on the base branch the flag names, on main or master, or on the default branch
// the repository records in refs/remotes/origin/HEAD. When that default cannot be read, only a branch of the proposal shape
// (numinance/memory/) is accepted: an unknown default is treated as possibly the checkout's own branch.
func refuseBaseBranch(repo, branch, base string) error {
	deny := func() error {
		return safeErrorf(KindPolicyDenied, "the checkout is on the branch %s, which may be a base branch: memory changes only by pull request, check out a branch of its own first", quote(branch))
	}
	if branch == base || branch == "main" || branch == "master" {
		return deny()
	}
	def := defaultBranch(repo)
	if def == branch {
		return deny()
	}
	if def == "" && !strings.HasPrefix(branch, "numinance/memory/") {
		return safeErrorf(KindPolicyDenied, "the default branch of %s cannot be told and %s is not a numinance/memory/ branch", quote(repo), quote(branch))
	}
	return nil
}

// defaultBranch reads the default branch from the loose refs/remotes/origin/HEAD, a symbolic ref. Packed refs hold no symbolic
// ref, so a repository that only has packed-refs entries for it is reported as unknown.
func defaultBranch(repo string) string {
	b, err := readBounded(filepath.Join(repo, ".git", "refs", "remotes", "origin", "HEAD"), 1024)
	if err != nil {
		return ""
	}
	ref, _ := strings.CutPrefix(strings.TrimSpace(string(b)), "ref: refs/remotes/origin/")
	if ref == strings.TrimSpace(string(b)) {
		return ""
	}
	return ref
}

// currentBranch reads the branch the checkout is on from its HEAD file: no git process is run. A detached HEAD, a missing
// repository and a worktree whose .git is a file are refused, because the branch cannot be told.
func currentBranch(repo string) (string, error) {
	b, err := readBounded(filepath.Join(repo, ".git", "HEAD"), 1024)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", safeErrorf(KindInvalid, "%s is not a git checkout", quote(repo))
		}
		return "", safeErrorf(KindInvalid, "the branch of %s cannot be told", quote(repo))
	}
	ref, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "ref: refs/heads/")
	if !ok || ref == "" {
		return "", safeErrorf(KindInvalid, "the checkout is not on a branch")
	}
	return ref, nil
}

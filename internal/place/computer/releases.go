// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitpast"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/shell"
	"latere.ai/x/wallfacer/internal/place"
)

const tagRefs = "refs/tags"

func (r repository) Tags(ctx context.Context, in string) ([]place.Tag, error) {
	var filter []string
	if in != "" {
		commit, err := r.hashOf(ctx, in)
		if err != nil {
			return nil, err
		}
		filter = []string{"--merged=" + commit}
	}
	// An annotated tag is an object of its own; *objectname is its commit. For a tag on another tag, an
	// older git names that one there.
	const format = "%(refname:strip=2)%00%(objectname)%00%(*objectname)%00%(*objecttype)%00%(creatordate:unix)"
	out, err := gitpast.AskWith(ctx, string(r), tagRefs, slices.Concat([]string{"for-each-ref", "--sort=-creatordate", "--format=" + format}, filter, []string{tagRefs})...)
	if err != nil {
		return nil, fmt.Errorf("list the tags of %s: %w", r, err)
	}
	var tags []place.Tag
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimSpace(line), "\x00")
		if len(fields) != 5 {
			continue
		}
		commit := fields[2]
		if commit == "" {
			commit = fields[1]
		}
		if fields[3] == "tag" {
			tip, err := gitref.Tip(ctx, string(r), tagRefs+"/"+fields[0])
			if err != nil {
				return nil, fmt.Errorf("find the commit of the tag %s of %s: %w", fields[0], r, err)
			}
			commit = tip
		}
		tags = append(tags, place.Tag{Name: fields[0], Commit: commit, At: unix(fields[4])})
	}
	return tags, nil
}

// hashOf returns the commit that a name is at now. What git says about that one can be kept.
func (r repository) hashOf(ctx context.Context, name string) (string, error) {
	if gitref.IsHash(name) {
		return name, nil
	}
	commit, err := gitref.Tip(ctx, string(r), name)
	if err != nil {
		return "", err
	}
	if commit == "" {
		return "", fmt.Errorf("%s has no commit at %s", r, name)
	}
	return commit, nil
}

// revisions are a range as git takes it: the newest commit, and the others with a "^" before them.
func (r repository) revisions(ctx context.Context, of place.Range) ([]string, error) {
	revs := make([]string, 0, 1+len(of.Without))
	for _, name := range slices.Concat([]string{of.To}, of.Without) {
		commit, err := r.hashOf(ctx, name)
		if err != nil {
			return nil, err
		}
		if len(revs) > 0 {
			commit = "^" + commit
		}
		revs = append(revs, commit)
	}
	return revs, nil
}

func (r repository) CommitsIn(ctx context.Context, of place.Range, most int) ([]place.InRange, error) {
	revs, err := r.revisions(ctx, of)
	if err != nil {
		return nil, err
	}
	if len(revs) == 1 { // git looks at everything it may list before it knows this order
		older, err := gitpast.Ask(ctx, string(r), "rev-list", "--first-parent", "--skip="+strconv.Itoa(most), "--max-count=1", revs[0], "--")
		if err != nil {
			return nil, fmt.Errorf("list the commits of %s: %w", r, err)
		}
		if older = strings.TrimSpace(older); older != "" {
			revs = []string{revs[0], "^" + older}
		}
	}
	args := append([]string{"log", "-z", "--topo-order", "--format=%H%x00%P%x00%ct%x00%an%x00%s%x00%b", "--max-count=" + strconv.Itoa(most)}, revs...)
	out, err := gitpast.Ask(ctx, string(r), append(args, "--")...)
	if err != nil {
		return nil, fmt.Errorf("list the commits of %s: %w", r, err)
	}
	var list []place.InRange
	for f := range slices.Chunk(strings.Split(out, "\x00"), 6) {
		if len(f) < 6 {
			break // what follows the last commit
		}
		list = append(list, place.InRange{Hash: strings.TrimSpace(f[0]), Parents: strings.Fields(f[1]), At: unix(f[2]), Author: f[3], Subject: f[4], Body: strings.TrimSpace(f[5])})
	}
	return list, nil
}

func (r repository) CountIn(ctx context.Context, of place.Range) (int, error) {
	revs, err := r.revisions(ctx, of)
	if err != nil {
		return 0, err
	}
	out, err := gitpast.Ask(ctx, string(r), append(append([]string{"rev-list", "--count"}, revs...), "--")...)
	if err != nil {
		return 0, fmt.Errorf("count the commits of %s: %w", r, err)
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

func unix(s string) time.Time {
	seconds, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

func (r repository) TagsWith(ctx context.Context, tags []string, commits ...string) (map[string]string, error) {
	with := map[string]string{}
	if len(tags) == 0 || len(commits) == 0 {
		return with, nil
	}
	args := []string{"name-rev", "--name-only"}
	for _, tag := range tags {
		args = append(args, "--refs="+tagRefs+"/"+tag)
	}
	out, err := gitpast.AskWith(ctx, string(r), tagRefs, append(args, commits...)...)
	if err != nil {
		return nil, fmt.Errorf("find the releases of commits in %s: %w", r, err)
	}
	for i, name := range strings.Split(out, "\n") {
		// The tag, and the way from it to the commit: tags/v1.2.0~3^2~1.
		tag, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(name), "tags/"), "~")
		tag, _, _ = strings.Cut(tag, "^")
		if tag != "" && tag != "undefined" && i < len(commits) {
			with[commits[i]] = tag
		}
	}
	return with, nil
}

func (r repository) IsTagged(ctx context.Context, tag string) (bool, error) {
	ref := tagRefs + "/" + tag
	if err := r.git(ctx, "check-ref-format", ref); err != nil {
		if ctx.Err() != nil {
			return false, err // git was stopped, which says nothing of the name
		}
		return false, place.ErrTagName
	}
	return r.git(ctx, "rev-parse", "--verify", "--quiet", ref) == nil, nil
}

func (r repository) git(ctx context.Context, args ...string) error {
	return cmdexec.Git(string(r), args...).WithContext(ctx).Run()
}

func (r repository) IsAt(ctx context.Context, branch, commit string) (bool, error) {
	if on, err := gitref.Branch(ctx, string(r)); err != nil || on != branch {
		return false, err
	}
	head, err := cmdexec.Git(string(r), "rev-parse", "HEAD").WithContext(ctx).Output()
	if err != nil {
		return false, fmt.Errorf("read the commit of %s: %w", r, err)
	}
	changes, err := cmdexec.Git(string(r), "status", "--porcelain", "--untracked-files=no").WithContext(ctx).Output()
	if err != nil {
		return false, fmt.Errorf("read the changes of %s: %w", r, err)
	}
	return head == commit && changes == "", nil
}

func (r repository) MakeTag(ctx context.Context, tag, commit, message string) error {
	out, err := cmdexec.Git(string(r), "tag", "--annotate", "--cleanup=whitespace", "--message="+message, tag, commit).WithContext(ctx).Combined()
	if err != nil {
		return fmt.Errorf("make the tag %s: %w: %s", tag, err, out)
	}
	if !gitorigin.IsSet(ctx, string(r)) {
		return nil
	}
	ref := tagRefs + "/" + tag
	made, err := cmdexec.Git(string(r), "rev-parse", ref).WithContext(ctx).Output()
	if err != nil {
		return fmt.Errorf("read the tag %s: %w", tag, err)
	}
	if err := gitremote.Push(ctx, string(r), ref); err != nil {
		// Also when ctx has ended. If the remote took the tag and only the answer
		// was lost, the next fetch brings it back.
		return errors.Join(refused(err), r.git(context.WithoutCancel(ctx), "update-ref", "-d", ref, made))
	}
	return nil
}

func (r repository) Release(ctx context.Context, command string) (string, error) {
	return shell.Run(ctx, string(r), command)
}

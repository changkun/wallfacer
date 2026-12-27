// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"testing"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/speccomment"
)

const publicRepo = "github.com/acme/website"

// claiming is the manifest of somebody who has a folder with the address of testRepo, which
// its host does not let them read. They can read publicRepo.
func claiming(id string) Manifest {
	return NewManifest(id, "v1", []WorkspaceRef{{Remote: testRepo}, {Remote: publicRepo, Readable: true}}, []string{"comments"})
}

func opOverTheWire(ev speccomment.Event) speccomment.Event {
	ev.Type = FrameSpecComment
	return ev
}

// expectOnly reads the next event, which is about publicRepo and has no thread.
func expectOnly(t *testing.T, conn *websocket.Conn, when string) {
	t.Helper()
	if ev := readEvent(t, conn); ev.Op != speccomment.OpSync || ev.Repo != publicRepo || len(ev.Threads) != 0 {
		t.Errorf("%s, a person who cannot read the repository gets %+v", when, ev)
	}
}

// A comment quotes the text it is about. So it goes to those who can read the repository, and
// an address in a folder does not say that.
func TestCoordinator_CommentsAreForWhoCanReadTheCode(t *testing.T) {
	url, _, store := commentHarness(t, member)
	reader, other := dial(t, url), dial(t, url)
	defer closeConn(reader)
	defer closeConn(other)
	writeFrame(t, reader, servingManifest(testRepo))
	readEvent(t, reader)
	writeFrame(t, reader, opOverTheWire(createEvent("specs/x.md", "secret", "")))
	thread := readEvent(t, reader).Thread.ID

	writeFrame(t, other, claiming("inst_b"))
	expectOnly(t, other, "after the connect")

	// Nor can they write there, also when they know what a thread is called and say that it
	// is one of a repository that they can read.
	reply := replyTo(thread, "let me in")
	resolve := onThread(speccomment.OpResolve, thread)
	for _, repo := range []string{testRepo, publicRepo} {
		reply.Repo, resolve.Repo = repo, repo
		writeFrame(t, other, opOverTheWire(reply))
		writeFrame(t, other, opOverTheWire(resolve))
	}
	writeFrame(t, other, opOverTheWire(createEvent("specs/x.md", "let me in", "")))
	writeFrame(t, other, claiming("inst_b"))
	expectOnly(t, other, "after writing")
	threads, err := store.ThreadsForRepo(t.Context(), "org_1", testRepo)
	if err != nil || len(threads) != 1 || len(threads[0].Comments) != 1 || threads[0].Resolved {
		t.Errorf("there is %+v (%v), want the first comment only", threads, err)
	}
}

// The host can stop to let somebody read. From the next manifest on, nothing goes to them.
func TestCoordinator_CommentsEndWithTheAccess(t *testing.T) {
	url, _, _ := commentHarness(t, member)
	reader, other := dial(t, url), dial(t, url)
	defer closeConn(reader)
	defer closeConn(other)
	writeFrame(t, reader, servingManifest(testRepo))
	readEvent(t, reader)
	before := servingManifest(testRepo)
	before.InstanceID = "inst_b"
	writeFrame(t, other, before)
	readEvent(t, other)

	writeFrame(t, other, claiming("inst_b"))
	expectOnly(t, other, "after the access has ended")
	writeFrame(t, reader, opOverTheWire(createEvent("specs/x.md", "secret", "")))
	readEvent(t, reader)
	writeFrame(t, other, claiming("inst_b"))
	expectOnly(t, other, "after a new comment")
}

// The ID of an instance is what the instance says. Whoever connects with that of another one
// does not get what the other one can read.
func TestCoordinator_AnotherInstanceWithTheSameID(t *testing.T) {
	url, _, _ := commentHarness(t, member)
	reader, other := dial(t, url), dial(t, url)
	defer closeConn(reader)
	defer closeConn(other)
	same := claiming(servingManifest().InstanceID)
	writeFrame(t, reader, servingManifest(testRepo))
	readEvent(t, reader)
	writeFrame(t, other, same)
	expectOnly(t, other, "after the connect")

	writeFrame(t, reader, servingManifest(testRepo))
	if ev := readEvent(t, reader); ev.Repo != testRepo {
		t.Errorf("the first instance gets %+v", ev)
	}
	writeFrame(t, reader, opOverTheWire(createEvent("specs/x.md", "secret", "")))
	writeFrame(t, reader, servingManifest(testRepo))
	if ev := readEvent(t, reader); ev.Op != speccomment.OpSync || len(ev.Threads) != 1 || ev.Threads[0].AuthorSub != member.Sub {
		t.Errorf("the comment of the first instance is %+v", ev)
	}
	writeFrame(t, other, same)
	expectOnly(t, other, "after the first one has changed what it says")
}

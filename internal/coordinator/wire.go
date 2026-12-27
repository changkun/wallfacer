// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package coordinator implements the coordination plane: what `wallfacer web`
// runs, and signed-in local wallfacer instances connect to over a single
// outbound WebSocket to share spec comments.
//
// This file defines the wire contract shared by the accept side (the
// coordinator) and the dial side (the local instance client). See
// specs/cloud/latere-integration/coordination-plane/connection-and-presence/connection.md
// for the design.
package coordinator

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Path is where an instance connects at a server.
const Path = "/api/coordination/ws"

// Address returns where an instance connects at a server, whose own address
// begins with http:// or https://.
func Address(server string) string { return "ws" + strings.TrimPrefix(server, "http") + Path }

// Frame type discriminators. Every frame on the connection is a JSON object
// whose "type" selects the payload. A peer ignores a type it does not know, so
// a newer one does not break an older one.
const (
	FrameManifest    = "manifest"
	FrameSpecComment = "spec-comment" // bidirectional comment event
	FrameWork        = "work"         // what an instance shows of a workspace, see SharedWork
	FrameRemark      = "remark"       // to an instance: what a member says about a task, see TaskRemark
	FrameRemarkTaken = "remark-taken" // from an instance: what became of it, see RemarkTaken
)

// Envelope is the minimal shape decoded first to dispatch on Type. The
// remaining bytes are decoded into the concrete payload by the capability that
// owns the frame type.
type Envelope struct {
	Type string         `json:"type"`
	Raw  jsontext.Value `json:"-"`
}

// DecodeEnvelope reads the type discriminator and retains the raw bytes for a
// second, payload-specific decode. An empty type is an error; an unknown but
// non-empty type is the caller's concern (the dispatcher ignores it with a
// warning rather than dropping the connection).
func DecodeEnvelope(b []byte) (Envelope, error) {
	var e struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(b, &e, jsonopt.Read); err != nil {
		return Envelope{}, fmt.Errorf("decode envelope: %w", err)
	}
	if e.Type == "" {
		return Envelope{}, fmt.Errorf("frame has no type")
	}
	return Envelope{Type: e.Type, Raw: append(jsontext.Value(nil), b...)}, nil
}

// Manifest is the first frame an instance sends after the handshake. It carries
// only registration metadata. Crucially, it does NOT carry the principal or
// org: the coordinator derives those from the validated JWT so a client cannot
// claim another principal.
type Manifest struct {
	Type         string         `json:"type"` // always FrameManifest
	InstanceID   string         `json:"instance_id"`
	Version      string         `json:"version"`
	Workspaces   []WorkspaceRef `json:"workspaces"`
	Capabilities []string       `json:"capabilities"`
}

// WorkspaceRef names a repository that an instance has in one of its workspaces, in the
// form of NormalizeRemoteURL.
type WorkspaceRef struct {
	Remote string `json:"remote"`
	// Readable is set when its host lets the person of the instance read it. An instance
	// asks there, because an address in a folder says nothing about that. The first
	// versions did not ask, and do not set it.
	Readable bool `json:"readable,omitzero"`
	// CommentKeys are the keys for the comments that are in the repository, the present one
	// first, see boardkey.Comments. An earlier version does not send them, and an earlier
	// coordinator does not read them. The coordinator keeps only their hashes, and nothing
	// logs them.
	CommentKeys []string `json:"comment_keys,omitempty"`
}

// Principal is the validated identity of a connection, taken from the JWT, never
// from the manifest body. It is the registry key.
type Principal struct {
	Sub   string
	OrgID string
}

// NewManifest builds a manifest frame with the type tag set.
func NewManifest(instanceID, version string, ws []WorkspaceRef, caps []string) Manifest {
	return Manifest{
		Type:         FrameManifest,
		InstanceID:   instanceID,
		Version:      version,
		Workspaces:   ws,
		Capabilities: caps,
	}
}

// Readable returns the repositories that the person of the instance can read. Nothing that
// is about any other one goes to the instance, or to its person.
func (m Manifest) Readable() []string {
	var out []string
	for _, w := range m.Workspaces {
		if w.Remote != "" && w.Readable {
			out = append(out, w.Remote)
		}
	}
	return out
}

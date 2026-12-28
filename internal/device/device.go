// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package device lets other devices of the person use the console, such as their phone.
// Each has a key of its own, which it got for a code that the person showed it, and can
// be shut out again without the others.
package device

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
)

const (
	// codeLasts and codeTries bound what a photograph of a code, or guessing, is worth.
	codeLasts = 10 * time.Minute
	codeTries = 10

	codeLength = 8
	// codeSigns has none that is easily taken for another one.
	codeSigns = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

	// seenEvery is how exact the file knows when a device was here last.
	seenEvery = time.Hour
)

var (
	// ErrCode means that the code is wrong, was used, or has ended.
	ErrCode = errors.New("device: no such code")
	// ErrNotFound means that no device has the ID.
	ErrNotFound = errors.New("device: no such device")
)

// A Device is one that may use the console.
//
//ts:export OtherDevice
type Device struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Added time.Time `json:"added"`
	Seen  time.Time `json:"seen"`
}

// A Code lets one device in, until it ends.
//
//ts:export DeviceCode
type Code struct {
	Code  string    `json:"code"`
	Until time.Time `json:"until"`
}

// kept is the file.
type kept struct {
	// Mark is in the name of the cookie. Browsers keep one for all ports of a host, so
	// that two servers on one computer would take each other's.
	Mark    string  `json:"mark,omitzero"`
	Way     Way     `json:"way,omitzero"`
	Devices []known `json:"devices,omitzero"`
}

type known struct {
	Device
	Hash string `json:"hash"` // of the key
}

// Devices are those that the file at a path knows.
type Devices struct {
	file jsonfile.Kept[kept]

	mu    sync.Mutex
	code  Code
	tries int                  // that the code has left
	here  map[string]*presence // by the ID of the device
}

// presence ends when the device is removed.
type presence struct {
	context.Context
	end context.CancelFunc
}

// Open returns the devices that the file at path knows.
func Open(path string) *Devices {
	return &Devices{file: jsonfile.Kept[kept]{Path: path}, here: map[string]*presence{}}
}

// List returns the devices, the latest first.
func (d *Devices) List() ([]Device, error) {
	now, err := d.file.View()
	list := make([]Device, 0, len(now.Devices))
	for _, one := range slices.Backward(now.Devices) {
		list = append(list, one.Device)
	}
	return list, err
}

// Offer makes a code. The one of before is good no more.
func (d *Devices) Offer() Code {
	signs := make([]byte, codeLength)
	for i := range signs {
		signs[i] = codeSigns[below(len(codeSigns))]
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.code, d.tries = Code{Code: string(signs), Until: time.Now().Add(codeLasts)}, codeTries
	return d.code
}

// below returns a random number from 0 up to and without n, each as likely as the others.
func below(n int) int {
	var one [1]byte
	for {
		_, _ = rand.Read(one[:]) // it never fails
		if v := int(one[0]); v < 256-256%n {
			return v % n
		}
	}
}

// Connect lets a device in for a code, as a person has typed it, and returns the key that
// it has from now on.
func (d *Devices) Connect(code, name string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.isOffered(code) {
		return "", ErrCode
	}
	key, now := rand.Text()+rand.Text(), time.Now()
	err := d.file.Change(func(was kept) (kept, error) {
		if was.Mark == "" {
			was.Mark = strings.ToLower(rand.Text()[:8])
		}
		was.Devices = append(slices.Clone(was.Devices), known{
			ID: strings.ToLower(rand.Text()), Name: name, Added: now, Seen: now, Hash: hashOf(key),
		})
		return was, nil
	})
	if err != nil {
		return "", err
	}
	d.code, d.tries = Code{}, 0
	return key, nil
}

// isOffered reports whether a code lets a device in, and counts the tries.
func (d *Devices) isOffered(typed string) bool {
	if d.tries == 0 || !time.Now().Before(d.code.Until) {
		return false
	}
	typed = strings.Map(func(r rune) rune {
		if strings.ContainsRune(codeSigns, r) {
			return r
		}
		return -1 // what separates the signs
	}, strings.ToUpper(typed))
	if subtle.ConstantTimeCompare([]byte(typed), []byte(d.code.Code)) == 1 {
		return true
	}
	d.tries--
	return false
}

// Cookie is the name of the cookie in which a device keeps its key, or empty while there
// is no device.
func (d *Devices) Cookie() string {
	now, err := d.file.View()
	if err != nil || now.Mark == "" {
		return ""
	}
	return "wallfacer_device_" + now.Mark
}

// Admit reports whether a device has the key, and returns a context that ends when it is
// removed.
func (d *Devices) Admit(key string) (context.Context, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now, err := d.file.View()
	if err != nil {
		logger.Main.Warn("no other device is let in, because their file cannot be read", "error", err)
		return nil, false
	}
	hash := []byte(hashOf(key))
	at := slices.IndexFunc(now.Devices, func(one known) bool { return subtle.ConstantTimeCompare([]byte(one.Hash), hash) == 1 })
	if at < 0 {
		return nil, false
	}
	one := now.Devices[at].Device
	d.see(one)
	if d.here[one.ID] == nil {
		ctx, end := context.WithCancel(context.Background())
		d.here[one.ID] = &presence{ctx, end}
	}
	return d.here[one.ID], true
}

// see notes that a device is here.
func (d *Devices) see(one Device) {
	now := time.Now()
	if now.Sub(one.Seen) < seenEvery {
		return
	}
	err := d.file.Change(func(was kept) (kept, error) {
		was.Devices = slices.Clone(was.Devices)
		for i := range was.Devices {
			if was.Devices[i].ID == one.ID {
				was.Devices[i].Seen = now
			}
		}
		return was, nil
	})
	if err != nil {
		logger.Main.Warn("it was not noted that a device is here", "error", err)
	}
}

// Remove shuts a device out. What it has open ends.
func (d *Devices) Remove(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	err := d.file.Change(func(was kept) (kept, error) {
		left := slices.DeleteFunc(slices.Clone(was.Devices), func(one known) bool { return one.ID == id })
		if len(left) == len(was.Devices) {
			return was, ErrNotFound
		}
		was.Devices = left
		return was, nil
	})
	if err != nil {
		return err
	}
	if p := d.here[id]; p != nil {
		p.end()
		delete(d.here, id)
	}
	return nil
}

func hashOf(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

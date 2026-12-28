// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package device_test

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/device"
)

func connect(t *testing.T, d *device.Devices, name string) string {
	t.Helper()
	key, err := d.Connect(d.Offer().Code, name)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func names(t *testing.T, d *device.Devices) (names []string) {
	t.Helper()
	list, err := d.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range list {
		names = append(names, one.Name)
	}
	return names
}

func TestConnect_LetsADeviceInUntilItIsRemoved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	d := device.Open(path)
	if d.Cookie() != "" {
		t.Error("there is a cookie before there is a device")
	}
	phone, tablet := connect(t, d, "iPhone"), connect(t, d, "iPad")
	if got, want := names(t, d), []string{"iPad", "iPhone"}; !reflect.DeepEqual(got, want) {
		t.Errorf("devices are %q, want %q", got, want)
	}
	raw, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(raw), phone) {
		t.Errorf("the file has the key of a device in it, or cannot be read: %v", err)
	}
	cookie := d.Cookie()
	if !regexp.MustCompile(`^wallfacer_device_[a-z2-7]{8}$`).MatchString(cookie) {
		t.Errorf("the cookie is named %q", cookie)
	}

	// A restart lets nobody go.
	d = device.Open(path)
	if d.Cookie() != cookie {
		t.Errorf("the cookie is named %q now, before %q", d.Cookie(), cookie)
	}
	here, ok := d.Admit(phone)
	if !ok || here.Err() != nil {
		t.Fatalf("the phone is not let in: %v", ok)
	}
	other, ok := d.Admit(tablet)
	if !ok {
		t.Fatal("the tablet is not let in")
	}
	list, err := d.List()
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Remove(list[1].ID); err != nil {
		t.Fatal(err)
	}
	if here.Err() == nil {
		t.Error("what the phone has open goes on")
	}
	if _, ok := d.Admit(phone); ok {
		t.Error("the phone is let in after it was removed")
	}
	if _, ok := d.Admit(tablet); !ok || other.Err() != nil {
		t.Error("the tablet was shut out with the phone")
	}
	if err := d.Remove(list[1].ID); !errors.Is(err, device.ErrNotFound) {
		t.Errorf("remove it again: %v, want ErrNotFound", err)
	}
	for _, key := range []string{"", "x", list[0].ID} {
		if _, ok := d.Admit(key); ok {
			t.Errorf("%q was let in", key)
		}
	}
}

func TestACode_IsForOneDeviceAndTenMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := device.Open(filepath.Join(t.TempDir(), "devices.json"))
		refused := func(when, code string) {
			t.Helper()
			if _, err := d.Connect(code, "iPhone"); !errors.Is(err, device.ErrCode) {
				t.Errorf("%s: %v, want ErrCode", when, err)
			}
		}
		refused("before there is one", "")

		first := d.Offer()
		if !regexp.MustCompile(`^[A-HJKMNP-Z2-9]{8}$`).MatchString(first.Code) || !first.Until.Equal(time.Now().Add(10*time.Minute)) {
			t.Errorf("code %+v, want eight signs for ten minutes", first)
		}
		second := d.Offer()
		refused("one that another has replaced", first.Code)
		// People type it as they like.
		typed := " " + strings.ToLower(second.Code[:4]) + "-" + second.Code[4:] + "\n"
		if _, err := d.Connect(typed, "iPhone"); err != nil {
			t.Errorf("%q: %v", typed, err)
		}
		refused("a second time", second.Code)

		late := d.Offer()
		time.Sleep(10 * time.Minute)
		refused("after ten minutes", late.Code)

		guessed := d.Offer()
		for range 9 {
			refused("a wrong one", "AAAAAAAA"[:7])
		}
		refused("the last wrong one", "")
		refused("after ten wrong ones", guessed.Code)
		if got := names(t, d); len(got) != 1 {
			t.Errorf("devices are %q, want one", got)
		}
	})
}

func TestSeen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "devices.json")
		d := device.Open(path)
		key := connect(t, d, "iPhone")
		seen := func() time.Duration {
			list, err := device.Open(path).List()
			if err != nil {
				t.Fatal(err)
			}
			return list[0].Seen.Sub(list[0].Added)
		}
		time.Sleep(59 * time.Minute)
		d.Admit(key)
		if got := seen(); got != 0 {
			t.Errorf("seen after %s, want the file left alone within an hour", got)
		}
		time.Sleep(time.Minute)
		d.Admit(key)
		if got := seen(); got != time.Hour {
			t.Errorf("seen after %s, want an hour", got)
		}
	})
}

func TestAFileThatCannotBeUsed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := device.Open(path)
	if _, err := d.List(); err == nil {
		t.Error("a broken file is a list without devices")
	}
	if _, err := d.Connect(d.Offer().Code, "iPhone"); err == nil || errors.Is(err, device.ErrCode) {
		t.Errorf("connect: %v, want the reason", err)
	}
	if _, ok := d.Admit("x"); ok || d.Cookie() != "" {
		t.Error("somebody is let in")
	}
}

func addr(t *testing.T, address string) net.Addr {
	t.Helper()
	a, err := net.ResolveTCPAddr("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestWays(t *testing.T) {
	c := device.Computer{Name: "mac.local", Addresses: []netip.Addr{
		netip.MustParseAddr("203.0.113.7"), netip.MustParseAddr("192.168.1.20"), netip.MustParseAddr("100.101.102.103"), netip.MustParseAddr("10.0.0.3"),
	}}
	name := device.Way{By: device.ByName, Address: "http://mac.local:8080"}
	network := device.Way{By: device.ByNetwork, Address: "http://192.168.1.20:8080"}
	tailscale := device.Way{By: device.ByTailscale, Address: "http://100.101.102.103:8080", Encrypted: true}
	for _, tt := range []struct {
		listens string
		want    []device.Way
	}{
		{"0.0.0.0:8080", []device.Way{name, network, tailscale}},
		{"[::]:8080", []device.Way{name, network, tailscale}},
		{"192.168.1.20:8080", []device.Way{network}},
		{"100.101.102.103:8080", []device.Way{tailscale}},
		{"127.0.0.1:8080", nil},
		{"[::1]:8080", nil},
	} {
		if got := c.Ways(addr(t, tt.listens)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("a server at %s: %+v, want %+v", tt.listens, got, tt.want)
		}
	}
	if got := (device.Computer{}).Ways(addr(t, "0.0.0.0:8080")); len(got) > 0 {
		t.Errorf("without a network: %+v", got)
	}
	if got := c.Ways(&net.UnixAddr{Name: "/tmp/x"}); len(got) > 0 {
		t.Errorf("not over TCP: %+v", got)
	}
}

func TestChoose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	found := []device.Way{{By: device.ByNetwork, Address: "http://192.168.1.20:8080"}, {By: device.ByTailscale, Address: "http://100.101.102.103:8080", Encrypted: true}}
	first := func(found []device.Way) string {
		t.Helper()
		ways, err := device.Open(path).Ways(found)
		if err != nil || len(ways) == 0 {
			t.Fatalf("ways: %+v, %v", ways, err)
		}
		return ways[0].Address
	}
	if got := first(found); got != "http://192.168.1.20:8080" {
		t.Errorf("before a choice: %s", got)
	}
	if err := device.Open(path).Choose(found[1]); err != nil {
		t.Fatal(err)
	}
	// The number that Tailscale gives can be another one later.
	if got := first([]device.Way{found[0], {By: device.ByTailscale, Address: "http://100.9.9.9:8080"}}); got != "http://100.9.9.9:8080" {
		t.Errorf("after a choice: %s", got)
	}
	// What is not there now is not used, and comes back.
	if got := first(found[:1]); got != "http://192.168.1.20:8080" {
		t.Errorf("without what was chosen: %s", got)
	}

	own, err := device.Own(" https://board.example.com/ ")
	if err != nil || own != (device.Way{By: device.ByOwn, Address: "https://board.example.com", Encrypted: true}) {
		t.Fatalf("own: %+v, %v", own, err)
	}
	if err := device.Open(path).Choose(own); err != nil {
		t.Fatal(err)
	}
	if got := first(found); got != own.Address {
		t.Errorf("after an own one: %s", got)
	}
	if got := first(nil); got != own.Address {
		t.Errorf("on this computer alone: %s", got)
	}
	for _, wrong := range []string{"", "board.example.com", "ftp://example.com", "https://", "https://me@example.com", "https://example.com/board", "https://example.com?x=1", "https://example.com#x", "://"} {
		if way, err := device.Own(wrong); !errors.Is(err, device.ErrAddress) {
			t.Errorf("%q: %+v, %v, want ErrAddress", wrong, way, err)
		}
	}
}

// TestThisComputer holds only what is true wherever the test runs.
func TestThisComputer(t *testing.T) {
	c := device.ThisComputer()
	if c.Name != "" && !strings.HasSuffix(c.Name, ".local") {
		t.Errorf("the name %q is not one of the network", c.Name)
	}
	for _, a := range c.Addresses {
		if !a.Is4() || a.IsLoopback() {
			t.Errorf("others cannot reach %s", a)
		}
	}
}

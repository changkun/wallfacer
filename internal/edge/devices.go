// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/device"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failDeviceCode = failure.New(http.StatusForbidden, "device_code_wrong",
		"This code is wrong or has expired. Create a new one in the settings on your computer.")
	failDeviceNotFound = failure.New(http.StatusNotFound, "device_not_found",
		"This device is no longer connected.")
	failDevicesNotRead = failure.New(http.StatusInternalServerError, "devices_not_read",
		"The devices could not be loaded. See the server log.")
	failDevicesNotSaved = failure.New(http.StatusInternalServerError, "devices_not_saved",
		"The change could not be saved. See the server log.")
	failDeviceAddress = failure.New(http.StatusBadRequest, "device_address_wrong",
		"Enter a server address such as https://wallfacer.example.com, without a path.")
)

// cookieLasts is how long a browser keeps the key of a device; none keeps it longer.
const cookieLasts = 400 * 24 * time.Hour

// deviceRoutes answers the console about the other devices of the person.
type deviceRoutes struct {
	known *device.Devices
	// at is where the server listens.
	at       net.Addr
	commands Commands
}

// otherDevices is what the settings show of them.
//
//ts:export OtherDevices
type otherDevices struct {
	Devices []device.Device `json:"devices"`
	// Ways are the addresses under which a device may find this computer. The first is
	// the one that is used.
	Ways []device.Way `json:"ways"`
	// Command starts the server so that others reach it. It is absent when they can now.
	Command string `json:"command,omitempty"`
}

func (d deviceRoutes) List(w http.ResponseWriter, r *http.Request) {
	list, err := d.known.List()
	ways, wrong := d.ways()
	if err := errors.Join(err, wrong); err != nil {
		failDevicesNotRead.Answer(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, otherDevices{Devices: list, Ways: ways, Command: d.onNetwork()})
}

// onNetwork returns the command that starts the server so that others reach it, and nothing for
// one that they reach already.
func (d deviceRoutes) onNetwork() string {
	tcp, ok := d.at.(*net.TCPAddr)
	if !ok || !tcp.IP.IsLoopback() || d.commands == nil {
		return ""
	}
	return d.commands.OnNetwork(tcp.Port)
}

func (d deviceRoutes) ways() ([]device.Way, error) {
	return d.known.Ways(device.ThisComputer().Ways(d.at))
}

// Choose keeps under which address the devices find this computer.
func (d deviceRoutes) Choose(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		By      device.By `json:"by"`
		Address string    `json:"address"`
	}](w, r)
	if !ok {
		return
	}
	way := device.Way{By: req.By}
	if req.By == device.ByOwn {
		var err error
		if way, err = device.Own(req.Address); err != nil {
			failDeviceAddress.Answer(w, r, err)
			return
		}
	}
	if err := d.known.Choose(way); err != nil {
		failDevicesNotSaved.Answer(w, r, err)
		return
	}
	d.List(w, r)
}

func (d deviceRoutes) Offer(w http.ResponseWriter, _ *http.Request) {
	reply.JSON(w, http.StatusOK, d.known.Offer())
}

// Connect lets the device that sends r in for a code. It needs no key: the device has none
// yet.
func (d deviceRoutes) Connect(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		Code string `json:"code"`
	}](w, r)
	if !ok {
		return
	}
	name := deviceName(r.UserAgent())
	key, err := d.known.Connect(req.Code, name)
	switch {
	case errors.Is(err, device.ErrCode):
		failDeviceCode.Answer(w, r, err)
		return
	case err != nil:
		failDevicesNotSaved.Answer(w, r, err)
		return
	}
	logger.Main.Info("another device uses this console now", "device", name)
	// No script can read it, and no page of another server can use it.
	http.SetCookie(w, &http.Cookie{
		Name: d.known.Cookie(), Value: key, Path: "/", MaxAge: int(cookieLasts / time.Second),
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: overHTTPS(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (d deviceRoutes) Remove(w http.ResponseWriter, r *http.Request) {
	err := d.known.Remove(r.PathValue("id"))
	switch {
	case errors.Is(err, device.ErrNotFound):
		failDeviceNotFound.Answer(w, r, err)
	case err != nil:
		failDevicesNotSaved.Answer(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// overHTTPS reports whether the browser that sent r has an encrypted connection, here or
// up to a proxy.
func overHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// deviceName says what kind of device a browser runs on, as far as it tells.
func deviceName(userAgent string) string {
	kinds := []struct{ sign, name string }{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Macintosh", "Mac"}, {"Windows", "Windows"}, {"CrOS", "Chromebook"}, {"Linux", "Linux"},
	}
	at := slices.IndexFunc(kinds, func(k struct{ sign, name string }) bool { return strings.Contains(userAgent, k.sign) })
	if at < 0 {
		return "Device"
	}
	return kinds[at].name
}

// admit returns r for a device that has a key, and what ends with it. The request ends
// when the device is shut out, and with it a stream that it reads.
func (d deviceRoutes) admit(r *http.Request) (*http.Request, context.CancelFunc, bool) {
	cookie, err := r.Cookie(d.known.Cookie())
	if err != nil {
		return nil, nil, false
	}
	here, ok := d.known.Admit(cookie.Value)
	if !ok {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(here, cancel) //nolint:contextcheck // the device ends by itself, not with a request
	return r.WithContext(ctx), func() { stop(); cancel() }, true
}

// link returns the address of the page that a notice is about, for a device that is not
// this computer, or empty when there is none.
func (d deviceRoutes) link(n notice.Notice) string {
	list, err := d.known.List()
	if err != nil || len(list) == 0 || n.Path == "" {
		return ""
	}
	ways, err := d.ways()
	if err != nil || len(ways) == 0 {
		return ""
	}
	return ways[0].Address + n.Address()
}

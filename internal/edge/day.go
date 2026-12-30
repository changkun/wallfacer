// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
)

const (
	// dayEvery is how often it is looked whether it is time to tell the person of their
	// day.
	dayEvery = 30 * time.Second
	// dayWaits is how much later they are still told, for a computer that was off.
	dayWaits = 4 * time.Hour
)

// mornings tells the person of their day when they want that, until ctx ends.
func (a agenda) mornings(ctx context.Context) {
	tick := time.NewTicker(dayEvery)
	defer tick.Stop()
	var last time.Time // when it was time last
	for {
		now := time.Now()
		if at := a.core.DayWanted(now); !at.IsZero() && !at.Equal(last) && now.Sub(at) < dayWaits {
			last = at
			if err := a.tellDay(ctx, at, now); err != nil {
				logger.Main.Error("schedule: the person was not told of their day", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// tellDay tells the person of the day that they wanted to hear of at a time, once, and
// says nothing when there is nothing.
func (a agenda) tellDay(ctx context.Context, at, now time.Time) error {
	first, err := a.book.TellDay(at)
	if err != nil || !first {
		return err
	}
	year, month, day := now.Date()
	_, events, _, err := a.book.Read(ctx, now, time.Date(year, month, day+1, 0, 0, 0, 0, now.Location()))
	if err != nil {
		return err
	}
	inbox, err := a.core.Inbox(ctx, now)
	if err != nil {
		return err
	}
	landed, err := a.core.LandedSince(ctx, calendar.Midnight(now).AddDate(0, 0, -1))
	if err != nil {
		return err
	}
	if text := dayText(events, len(inbox.Items), landed, now); text != "" {
		page := "/schedule"
		if len(inbox.Items) > 0 {
			page = "/inbox"
		}
		a.crier.Say(ctx, notice.Notice{Title: "Daily summary", Text: text, Path: page})
	}
	return nil
}

// dayText says in a line what there is on a day, or nothing. events are those that are
// not over, waiting is how much waits for the person, and landed how many tasks have landed since
// yesterday began.
func dayText(events []calendar.PlannedEvent, waiting, landed int, now time.Time) string {
	var parts []string
	if n := len(events); n > 0 {
		part := counted(n, "event", "events")
		if i := slices.IndexFunc(events, func(e calendar.PlannedEvent) bool { return !e.AllDay && !e.Start.Before(now) }); i >= 0 {
			part += map[bool]string{true: " at ", false: ", the next at "}[n == 1] + events[i].Clock()
		}
		parts = append(parts, part)
	}
	if waiting > 0 {
		parts = append(parts, counted(waiting, "thing waits", "things wait")+" for you")
	}
	if landed > 0 {
		parts = append(parts, counted(landed, "task", "tasks")+" merged since yesterday")
	}
	return strings.Join(parts, " · ")
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

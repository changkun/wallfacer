// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strconv"

	"latere.ai/x/wallfacer/internal/analytics"
	"latere.ai/x/wallfacer/internal/failure"
)

var failAnalyticsDays = failure.New(failure.Unprocessable, "analytics_days_invalid",
	"Enter a number of days from 0 to 3650. Use 0 for all time.")

// analyticsDays reads the days parameter of the analytics requests: how many
// days up to and including today are asked for, with 0 for all time.
func analyticsDays(w http.ResponseWriter, r *http.Request, absent int) (days int, ok bool) {
	v := r.URL.Query().Get("days")
	if v == "" {
		return absent, true
	}
	days, err := strconv.Atoi(v)
	if err != nil || days < 0 || days > 3650 {
		fail(w, r, failAnalyticsDays, nil)
		return 0, false
	}
	return days, true
}

// spent returns what the workspace spent in a period, see SpentIn. It answers the request when it
// returns false.
func (b *Board) spent(w http.ResponseWriter, r *http.Request, p analytics.Period, folder string) (analytics.Report, bool) {
	report, refused := b.SpentIn(r.Context(), p, folder)
	if refused != nil {
		refuse(w, r, refused)
	}
	return report, refused == nil
}

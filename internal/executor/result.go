// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"bytes"
	"encoding/json/v2"
	"io"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// resultWriter passes the output of such an agent on as it comes and adds the
// record of the result as the last line.
type resultWriter struct {
	out    io.Writer
	report harness.Report
	rest   []byte // the beginning of a line whose end has not come yet
	passed bool   // something was written
}

func (w *resultWriter) Write(p []byte) (int, error) {
	w.passed = w.passed || len(p) > 0
	w.rest = append(w.rest, p...)
	for {
		line, rest, found := bytes.Cut(w.rest, []byte("\n"))
		if !found {
			break
		}
		w.report.Line(line)
		w.rest = rest
	}
	return w.out.Write(p)
}

// finish writes the result record. An agent that was cut off may have left its
// last line open.
func (w *resultWriter) finish() {
	if len(w.rest) > 0 {
		w.report.Line(w.rest)
		_, _ = w.out.Write([]byte("\n")) // a stream takes every write
	}
	record, err := json.Marshal(w.report.Result(), jsonopt.Write)
	if err != nil {
		logger.Runner.Error("host backend: write the result of a run", "error", err)
		return
	}
	_, _ = w.out.Write(append(record, '\n')) // a stream takes every write
}

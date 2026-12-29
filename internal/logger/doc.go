// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package logger has one logger for each part of the program: [Main], [Runner],
// [Store] and so on. Every line names the part it comes from.
//
// [Init] chooses the format, "text" for a person or "json" for a machine. A
// server also sends its log to the trace collector. It gives the handler of
// [NewFormatHandler] to otel.Bootstrap as Config.Stdout, and the logger that it
// gets back to [Adopt]:
//
//	base, shutdown, err := otel.Bootstrap(ctx, otel.Config{
//		ServiceName: "wallfacer",
//		Stdout:      logger.NewFormatHandler(format, level),
//	})
//	logger.Adopt(base)
//
// What is printed is the same either way.
package logger

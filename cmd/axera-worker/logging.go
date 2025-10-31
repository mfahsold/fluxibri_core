// SPDX-FileCopyrightText: 2024 Axel Springer SE
//
// SPDX-License-Identifier: MIT

package main

import (
	"log/slog"
	"os"
)

func setupLogger() {
	handler := slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level:     slog.LevelDebug,
		AddSource: true,
	})
	logger := slog.New(handler)
	slog.SetDefault(logger)
}

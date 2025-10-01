//go:build !embed_grpc

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

// This stub avoids build errors ("build constraints exclude all Go files")
// when building or testing the repo without the embed_grpc tag. The real
// server implementation lives in main.go behind the embed_grpc build tag.

func main() {}


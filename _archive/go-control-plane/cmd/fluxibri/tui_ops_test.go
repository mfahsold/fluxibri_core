// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestWriteKeyToPTYEncodings(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		msg  tea.KeyMsg
		want []byte
	}{
		{name: "Rune", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}, want: []byte("a")},
		{name: "Enter", msg: tea.KeyMsg{Type: tea.KeyEnter}, want: []byte("\n")},
		{name: "Backspace", msg: tea.KeyMsg{Type: tea.KeyBackspace}, want: []byte{0x7f}},
		{name: "Tab", msg: tea.KeyMsg{Type: tea.KeyTab}, want: []byte("\t")},
		{name: "ArrowUp", msg: tea.KeyMsg{Type: tea.KeyUp}, want: []byte("\x1b[A")},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			if err := writeKeyToPTY(&buf, tc.msg); err != nil {
				t.Fatalf("writeKeyToPTY error: %v", err)
			}
			if !bytes.Equal(buf.Bytes(), tc.want) {
				t.Fatalf("unexpected bytes: want %q, got %q", tc.want, buf.Bytes())
			}
		})
	}
}

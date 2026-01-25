// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os/exec"
	"strings"
	"sync"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/viper"
)

// Unified styles for all Bubble Tea screens
var (
	titleStyle     = lipgloss.NewStyle().Margin(1, 2).Bold(true)
	headerStyle    = lipgloss.NewStyle().Bold(true).Margin(1, 0)
	stepTitleStyle = lipgloss.NewStyle().Bold(true)
	doneStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))  // green
	errorStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))   // red
	runningStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("226")) // yellow
	faintStyle     = lipgloss.NewStyle().Faint(true)
	keyStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
	hintStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	hudStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("45")).Bold(true)
	// Scrollbar styles
	scrollTrackStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))           // gray track
	scrollThumbStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("63")).Bold(true) // blue thumb
)

// keysLegend renders a compact legend like: [Tab] next • [Shift+Tab] prev • ...
func keysLegend(pairs ...string) string {
	if len(pairs)%2 != 0 {
		return ""
	}
	items := make([]string, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		items = append(items, keyStyle.Render("["+pairs[i]+"]")+" "+pairs[i+1])
	}
	return hintStyle.Render(strings.Join(items, "  •  "))
}

// renderScreen composes a standard header/body/footer layout with a legend.
func renderScreen(title, body string, pairs ...string) string {
	var b strings.Builder
	if title != "" {
		b.WriteString(titleStyle.Render(title))
		b.WriteString("\n")
	}
	b.WriteString(body)
	if len(pairs) > 0 {
		b.WriteString("\n")
		b.WriteString(keysLegend(pairs...))
	}
	b.WriteString("\n")
	return b.String()
}

// defaultLegend returns default key legends for common screen types.
// Types: "menu", "form", "confirm", "logs", "progress".
func defaultLegend(screen string) []string {
	switch screen {
	case "menu":
		return []string{"Enter", "select", "q/Esc", "back"}
	case "form":
		return []string{"Tab", "next", "Shift+Tab", "prev", "\u2190/\u2192", "change", "Space", "toggle", "Enter", "save", "q/Esc", "back"}
	case "confirm":
		return []string{"y/Enter", "back", "n", "stay", "q/Esc", "back"}
	case "logs":
		// Simpler legend: scroll keys + quit
		return []string{"\u2191/\u2193", "scroll", "PgUp/PgDn", "page", "Home/End", "edge", "Mouse", "wheel", "q/Esc", "quit"}
	case "progress":
		return []string{"q/Esc", "abort"}
	default:
		return []string{"q/Esc", "back"}
	}
}

// renderViewportWithScrollbar renders a viewport with a 1‑char scrollbar.
// Uses the viewport’s own line counts so callers don’t need to pass content.
func renderViewportWithScrollbar(vp viewport.Model) string {
	left := vp.View()
	h := vp.Height
	if h <= 0 {
		return left
	}
	total := vp.TotalLineCount()
	if total < 1 {
		total = 1
	}
	visible := vp.VisibleLineCount()
	if visible < 1 {
		visible = 1
	}
	if visible > h {
		visible = h
	}
	// Thumb size proportional to visible/total; at least 1 row
	thumbHeight := h * visible / total
	if thumbHeight < 1 {
		thumbHeight = 1
	}
	if thumbHeight > h {
		thumbHeight = h
	}
	// Thumb position based on YOffset
	thumbTop := 0
	if total > visible {
		thumbTop = (vp.YOffset * (h - thumbHeight)) / (total - visible)
	}
	// Build vertical bar
	var bar strings.Builder
	for i := 0; i < h; i++ {
		if i >= thumbTop && i < thumbTop+thumbHeight {
			bar.WriteString(scrollThumbStyle.Render("█"))
		} else {
			bar.WriteString(scrollTrackStyle.Render("│"))
		}
		if i < h-1 {
			bar.WriteString("\n")
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", bar.String())
}

// renderViewportAuto selects a safe rendering path for the viewport depending on env.
// If FLUXIBRI_TUI_NO_SCROLLBAR=1, skip the custom scrollbar and use the
// viewport's own View() only. This avoids additional lipgloss composition and
// provides a conservative fallback on terminals/toolchains where complex ANSI
// wrapping is problematic.
func renderViewportAuto(vp viewport.Model) string {
	if strings.TrimSpace(viper.GetString("FLUXIBRI_TUI_NO_SCROLLBAR")) == "1" {
		return vp.View()
	}
	return renderViewportWithScrollbar(vp)
}

// Version helpers for footer
var (
	verOnce sync.Once
	verStr  string
)

func versionString() string {
	verOnce.Do(func() {
		// Prefer explicit env (can be set by build pipeline)
		if v := viper.GetString("FLUXIBRI_VERSION"); v != "" {
			verStr = v
			return
		}
		if t := strings.TrimSpace(viper.GetString("TAG")); t != "" {
			verStr = t
			return
		}
		// Best-effort: git short sha
		if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
			s := strings.TrimSpace(string(out))
			if s != "" {
				verStr = s
				return
			}
		}
		verStr = "dev"
	})
	return verStr
}

func legendWithVersion(pairs ...string) []string {
	l := append([]string{}, pairs...)
	l = append(l, "Fluxibri", versionString())
	return l
}

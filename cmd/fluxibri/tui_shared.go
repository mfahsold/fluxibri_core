package main

import (
    tea "github.com/charmbracelet/bubbletea"
    "github.com/charmbracelet/bubbles/viewport"
    ptypkg "github.com/creack/pty"
    "os"
)

// applyViewportResize normalizes viewport sizing and forwards the new size
// to an attached PTY so child processes can redraw correctly.
// reserved is the number of terminal rows kept for header/footer outside the viewport.
func applyViewportResize(vp *viewport.Model, ptyF *os.File, msg tea.WindowSizeMsg, reserved int) {
    if msg.Width > 2 {
        vp.Width = msg.Width - 2
    } else {
        vp.Width = msg.Width
    }
    h := msg.Height - reserved
    if h < 1 { h = 1 }
    vp.Height = h
    if ptyF != nil {
        _ = ptypkg.Setsize(ptyF, &ptypkg.Winsize{Rows: uint16(vp.Height), Cols: uint16(vp.Width)})
    }
}

// handleTUIKey standardizes s/i toggles and key forwarding to PTY when input mode is active.
// It returns the potentially updated viewport, mouse and input modes, an optional command,
// and a boolean indicating whether the key was fully handled.
func handleTUIKey(vp viewport.Model, ptyF *os.File, mouseOn, inputOn bool, key tea.KeyMsg) (viewport.Model, bool, bool, tea.Cmd, bool) {
    switch key.String() {
    case "s":
        mouseOn = !mouseOn
        if mouseOn {
            return vp, mouseOn, inputOn, tea.EnableMouseCellMotion, true
        }
        return vp, mouseOn, inputOn, tea.DisableMouse, true
    case "i":
        inputOn = !inputOn
        return vp, mouseOn, inputOn, nil, true
    }
    if inputOn && ptyF != nil {
        _ = writeKeyToPTY(ptyF, key)
        return vp, mouseOn, inputOn, nil, true
    }
    // Delegate to viewport for scrolling and other keys
    var vcmd tea.Cmd
    vp, vcmd = vp.Update(key)
    return vp, mouseOn, inputOn, vcmd, true
}

// handleSimpleScrollKeys provides a minimal handler: toggle mouse with 's' and
// delegate all other keys to the viewport for scrolling. No PTY passthrough.
func handleSimpleScrollKeys(vp viewport.Model, mouseOn bool, key tea.KeyMsg) (viewport.Model, bool, tea.Cmd) {
    switch key.String() {
    case "s":
        mouseOn = !mouseOn
        if mouseOn {
            return vp, mouseOn, tea.EnableMouseCellMotion
        }
        return vp, mouseOn, tea.DisableMouse
    }
    var vcmd tea.Cmd
    vp, vcmd = vp.Update(key)
    return vp, mouseOn, vcmd
}

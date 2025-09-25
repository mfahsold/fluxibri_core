// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
    "bytes"
    "flag"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "time"
)

func main() {
    dev := flag.String("device", "", "ffmpeg -hwaccel device (cuda|vaapi|qsv|none)")
    flag.Usage = func() {
        fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [--device=cuda|vaapi|qsv] <video>\n", filepath.Base(os.Args[0]))
        flag.PrintDefaults()
    }
    flag.Parse()
    if flag.NArg() < 1 {
        flag.Usage()
        os.Exit(2)
    }
    video := flag.Arg(0)
    // Count frames with ffprobe (best effort)
    frames, _ := ffprobeCount(video)
    // Decode to null
    start := time.Now()
    if err := ffmpegNull(*dev, video); err != nil {
        fmt.Fprintf(os.Stderr, "ffmpeg failed: %v\n", err)
        os.Exit(1)
    }
    dur := time.Since(start)
    fps := 0.0
    if frames > 0 && dur > 0 {
        fps = float64(frames) / dur.Seconds()
    }
    fmt.Printf("decode time=%0.3fs frames=%d fps=%0.1f\n", dur.Seconds(), frames, fps)
}

func ffprobeCount(path string) (int, error) {
    cmd := exec.Command("ffprobe", "-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries", "stream=nb_read_frames", "-of", "default=nokey=1:noprint_wrappers=1", path)
    out, err := cmd.Output()
    if err != nil {
        return 0, err
    }
    s := strings.TrimSpace(string(out))
    var n int
    fmt.Sscanf(s, "%d", &n)
    return n, nil
}

func ffmpegNull(device, path string) error {
    args := []string{"-hide_banner", "-loglevel", "error"}
    if device != "" && device != "none" {
        args = append(args, "-hwaccel", device)
    }
    args = append(args, "-i", path, "-f", "null", "-")
    var stderr bytes.Buffer
    cmd := exec.Command("ffmpeg", args...)
    cmd.Stderr = &stderr
    if err := cmd.Run(); err != nil {
        return fmt.Errorf("%v: %s", err, stderr.String())
    }
    return nil
}


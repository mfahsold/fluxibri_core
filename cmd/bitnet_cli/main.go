package main

import (
    "bufio"
    "flag"
    "fmt"
    "io"
    "os"
    "strings"
    "time"

    bnet "github.com/mfahsold/llm_local/pkg/bitnet"
)

func readPrompt(stdinMode bool, promptFlag string) (string, error) {
    if promptFlag != "" && !stdinMode {
        return promptFlag, nil
    }
    // stdin mode or prompt missing
    var sb strings.Builder
    r := bufio.NewReader(os.Stdin)
    for {
        line, err := r.ReadString('\n')
        sb.WriteString(line)
        if err == io.EOF {
            break
        }
        if err != nil {
            return "", err
        }
    }
    return sb.String(), nil
}

func streamFallback(prompt string, chunk int, delay time.Duration) {
    // minimal echo-style streaming so external integration works without -tags=bitnet
    out := bufio.NewWriter(os.Stdout)
    defer out.Flush()
    _, _ = fmt.Fprintln(out, "[bitnet-cli] (fallback)")
    if prompt == "" {
        _, _ = fmt.Fprintln(out, "<empty>")
        return
    }
    runeSlice := []rune(prompt)
    for i := 0; i < len(runeSlice); i += chunk {
        end := i + chunk
        if end > len(runeSlice) {
            end = len(runeSlice)
        }
        _, _ = fmt.Fprintln(out, string(runeSlice[i:end]))
        if delay > 0 {
            time.Sleep(delay)
        }
    }
}

func main() {
    model := flag.String("model", os.Getenv("SMALL_MODEL_PATH"), "Path to model (stub uses presence only)")
    prompt := flag.String("prompt", "", "Prompt text (use with --stdin=0)")
    stdinMode := flag.Bool("stdin", strings.TrimSpace(os.Getenv("BITNET_STDIN")) == "1", "Read prompt from STDIN")
    chunk := flag.Int("chunk", 16, "Fallback chunk size when native bitnet is unavailable")
    delayMs := flag.Int("delay_ms", 0, "Optional per-chunk delay for fallback mode")
    flag.Parse()

    text, err := readPrompt(*stdinMode, *prompt)
    if err != nil {
        fmt.Fprintln(os.Stderr, "read prompt:", err)
        os.Exit(2)
    }

    if *model == "" {
        // Keep behavior consistent with llm_service: require a model path
        fmt.Fprintln(os.Stderr, "model path not specified; set --model or SMALL_MODEL_PATH")
        os.Exit(2)
    }

    // Try native bitnet first
    if ctx, err := bnet.Init(*model); err == nil && ctx != nil {
        defer ctx.Close()
        w := bufio.NewWriter(os.Stdout)
        defer w.Flush()
        cb := func(tok string) bool {
            _, _ = fmt.Fprintln(w, tok)
            return true
        }
        if err := ctx.Generate(text, cb); err != nil {
            fmt.Fprintln(os.Stderr, "bitnet generate:", err)
            os.Exit(1)
        }
        return
    }

    // Fallback echo streamer so external mode works without -tags=bitnet
    streamFallback(text, *chunk, time.Duration(*delayMs)*time.Millisecond)
}


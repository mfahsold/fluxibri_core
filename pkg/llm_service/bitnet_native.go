//go:build bitnet

package llm_service

import (
    "bufio"
    "fmt"
    "os"
    "os/exec"
    "strings"

    bnet "github.com/mfahsold/llm_local/pkg/bitnet"
)

// bitnetService wraps either an underlying llama Service (CPU path) or an
// external BitNet CLI when BITNET_CLI is set. This keeps the CPU-first
// workflow usable while we wire a native bitnet.cpp binding.
type bitnetService struct {
    Service        // optional fallback (llama CPU)
    cli   string   // optional external CLI path
    ctx   *bnet.Context // native context when cli == ""
}

// NewBitNetService loads the CPU-friendly BitNet backend.
// Behaviour:
// - When BITNET_CLI is set: use external executable (streams stdout).
// - Otherwise: fallback to llama.cpp CPU path (already optimized for CPU).
// TODO: replace with native bitnet.cpp wrapper and proper model loader.
func NewBitNetService(path string) (Service, error) {
    if cli := os.Getenv("BITNET_CLI"); cli != "" {
        return &bitnetService{cli: cli}, nil
    }
    if path == "" {
        return nil, fmt.Errorf("model path not specified; set SMALL_MODEL_PATH")
    }
    // Try native bitnet first.
    if ctx, err := bnet.Init(path); err == nil {
        return &bitnetService{ctx: ctx}, nil
    }
    // Fallback to llama CPU if native init failed.
    s, err := NewLLama(path)
    if err != nil {
        return nil, err
    }
    return &bitnetService{Service: s}, nil
}

func (b *bitnetService) Generate(prompt string, _ int, cb func(string) bool) error {
    if b.cli == "" {
        if b.ctx != nil {
            return b.ctx.Generate(prompt, cb)
        }
        // delegate to fallback llama Service
        return b.Service.Generate(prompt, 0, cb)
    }
    // External CLI mode. Convention: bitnet-cli --prompt <text>
    // If the CLI expects stdin, set BITNET_STDIN=1 and we will write the prompt to stdin.
    stdinMode := strings.TrimSpace(os.Getenv("BITNET_STDIN")) == "1"
    var cmd *exec.Cmd
    if stdinMode {
        cmd = exec.Command(b.cli)
    } else {
        cmd = exec.Command(b.cli, "--prompt", prompt)
    }
    cmd.Env = os.Environ()
    stdout, err := cmd.StdoutPipe()
    if err != nil {
        return err
    }
    cmd.Stderr = os.Stderr
    var stdinW *os.File
    if stdinMode {
        stdin, err := cmd.StdinPipe()
        if err != nil {
            return err
        }
        stdinW = stdin.(*os.File)
    }
    if err := cmd.Start(); err != nil {
        return err
    }
    if stdinMode && stdinW != nil {
        _, _ = stdinW.WriteString(prompt)
        _ = stdinW.Close()
    }
    scanner := bufio.NewScanner(stdout)
    scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
    for scanner.Scan() {
        line := scanner.Text()
        if !cb(line + "\n") {
            break
        }
    }
    if err := scanner.Err(); err != nil {
        _ = cmd.Process.Kill()
        _ = cmd.Wait()
        return err
    }
    return cmd.Wait()
}

func (b *bitnetService) Embed(string) ([]float64, error) {
    if b.cli == "" && b.Service != nil {
        return b.Service.Embed("")
    }
    return nil, fmt.Errorf("bitnet: embedding not implemented")
}

func (b *bitnetService) Close() error {
    if b.ctx != nil {
        b.ctx.Close()
        b.ctx = nil
    }
    if b.Service != nil {
        return b.Service.Close()
    }
    return nil
}

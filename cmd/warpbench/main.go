package main

import (
    "bufio"
    "encoding/csv"
    "encoding/json"
    "errors"
    "flag"
    "fmt"
    "io"
    "math"
    "math/rand"
    "context"
    "os"
    "sort"
    "strings"
    "time"

    "github.com/mfahsold/llm_local/pkg/memvid"
    "github.com/mfahsold/llm_local/pkg/warpstore"
)
import "path/filepath"
import (
    pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

type vec []float32

func l2(a, b vec) float64 {
    var s float64
    for i := range a {
        d := float64(a[i]-b[i])
        s += d * d
    }
    return math.Sqrt(s)
}

func topKBruteForce(q vec, embeds []vec, k int) []int {
    type pair struct{ id int; d float64 }
    arr := make([]pair, len(embeds))
    for i := range embeds {
        arr[i] = pair{id: i, d: l2(q, embeds[i])}
    }
    sort.Slice(arr, func(i, j int) bool { return arr[i].d < arr[j].d })
    if k > len(arr) {
        k = len(arr)
    }
    out := make([]int, k)
    for i := 0; i < k; i++ { out[i] = arr[i].id }
    return out
}

func recallAtK(trueTopK, cand []int) float64 {
    hit := 0
    want := make(map[int]struct{}, len(trueTopK))
    for _, id := range trueTopK { want[id] = struct{}{} }
    for _, id := range cand { if _, ok := want[id]; ok { hit++ } }
    if len(trueTopK) == 0 { return 0 }
    return float64(hit) / float64(len(trueTopK))
}

func genClustered(n, dim, clusters int, seed int64) ([]vec, []vec) {
    if clusters <= 0 { clusters = 1 }
    r := rand.New(rand.NewSource(seed))
    centers := make([]vec, clusters)
    for c := 0; c < clusters; c++ {
        centers[c] = make(vec, dim)
        // random unit vector
        var norm float64
        for j := 0; j < dim; j++ {
            v := r.NormFloat64()
            centers[c][j] = float32(v)
            norm += v * v
        }
        norm = math.Sqrt(norm)
        if norm == 0 { norm = 1 }
        for j := 0; j < dim; j++ {
            centers[c][j] = float32(float64(centers[c][j]) / norm)
        }
    }
    embeds := make([]vec, n)
    for i := 0; i < n; i++ {
        base := centers[r.Intn(clusters)]
        v := make(vec, dim)
        for j := 0; j < dim; j++ {
            // cluster with modest Gaussian noise
            noise := 0.15 * r.NormFloat64()
            v[j] = base[j] + float32(noise)
        }
        embeds[i] = v
    }
    return embeds, centers
}

func as2D(in []vec) [][]float32 {
    out := make([][]float32, len(in))
    for i := range in { out[i] = in[i] }
    return out
}

func main() {
    var (
        n        = flag.Int("n", 2000, "number of vectors")
        qn       = flag.Int("q", 200, "number of queries")
        dim      = flag.Int("dim", 768, "embedding dimension")
        clusters = flag.Int("clusters", 8, "synthetic clusters")
        k        = flag.Int("k", 10, "top-K for recall")
        inflate  = flag.Int("inflate", 2, "candidate inflation factor for warp (multiplier of K)")
        seed     = flag.Int64("seed", 42, "random seed")
        csvPath  = flag.String("csv", "", "CSV file with rows as vectors (dim columns)")
        jsonl    = flag.String("jsonl", "", "JSONL file with lines as arrays or {\"vec\":[...]}")
        energy   = flag.Bool("energy", false, "sample energy (RAPL/NVML) around queries if available")
        emit     = flag.String("emit", "none", "metrics sink: none|stdout|file:/path")
        format   = flag.String("format", "json", "metrics format: json|csv")
        grpcRet  = flag.String("grpc_retriever", "", "gRPC retriever endpoint for latency/recall baseline (host:port)")
        grpcBase = flag.String("grpc_baseline", "", "Optional secondary baseline endpoint (e.g., redissearch)")
        queriesJ = flag.String("queries_jsonl", "", "JSONL with {query:string, truth:[string|int]} for gRPC baselines")
        _        = flag.Duration("rpc_timeout", 5*time.Second, "gRPC request timeout (unused placeholder)")
    )
    flag.Parse()

    var embeds []vec
    var centers []vec
    if *csvPath != "" || *jsonl != "" {
        var err error
        if *csvPath != "" { embeds, err = loadCSV(*csvPath, *dim) }
        if *jsonl != "" { embeds, err = loadJSONL(*jsonl, *dim) }
        if err != nil { panic(err) }
        if len(embeds) == 0 { panic("no vectors loaded") }
        fmt.Printf("[warpbench] loaded %d vectors (dim=%d)\n", len(embeds), *dim)
        // synthetic centers from random picks
        r := rand.New(rand.NewSource(*seed))
        centers = make([]vec, 8)
        for i := 0; i < 8; i++ { centers[i] = embeds[r.Intn(len(embeds))] }
        *n = len(embeds)
    } else {
        fmt.Printf("[warpbench] synthetic generation n=%d dim=%d clusters=%d\n", *n, *dim, *clusters)
        embeds, centers = genClustered(*n, *dim, *clusters, *seed)
    }

    // Build warpstore (memvid disabled for lightweight runs)
    opts := warpstore.DefaultBuildOptions("")
    opts.EnableMemvid = false

    t0 := time.Now()
    ws, err := warpstore.BuildWithOptions(opts, as2D(embeds))
    if err != nil {
        panic(err)
    }
    buildDur := time.Since(t0)

    // Queries near random centers with small noise
    r := rand.New(rand.NewSource(*seed + 7))
    queries := make([]vec, *qn)
    for i := 0; i < *qn; i++ {
        base := centers[r.Intn(len(centers))]
        q := make(vec, *dim)
        for j := 0; j < *dim; j++ {
            q[j] = base[j] + float32(0.12*r.NormFloat64())
        }
        queries[i] = q
    }

    kTruth := *k
    kWarp := *k * *inflate
    if kWarp < kTruth { kWarp = kTruth }

    var sumRecall float64
    var sumTruthT, sumWarpT time.Duration

    // Optional energy sampling
    var sampler func() (uint64, error)
    var energyStart uint64
    if *energy {
        if s, _, _, err := memvid.NewEnergySampler(""); err == nil && s != nil {
            sampler = s
            if v, err := sampler(); err == nil { energyStart = v }
        } else {
            fmt.Printf("[warpbench] energy sampler unavailable: %v\n", err)
        }
    }

    for i := 0; i < *qn; i++ {
        qt0 := time.Now()
        truth := topKBruteForce(queries[i], embeds, kTruth)
        sumTruthT += time.Since(qt0)

        wt0 := time.Now()
        cand, err := ws.Query(queries[i], kWarp)
        if err != nil { panic(err) }
        // Optional refine stage (Y+Cb/Cr) for final K
        refined, rerr := ws.Refine(queries[i], cand, kTruth)
        if rerr == nil && len(refined) == kTruth {
            cand = refined
        }
        // recall@K comparing warp candidate set versus true top-K
        rec := recallAtK(truth, cand)
        sumWarpT += time.Since(wt0)
        sumRecall += rec
    }

    meanRecall := sumRecall / float64(*qn)
    ppsTruth := float64(*qn) / sumTruthT.Seconds()
    ppsWarp := float64(*qn) / sumWarpT.Seconds()
    var energyJ float64
    if sampler != nil {
        if v, err := sampler(); err == nil && v >= energyStart {
            energyJ = float64(v-energyStart) / 1e6
            fmt.Printf("[warpbench] energy: %.3f J over %d queries (avg %.6f J/q)\n", energyJ, *qn, energyJ/float64(*qn))
        }
    }
    fmt.Printf("[warpbench] build: %s\n", buildDur)
    fmt.Printf("[warpbench] queries: %d (truth avg %.2f q/s, warp avg %.2f q/s)\n", *qn, ppsTruth, ppsWarp)
    fmt.Printf("[warpbench] recall@%d with %dxK warp candidates: %.4f\n", kTruth, *inflate, meanRecall)

    // Optional gRPC baselines (latency and recall if truth available)
    var grpcQPS, grpcRec, baseQPS, baseRec float64
    if *grpcRet != "" && *queriesJ != "" {
        qlist, truths, err := loadQueriesJSONL(*queriesJ)
        if err == nil && len(qlist) > 0 {
            grpcQPS, grpcRec = runGRPCBench(*grpcRet, qlist, truths, *k)
            fmt.Printf("[warpbench] grpc %s: avg %.2f q/s, recall@%d=%.4f\n", *grpcRet, grpcQPS, *k, grpcRec)
            if *grpcBase != "" {
                baseQPS, baseRec = runGRPCBench(*grpcBase, qlist, truths, *k)
                fmt.Printf("[warpbench] grpc baseline %s: avg %.2f q/s, recall@%d=%.4f\n", *grpcBase, baseQPS, *k, baseRec)
            }
        }
    }

    // Central sink emission (delegated parsing downstream). We only serialize.
    if *emit != "none" {
        type row struct {
            N int `json:"n"`
            Q int `json:"q"`
            Dim int `json:"dim"`
            K int `json:"k"`
            Inflate int `json:"inflate"`
            Recall float64 `json:"recall"`
            TruthQPS float64 `json:"truth_qps"`
            WarpQPS float64 `json:"warp_qps"`
            BuildMs int64 `json:"build_ms"`
            EnergyJ float64 `json:"energy_j"`
            Timestamp int64 `json:"ts"`
            GRPCQPS float64 `json:"grpc_qps,omitempty"`
            GRPCRecall float64 `json:"grpc_recall,omitempty"`
            BaselineQPS float64 `json:"baseline_qps,omitempty"`
            BaselineRecall float64 `json:"baseline_recall,omitempty"`
        }
        r := row{N: *n, Q: *qn, Dim: *dim, K: kTruth, Inflate: *inflate, Recall: meanRecall, TruthQPS: ppsTruth, WarpQPS: ppsWarp, BuildMs: buildDur.Milliseconds(), EnergyJ: energyJ, Timestamp: time.Now().Unix(), GRPCQPS: grpcQPS, GRPCRecall: grpcRec, BaselineQPS: baseQPS, BaselineRecall: baseRec}
        var out string
        switch strings.ToLower(*format) {
        case "csv":
            out = fmt.Sprintf("%d,%d,%d,%d,%d,%.6f,%.4f,%.4f,%d,%.6f,%d\n", r.N, r.Q, r.Dim, r.K, r.Inflate, r.Recall, r.TruthQPS, r.WarpQPS, r.BuildMs, r.EnergyJ, r.Timestamp)
        default:
            b, _ := json.Marshal(r)
            out = string(b) + "\n"
        }
        switch {
        case strings.HasPrefix(*emit, "file:"):
            p := strings.TrimPrefix(*emit, "file:")
            _ = os.MkdirAll(filepath.Dir(p), 0o755)
            f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
            if err == nil {
                _, _ = f.WriteString(out)
                _ = f.Close()
            }
        default:
            fmt.Print(out)
        }
    }
}

func loadCSV(path string, dim int) ([]vec, error) {
    f, err := os.Open(path)
    if err != nil { return nil, err }
    defer f.Close()
    r := csv.NewReader(bufio.NewReader(f))
    var out []vec
    for {
        rec, err := r.Read()
        if errors.Is(err, io.EOF) { break }
        if err != nil { return nil, err }
        if len(rec) == 0 { continue }
        if dim <= 0 { dim = len(rec) }
        v := make(vec, dim)
        for i := 0; i < dim && i < len(rec); i++ {
            var x float64
            fmt.Sscanf(strings.TrimSpace(rec[i]), "%f", &x)
            v[i] = float32(x)
        }
        out = append(out, v)
    }
    return out, nil
}

func loadJSONL(path string, dim int) ([]vec, error) {
    f, err := os.Open(path)
    if err != nil { return nil, err }
    defer f.Close()
    rd := bufio.NewReader(f)
    var out []vec
    for {
        line, err := rd.ReadString('\n')
        if errors.Is(err, io.EOF) && len(line) == 0 { break }
        if err != nil && !errors.Is(err, io.EOF) { return nil, err }
        s := strings.TrimSpace(line)
        if s == "" { if errors.Is(err, io.EOF) { break }; continue }
        // Accept [..] or {"vec":[..]}
        var arr []float32
        if strings.HasPrefix(s, "[") {
            if uerr := json.Unmarshal([]byte(s), &arr); uerr != nil { return nil, uerr }
        } else {
            var obj struct{ Vec []float32 `json:"vec"` }
            if uerr := json.Unmarshal([]byte(s), &obj); uerr != nil { return nil, uerr }
            arr = obj.Vec
        }
        if len(arr) == 0 { continue }
        if dim <= 0 { dim = len(arr) }
        v := make(vec, dim)
        copy(v, arr[:min(dim, len(arr))])
        out = append(out, v)
        if errors.Is(err, io.EOF) { break }
    }
    return out, nil
}

func min(a, b int) int { if a < b { return a }; return b }

// JSONL schema for gRPC baseline: {"query":"...", "truth":["id", ...]}
func loadQueriesJSONL(path string) ([]string, [][]string, error) {
    f, err := os.Open(path)
    if err != nil { return nil, nil, err }
    defer f.Close()
    rd := bufio.NewReader(f)
    var queries []string
    var truths [][]string
    for {
        line, err := rd.ReadString('\n')
        if errors.Is(err, io.EOF) && len(line) == 0 { break }
        if err != nil && !errors.Is(err, io.EOF) { return nil, nil, err }
        s := strings.TrimSpace(line)
        if s == "" { if errors.Is(err, io.EOF) { break }; continue }
        var obj struct{
            Query string `json:"query"`
            Truth []string `json:"truth"`
        }
        if uerr := json.Unmarshal([]byte(s), &obj); uerr != nil { return nil, nil, uerr }
        if obj.Query == "" { continue }
        queries = append(queries, obj.Query)
        truths = append(truths, obj.Truth)
        if errors.Is(err, io.EOF) { break }
    }
    return queries, truths, nil
}

func runGRPCBench(addr string, queries []string, truths [][]string, k int) (qps float64, recall float64) {
    if addr == "" || len(queries) == 0 { return 0, 0 }
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    conn, err := grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil { return 0, 0 }
    defer conn.Close()
    cli := pb.NewRetrieverClient(conn)
    start := time.Now()
    var sumRecall float64
    for i, q := range queries {
        reqCtx, c := context.WithTimeout(context.Background(), 5*time.Second)
        resp, err := cli.Retrieve(reqCtx, &pb.RetrievalRequest{QueryText: q, TopK: int32(k)})
        c()
        if err != nil { continue }
        if i < len(truths) && len(truths[i]) > 0 {
            // compute recall against string IDs
            got := make(map[string]struct{}, len(resp.GetResults()))
            for _, d := range resp.GetResults() { got[d.GetDocId()] = struct{}{} }
            hit := 0
            needed := min(len(truths[i]), k)
            for j := 0; j < needed; j++ {
                if _, ok := got[truths[i][j]]; ok { hit++ }
            }
            if needed > 0 { sumRecall += float64(hit) / float64(needed) }
        }
    }
    dur := time.Since(start)
    if dur > 0 { qps = float64(len(queries)) / dur.Seconds() }
    if len(queries) > 0 { recall = sumRecall / float64(len(queries)) }
    return
}

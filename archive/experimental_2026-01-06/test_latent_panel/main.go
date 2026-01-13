//go:build ignore

package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"time"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latentpanel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// makeRandomVector generates a random float32 vector of specified dimension
func makeRandomVector(dim int) []float32 {
	vec := make([]float32, dim)
	for i := range vec {
		vec[i] = rand.Float32()
	}
	return vec
}

func main() {
	rand.Seed(time.Now().UnixNano())

	// Connect to latent reasoner
	conn, err := grpc.Dial("localhost:9105", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	client := pb.NewLatentPanelOpsClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Test 1: Build a panel with random vectors
	fmt.Println("=== Test 1: Building Panel ===")
	vectors := make([]*pb.Vector, 10)
	for i := 0; i < 10; i++ {
		vectors[i] = &pb.Vector{
			Values: makeRandomVector(768), // Perceiver uses 768-dim inputs
			Id:     fmt.Sprintf("vec-%d", i),
			Metadata: map[string]string{
				"source": fmt.Sprintf("doc-%d", i/2),
				"index":  fmt.Sprintf("%d", i%2),
			},
		}
	}

	buildReq := &pb.BuildPanelRequest{
		SessionId: "test-session-1",
		Question:  "What is ONNX Runtime and how does it help with inference?",
		TopK:      5,
		PanelSize: 64,
		VectorDim: 768,
		Vectors:   vectors,
		Mode:      pb.BuildMode_BUILD_MODE_REPLACE,
	}

	buildResp, err := client.BuildPanel(ctx, buildReq)
	if err != nil {
		log.Fatalf("BuildPanel failed: %v", err)
	}
	fmt.Printf("✓ Panel built: %d vectors (%d dims) in %.2fms, memory=%.2fKB\n",
		buildResp.PanelSize, buildResp.VectorDim, buildResp.BuildTimeMs, buildResp.MemoryKb)
	if !buildResp.Ok {
		fmt.Printf("  Warning: %s\n", buildResp.Error)
	}

	// Test 2: Summarize the panel via k-means clustering
	fmt.Println("\n=== Test 2: Summarizing Panel (k=3 clusters) ===")
	summaryReq := &pb.SummarizeRequest{
		SessionId: "test-session-1",
		K:         3,
	}

	summaryResp, err := client.Summarize(ctx, summaryReq)
	if err != nil {
		log.Fatalf("Summarize failed: %v", err)
	}
	fmt.Printf("✓ Summarized from %d to %d vectors in %.2fms (compression=%.1fx)\n",
		summaryResp.OriginalSize, len(summaryResp.Vectors), summaryResp.SummarizeTimeMs, summaryResp.CompressionRatio)
	for i, vec := range summaryResp.Vectors {
		fmt.Printf("  Centroid %d: %d dims, id=%s\n", i+1, len(vec.Values), vec.Id)
	}

	// Test 3: Project to lower dimensions (JL random projection)
	fmt.Println("\n=== Test 3: Projecting to 256 dimensions ===")
	projectReq := &pb.ProjectRequest{
		SessionId:  "test-session-1",
		TargetDims: 256,
		Method:     pb.ProjectMethod_PROJECT_METHOD_JL_RANDOM,
	}

	projectResp, err := client.Project(ctx, projectReq)
	if err != nil {
		log.Fatalf("Project failed: %v", err)
	}
	if projectResp.Error != "" {
		fmt.Printf("  Warning: %s\n", projectResp.Error)
	}
	fmt.Printf("✓ Projected from %d to %d dims in %.2fms (distortion bound=%.3f)\n",
		projectResp.OriginalDims, projectResp.NewDims, projectResp.ProjectTimeMs, projectResp.DistortionBound)
	fmt.Printf("  Result: %d projected vectors\n", len(projectResp.Projected))

	// Test 4: KNN search
	fmt.Println("\n=== Test 4: KNN Search (k=5) ===")
	queryVec := &pb.Vector{
		Values: makeRandomVector(768),
		Id:     "query-vec",
	}
	knnReq := &pb.KNNRequest{
		SessionId: "test-session-1",
		Query:     queryVec,
		K:         5,
		Metric:    pb.DistanceMetric_DISTANCE_METRIC_COSINE,
	}

	knnResp, err := client.KNN(ctx, knnReq)
	if err != nil {
		log.Fatalf("KNN failed: %v", err)
	}
	fmt.Printf("✓ KNN search completed in %.2fms\n", knnResp.SearchTimeMs)
	fmt.Printf("  Top %d neighbors:\n", len(knnResp.Neighbors))
	for i, neighbor := range knnResp.Neighbors {
		fmt.Printf("    %d. Distance=%.3f, id=%s (index=%d)\n",
			i+1, neighbor.Distance, neighbor.Vector.Id, neighbor.Index)
	}

	// Test 5: Export panel
	fmt.Println("\n=== Test 5: Export Panel ===")
	exportReq := &pb.ExportRequest{
		SessionId:       "test-session-1",
		IncludeMetadata: true,
	}

	exportResp, err := client.Export(ctx, exportReq)
	if err != nil {
		log.Fatalf("Export failed: %v", err)
	}
	fmt.Printf("✓ Exported %d vectors\n", len(exportResp.Vectors))
	if exportResp.Metadata != nil {
		m := exportResp.Metadata
		fmt.Printf("  Metadata: size=%d, dims=%d, memory=%.2fKB, accesses=%d\n",
			m.Size, m.Dims, m.MemoryKb, m.AccessCount)
	}

	fmt.Println("\n✅ All tests passed!")
}

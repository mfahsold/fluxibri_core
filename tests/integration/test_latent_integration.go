package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	// Start latent reasoner service for testing
	cmd := exec.Command("./latentreasoner")
	cmd.Env = append(os.Environ(), "LATENT_REASONER_PORT=5001")
	if err := cmd.Start(); err != nil {
		log.Fatalf("Failed to start latent reasoner: %v", err)
	}
	defer cmd.Process.Kill()

	// Wait for service to start
	time.Sleep(2 * time.Second)

	// Test gRPC connection
	conn, err := grpc.Dial("localhost:5001", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect to latent reasoner: %v", err)
	}
	defer conn.Close()

	client := latent.NewLatentReasonerClient(conn)

	// Test different reasoning modes with mathematical/complex queries
	testCases := []struct {
		mode  string
		query string
	}{
		{"default", "Solve the equation x² + 2x + 1 = 0 using the quadratic formula"},
		{"steer", "Calculate the derivative of f(x) = x³ + 2x² - 3x + 5"},
		{"ccot", "Integrate ∫(x² + 3x + 2) dx from 0 to 2"},
		{"coconut", "Prove that the sum of interior angles in a triangle equals 180 degrees"},
	}

	rand.Seed(time.Now().UnixNano())

	fmt.Println("=== Testing Latent Reasoner gRPC Integration ===")
	for i, tc := range testCases {
		fmt.Printf("\n%d. Testing mode: %s\n", i+1, tc.mode)
		fmt.Printf("Query: %s\n", tc.query)

		// Create random embeddings for test
		embeds := make([]float32, 384)
		for j := range embeds {
			embeds[j] = float32(rand.NormFloat64()*0.1) + 0.5
		}

		req := &latent.LatentRequest{
			Text:      tc.query,
			Embeds:    embeds,
			Mode:      tc.mode,
			SessionId: fmt.Sprintf("test-session-%d", i),
		}

		resp, err := client.Reason(context.Background(), req)
		if err != nil {
			fmt.Printf("❌ Error: %v\n", err)
			continue
		}

		fmt.Printf("✅ Success - Confidence: %.2f\n", resp.Confidence)
		fmt.Printf("Response length: %d characters\n", len(resp.FinalAnswer))

		// Validate response contains expected mathematical content
		if strings.Contains(resp.FinalAnswer, "answer") || strings.Contains(resp.FinalAnswer, "=") {
			fmt.Println("✅ Contains expected mathematical content")
		} else {
			fmt.Println("⚠️  Response may not be properly formatted")
		}

		fmt.Printf("Trace length: %d floats\n", len(resp.Trace))
		if resp.EvidenceNote != "" {
			fmt.Printf("Evidence: %s\n", resp.EvidenceNote)
		}
	}

	fmt.Println("\n=== Latent Reasoner Integration Test Complete ===")
}

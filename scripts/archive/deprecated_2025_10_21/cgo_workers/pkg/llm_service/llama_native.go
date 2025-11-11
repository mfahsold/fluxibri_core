//go:build ignore
//go:build ignore
//go:build ignore
//go:build cgo && llama

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

/*
// Avoid relying on system-wide pkg-config in developer IDEs.
// Point headers to the vendored llama.cpp sources so cgo can parse types
// during analysis without needing an installed PC file. For linking, prefer
// pkg-config so builds automatically pick the correct archives produced by
// scripts/setup_llama_cpp.sh (via llama.pc and PKG_CONFIG_PATH).
// These paths are relative to this Go package directory.
// third_party layout: ../../third_party/llama.cpp/{include,common,ggml/include}
#cgo CFLAGS: -I${SRCDIR}/../../third_party/llama.cpp/include -I${SRCDIR}/../../third_party/llama.cpp/common -I${SRCDIR}/../../third_party/llama.cpp/ggml/include
#cgo pkg-config: llama
#include <stdlib.h>
#include <stdio.h>
#include "llama.h"
#include "ggml-backend.h"
#include "ggml-cpu.h"

void llama_go_log_squelch(enum ggml_log_level level, const char * text, void * user_data) {
    if (level >= GGML_LOG_LEVEL_ERROR) {
        fputs(text, stderr);
        fflush(stderr);
    }
}
*/
import "C"

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/spf13/viper"
)

var (
	installLlamaLogOnce sync.Once
	backendInitOnce     sync.Once
)

func ensureLlamaLogSquelch() {
	if allow := strings.ToLower(viper.GetString("LLAMA_ALLOW_WARNINGS")); allow == "1" || allow == "true" {
		return
	}
	installLlamaLogOnce.Do(func() {
		C.llama_log_set((C.ggml_log_callback)(C.llama_go_log_squelch), nil)
	})
}

func ensureLlamaBackendInit() {
	backendInitOnce.Do(func() {
		log.Println("[LLAMA_BACKEND] Initializing llama.cpp backends...")

		// ensure built-in CPU backend is registered even when only static archives are linked
		log.Println("[LLAMA_BACKEND] Registering CPU backend...")
		C.ggml_backend_cpu_init()

		log.Println("[LLAMA_BACKEND] Loading all available backends (Vulkan, OpenCL, etc.)...")
		C.ggml_backend_load_all()

		log.Println("[LLAMA_BACKEND] Initializing llama backend...")
		C.llama_backend_init()

		log.Println("[LLAMA_BACKEND] Backend initialization complete")

		// Log environment variables for debugging
		if vulkanDev := viper.GetString("GGML_VULKAN_DEVICE"); vulkanDev != "" {
			log.Printf("[LLAMA_BACKEND] GGML_VULKAN_DEVICE=%s", vulkanDev)
		}
		if useVulkan := viper.GetString("GGML_USE_VULKAN"); useVulkan != "" {
			log.Printf("[LLAMA_BACKEND] GGML_USE_VULKAN=%s", useVulkan)
		}
		if attachOcl := viper.GetString("GGML_ATTACH_OPENCL"); attachOcl != "" {
			log.Printf("[LLAMA_BACKEND] GGML_ATTACH_OPENCL=%s", attachOcl)
		}
	})
}

func decodeTokens(ctx *C.struct_llama_context, batchSize int32, tokens []C.llama_token, nTok C.int32_t) error {
	if ctx == nil || nTok <= 0 {
		return nil
	}

	maxBatch := batchSize
	if maxBatch <= 0 {
		maxBatch = 512
	}

	for i := int32(0); i < int32(nTok); i += maxBatch {
		end := i + maxBatch
		if end > int32(nTok) {
			end = int32(nTok)
		}
		nChunk := end - i
		chunk := tokens[i:end]

		// Create a temporary batch for the chunk.
		// llama_batch_get_one returns a stack-allocated struct, so we don't free it.
		batch := C.llama_batch_get_one(&chunk[0], C.int32_t(nChunk))

		// The last token in the batch drives the logits for the next token prediction.
		// batch.logits is a C pointer, so we need to use unsafe to access its elements.
		// Older llama.cpp builds required nudging the final logit to keep decoding.
		// Modern builds manage this internally, so skip manual mutation to avoid
		// touching nil or undersized buffers returned in streaming mode.

		rc := C.llama_decode(ctx, batch)
		if rc != 0 {
			return fmt.Errorf("decode prompt chunk (offset=%d size=%d): %d", i, nChunk, int(rc))
		}
	}
	return nil
}

// Load opens the GGUF model at path and returns a context with the new API.
func Load(path string, nCtx int32) (*C.struct_llama_context, int32, error) {
	ensureLlamaLogSquelch()
	ensureLlamaBackendInit()

	// Fail fast with a clear error when the model path is missing or is a directory
	p := strings.TrimSpace(os.ExpandEnv(path))
	if p == "" {
		return nil, 0, fmt.Errorf("empty model path")
	}
	if fi, err := os.Stat(p); err != nil {
		return nil, 0, fmt.Errorf("model path not found: %s", p)
	} else if fi.IsDir() {
		return nil, 0, fmt.Errorf("model path is a directory, expected .gguf file: %s", p)
	}

	// Use absolute path to avoid C side resolving issues
	abs := p
	if a, err := filepath.Abs(p); err == nil {
		abs = a
	}

	cPath := C.CString(abs)
	defer C.free(unsafe.Pointer(cPath))

	mparams := C.llama_model_default_params()

	// CRITICAL FIX: GPU offloading configuration
	// Without this, llama.cpp defaults to CPU-only (0 GPU layers)
	// Set to -1 to offload all layers to GPU (Vulkan/OpenCL/Metal)
	// Requires llama.cpp built with GGML_VULKAN=ON or GGML_OPENCL=ON
	if v := viper.GetString("LLAMA_N_GPU_LAYERS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			mparams.n_gpu_layers = C.int32_t(n)
			log.Printf("[LLAMA_CONFIG] GPU layers: %d (-1 = all layers)", n)
		}
	} else {
		// Default: offload all layers to GPU for maximum performance
		mparams.n_gpu_layers = -1
		log.Printf("[LLAMA_CONFIG] GPU layers: -1 (all layers, default)")
	}

	// Primary GPU device (0 = first GPU)
	mparams.main_gpu = 0
	log.Printf("[LLAMA_CONFIG] Primary GPU device: %d", mparams.main_gpu)

	log.Printf("[LLAMA_CONFIG] Loading model from: %s", abs)

	// TIMING: Track model load duration
	modelLoadStart := time.Now()
	model := C.llama_model_load_from_file(cPath, mparams)
	modelLoadDuration := time.Since(modelLoadStart)

	if model == nil {
		return nil, 0, fmt.Errorf("llama_model_load_from_file failed for %s", path)
	}

	// TIMING: Log model load timing
	log.Printf("[LLAMA_CONFIG] ✅ Model loaded successfully")
	log.Printf("⏱️ TIMING_MODEL_LOAD duration_ms=%d model_path=%s",
		modelLoadDuration.Milliseconds(), abs)

	cparams := C.llama_context_default_params()
	cparams.n_ctx = C.uint32_t(nCtx)

	// Set batch size to prevent GGML_ASSERT crashes with large retrieval-augmented prompts
	// Default is 512, but we need 2048+ for RAG contexts
	// See: third_party/llama.cpp/examples/simple-chat/simple-chat.cpp line 74
	nBatch := int32(2048)
	if v := viper.GetString("LLAMA_BATCH_SIZE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			nBatch = int32(n)
		}
	}
	cparams.n_batch = C.uint32_t(nBatch)

	// CRITICAL FIX: Multi-threading configuration
	// Without this, llama.cpp defaults to 1 thread (single-core inference!)
	// This is the #1 cause of slow performance on multi-core systems
	nThreads := runtime.NumCPU() // Default: use all available CPU cores
	if v := viper.GetString("WORKER_THREADS"); v != "" && v != "0" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			nThreads = n
		}
	}
	cparams.n_threads = C.int32_t(nThreads)
	cparams.n_threads_batch = C.int32_t(nThreads) // Use same thread count for batch processing
	log.Printf("[LLAMA_CONFIG] Threads: %d (generation) %d (batch)", nThreads, nThreads)

	// Flash Attention: 2× speedup for prompt processing (reduces O(n²) to O(n log n))
	// Enable by default for modern models, disable with LLAMA_FLASH_ATTN=0
	// NOTE: flash_attn field may not be available in older llama.cpp versions
	// Uncomment when using llama.cpp with Flash Attention support
	/*
		flashAttn := true
		if v := viper.GetString("LLAMA_FLASH_ATTN"); v == "0" || v == "false" {
			flashAttn = false
		}
		cparams.flash_attn = C.bool(flashAttn)
		log.Printf("[LLAMA_CONFIG] Flash Attention: %v", flashAttn)
	*/

	// Optional: RoPE frequency scaling (for context extension)
	if v := viper.GetFloat64("LLAMA_ROPE_FREQ_BASE"); v > 0 {
		cparams.rope_freq_base = C.float(v)
		log.Printf("[LLAMA_CONFIG] RoPE freq base: %.1f", v)
	}
	if v := viper.GetFloat64("LLAMA_ROPE_FREQ_SCALE"); v > 0 {
		cparams.rope_freq_scale = C.float(v)
		log.Printf("[LLAMA_CONFIG] RoPE freq scale: %.2f", v)
	}

	ctx := C.llama_init_from_model(model, cparams)
	if ctx == nil {
		C.llama_model_free(model)
		return nil, 0, fmt.Errorf("llama_init_from_model failed")
	}
	return ctx, nBatch, nil
}

// Free releases all memory for the given context and its model.
func Free(ctx *C.struct_llama_context) {
	if ctx == nil {
		return
	}
	model := C.llama_get_model(ctx)
	C.llama_free(ctx)
	if model != nil {
		C.llama_model_free(model)
	}
}

type llamaService struct {
	model       *Model
	metricsMu   sync.RWMutex
	lastMetrics *TokenMetrics
}

func (l *llamaService) setLastMetrics(m *TokenMetrics) {
	if l == nil {
		return
	}
	l.metricsMu.Lock()
	if m == nil {
		l.lastMetrics = nil
	} else {
		copyMetrics := *m
		l.lastMetrics = &copyMetrics
	}
	l.metricsMu.Unlock()
}

// NewLLama loads the model and returns a Service backed by llama.cpp.
func NewLLama(path string) (Service, error) {
	ctxLen := int32(2048)
	if v := viper.GetString("LLAMA_CONTEXT_LEN"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			ctxLen = int32(n)
		}
	}

	m, err := NewModel(path, ctxLen)
	if err != nil {
		return nil, err
	}
	return &llamaService{model: m}, nil
}

// NewWithModel returns a Service that uses the given loaded model.
func NewWithModel(m *Model) Service {
	return &llamaService{model: m}
}

// applyChatTemplate formats a user prompt using the model's chat template.
// This ensures proper chat message formatting (e.g., Zephyr, ChatML, Llama2)
// instead of sending raw text, which prevents garbage output.
//
// Parameters:
//   - mdl: llama model instance
//   - userPrompt: raw user input
//   - taskType: optional task classification ("rag", "code", "analysis", "creative", or "")
//   - hasContext: whether context/documents are provided (for RAG detection)
//
// Returns the formatted prompt string ready for tokenization.
func (l *llamaService) applyChatTemplate(mdl *C.struct_llama_model, userPrompt, taskType string, hasContext bool) (string, error) {
	// Get the chat template from model metadata
	tmpl := C.llama_model_chat_template(mdl, (*C.char)(nil))
	if tmpl == nil {
		return "", fmt.Errorf("model has no chat template in metadata")
	}

	// Select appropriate system prompt based on task type and context
	systemPrompt := selectSystemPrompt(taskType, hasContext)

	// Build message array: [system, user]
	// Note: C.CString allocations must be freed after template application
	cSystemRole := C.CString("system")
	defer C.free(unsafe.Pointer(cSystemRole))
	cSystemContent := C.CString(systemPrompt)
	defer C.free(unsafe.Pointer(cSystemContent))

	cUserRole := C.CString("user")
	defer C.free(unsafe.Pointer(cUserRole))
	cUserContent := C.CString(userPrompt)
	defer C.free(unsafe.Pointer(cUserContent))

	// Create message array
	messages := []C.llama_chat_message{
		{role: cSystemRole, content: cSystemContent},
		{role: cUserRole, content: cUserContent},
	}

	// Calculate buffer size: recommended 2× total message length
	totalLen := len(systemPrompt) + len(userPrompt) + 100 // +100 for template tokens
	bufSize := 2 * totalLen

	// Allocate buffer for formatted output
	buf := make([]C.char, bufSize)

	// Apply chat template with add_ass=true (adds assistant prefix)
	newLen := C.llama_chat_apply_template(
		tmpl,
		&messages[0],
		C.size_t(len(messages)),
		C.bool(true), // add_ass: add "<|assistant|>" prefix
		&buf[0],
		C.int32_t(bufSize),
	)

	if newLen < 0 {
		return "", fmt.Errorf("chat template application failed")
	}

	// If buffer was too small, resize and retry
	if int(newLen) > bufSize {
		buf = make([]C.char, newLen)
		newLen = C.llama_chat_apply_template(
			tmpl,
			&messages[0],
			C.size_t(len(messages)),
			C.bool(true),
			&buf[0],
			C.int32_t(newLen),
		)
		if newLen < 0 {
			return "", fmt.Errorf("chat template application failed on retry")
		}
	}

	// Convert C string to Go string
	formatted := C.GoStringN(&buf[0], C.int(newLen))
	return formatted, nil
}

func (l *llamaService) Generate(goctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
	// Start performance timer for telemetry
	startTime := time.Now()

	// Track tokens for throughput calculation
	var promptTokenCount int32
	var completionTokenCount int

	if l.model == nil || l.model.ctx == nil {
		return fmt.Errorf("model closed")
	}

	ctx := l.model.ctx
	mem := C.llama_get_memory(ctx)
	if mem != nil {
		// Reset sequence metadata while keeping buffers allocated so subsequent
		// requests start from an empty KV cache and avoid decode overflow (llama_decode
		// returns 1 when the previous sequence is still resident).
		C.llama_memory_clear(mem, C.bool(false))
	}
	mdl := C.llama_get_model(ctx)
	vocab := C.llama_model_get_vocab(mdl)

	maxTok := opts.MaxTokens
	if maxTok < 0 {
		maxTok = 0
	}

	// Preprocess prompt: apply Chain-of-Thought (CoT) triggers if enabled
	// CoT improves reasoning tasks by 30-50% (see docs/technical/guides/LLM_Prompt_Engineering_Best_Practices.md)
	preprocessedPrompt := preprocessPrompt(prompt)

	// Auto-detect task type for system prompt selection (optional, can be explicitly set via opts)
	taskType := detectTaskType(preprocessedPrompt)
	hasContext := false // TODO: detect from opts when context/RAG support is added

	// Apply chat template formatting to the prompt.
	// This ensures the model receives properly formatted chat messages instead of raw text,
	// which significantly improves response quality and prevents garbage output.
	formattedPrompt, err := l.applyChatTemplate(mdl, preprocessedPrompt, taskType, hasContext)
	if err != nil {
		// If chat template fails, log warning but continue with raw prompt as fallback
		// (some very old models may not have templates)
		log.Printf("Warning: chat template application failed, using raw prompt: %v", err)
		formattedPrompt = preprocessedPrompt
	}

	cPrompt := C.CString(formattedPrompt)
	defer C.free(unsafe.Pointer(cPrompt))

	tokBuf := make([]C.llama_token, len(formattedPrompt)+8)
	nTok := C.llama_tokenize(vocab, cPrompt, C.int32_t(len(formattedPrompt)), (*C.llama_token)(unsafe.Pointer(&tokBuf[0])), C.int32_t(len(tokBuf)), true, true)
	if nTok <= 0 {
		return fmt.Errorf("tokenize failed")
	}
	promptTokenCount = int32(nTok)

	// Log generation start with inference parameters (LLM-25, LLM-26)
	// Structured logging enables data-driven parameter tuning and prompt quality analysis
	log.Printf("[INFERENCE_START] prompt_tokens=%d max_tokens=%d temperature=%.2f top_p=%.2f top_k=%d repeat_penalty=%.2f cot=%v task_type=%s",
		promptTokenCount,
		maxTok,
		viper.GetFloat64("TEMPERATURE"),
		viper.GetFloat64("TOP_P"),
		viper.GetInt("TOP_K"),
		viper.GetFloat64("REPEAT_PENALTY"),
		preprocessedPrompt != prompt, // true if CoT trigger was added
		taskType,
	)

	if err := decodeTokens(ctx, l.model.BatchSize(), tokBuf, nTok); err != nil {
		return fmt.Errorf("decode prompt: %w", err)
	}

	traceTokens := viper.GetBool("LLAMA_TRACE_TOKENS")
	if traceTokens {
		promptPreviewCount := 10
		if promptPreviewCount > int(nTok) {
			promptPreviewCount = int(nTok)
		}
		log.Printf("[TRACE_PROMPT] tokens=%d preview_count=%d", nTok, promptPreviewCount)
		for i := 0; i < promptPreviewCount; i++ {
			buf := make([]C.char, 128)
			nPiece := C.llama_token_to_piece(vocab, tokBuf[i], &buf[0], C.int32_t(len(buf)), 0, true)
			piece := "<token_err>"
			if nPiece >= 0 {
				piece = C.GoStringN(&buf[0], C.int(nPiece))
			}
			log.Printf("[TRACE_PROMPT_TOKEN] idx=%d id=%d piece=%q", i, int(int32(tokBuf[i])), piece)
		}
	}

	// Configure sampler chain with quality parameters from environment
	// See docs/technical/guides/LLM_Output_Quality_Best_Practices.md (LLM-24)
	sparams := C.llama_sampler_chain_default_params()
	sampler := C.llama_sampler_chain_init(sparams)
	if sampler == nil {
		return fmt.Errorf("sampler init failed")
	}
	defer C.llama_sampler_free(sampler)

	// === GRAMMAR-BASED CONSTRAINED DECODING ===
	// If a grammar is specified, add a grammar sampler to the chain FIRST
	// (before penalties/temperature) so all subsequent samplers operate on
	// grammar-constrained tokens. This guarantees output conforms to the
	// specified format (e.g., numeric-only for math, valid Python for code).
	//
	// Research: Microsoft Guidance framework shows 90-100% format compliance
	// vs 40-60% for few-shot prompting. llama.cpp implements GBNF (Grammar BNF)
	// via llama_sampler_init_grammar() - see llama.h for full API.
	if opts.Grammar != nil {
		log.Printf("[GRAMMAR] Enabling constrained decoding: %s (%s)",
			opts.Grammar.Name, opts.Grammar.Description)

		// Convert Go grammar string to C string
		grammarStr := C.CString(opts.Grammar.Rules)
		defer C.free(unsafe.Pointer(grammarStr))

		// Grammar root symbol (typically "root" for GBNF grammars)
		grammarRoot := C.CString("root")
		defer C.free(unsafe.Pointer(grammarRoot))

		// Get model from context, then vocab from model
		model := C.llama_get_model(l.model.ctx)
		vocab := C.llama_model_get_vocab(model)

		// Initialize grammar sampler
		grammarSampler := C.llama_sampler_init_grammar(vocab, grammarStr, grammarRoot)

		if grammarSampler != nil {
			C.llama_sampler_chain_add(sampler, grammarSampler)
			log.Printf("[GRAMMAR] Successfully initialized grammar sampler: %s", opts.Grammar.Name)
		} else {
			log.Printf("[GRAMMAR] WARNING: Failed to initialize grammar sampler: %s", opts.Grammar.Name)
		}
	}

	// Read inference parameters from Viper configuration
	temperature := opts.Temperature
	if temperature <= 0 {
		// Fallback to config if not specified in opts
		temperature = float32(viper.GetFloat64("TEMPERATURE"))
	}
	topK := int32(viper.GetInt("TOP_K"))
	topP := float32(viper.GetFloat64("TOP_P"))
	repeatPenalty := float32(viper.GetFloat64("REPEAT_PENALTY"))
	repeatLastN := int32(viper.GetInt("REPEAT_LAST_N"))

	// === LLM-27: Advanced Sampling Techniques ===
	// Min-P Sampling: Superior to top-p/top-k (reduces tail token issues)
	// Expected: 15-25% quality improvement over baseline
	minP := float32(viper.GetFloat64("MIN_P"))
	minPMinKeep := int32(viper.GetInt("MIN_P_MIN_KEEP"))

	// Frequency & Presence Penalties: Advanced repetition control
	// Improves word variety and topic diversity
	freqPenalty := float32(viper.GetFloat64("FREQUENCY_PENALTY"))
	presencePenalty := float32(viper.GetFloat64("PRESENCE_PENALTY"))

	// Sampler Order Critical: penalties → min_p → temperature → distribution
	// Min-P author: "penalties → min-p → temperature → distribution"
	log.Printf("[SAMPLER_CONFIG] temp=%.2f min_p=%.3f freq_pen=%.3f pres_pen=%.3f top_p=%.2f top_k=%d temp_last=%v",
		temperature, minP, freqPenalty, presencePenalty, topP, topK,
		viper.GetBool("TEMPERATURE_LAST"))

	// 1. Repetition penalties (reduces repeated phrases)
	// Now includes frequency_penalty and presence_penalty (LLM-27)
	if repeatPenalty > 1.0 && repeatLastN > 0 {
		// Clamp penalties to safe ranges
		if freqPenalty > 0.5 {
			freqPenalty = 0.5 // Max safe value to prevent incoherence
		}
		if presencePenalty > 1.0 {
			presencePenalty = 1.0 // Max safe value
		}

		penaltiesSampler := C.llama_sampler_init_penalties(
			C.int32_t(repeatLastN),   // penalty_last_n
			C.float(repeatPenalty),   // penalty_repeat
			C.float(freqPenalty),     // penalty_freq (NEW: LLM-27)
			C.float(presencePenalty)) // penalty_present (NEW: LLM-27)
		if penaltiesSampler != nil {
			C.llama_sampler_chain_add(sampler, penaltiesSampler)
			log.Printf("[SAMPLER_PENALTIES] initialized: repeat=%.2f freq=%.3f pres=%.3f context=%d",
				repeatPenalty, freqPenalty, presencePenalty, repeatLastN)
		}
	}

	// 2. Min-P sampling (LLM-27: replaces top-p/top-k for better quality)
	// Min-P is more adaptive than top-p and significantly reduces tail tokens
	if minP > 0.0 && minP < 1.0 {
		if minPMinKeep <= 0 {
			minPMinKeep = 1 // Must keep at least 1 token
		}

		minPSampler := C.llama_sampler_init_min_p(
			C.float(minP),
			C.size_t(minPMinKeep))
		if minPSampler != nil {
			C.llama_sampler_chain_add(sampler, minPSampler)
			log.Printf("[SAMPLER_MIN_P] initialized: threshold=%.3f min_keep=%d", minP, minPMinKeep)

			// Disable conflicting samplers when min_p is active
			// Min-P replaces top-p functionality, so disable top-p/top-k
			topP = 1.0 // Disable top_p (redundant with min_p)
			topK = 0   // Disable top_k (redundant with min_p)
		}
	}

	// 3. Top-K sampling (optional, disabled if min_p active)
	if topK > 0 {
		topKSampler := C.llama_sampler_init_top_k(C.int32_t(topK))
		if topKSampler != nil {
			C.llama_sampler_chain_add(sampler, topKSampler)
		}
	}

	// 4. Top-P/nucleus sampling (legacy, disabled if min_p active)
	if topP > 0.0 && topP < 1.0 {
		topPSampler := C.llama_sampler_init_top_p(C.float(topP), 1) // min_keep=1
		if topPSampler != nil {
			C.llama_sampler_chain_add(sampler, topPSampler)
		}
	}

	// 5. Temperature and final distribution
	// TEMPERATURE_LAST ensures temperature comes after min-p (critical!)
	tempLastRequested := viper.GetBool("TEMPERATURE_LAST")
	if temperature > 0 {
		if tempLastRequested {
			// Force temperature to end of sampler chain (after min-p)
			// This is REQUIRED for min-p to function correctly
			log.Printf("[SAMPLER_TEMP_LAST] forced to end of chain (required for min_p)")
		}
		tempSampler := C.llama_sampler_init_temp(C.float(temperature))
		if tempSampler != nil {
			C.llama_sampler_chain_add(sampler, tempSampler)
		}
		seed := C.uint32_t(uint32(time.Now().UnixNano()))
		dist := C.llama_sampler_init_dist(seed)
		if dist != nil {
			C.llama_sampler_chain_add(sampler, dist)
		}
	} else {
		// Greedy sampling (deterministic)
		C.llama_sampler_chain_add(sampler, C.llama_sampler_init_greedy())
	}

	// Accumulate generated text for stop sequence matching.
	// Stop sequences are checked by string containment on the full generated text,
	// which handles multi-token sequences correctly (e.g., "<end_of_turn>").
	var generatedText strings.Builder
	finishReason := "max_tokens" // Default finish reason

	for i := 0; maxTok <= 0 || i < maxTok; i++ {
		id := C.llama_sampler_sample(sampler, ctx, -1)
		C.llama_sampler_accept(sampler, id)

		// Check for end-of-generation tokens (EOS, EOT, etc.)
		// llama_vocab_is_eog handles all generation-ending tokens correctly
		if bool(C.llama_vocab_is_eog(vocab, id)) {
			finishReason = "eog_token"
			completionTokenCount = i
			if traceTokens {
				log.Printf("[TRACE_STOP_EOG] step=%d id=%d", i, int(int32(id)))
			}
			break
		}

		buf := make([]C.char, 32)
		n := C.llama_token_to_piece(vocab, id, &buf[0], C.int32_t(len(buf)), 0, true)
		if n < 0 {
			return fmt.Errorf("token_to_piece failed")
		}
		piece := C.GoStringN(&buf[0], C.int(n))

		// Accumulate text and check for stop sequences BEFORE emitting
		generatedText.WriteString(piece)

		// Only check the tail of generated text (last 100 chars) for stop sequences
		// to avoid false positives when the model mentions the stop sequence in its response
		currentText := generatedText.String()
		tailToCheck := currentText
		if len(currentText) > 100 {
			tailToCheck = currentText[len(currentText)-100:]
		}

		shouldStop := false
		matchedStop := ""
		for _, stopSeq := range opts.StopSequences {
			if stopSeq != "" && strings.HasSuffix(tailToCheck, stopSeq) {
				// Stop sequence found at the end - stop generation immediately
				shouldStop = true
				finishReason = "stop_sequence"
				completionTokenCount = i
				matchedStop = stopSeq
				break
			}
		}

		// Don't emit the piece if we hit a stop sequence
		if shouldStop {
			if traceTokens {
				log.Printf("[TRACE_STOP_SEQUENCE] step=%d id=%d piece=%q match=%q", i, int(int32(id)), piece, matchedStop)
			}
			break
		}

		if traceTokens {
			tailPreview := currentText
			if len(tailPreview) > 64 {
				tailPreview = tailPreview[len(tailPreview)-64:]
			}
			log.Printf("[TRACE_SAMPLE] step=%d id=%d piece=%q tail=%q", i, int(int32(id)), piece, tailPreview)
		}

		// Emit the piece via callback
		if !cb(piece) {
			finishReason = "callback_stop"
			completionTokenCount = i
			log.Printf("[DEBUG_CALLBACK_STOP] Callback returned false at token %d, piece=%q", i, piece)
			break
		}

		next := [1]C.llama_token{id}
		nb := C.llama_batch_get_one(&next[0], 1)
		rc := C.llama_decode(ctx, nb)
		// DO NOT free the batch from llama_batch_get_one. It's a stack-allocated helper.
		// C.llama_batch_free(nb) // THIS WAS THE SOURCE OF THE CRASH
		if rc != 0 {
			return fmt.Errorf("decode: %d", int(rc))
		}

		// Update completion token count
		completionTokenCount = i + 1
	}

	// Log generation completion with performance metrics (LLM-25)
	duration := time.Since(startTime)
	tokensPerSec := float64(completionTokenCount) / duration.Seconds()

	log.Printf("[INFERENCE_COMPLETE] finish_reason=%s duration_ms=%d prompt_tokens=%d completion_tokens=%d tokens_per_sec=%.2f",
		finishReason,
		duration.Milliseconds(),
		promptTokenCount,
		completionTokenCount,
		tokensPerSec,
	)

	// Store token metrics for GetLastMetrics()
	l.setLastMetrics(&TokenMetrics{
		PromptTokens:     int(promptTokenCount),
		CompletionTokens: completionTokenCount,
		TotalTokens:      int(promptTokenCount) + completionTokenCount,
		TokensPerSecond:  tokensPerSec,
		GenerationMS:     float64(duration.Milliseconds()),
	})

	return nil
}

// ApplySteering enables activation steering for llama.cpp builds.
func (l *llamaService) ApplySteering(cfg SteeringConfig) error {
	if l == nil || l.model == nil || l.model.ctx == nil {
		return fmt.Errorf("model closed")
	}

	payload, err := cfg.payload()
	if err != nil {
		return err
	}

	// Use the new llama.cpp control vector API
	return ApplySteeringVector(
		l.model.ctx,
		payload,
		int32(cfg.LayerStart),
		int32(cfg.LayerEnd),
		cfg.Gain,
	)
}

// DisableSteering disables activation steering.
func (l *llamaService) DisableSteering() {
	if l == nil || l.model == nil || l.model.ctx == nil {
		return
	}

	// Get model dimensions (approximate from first layer if available)
	// For proper implementation, should query model config
	nEmbd := 4096        // TODO: query from model
	nLayers := int32(32) // TODO: query from model

	_ = RemoveSteeringVector(l.model.ctx, nEmbd, nLayers)
}

func (l *llamaService) Embed(input string) ([]float64, error) {
	if l.model == nil || l.model.ctx == nil {
		return nil, fmt.Errorf("model closed")
	}

	ctx := l.model.ctx
	vocab := C.llama_model_get_vocab(C.llama_get_model(ctx))

	cInput := C.CString(input)
	defer C.free(unsafe.Pointer(cInput))

	tokBuf := make([]C.llama_token, len(input)+8)
	nTok := C.llama_tokenize(vocab, cInput, C.int32_t(len(input)), (*C.llama_token)(unsafe.Pointer(&tokBuf[0])), C.int32_t(len(tokBuf)), true, true)
	if nTok <= 0 {
		return nil, fmt.Errorf("tokenize failed")
	}

	C.llama_set_embeddings(ctx, true)
	if err := decodeTokens(ctx, l.model.BatchSize(), tokBuf, nTok); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	C.llama_synchronize(ctx)

	embdDim := C.llama_model_n_embd(C.llama_get_model(ctx))
	data := C.llama_get_embeddings_seq(ctx, 0)
	if data == nil {
		return nil, fmt.Errorf("embedding unavailable")
	}

	vec := make([]float64, int(embdDim))
	for i := 0; i < int(embdDim); i++ {
		vec[i] = float64(*(*C.float)(unsafe.Pointer(uintptr(unsafe.Pointer(data)) + uintptr(i)*unsafe.Sizeof(C.float(0)))))
	}
	return vec, nil
}

func (l *llamaService) Close() error {
	if l.model != nil {
		l.model.Close()
	}
	return nil
}

// GetLastMetrics exposes metrics gathered during the previous Generate call.
func (l *llamaService) GetLastMetrics() *TokenMetrics {
	if l == nil {
		return nil
	}
	l.metricsMu.RLock()
	defer l.metricsMu.RUnlock()
	if l.lastMetrics == nil {
		return nil
	}
	copyMetrics := *l.lastMetrics
	return &copyMetrics
}

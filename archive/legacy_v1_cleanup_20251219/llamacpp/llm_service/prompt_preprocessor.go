// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"strings"

	"github.com/spf13/viper"
)

// selectSystemPrompt chooses the appropriate system prompt based on task type or context.
// Task types: "rag", "code", "analysis", "creative", or "" for default.
// Priority: task-specific > tier-specific > global default
func selectSystemPrompt(taskType string, hasContext bool) string {
	// If task type explicitly provided, use task-specific prompt
	if taskType != "" {
		key := "SYSTEM_PROMPT_" + strings.ToUpper(taskType)
		if prompt := viper.GetString(key); prompt != "" {
			return prompt
		}
	}

	// If context is provided (RAG scenario), prefer RAG prompt
	if hasContext {
		if prompt := viper.GetString("SYSTEM_PROMPT_RAG"); prompt != "" {
			return prompt
		}
	}

	// Fallback to default system prompt
	return viper.GetString("SYSTEM_PROMPT")
}

// preprocessPrompt applies Chain-of-Thought (CoT) triggers if the prompt requires reasoning.
// Returns the original prompt with CoT trigger appended if detection enabled and keywords match.
func preprocessPrompt(userPrompt string) string {
	if !viper.GetBool("COT_ENABLED") {
		return userPrompt
	}

	if requiresReasoning(userPrompt) {
		trigger := viper.GetString("COT_TRIGGER")
		if trigger == "" {
			trigger = "Let's think step by step"
		}
		return userPrompt + "\n\n" + trigger + ":"
	}

	return userPrompt
}

// requiresReasoning checks if the prompt contains keywords indicating complex reasoning tasks.
// Uses COT_KEYWORDS config (comma-separated list) for detection.
func requiresReasoning(prompt string) bool {
	keywords := viper.GetString("COT_KEYWORDS")
	if keywords == "" {
		// Default reasoning keywords if not configured
		keywords = "calculate,solve,analyze,why,how many,explain,compare,deduce,reasoning,prove,derive"
	}

	lower := strings.ToLower(prompt)

	for _, kw := range strings.Split(keywords, ",") {
		keyword := strings.TrimSpace(kw)
		if keyword == "" {
			continue
		}

		if strings.Contains(lower, keyword) {
			return true
		}
	}

	return false
}

// detectTaskType attempts to auto-detect the task type from the prompt.
// Returns: "code", "analysis", "creative", or "" if ambiguous.
func detectTaskType(prompt string) string {
	lower := strings.ToLower(prompt)

	// Code generation detection
	codeKeywords := []string{
		"write code", "implement", "function", "debug", "refactor",
		"def ", "func ", "class ", "import ", "package ",
		"<code>", "```", "programming",
	}
	if containsAny(lower, codeKeywords) {
		return "code"
	}

	// Technical analysis detection
	analysisKeywords := []string{
		"analyze", "evaluate", "assess", "investigate",
		"troubleshoot", "diagnose", "examine", "review",
		"technical", "architecture", "design pattern",
	}
	if containsAny(lower, analysisKeywords) {
		return "analysis"
	}

	// Creative writing detection
	creativeKeywords := []string{
		"write a story", "poem", "creative", "imagine",
		"fictional", "narrative", "character", "plot",
		"write about", "describe a scene",
	}
	if containsAny(lower, creativeKeywords) {
		return "creative"
	}

	// Default: ambiguous, use general prompt
	return ""
}

// containsAny checks if the text contains any of the given keywords.
func containsAny(text string, keywords []string) bool {
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

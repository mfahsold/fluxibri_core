// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"fmt"
	"math/rand"
	"strings"
)

// AddPepTalk prefixes the prompt with a short motivational line.
// If no pep talks are provided the original prompt is returned.
func AddPepTalk(prompt string, pepTalks []string) string {
	if len(pepTalks) == 0 {
		return prompt
	}
	return pepTalks[rand.Intn(len(pepTalks))] + "\n" + prompt
}

// WrapInFantasy prepends a world description before the prompt.
// The world string may contain a %s placeholder which will be
// replaced by the original prompt if present.
func WrapInFantasy(world, prompt string) string {
	if world == "" {
		return prompt
	}
	if idx := strings.Index(world, "%s"); idx >= 0 {
		return fmt.Sprintf(world, prompt)
	}
	return world + "\n" + prompt
}

type PromptDecorators struct {
	PepTalk      string
	FantasyWorld string
}

// Apply returns the prompt with all decorators applied in order.
func (d PromptDecorators) Apply(prompt string) string {
	if d.PepTalk != "" {
		prompt = AddPepTalk(prompt, []string{d.PepTalk})
	}
	if d.FantasyWorld != "" {
		prompt = WrapInFantasy(d.FantasyWorld, prompt)
	}
	return prompt
}

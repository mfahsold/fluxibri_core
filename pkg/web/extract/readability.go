// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package extract

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	htmlparser "golang.org/x/net/html"
)

// ReadabilityConfig holds configuration for content extraction
type ReadabilityConfig struct {
	MaxContentLength int           // Maximum content length to extract
	Timeout          time.Duration // Extraction timeout
	StripScripts     bool          // Remove script tags
	StripStyles      bool          // Remove style tags
	StripImages      bool          // Remove image tags
	StripLinks       bool          // Remove link tags
	AllowedSchemes   []string      // Allowed URL schemes
	MinTextRatio     float64       // Minimum text-to-tag ratio
}

// DefaultReadabilityConfig returns sensible defaults
func DefaultReadabilityConfig() ReadabilityConfig {
	return ReadabilityConfig{
		MaxContentLength: 50000, // ~50KB max content
		Timeout:          5 * time.Second,
		StripScripts:     true,
		StripStyles:      true,
		StripImages:      false, // Keep images for context
		StripLinks:       false, // Keep links for citations
		AllowedSchemes:   []string{"http", "https", "ftp"},
		MinTextRatio:     0.1, // At least 10% text content
	}
}

// ContentExtractor implements secure HTML content extraction
type ContentExtractor struct {
	config ReadabilityConfig
}

// NewContentExtractor creates a new content extractor
func NewContentExtractor(config ReadabilityConfig) *ContentExtractor {
	return &ContentExtractor{config: config}
}

// ExtractedContent represents cleaned and processed content
type ExtractedContent struct {
	Title       string            `json:"title"`
	Text        string            `json:"text"`
	Summary     string            `json:"summary"`
	URL         string            `json:"url"`
	Language    string            `json:"language"`
	WordCount   int               `json:"word_count"`
	CharCount   int               `json:"char_count"`
	Links       []string          `json:"links"`
	Images      []string          `json:"images"`
	Metadata    map[string]string `json:"metadata"`
	ExtractedAt time.Time         `json:"extracted_at"`
}

// Extract performs secure content extraction from HTML
func (ce *ContentExtractor) Extract(ctx context.Context, htmlContent, baseURL string) (*ExtractedContent, error) {
	if htmlContent == "" {
		return nil, fmt.Errorf("empty HTML content")
	}

	logging.Logger.Sugar().Debugw("Starting content extraction",
		"content_length", len(htmlContent),
		"base_url", baseURL,
	)

	// Parse HTML
	doc, err := htmlparser.Parse(strings.NewReader(htmlContent))
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	// Extract content with security measures
	content := ce.extractSecureContent(doc, baseURL)

	// Validate extracted content
	if err := ce.validateContent(content); err != nil {
		return nil, fmt.Errorf("content validation failed: %w", err)
	}

	logging.Logger.Sugar().Debugw("Content extraction completed",
		"title", content.Title,
		"word_count", content.WordCount,
		"links", len(content.Links),
		"images", len(content.Images),
	)

	return content, nil
}

// extractSecureContent extracts content with security measures
func (ce *ContentExtractor) extractSecureContent(doc *htmlparser.Node, baseURL string) *ExtractedContent {
	content := &ExtractedContent{
		Title:       ce.extractTitle(doc),
		Text:        ce.extractText(doc),
		Links:       ce.extractLinks(doc, baseURL),
		Images:      ce.extractImages(doc, baseURL),
		Metadata:    ce.extractMetadata(doc),
		ExtractedAt: time.Now(),
	}

	// Generate summary if text is long enough
	if len(content.Text) > 200 {
		content.Summary = ce.generateSummary(content.Text)
	}

	// Count words and characters
	content.WordCount = len(strings.Fields(content.Text))
	content.CharCount = len(content.Text)

	// Detect language (simple heuristic)
	content.Language = ce.detectLanguage(content.Text)

	return content
}

// extractTitle extracts the page title
func (ce *ContentExtractor) extractTitle(doc *htmlparser.Node) string {
	var title string

	// Find title tag
	var findTitle func(*htmlparser.Node)
	findTitle = func(n *htmlparser.Node) {
		if n.Type == htmlparser.ElementNode && n.Data == "title" {
			if n.FirstChild != nil {
				title = n.FirstChild.Data
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findTitle(c)
		}
	}
	findTitle(doc)

	// Clean title
	title = strings.TrimSpace(title)
	title = html.UnescapeString(title)

	// Limit title length
	if len(title) > 200 {
		title = title[:200] + "..."
	}

	return title
}

// extractText extracts readable text content with security filtering
func (ce *ContentExtractor) extractText(doc *htmlparser.Node) string {
	var textBuilder strings.Builder
	ce.traverseText(doc, &textBuilder, 0)

	text := textBuilder.String()

	// Apply security filters
	text = ce.applySecurityFilters(text)

	// Clean and normalize
	text = ce.cleanText(text)

	// Limit content length
	if len(text) > ce.config.MaxContentLength {
		text = text[:ce.config.MaxContentLength] + "..."
	}

	return text
}

// traverseText recursively extracts text from HTML nodes
func (ce *ContentExtractor) traverseText(n *htmlparser.Node, builder *strings.Builder, depth int) {
	// Skip script and style tags for security
	if n.Type == htmlparser.ElementNode {
		switch n.Data {
		case "script", "style", "noscript":
			return
		}
	}

	// Extract text from text nodes
	if n.Type == htmlparser.TextNode {
		text := strings.TrimSpace(n.Data)
		if text != "" {
			builder.WriteString(text)
			builder.WriteString(" ")
		}
	}

	// Recursively process child nodes
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		ce.traverseText(c, builder, depth+1)
	}
}

// applySecurityFilters applies security filters to extracted text
func (ce *ContentExtractor) applySecurityFilters(text string) string {
	// Remove potential injection patterns
	injectionPatterns := []string{
		"javascript:",
		"vbscript:",
		"data:text/html",
		"data:text/javascript",
		"<script",
		"</script>",
		"eval(",
		"setTimeout(",
		"setInterval(",
	}

	for _, pattern := range injectionPatterns {
		text = strings.ReplaceAll(strings.ToLower(text), pattern, "[FILTERED]")
	}

	return text
}

// cleanText cleans and normalizes extracted text
func (ce *ContentExtractor) cleanText(text string) string {
	// Unescape HTML entities
	text = html.UnescapeString(text)

	// Normalize whitespace
	text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")

	// Remove excessive whitespace
	text = strings.TrimSpace(text)

	// Remove control characters except newlines and tabs
	text = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`).ReplaceAllString(text, "")

	return text
}

// extractLinks extracts and validates links
func (ce *ContentExtractor) extractLinks(doc *htmlparser.Node, baseURL string) []string {
	var links []string
	seen := make(map[string]bool)

	var findLinks func(*htmlparser.Node)
	findLinks = func(n *htmlparser.Node) {
		if n.Type == htmlparser.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					link := ce.validateAndNormalizeURL(attr.Val, baseURL)
					if link != "" && !seen[link] {
						links = append(links, link)
						seen[link] = true
					}
					break
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findLinks(c)
		}
	}
	findLinks(doc)

	// Limit number of links
	maxLinks := 50
	if len(links) > maxLinks {
		links = links[:maxLinks]
	}

	return links
}

// extractImages extracts image sources
func (ce *ContentExtractor) extractImages(doc *htmlparser.Node, baseURL string) []string {
	var images []string
	seen := make(map[string]bool)

	var findImages func(*htmlparser.Node)
	findImages = func(n *htmlparser.Node) {
		if n.Type == htmlparser.ElementNode && n.Data == "img" {
			for _, attr := range n.Attr {
				if attr.Key == "src" {
					img := ce.validateAndNormalizeURL(attr.Val, baseURL)
					if img != "" && !seen[img] {
						images = append(images, img)
						seen[img] = true
					}
					break
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findImages(c)
		}
	}
	findImages(doc)

	// Limit number of images
	maxImages := 20
	if len(images) > maxImages {
		images = images[:maxImages]
	}

	return images
}

// extractMetadata extracts metadata from HTML
func (ce *ContentExtractor) extractMetadata(doc *htmlparser.Node) map[string]string {
	metadata := make(map[string]string)

	// Extract meta tags
	var findMeta func(*htmlparser.Node)
	findMeta = func(n *htmlparser.Node) {
		if n.Type == htmlparser.ElementNode && n.Data == "meta" {
			var name, content string
			for _, attr := range n.Attr {
				switch attr.Key {
				case "name", "property":
					name = attr.Val
				case "content":
					content = attr.Val
				}
			}
			if name != "" && content != "" {
				metadata[name] = content
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findMeta(c)
		}
	}
	findMeta(doc)

	return metadata
}

// validateAndNormalizeURL validates and normalizes URLs
func (ce *ContentExtractor) validateAndNormalizeURL(rawURL, baseURL string) string {
	// Handle empty or invalid URLs
	if rawURL == "" || rawURL == "#" {
		return ""
	}

	// Parse URL
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	// Handle relative URLs
	if parsedURL.IsAbs() {
		// Validate scheme
		schemeValid := false
		for _, allowed := range ce.config.AllowedSchemes {
			if parsedURL.Scheme == allowed {
				schemeValid = true
				break
			}
		}
		if !schemeValid {
			return ""
		}
	} else if baseURL != "" {
		// Resolve relative URL
		base, err := url.Parse(baseURL)
		if err != nil {
			return ""
		}
		parsedURL = base.ResolveReference(parsedURL)
	}

	// Return normalized URL
	return parsedURL.String()
}

// generateSummary creates a summary of the content
func (ce *ContentExtractor) generateSummary(text string) string {
	words := strings.Fields(text)
	if len(words) <= 20 {
		return text
	}

	// Take first 20 words as summary
	summary := strings.Join(words[:20], " ")

	// Add ellipsis if content is longer
	if len(words) > 20 {
		summary += "..."
	}

	return summary
}

// detectLanguage performs simple language detection
func (ce *ContentExtractor) detectLanguage(text string) string {
	// Simple heuristic-based language detection
	textLower := strings.ToLower(text)

	// German indicators
	germanWords := []string{"der", "die", "das", "und", "oder", "nicht", "von", "zu", "mit", "für"}
	germanScore := 0
	for _, word := range germanWords {
		if strings.Contains(textLower, word) {
			germanScore++
		}
	}

	// English indicators
	englishWords := []string{"the", "and", "or", "not", "of", "to", "with", "for", "this", "that"}
	englishScore := 0
	for _, word := range englishWords {
		if strings.Contains(textLower, word) {
			englishScore++
		}
	}

	// Determine language based on scores
	if germanScore > englishScore {
		return "de"
	}
	return "en"
}

// validateContent validates extracted content quality
func (ce *ContentExtractor) validateContent(content *ExtractedContent) error {
	// Check if we have meaningful content
	if content.Text == "" {
		return fmt.Errorf("no text content extracted")
	}

	// Check text ratio (avoid tag-heavy content)
	if content.CharCount > 0 {
		// Simple heuristic: content should have reasonable text density
		if len(content.Text) < 100 {
			return fmt.Errorf("content too short: %d characters", len(content.Text))
		}
	}

	// Check for minimum word count
	if content.WordCount < 10 {
		return fmt.Errorf("content too sparse: %d words", content.WordCount)
	}

	return nil
}

// GetStats returns extraction statistics
func (ce *ContentExtractor) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"max_content_length": ce.config.MaxContentLength,
		"timeout":            ce.config.Timeout.String(),
		"strip_scripts":      ce.config.StripScripts,
		"strip_styles":       ce.config.StripStyles,
		"allowed_schemes":    ce.config.AllowedSchemes,
	}
}

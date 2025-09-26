// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"strconv"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/cobra"
)

var xmlPath string
var outPath string

func run(cmd *cobra.Command, args []string) error {
	data, err := os.ReadFile(xmlPath)
	if err != nil {
		return err
	}
	var root struct {
		LineRate string `xml:"line-rate,attr"`
	}
	if err := xml.Unmarshal(data, &root); err != nil {
		return err
	}
	rate, _ := strconv.ParseFloat(root.LineRate, 64)
	percent := int(rate*100.0 + 0.5)
	color := "red"
	if percent >= 85 {
		color = "brightgreen"
	} else if percent >= 50 {
		color = "yellow"
	}
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="110" height="20">
  <linearGradient id="b" x2="0" y2="100%%">
    <stop offset="0" stop-color="#fff" stop-opacity=".7"/>
    <stop offset="1" stop-opacity=".7"/>
  </linearGradient>
  <mask id="a">
    <rect width="110" height="20" rx="3" fill="#fff"/>
  </mask>
  <g mask="url(#a)">
    <rect width="55" height="20" fill="#555"/>
    <rect x="55" width="55" height="20" fill="%s"/>
    <rect width="110" height="20" fill="url(#b)"/>
  </g>
  <g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" text-rendering="geometricPrecision" font-size="11">
    <text x="27.5" y="15" fill="#010101" fill-opacity=".3">coverage</text>
    <text x="27.5" y="14">coverage</text>
    <text x="82.5" y="15" fill="#010101" fill-opacity=".3">%d%%</text>
    <text x="82.5" y="14">%d%%</text>
  </g>
</svg>`, color, percent, percent)
	return os.WriteFile(outPath, []byte(svg), 0o644)
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	root := &cobra.Command{Use: "generate_coverage_badge", Short: "Create coverage badge", RunE: run}
	root.Flags().StringVar(&xmlPath, "xml", "coverage.xml", "coverage XML file")
	root.Flags().StringVar(&outPath, "out", "coverage.svg", "output badge path")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

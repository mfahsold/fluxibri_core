// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package otel

import (
	"context"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// StartFromEnv configures OpenTelemetry tracing using environment variables.
// The returned shutdown function terminates the tracer provider.
func InitTracing(serviceName string) (func(context.Context) error, error) {
	if ep := viper.GetString("OTEL_EXPORTER_OTLP_ENDPOINT"); ep != "" {
		opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(ep)}
		if viper.GetString("OTEL_EXPORTER_OTLP_INSECURE") != "" {
			opts = append(opts, otlptracegrpc.WithInsecure())
		} else {
			opts = append(opts, otlptracegrpc.WithTLSCredentials(insecure.NewCredentials()))
		}
		exporter, err := otlptracegrpc.New(context.Background(), opts...)
		if err != nil {
			return nil, fmt.Errorf("otel: failed to create trace exporter: %w", err)
		}
		res, err := resource.New(context.Background(),
			resource.WithAttributes(
				semconv.ServiceName(viper.GetString("OTEL_SERVICE_NAME")),

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package grpcutil

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// ClientTransportCredentials derives gRPC transport credentials for clients connecting
// to the orchestrator (or other TLS-enabled services). It honours the same
// environment variables that `fluxibri up` forwards to workers so services can reuse
// the local TLS setup without bespoke wiring.
func ClientTransportCredentials(addr string) (credentials.TransportCredentials, error) {
	if isEnabled(viper.GetString("WORKER_INSECURE")) || isEnabled(viper.GetString("GRPC_INSECURE")) {
		return insecure.NewCredentials(), nil
	}

	caPath := firstNonEmpty(viper.GetString("GRPC_CA_FILE"), viper.GetString("CA_CERT"))
	certPath := firstNonEmpty(viper.GetString("TLS_CERT"), viper.GetString("GRPC_CERT_FILE"))
	keyPath := firstNonEmpty(viper.GetString("TLS_KEY"), viper.GetString("GRPC_KEY_FILE"))
	skipVerify := isEnabled(viper.GetString("GRPC_SKIP_VERIFY"))

	if caPath == "" && certPath == "" && keyPath == "" && !skipVerify {
		return insecure.NewCredentials(), nil
	}

	tlsConf := &tls.Config{MinVersion: tls.VersionTLS12}
	if skipVerify {
		tlsConf.InsecureSkipVerify = true
	}

	serverName := strings.TrimSpace(viper.GetString("GRPC_SERVER_NAME"))
	if serverName == "" {
		host := addr
		if host == "" {
			host = firstNonEmpty(viper.GetString("ORCHESTRATOR_HOST"))
		}
		if host == "" {
			host = "localhost"
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		serverName = host
	}
	if serverName != "" {
		tlsConf.ServerName = serverName
	}

	if caPath != "" {
		pem, err := os.ReadFile(resolvePath(caPath))
		if err != nil {
			return nil, fmt.Errorf("read CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if ok := pool.AppendCertsFromPEM(pem); !ok {
			return nil, fmt.Errorf("parse CA bundle")
		}
		tlsConf.RootCAs = pool
	}

	if certPath != "" || keyPath != "" {
		if certPath == "" || keyPath == "" {
			return nil, fmt.Errorf("client TLS certificate/key pair incomplete")
		}
		cert, err := tls.LoadX509KeyPair(resolvePath(certPath), resolvePath(keyPath))
		if err != nil {
			return nil, fmt.Errorf("load client certificate: %w", err)
		}
		tlsConf.Certificates = []tls.Certificate{cert}
	}

	return credentials.NewTLS(tlsConf), nil
}

func isEnabled(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func resolvePath(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	expanded := os.ExpandEnv(p)
	if filepath.IsAbs(expanded) {
		return expanded
	}
	if abs, err := filepath.Abs(expanded); err == nil {
		return abs
	}
	return expanded
}

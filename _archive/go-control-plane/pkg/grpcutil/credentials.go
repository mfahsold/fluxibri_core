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

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// ClientTransportCredentials derives gRPC transport credentials for clients connecting
// to the orchestrator (or other TLS-enabled services). It honours the same
// environment variables that `fluxibri up` forwards to workers so services can reuse
// the local TLS setup without bespoke wiring.
func ClientTransportCredentials(addr string) (credentials.TransportCredentials, error) {
	logging.Logger.Sugar().Debugf("🔍 ClientTransportCredentials called for addr=%s", addr)

	if isEnabled(viper.GetString("WORKER_INSECURE")) || isEnabled(viper.GetString("GRPC_INSECURE")) {
		logging.Logger.Sugar().Infof("🔓 INSECURE mode: WORKER_INSECURE or GRPC_INSECURE enabled")
		return insecure.NewCredentials(), nil
	}

	caPath := firstNonEmpty(
		viper.GetString("GRPC_CA_FILE"),
		viper.GetString("CA_CERT"),
		viper.GetString("RETRIEVER_CA"),
	)
	certPath := firstNonEmpty(
		viper.GetString("TLS_CERT"),
		viper.GetString("GRPC_CERT_FILE"),
		viper.GetString("RETRIEVER_CERT"),
	)
	keyPath := firstNonEmpty(
		viper.GetString("TLS_KEY"),
		viper.GetString("GRPC_KEY_FILE"),
		viper.GetString("RETRIEVER_KEY"),
	)
	skipVerify := isEnabled(viper.GetString("GRPC_SKIP_VERIFY"))

	logging.Logger.Sugar().Debugf("🔍 TLS paths: ca=%s, cert=%s, key=%s, skipVerify=%v", caPath, certPath, keyPath, skipVerify)

	if caPath == "" && certPath == "" && keyPath == "" && !skipVerify {
		logging.Logger.Sugar().Infof("🔓 No TLS config found, using insecure credentials")
		return insecure.NewCredentials(), nil
	}

	tlsConf := &tls.Config{MinVersion: tls.VersionTLS12}
	if skipVerify {
		logging.Logger.Sugar().Warnf("⚠️ TLS certificate verification DISABLED (GRPC_SKIP_VERIFY=true)")
		tlsConf.InsecureSkipVerify = true
	}

	serverName := strings.TrimSpace(firstNonEmpty(
		viper.GetString("GRPC_SERVER_NAME"),
		viper.GetString("RETRIEVER_SERVER_NAME"),
	))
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
		logging.Logger.Sugar().Infof("🎯 TLS ServerName set to: %s", serverName)
	}

	if caPath != "" {
		logging.Logger.Sugar().Debugf("📜 Loading CA certificate from: %s", caPath)
		pem, err := os.ReadFile(resolvePath(caPath))
		if err != nil {
			logging.Logger.Sugar().Errorf("❌ Failed to read CA file %s: %v", caPath, err)
			return nil, fmt.Errorf("read CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if ok := pool.AppendCertsFromPEM(pem); !ok {
			logging.Logger.Sugar().Errorf("❌ Failed to parse CA bundle from: %s", caPath)
			return nil, fmt.Errorf("parse CA bundle")
		}
		tlsConf.RootCAs = pool
		logging.Logger.Sugar().Infof("✅ CA certificate loaded successfully from: %s", caPath)
	}

	if certPath != "" || keyPath != "" {
		if certPath == "" || keyPath == "" {
			logging.Logger.Sugar().Errorf("❌ Client TLS certificate/key pair incomplete: cert=%s, key=%s", certPath, keyPath)
			return nil, fmt.Errorf("client TLS certificate/key pair incomplete")
		}
		logging.Logger.Sugar().Debugf("🔑 Loading client certificate: cert=%s, key=%s", certPath, keyPath)
		cert, err := tls.LoadX509KeyPair(resolvePath(certPath), resolvePath(keyPath))
		if err != nil {
			logging.Logger.Sugar().Errorf("❌ Failed to load client certificate: %v", err)
			return nil, fmt.Errorf("load client certificate: %w", err)
		}
		tlsConf.Certificates = []tls.Certificate{cert}
		logging.Logger.Sugar().Infof("✅ Client certificate loaded successfully")
	}

	logging.Logger.Sugar().Infof("✅ TLS credentials configured: ServerName=%s, CA=%v, ClientCert=%v",
		serverName, caPath != "", certPath != "")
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

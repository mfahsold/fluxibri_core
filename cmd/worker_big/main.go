// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Usage: set WORKER_NAME to override the default name. NODE_IP can be set
// to bypass automatic IP detection.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"github.com/spf13/viper"
	"google.golang.org/grpc/credentials"
)

func workerName() string {
	if n := viper.GetString("WORKER_NAME"); n != "" {
		return n
	}
	return "worker_big"
}

func waitForBackchannel()                           { simpleworker.WaitClient() }
func sendBackchannelRequest(jobID, q string, k int) { simpleworker.SendRequest(jobID, q, k) }

// reference optional helper for optional backchannel usage
var _ = sendBackchannelRequest

func RunE() error {
	if err := config.LoadAll(); err != nil {
		return fmt.Errorf("load env: %w", err)
	}
	if err := logging.InitFromEnv("info"); err != nil {
		return err
	}
	defer logging.Shutdown()
	defer waitForBackchannel()

	backend := flag.String("backend", "", "override FLUXIBRI_BACKEND")
	tlsCert := flag.String("tls-cert", "", "client certificate for the orchestrator")
	tlsKey := flag.String("tls-key", "", "client key for the orchestrator")
	caCert := flag.String("ca-cert", "", "CA certificate to verify the orchestrator")
	insecure := flag.Bool("insecure", false, "skip TLS certificate verification")
	enableStreaming := flag.Bool("enable-streaming", false, "enable Redis token streaming output")
	flag.Parse()
	workerutil.ApplyTLSFlags(tlsCert, tlsKey, caCert)

	if *tlsCert == "" {
		*tlsCert = config.GRPCCertFile()
	}
	if *tlsKey == "" {
		*tlsKey = config.GRPCKeyFile()
	}
	if *caCert == "" {
		*caCert = config.GRPCCAFile()
	}

	var creds credentials.TransportCredentials
	if *tlsCert != "" || *caCert != "" {
		tlsConf := &tls.Config{InsecureSkipVerify: *insecure}
		if *caCert != "" {
			caPEM, err := os.ReadFile(*caCert)
			if err != nil {
				return err
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return fmt.Errorf("parse ca cert")
			}
			tlsConf.RootCAs = pool
		}
		if *tlsCert != "" && *tlsKey != "" {
			cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
			if err != nil {
				return err
			}
			tlsConf.Certificates = []tls.Certificate{cert}
		}
		creds = credentials.NewTLS(tlsConf)
	} else if *insecure {
		// Leave creds nil to use insecure.NewCredentials() in simpleworker
		creds = nil
	} else {
		return fmt.Errorf("no TLS credentials; pass --insecure to disable verification")
	}

	if *backend != "" {
		os.Setenv("FLUXIBRI_BACKEND", *backend)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var backends []string
	if v := strings.TrimSpace(viper.GetString("WORKER_BIG_BACKEND")); v != "" {
		backends = []string{v}
	}

	opt := simpleworker.Options{
		Name:            workerName(),
		ModelEnv:        "BIG_MODEL_PATH",
		QueueEnv:        "JOB_QUEUE_BIG",
		DefaultQueue:    "jobs.big",
		Creds:           creds,
		Tier:            "big",
		Models:          []string{viper.GetString("BIG_MODEL_REPO")},
		Backends:        backends,
		EnableStreaming: *enableStreaming,
	}
	if err := simpleworker.Run(ctx, opt, nil); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}

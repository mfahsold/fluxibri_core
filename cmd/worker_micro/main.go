// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Usage: set WORKER_NAME to override the default name. Use NODE_IP when
// auto-detection picks the wrong address.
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
	"syscall"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"google.golang.org/grpc/credentials"
)

func workerName() string {
	if n := os.Getenv("WORKER_NAME"); n != "" {
		return n
	}
	return "worker_micro"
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

	tlsCert := flag.String("tls-cert", "", "client certificate for the orchestrator")
	tlsKey := flag.String("tls-key", "", "client key for the orchestrator")
	caCert := flag.String("ca-cert", "", "CA certificate to verify the orchestrator")
	insecure := flag.Bool("insecure", false, "skip TLS certificate verification")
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
		creds = credentials.NewTLS(&tls.Config{InsecureSkipVerify: true})
	} else {
		return fmt.Errorf("no TLS credentials; pass --insecure to disable verification")
	}

	opt := simpleworker.Options{
		Name:         workerName(),
		ModelEnv:     "MICRO_MODEL_PATH",
		AltModelEnv:  "WORKER_MICRO_PATH",
		QueueEnv:     "JOB_QUEUE_MICRO",
		DefaultQueue: "jobs.micro",
		Creds:        creds,
		Tier:         "micro",
		Models:       []string{os.Getenv("MICRO_MODEL_REPO")},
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

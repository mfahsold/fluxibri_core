// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voiceworker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
)

// Options configures the voice worker runtime.
type Options struct {
	Name            string
	QueueEnv        string
	DefaultQueue    string
	PipelineFactory func() (Pipeline, error)
	WakeFactory     func() (voice.WakeWatcher, error)
}

// Pipeline defines the methods required by the worker to transcribe audio.
type Pipeline interface {
	Process(ctx context.Context, job voice.Job) (voice.Result, error)
}

// Run executes the voice worker loop until the context is cancelled.
func Run(ctx context.Context, opt Options, ready chan<- struct{}) error {
	if opt.QueueEnv == "" {
		opt.QueueEnv = "VOICE_QUEUE"
	}
	if opt.DefaultQueue == "" {
		opt.DefaultQueue = "jobs.voice"
	}
	if opt.Name == "" {
		opt.Name = "worker_voice"
	}
	if opt.PipelineFactory == nil {
		opt.PipelineFactory = func() (Pipeline, error) {
			return voice.NewPipelineFromEnv()
		}
	}

	host := viper.GetString("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	port := viper.GetString("REDIS_PORT")
	if port == "" {
		port = "6379"
	}
	db := 0
	if v := viper.GetString("REDIS_DB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			db = n
		}
	}
	queue := viper.GetString(opt.QueueEnv)
	if queue == "" {
		queue = opt.DefaultQueue
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", host, port),
		DB:       db,
		Password: viper.GetString("REDIS_PASSWORD"),
	})
	defer func() {
		_ = rdb.Close()
	}()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("voice worker: redis ping: %w", err)
	}

	pipe, err := opt.PipelineFactory()
	if err != nil {
		return err
	}
	if closer, ok := pipe.(interface{ Close() error }); ok {
		defer func() {
			_ = closer.Close()
		}()
	}
	var wake voice.WakeWatcher
	if opt.WakeFactory != nil {
		wake, err = opt.WakeFactory()
	} else {
		wake, err = voice.NewWakeWatcherFromEnv()
	}
	if err != nil {
		return err
	}
	status := voice.StatusFromEnv()
	log := logging.Logger.Sugar()
	if status.Ready {
		log.Infof("voice worker ready: binary=%s model=%s threads=%d sample_rate=%d channels=%d", status.BinaryExec, status.ModelName, status.Threads, status.SampleRate, status.Channels)
		if status.FFmpegPath != "" {
			log.Infof("voice worker ffmpeg: %s", status.FFmpegPath)
		} else if status.FFmpegError != "" {
			log.Warnf("voice worker ffmpeg unavailable: %s", status.FFmpegError)
		}
	} else {
		issues := status.Issues()
		if len(issues) == 0 {
			issues = []string{"unknown voice pipeline issue"}
		}
		log.Warnf("voice worker not fully configured: %s", strings.Join(issues, "; "))
	}
	if wake != nil {
		label := opt.Name
		if label == "" {
			label = "worker_voice"
		}
		log.Infof("voice wake watcher enabled: kind=%s source=%s", wake.Kind(), wake.Source())
		wakeCtx, cancelWake := context.WithCancel(ctx)
		go func() {
			if err := wake.Run(wakeCtx); err != nil && !errors.Is(err, context.Canceled) {
				log.Warnf("voice wake watcher halted: %v", err)
			}
		}()
		go func() {
			for {
				select {
				case <-wakeCtx.Done():
					return
				case ts, ok := <-wake.Events():
					if !ok {
						return
					}
					metrics.VoiceWakeEvents.WithLabelValues(label).Inc()
					metrics.VoiceWakeTimestamp.WithLabelValues(label).Set(float64(ts.Unix()))
				}
			}
		}()
		defer cancelWake()
	}

	if ready != nil {
		select {
		case ready <- struct{}{}:
		default:
		}
	}
	threads, _ := workerutil.WorkerThreadCount("WORKER_THREADS")
	workerutil.ApplyThreadHints(threads)

	consumer := viper.GetString("CONSUMER_NAME")
	if consumer == "" {
		consumer = fmt.Sprintf("%s-%d", opt.Name, os.Getpid())
	}
	group := "voice-" + strings.TrimPrefix(opt.Name, "worker_")
	if err := rdb.XGroupCreateMkStream(ctx, queue, group, "0").Err(); err != nil {
		if !strings.Contains(err.Error(), "BUSYGROUP") {
			return fmt.Errorf("voice worker: create group: %w", err)
		}
	}
	streamBlock := cfgpkg.RedisStreamBlock()
	if streamBlock <= 0 {
		streamBlock = time.Second
	}
	readTimeout := streamBlock + cfgpkg.RedisPubSubTimeout()
	if readTimeout < streamBlock {
		readTimeout = streamBlock + time.Second
	}
	maxBackoff := cfgpkg.RedisStreamBackoff()
	if streamBlock > 0 && (maxBackoff <= 0 || maxBackoff > streamBlock) {
		maxBackoff = streamBlock
	}
	if maxBackoff < 200*time.Millisecond {
		maxBackoff = 200 * time.Millisecond
	}
	readBackoff := workerutil.NewExponentialBackoff(200*time.Millisecond, maxBackoff)
	labelBase := opt.Name
	if labelBase == "" {
		labelBase = "worker_voice"
	}
	processJob := func(job voice.Job) {
		start := time.Now()
		logger := logging.Logger.Sugar()
		jobTimeout := cfgpkg.JobTimeout()
		if job.TimeoutSec > 0 {
			jobTimeout = time.Duration(job.TimeoutSec) * time.Second
		}
		jobCtx, cancelJob := context.WithTimeout(ctx, jobTimeout)
		timer := prometheus.NewTimer(metrics.JobDuration.WithLabelValues(labelBase))
		result, procErr := pipe.Process(jobCtx, job)
		timer.ObserveDuration()
		if procErr == nil {
			streamSegments(jobCtx, rdb, job.JobID, result)
		}
		cancelJob()
		wakeTime := wakeTimeFromJob(job, wake)
		if procErr != nil {
			logger.Errorf("voice job %s failed: %v", job.JobID, procErr)
			payload := map[string]any{"error": procErr.Error()}
			saveCtx, cancelSave := context.WithTimeout(ctx, 2*time.Second)
			saveResult(saveCtx, rdb, job.JobID, payload, labelBase)
			cancelSave()
			rdb.Publish(ctx, streamKey(job.JobID), fmt.Sprintf("[error] %s", procErr.Error()))
			return
		}
		payload := map[string]any{"output": result.Transcript, "duration_ms": time.Since(start).Milliseconds()}
		if len(result.Segments) > 0 {
			payload["segments"] = result.Segments
		}
		if !wakeTime.IsZero() {
			payload["wake_unix_ms"] = wakeTime.UnixMilli()
			if latency := time.Since(wakeTime); latency > 0 {
				metrics.VoiceWakeLatency.WithLabelValues(labelBase).Observe(latency.Seconds())
				payload["wake_latency_ms"] = latency.Milliseconds()
			}
		}
		saveCtx, cancelSave := context.WithTimeout(ctx, 2*time.Second)
		saveResult(saveCtx, rdb, job.JobID, payload, labelBase)
		cancelSave()
		rdb.Publish(ctx, streamKey(job.JobID), "[DONE]")
	}
	useGroups := true
	lastID := "0"
	pending := true

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if useGroups {
			id := ">"
			if pending {
				id = "0"
			}
			ctxRead, cancel := context.WithTimeout(ctx, readTimeout)
			res, err := rdb.XReadGroup(ctxRead, &redis.XReadGroupArgs{
				Group:    group,
				Consumer: consumer,
				Streams:  []string{queue, id},
				Count:    1,
				Block:    streamBlock,
			}).Result()
			cancel()
			if err != nil {
				errLower := strings.ToLower(err.Error())
				if strings.Contains(errLower, "unknown command") {
					logging.Logger.Sugar().Info("voice worker: Redis consumer groups unavailable, falling back to XREAD")
					useGroups = false
					lastID = "0"
					readBackoff.Reset()
					continue
				}
				if strings.Contains(errLower, "nogroup") {
					if createErr := rdb.XGroupCreateMkStream(ctx, queue, group, "0").Err(); createErr != nil && !strings.Contains(createErr.Error(), "BUSYGROUP") {
						logging.Logger.Sugar().Errorf("voice worker: recreate group failed: %v", createErr)
						time.Sleep(readBackoff.Next())
					}
					readBackoff.Reset()
					continue
				}
				if errors.Is(err, context.DeadlineExceeded) {
					readBackoff.Reset()
					continue
				}
				if err == redis.Nil {
					readBackoff.Reset()
					if pending {
						pending = false
					}
					continue
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				logging.Logger.Sugar().Errorf("voice worker: xreadgroup: %v", err)
				time.Sleep(readBackoff.Next())
				continue
			}
			readBackoff.Reset()
			delivered := false
			for _, stream := range res {
				for _, msg := range stream.Messages {
					val, ok := msg.Values["data"].(string)
					if !ok {
						rdb.XAck(ctx, queue, group, msg.ID)
						continue
					}
					var job voice.Job
					if json.Unmarshal([]byte(val), &job) != nil || job.JobID == "" {
						rdb.XAck(ctx, queue, group, msg.ID)
						continue
					}
					processJob(job)
					rdb.XAck(ctx, queue, group, msg.ID)
					delivered = true
					pending = false
				}
			}
			if !delivered {
				pending = false
			}
			continue
		}

		ctxRead, cancel := context.WithTimeout(ctx, readTimeout)
		res, err := rdb.XRead(ctxRead, &redis.XReadArgs{
			Streams: []string{queue, lastID},
			Count:   1,
			Block:   streamBlock,
		}).Result()
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || err == redis.Nil {
				readBackoff.Reset()
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logging.Logger.Sugar().Errorf("voice worker: xread: %v", err)
			time.Sleep(readBackoff.Next())
			continue
		}
		readBackoff.Reset()
		for _, stream := range res {
			for _, msg := range stream.Messages {
				lastID = msg.ID
				val, ok := msg.Values["data"].(string)
				if !ok {
					rdb.XDel(ctx, queue, msg.ID)
					continue
				}
				var job voice.Job
				if json.Unmarshal([]byte(val), &job) != nil || job.JobID == "" {
					rdb.XDel(ctx, queue, msg.ID)
					continue
				}
				processJob(job)
				rdb.XDel(ctx, queue, msg.ID)
			}
		}
	}
}

func streamKey(jobID string) string { return "stream:" + jobID }

func resultKey(jobID string) string { return "result:" + jobID }

func streamSegments(ctx context.Context, rdb *redis.Client, jobID string, res voice.Result) {
	if len(res.Segments) == 0 {
		if res.Transcript != "" {
			_ = rdb.Publish(ctx, streamKey(jobID), res.Transcript).Err()
		}
		return
	}
	for _, seg := range res.Segments {
		if seg.Text == "" {
			continue
		}
		payload, err := json.Marshal(map[string]any{
			"text":  seg.Text,
			"start": seg.Start,
			"end":   seg.End,
		})
		if err != nil {
			continue
		}
		_ = rdb.Publish(ctx, streamKey(jobID), string(payload)).Err()
	}
}

func saveResult(ctx context.Context, rdb *redis.Client, jobID string, payload map[string]any, worker string) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_ = rdb.RPush(ctx, resultKey(jobID), string(data)).Err()
	metrics.JobsProcessed.WithLabelValues(worker).Inc()
}

func wakeTimeFromJob(job voice.Job, watcher voice.WakeWatcher) time.Time {
	if job.WakeUnixMS > 0 {
		return time.UnixMilli(job.WakeUnixMS)
	}
	if watcher != nil {
		return watcher.LastWake()
	}
	return time.Time{}
}

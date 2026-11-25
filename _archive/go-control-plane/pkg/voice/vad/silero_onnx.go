// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build onnx && cgo

package vad

import (
	"encoding/binary"
	"errors"
	"math"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

var sileroOnce struct {
	sync.Once
	err error
}

func initOrtOnce() error {
	sileroOnce.Do(func() {
		sileroOnce.err = ort.InitializeEnvironment()
	})
	return sileroOnce.err
}

// SileroVAD wraps the Silero ONNX model.
type SileroVAD struct {
	session          *ort.DynamicAdvancedSession
	sampleRate       int
	chunkSamples     int
	contextSamples   int
	threshold        float32
	minSpeechChunks  int
	minSilenceChunks int
	padChunks        int

	state    []float32
	context  []float32
	residual []int16

	inSpeech      bool
	speechChunks  int
	silenceChunks int
	holdChunks    int

	mu sync.Mutex
}

// NewSilero loads a Silero ONNX model when built with the `onnx` tag.
func NewSilero(cfg SileroConfig) (Detector, error) {
	if cfg.ModelPath == "" {
		return nil, errors.New("silero vad: model path required")
	}
	if err := initOrtOnce(); err != nil {
		return nil, err
	}

	sr := cfg.SampleRate
	if sr == 0 {
		sr = 16000
	}
	if sr != 16000 {
		return nil, errors.New("silero vad currently supports 16kHz only")
	}

	opts, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	if err := opts.SetIntraOpNumThreads(1); err != nil {
		return nil, err
	}
	if err := opts.SetInterOpNumThreads(1); err != nil {
		return nil, err
	}

	inputs := []string{"input", "state", "sr"}
	outputs := []string{"output", "state"}
	sess, err := ort.NewDynamicAdvancedSession(cfg.ModelPath, inputs, outputs, opts)
	if err != nil {
		return nil, err
	}

	chunkSamples := sr * 32 / 1000
	if chunkSamples == 0 {
		chunkSamples = 512
	}
	contextSamples := chunkSamples / 8
	if contextSamples == 0 {
		contextSamples = 64
	}

	threshold := cfg.Threshold
	if threshold <= 0 {
		threshold = 0.5
	}
	frameMs := float64(chunkSamples) * 1000.0 / float64(sr)
	if frameMs <= 0 {
		frameMs = 32
	}
	minSpeechMs := cfg.MinSpeechMs
	if minSpeechMs <= 0 {
		minSpeechMs = 250
	}
	minSilenceMs := cfg.MinSilenceMs
	if minSilenceMs <= 0 {
		minSilenceMs = 100
	}
	padMs := cfg.SpeechPadMs
	if padMs < 0 {
		padMs = 0
	}

	minSpeechChunks := int(math.Ceil(float64(minSpeechMs) / frameMs))
	if minSpeechChunks < 1 {
		minSpeechChunks = 1
	}
	minSilenceChunks := int(math.Ceil(float64(minSilenceMs) / frameMs))
	if minSilenceChunks < 1 {
		minSilenceChunks = 1
	}
	padChunks := int(math.Ceil(float64(padMs) / frameMs))

	v := &SileroVAD{
		session:          sess,
		sampleRate:       sr,
		chunkSamples:     chunkSamples,
		contextSamples:   contextSamples,
		threshold:        threshold,
		minSpeechChunks:  minSpeechChunks,
		minSilenceChunks: minSilenceChunks,
		padChunks:        padChunks,
		state:            make([]float32, 2*1*128),
		context:          make([]float32, contextSamples),
	}
	return v, nil
}

func (s *SileroVAD) Push(pcm []byte) (bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(pcm) < 2 {
		return false, false
	}
	samples := len(pcm) / 2
	tmp := make([]int16, samples)
	for i := 0; i < samples; i++ {
		tmp[i] = int16(binary.LittleEndian.Uint16(pcm[2*i : 2*i+2]))
	}
	s.residual = append(s.residual, tmp...)
	var start, end bool
	for len(s.residual) >= s.chunkSamples {
		chunk := make([]int16, s.chunkSamples)
		copy(chunk, s.residual[:s.chunkSamples])
		s.residual = s.residual[s.chunkSamples:]
		prob, err := s.forward(chunk)
		if err != nil {
			continue
		}
		st, ed := s.update(prob)
		start = start || st
		end = end || ed
	}
	return start, end
}

func (s *SileroVAD) forward(chunk []int16) (float32, error) {
	inputLen := s.contextSamples + len(chunk)
	data := make([]float32, inputLen)
	copy(data, s.context)
	for i, sample := range chunk {
		data[s.contextSamples+i] = float32(sample) / 32768.0
	}

	inputTensor, err := ort.NewTensor[float32](ort.NewShape(1, int64(inputLen)), data)
	if err != nil {
		return 0, err
	}
	stateTensor, err := ort.NewTensor[float32](ort.NewShape(2, 1, 128), s.state)
	if err != nil {
		inputTensor.Destroy()
		return 0, err
	}
	srTensor, err := ort.NewTensor[int64](ort.NewShape(1), []int64{int64(s.sampleRate)})
	if err != nil {
		inputTensor.Destroy()
		stateTensor.Destroy()
		return 0, err
	}

	inputs := []ort.Value{inputTensor, stateTensor, srTensor}
	outputs := make([]ort.Value, 2)
	err = s.session.Run(inputs, outputs)
	inputTensor.Destroy()
	stateTensor.Destroy()
	srTensor.Destroy()
	if err != nil {
		for _, o := range outputs {
			if o != nil {
				o.Destroy()
			}
		}
		return 0, err
	}

	outTensor, ok := outputs[0].(*ort.Tensor[float32])
	if !ok {
		for _, o := range outputs {
			if o != nil {
				o.Destroy()
			}
		}
		return 0, errors.New("silero vad: unexpected output tensor type")
	}
	probs := outTensor.GetData()
	prob := float32(0)
	if len(probs) > 0 {
		prob = probs[len(probs)-1]
	}
	outTensor.Destroy()

	stateOut, ok := outputs[1].(*ort.Tensor[float32])
	if ok {
		data := stateOut.GetData()
		copy(s.state, data)
		stateOut.Destroy()
	} else {
		outputs[1].Destroy()
	}

	if len(data) >= s.contextSamples {
		copy(s.context, data[inputLen-s.contextSamples:])
	}
	return prob, nil
}

func (s *SileroVAD) update(prob float32) (bool, bool) {
	start := false
	end := false
	if prob >= s.threshold {
		s.speechChunks++
		s.silenceChunks = 0
		s.holdChunks = s.padChunks
		if !s.inSpeech && s.speechChunks >= s.minSpeechChunks {
			s.inSpeech = true
			start = true
		}
	} else {
		if s.inSpeech {
			s.silenceChunks++
			if s.holdChunks > 0 {
				s.holdChunks--
			}
			if s.silenceChunks >= s.minSilenceChunks && s.holdChunks <= 0 {
				s.inSpeech = false
				s.speechChunks = 0
				s.silenceChunks = 0
				s.holdChunks = 0
				end = true
			}
		} else {
			s.speechChunks = 0
		}
	}
	return start, end
}

func (s *SileroVAD) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state {
		s.state[i] = 0
	}
	for i := range s.context {
		s.context[i] = 0
	}
	s.residual = s.residual[:0]
	s.inSpeech = false
	s.speechChunks = 0
	s.silenceChunks = 0
	s.holdChunks = 0
}

func (s *SileroVAD) Close() error {
	if s.session != nil {
		s.session.Destroy()
	}
	return nil
}

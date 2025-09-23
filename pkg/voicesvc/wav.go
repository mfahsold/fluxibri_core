// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voicesvc

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
)

// wavWriter writes a simple PCM s16le WAV file with a fixed header updated on Close.
type WAVWriter struct {
	f          *os.File
	sampleRate int
	channels   int
	dataBytes  int64
}

func NewWAVWriter(f *os.File, sampleRate, channels int) (*WAVWriter, error) {
	w := &WAVWriter{f: f, sampleRate: sampleRate, channels: channels}
	if err := w.writeHeader(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *WAVWriter) SetFormat(sampleRate, channels int) {
	// format is only finalized on Close; no-op for mid-stream changes
	if sampleRate > 0 {
		w.sampleRate = sampleRate
	}
	if channels > 0 {
		w.channels = channels
	}
}

func (w *WAVWriter) Write(p []byte) (int, error) {
	n, err := w.f.Write(p)
	w.dataBytes += int64(n)
	return n, err
}

func (w *WAVWriter) Close() error {
	// finalize header with sizes
	if _, err := w.f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := w.writeHeader(); err != nil {
		return err
	}
	// place file cursor to end for completeness
	if _, err := w.f.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	return w.f.Close()
}

func (w *WAVWriter) writeHeader() error {
	// Constants
	bitsPerSample := 16
	byteRate := w.sampleRate * w.channels * bitsPerSample / 8
	blockAlign := w.channels * bitsPerSample / 8

	// RIFF header
	if _, err := w.f.Write([]byte("RIFF")); err != nil {
		return err
	}
	// ChunkSize = 36 + Subchunk2Size
	chunkSize := uint32(36 + w.dataBytes)
	if err := binary.Write(w.f, binary.LittleEndian, chunkSize); err != nil {
		return err
	}
	if _, err := w.f.Write([]byte("WAVE")); err != nil {
		return err
	}

	// fmt subchunk
	if _, err := w.f.Write([]byte("fmt ")); err != nil {
		return err
	}
	if err := binary.Write(w.f, binary.LittleEndian, uint32(16)); err != nil {
		return err
	} // Subchunk1Size
	if err := binary.Write(w.f, binary.LittleEndian, uint16(1)); err != nil {
		return err
	} // AudioFormat PCM
	if err := binary.Write(w.f, binary.LittleEndian, uint16(w.channels)); err != nil {
		return err
	}
	if err := binary.Write(w.f, binary.LittleEndian, uint32(w.sampleRate)); err != nil {
		return err
	}
	if err := binary.Write(w.f, binary.LittleEndian, uint32(byteRate)); err != nil {
		return err
	}
	if err := binary.Write(w.f, binary.LittleEndian, uint16(blockAlign)); err != nil {
		return err
	}
	if err := binary.Write(w.f, binary.LittleEndian, uint16(bitsPerSample)); err != nil {
		return err
	}

	// data subchunk
	if _, err := w.f.Write([]byte("data")); err != nil {
		return err
	}
	if err := binary.Write(w.f, binary.LittleEndian, uint32(w.dataBytes)); err != nil {
		return err
	}
	return nil
}

// EncodeWAV builds a minimal PCM s16le WAV byte slice for the given PCM data.
// The input pcm must be little-endian signed 16-bit samples interleaved by channel.
func EncodeWAV(sampleRate, channels int, pcm []byte) []byte {
	bitsPerSample := 16
	byteRate := sampleRate * channels * bitsPerSample / 8
	blockAlign := channels * bitsPerSample / 8
	dataBytes := len(pcm)

	buf := &bytes.Buffer{}
	// RIFF
	buf.WriteString("RIFF")
	chunkSize := uint32(36 + dataBytes)
	_ = binary.Write(buf, binary.LittleEndian, chunkSize)
	buf.WriteString("WAVE")
	// fmt chunk
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16)) // PCM fmt size
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))  // PCM format
	_ = binary.Write(buf, binary.LittleEndian, uint16(channels))
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(byteRate))
	_ = binary.Write(buf, binary.LittleEndian, uint16(blockAlign))
	_ = binary.Write(buf, binary.LittleEndian, uint16(bitsPerSample))
	// data chunk
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataBytes))
	buf.Write(pcm)
	return buf.Bytes()
}

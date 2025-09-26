// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_native

package memvid

import (
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"os"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

const qrMagic = "MQR1"

type qrNativeEncoder struct{}

func (qrNativeEncoder) check(*Store) error { return nil }

func (qrNativeEncoder) encodeSegments(s *Store, segs []string) error {
	if len(segs) == 0 {
		if err := os.Remove(s.videoPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	frames := make([]qrFrame, len(segs))
	for i, seg := range segs {
		frame, err := encodeQRFrame(seg)
		if err != nil {
			logging.Logger.Sugar().Warnf("memvid native encode fallback: %v", err)
			frame = frameFromImage(segmentImageFallback(seg))
		}
		frames[i] = frame
	}
	tmp := s.videoPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := f.Write([]byte(qrMagic)); err != nil {
		f.Close()
		return err
	}
	if err := binary.Write(f, binary.BigEndian, uint32(len(frames))); err != nil {
		f.Close()
		return err
	}
	for _, frame := range frames {
		if err := frame.write(f); err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.videoPath)
}

func (qrNativeEncoder) decodeSegments(s *Store) ([]string, error) {
	f, err := os.Open(s.videoPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := expectMagic(f); err != nil {
		return nil, err
	}
	count, err := readCount(f)
	if err != nil {
		return nil, err
	}
	res := make([]string, 0, count)
	for i := 0; i < int(count); i++ {
		frame, err := readFrame(f)
		if err != nil {
			return nil, err
		}
		res = append(res, decodeImage(frame.toImage()))
	}
	return res, nil
}

func (qrNativeEncoder) decodeFrame(s *Store, idx int) (string, error) {
	f, err := os.Open(s.videoPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := expectMagic(f); err != nil {
		return "", err
	}
	count, err := readCount(f)
	if err != nil {
		return "", err
	}
	if idx < 0 || idx >= int(count) {
		return "", fmt.Errorf("memvid: frame %d out of range", idx)
	}
	for i := 0; i <= idx; i++ {
		frame, err := readFrame(f)
		if err != nil {
			return "", err
		}
		if i == idx {
			return decodeImage(frame.toImage()), nil
		}
	}
	return "", io.EOF
}

type qrFrame struct {
	width  uint16
	height uint16
	data   []byte
}

func frameFromImage(img image.Image) qrFrame {
	gray := toGray(img)
	bounds := gray.Bounds()
	data := extractTight(gray)
	return qrFrame{width: uint16(bounds.Dx()), height: uint16(bounds.Dy()), data: data}
}

func (f qrFrame) write(w io.Writer) error {
	if err := binary.Write(w, binary.BigEndian, f.width); err != nil {
		return err
	}
	if err := binary.Write(w, binary.BigEndian, f.height); err != nil {
		return err
	}
	if err := binary.Write(w, binary.BigEndian, uint32(len(f.data))); err != nil {
		return err
	}
	_, err := w.Write(f.data)
	return err
}

func readFrame(r io.Reader) (qrFrame, error) {
	var width uint16
	var height uint16
	if err := binary.Read(r, binary.BigEndian, &width); err != nil {
		return qrFrame{}, err
	}
	if err := binary.Read(r, binary.BigEndian, &height); err != nil {
		return qrFrame{}, err
	}
	var size uint32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return qrFrame{}, err
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return qrFrame{}, err
	}
	return qrFrame{width: width, height: height, data: buf}, nil
}

func (f qrFrame) toImage() image.Image {
	return grayFromData(int(f.width), int(f.height), f.data)
}

func expectMagic(r io.Reader) error {
	head := make([]byte, len(qrMagic))
	if _, err := io.ReadFull(r, head); err != nil {
		return err
	}
	if string(head) != qrMagic {
		return fmt.Errorf("memvid: invalid native container")
	}
	return nil
}

func readCount(r io.Reader) (uint32, error) {
	var count uint32
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return 0, err
	}
	return count, nil
}

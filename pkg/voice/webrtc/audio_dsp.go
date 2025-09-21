package webrtc

import (
    "encoding/binary"
    "math"

    "github.com/pion/rtp"
    gopus "layeh.com/gopus"
)

// decodeOpusPacket decodes an Opus RTP payload into PCM16 samples (interleaved).
func decodeOpusPacket(dec *gopus.Decoder, pkt *rtp.Packet) ([]int16, error) {
    // Use 20ms frames at 48kHz by default: 960 samples per channel
    const frameSize = 960
    // false = no FEC. We rely on WebRTC jitter buffer for reordering.
    pcm, err := dec.Decode(pkt.Payload, frameSize, false)
    if err != nil {
        return nil, err
    }
    return pcm, nil
}

// resampleMixPCM16 converts interleaved PCM16 from srcRate/srcCh to dstRate/dstCh and returns raw bytes (LE).
func resampleMixPCM16(pcm []int16, srcRate, srcCh, dstRate, dstCh int) []byte {
    if len(pcm) == 0 {
        return nil
    }
    if srcCh <= 0 {
        srcCh = 1
    }
    if dstCh <= 0 {
        dstCh = 1
    }
    // First, channel mix to mono if needed
    mixed := pcm
    if srcCh > 1 && dstCh == 1 {
        frames := len(pcm) / srcCh
        mono := make([]int16, frames)
        for i := 0; i < frames; i++ {
            sum := 0
            for c := 0; c < srcCh; c++ {
                sum += int(pcm[i*srcCh+c])
            }
            mono[i] = int16(sum / srcCh)
        }
        mixed = mono
    } else if srcCh == 1 && dstCh == 2 {
        // Duplicate mono to stereo
        frames := len(pcm)
        stereo := make([]int16, frames*2)
        for i := 0; i < frames; i++ {
            v := pcm[i]
            stereo[2*i] = v
            stereo[2*i+1] = v
        }
        mixed = stereo
    }

    // Then, resample to target rate (naive nearest-neighbor or simple decimation for 48k->16k)
    if srcRate <= 0 {
        srcRate = 48000
    }
    if dstRate <= 0 || dstRate == srcRate {
        // No resample; just return bytes
        out := make([]byte, len(mixed)*2)
        for i, v := range mixed {
            binary.LittleEndian.PutUint16(out[2*i:], uint16(v))
        }
        return out
    }

    ratio := float64(dstRate) / float64(srcRate)
    dstLen := int(math.Round(float64(len(mixed)) * ratio))
    if dstLen <= 0 {
        return nil
    }
    res := make([]int16, dstLen)
    for i := 0; i < dstLen; i++ {
        srcIdx := int(math.Round(float64(i) / ratio))
        if srcIdx >= len(mixed) {
            srcIdx = len(mixed) - 1
        }
        res[i] = mixed[srcIdx]
    }
    out := make([]byte, len(res)*2)
    for i, v := range res {
        binary.LittleEndian.PutUint16(out[2*i:], uint16(v))
    }
    return out
}

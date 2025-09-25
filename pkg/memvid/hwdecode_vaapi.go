// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_vaapi

package memvid

/*
#cgo pkg-config: libavformat libavcodec libavutil

#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/hwcontext.h>
#include <libavutil/imgutils.h>
#include <libavutil/avstring.h>
#include <stdlib.h>

static enum AVPixelFormat hw_pix_fmt_vaapi = AV_PIX_FMT_NONE;

static enum AVPixelFormat get_hw_format_vaapi(AVCodecContext *ctx, const enum AVPixelFormat *pix_fmts) {
    const enum AVPixelFormat *p;
    for (p = pix_fmts; *p != -1; p++) {
        if (*p == hw_pix_fmt_vaapi)
            return *p;
    }
    return AV_PIX_FMT_NONE;
}

static int hw_decoder_init_vaapi(AVCodecContext *ctx, const enum AVHWDeviceType type) {
    int err = 0;
    AVBufferRef *hw_device_ctx = NULL;
    if ((err = av_hwdevice_ctx_create(&hw_device_ctx, type, NULL, NULL, 0)) < 0) {
        return err;
    }
    ctx->hw_device_ctx = av_buffer_ref(hw_device_ctx);
    av_buffer_unref(&hw_device_ctx);
    return 0;
}

static int probe_vaapi_decode(const char* filename, int max_frames, int *out_frames, int *out_w, int *out_h) {
    AVFormatContext *input_ctx = NULL;
    int video_stream = -1;
    int ret = 0;
    *out_frames = 0;
    *out_w = 0;
    *out_h = 0;

    if ((ret = avformat_open_input(&input_ctx, filename, NULL, NULL)) < 0) {
        return ret;
    }
    if ((ret = avformat_find_stream_info(input_ctx, NULL)) < 0) {
        avformat_close_input(&input_ctx);
        return ret;
    }
    for (unsigned int i = 0; i < input_ctx->nb_streams; i++) {
        if (input_ctx->streams[i]->codecpar->codec_type == AVMEDIA_TYPE_VIDEO) {
            video_stream = i;
            break;
        }
    }
    if (video_stream < 0) {
        avformat_close_input(&input_ctx);
        return AVERROR_STREAM_NOT_FOUND;
    }
    AVCodecParameters *codecpar = input_ctx->streams[video_stream]->codecpar;
    const AVCodec *decoder = avcodec_find_decoder(codecpar->codec_id);
    if (!decoder) {
        avformat_close_input(&input_ctx);
        return AVERROR_DECODER_NOT_FOUND;
    }
    enum AVHWDeviceType type = av_hwdevice_find_type_by_name("vaapi");
    if (type == AV_HWDEVICE_TYPE_NONE) {
        avformat_close_input(&input_ctx);
        return AVERROR_BUG;
    }
    for (int i = 0;; i++) {
        const AVCodecHWConfig *config = avcodec_get_hw_config(decoder, i);
        if (!config) {
            avformat_close_input(&input_ctx);
            return AVERROR(38);
        }
        if (config->methods & AV_CODEC_HW_CONFIG_METHOD_HW_DEVICE_CTX &&
            config->device_type == type) {
            hw_pix_fmt_vaapi = config->pix_fmt;
            break;
        }
    }
    AVCodecContext *decoder_ctx = avcodec_alloc_context3(decoder);
    if (!decoder_ctx) {
        avformat_close_input(&input_ctx);
        return AVERROR(12);
    }
    if ((ret = avcodec_parameters_to_context(decoder_ctx, codecpar)) < 0) {
        avcodec_free_context(&decoder_ctx);
        avformat_close_input(&input_ctx);
        return ret;
    }
    decoder_ctx->get_format = get_hw_format_vaapi;
    if ((ret = hw_decoder_init_vaapi(decoder_ctx, type)) < 0) {
        avcodec_free_context(&decoder_ctx);
        avformat_close_input(&input_ctx);
        return ret;
    }
    if ((ret = avcodec_open2(decoder_ctx, decoder, NULL)) < 0) {
        avcodec_free_context(&decoder_ctx);
        avformat_close_input(&input_ctx);
        return ret;
    }
    AVPacket *pkt = av_packet_alloc();
    AVFrame *frame = av_frame_alloc();
    int got = 0;
    while ((ret = av_read_frame(input_ctx, pkt)) >= 0) {
        if (pkt->stream_index == video_stream) {
            if ((ret = avcodec_send_packet(decoder_ctx, pkt)) < 0) {
                ret = 0;
            }
            while ((ret = avcodec_receive_frame(decoder_ctx, frame)) >= 0) {
                got++;
                if (*out_w == 0) {
                    *out_w = frame->width;
                    *out_h = frame->height;
                }
                av_frame_unref(frame);
                if (max_frames > 0 && got >= max_frames) break;
            }
            if (ret == AVERROR(EAGAIN)) ret = 0;
        }
        av_packet_unref(pkt);
        if (max_frames > 0 && got >= max_frames) break;
    }
    avcodec_send_packet(decoder_ctx, NULL);
    while (avcodec_receive_frame(decoder_ctx, frame) >= 0) {
        got++;
        av_frame_unref(frame);
        if (max_frames > 0 && got >= max_frames) break;
    }
    *out_frames = got;
    av_frame_free(&frame);
    av_packet_free(&pkt);
    avcodec_free_context(&decoder_ctx);
    avformat_close_input(&input_ctx);
    return 0;
}
*/
import "C"

import (
    "fmt"
    "unsafe"
)

func ProbeVAAPIZeroCopy(videoPath string, maxFrames int) (*CUDAHWProbe, error) { // reuse struct
    cpath := C.CString(videoPath)
    defer C.free(unsafe.Pointer(cpath))
    var cFrames, cW, cH C.int
    if ret := C.probe_vaapi_decode(cpath, C.int(maxFrames), &cFrames, &cW, &cH); ret != 0 {
        return nil, fmt.Errorf("vaapi hw decode probe failed: %d", int(ret))
    }
    return &CUDAHWProbe{Frames: int(cFrames), Width: int(cW), Height: int(cH)}, nil
}


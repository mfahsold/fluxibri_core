// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_cuda

package memvid

/*
#cgo pkg-config: libavformat libavcodec libavutil libswscale

#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/hwcontext.h>
#include <libavutil/imgutils.h>
#include <libavutil/avstring.h>
#include <libavutil/mem.h>
#include <libavutil/pixfmt.h>
#include <libswscale/swscale.h>
#include <stdlib.h>

static enum AVPixelFormat hw_pix_fmt = AV_PIX_FMT_NONE;

static enum AVPixelFormat get_hw_format(AVCodecContext *ctx, const enum AVPixelFormat *pix_fmts) {
    const enum AVPixelFormat *p;
    for (p = pix_fmts; *p != -1; p++) {
        if (*p == hw_pix_fmt)
            return *p;
    }
    return AV_PIX_FMT_NONE;
}

static int hw_decoder_init(AVCodecContext *ctx, const enum AVHWDeviceType type) {
    int err = 0;
    AVBufferRef *hw_device_ctx = NULL;
    if ((err = av_hwdevice_ctx_create(&hw_device_ctx, type, NULL, NULL, 0)) < 0) {
        return err;
    }
    ctx->hw_device_ctx = av_buffer_ref(hw_device_ctx);
    av_buffer_unref(&hw_device_ctx);
    return 0;
}

// probe_cuda_decode opens a video, sets up CUDA HW decode and counts up to max_frames
// frames that land in device memory (zero-copy surfaces). It returns width/height
// of the first decoded frame for convenience.
static int probe_cuda_decode(const char* filename, int max_frames, int *out_frames, int *out_w, int *out_h) {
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
    enum AVHWDeviceType type = av_hwdevice_find_type_by_name("cuda");
    if (type == AV_HWDEVICE_TYPE_NONE) {
        avformat_close_input(&input_ctx);
        return AVERROR_BUG;
    }
    for (int i = 0;; i++) {
        const AVCodecHWConfig *config = avcodec_get_hw_config(decoder, i);
        if (!config) {
            avformat_close_input(&input_ctx);
            return AVERROR(38); // ENOSYS
        }
        if (config->methods & AV_CODEC_HW_CONFIG_METHOD_HW_DEVICE_CTX &&
            config->device_type == type) {
            hw_pix_fmt = config->pix_fmt;
            break;
        }
    }
    AVCodecContext *decoder_ctx = avcodec_alloc_context3(decoder);
    if (!decoder_ctx) {
        avformat_close_input(&input_ctx);
        return AVERROR(12); // ENOMEM
    }
    if ((ret = avcodec_parameters_to_context(decoder_ctx, codecpar)) < 0) {
        avcodec_free_context(&decoder_ctx);
        avformat_close_input(&input_ctx);
        return ret;
    }
    decoder_ctx->get_format = get_hw_format;
    if ((ret = hw_decoder_init(decoder_ctx, type)) < 0) {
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
                ret = 0; // continue
            }
            while ((ret = avcodec_receive_frame(decoder_ctx, frame)) >= 0) {
                if (frame->format == hw_pix_fmt) {
                    got++;
                    if (*out_w == 0) {
                        *out_w = frame->width;
                        *out_h = frame->height;
                    }
                } else {
                    got++;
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

static int decode_cuda_frame(const char* filename, int target, uint8_t **out_buf, int *out_size, int *out_w, int *out_h) {
    AVFormatContext *input_ctx = NULL;
    AVCodecContext *decoder_ctx = NULL;
    AVPacket *pkt = NULL;
    AVFrame *frame = NULL;
    AVFrame *sw_frame = NULL;
    AVFrame *rgb_frame = NULL;
    struct SwsContext *sws = NULL;
    int video_stream = -1;
    int ret = 0;
    int current = -1;
    int done = 0;

    *out_buf = NULL;
    *out_size = 0;
    *out_w = 0;
    *out_h = 0;

    if (target < 0) {
        return AVERROR(EINVAL);
    }

    if ((ret = avformat_open_input(&input_ctx, filename, NULL, NULL)) < 0) {
        goto cleanup;
    }
    if ((ret = avformat_find_stream_info(input_ctx, NULL)) < 0) {
        goto cleanup;
    }
    for (unsigned int i = 0; i < input_ctx->nb_streams; i++) {
        if (input_ctx->streams[i]->codecpar->codec_type == AVMEDIA_TYPE_VIDEO) {
            video_stream = i;
            break;
        }
    }
    if (video_stream < 0) {
        ret = AVERROR_STREAM_NOT_FOUND;
        goto cleanup;
    }

    AVCodecParameters *codecpar = input_ctx->streams[video_stream]->codecpar;
    const AVCodec *decoder = avcodec_find_decoder(codecpar->codec_id);
    if (!decoder) {
        ret = AVERROR_DECODER_NOT_FOUND;
        goto cleanup;
    }

    enum AVHWDeviceType type = av_hwdevice_find_type_by_name("cuda");
    if (type == AV_HWDEVICE_TYPE_NONE) {
        ret = AVERROR(38); // ENOSYS
        goto cleanup;
    }
    for (int i = 0;; i++) {
        const AVCodecHWConfig *config = avcodec_get_hw_config(decoder, i);
        if (!config) {
            ret = AVERROR(38); // ENOSYS
            goto cleanup;
        }
        if (config->methods & AV_CODEC_HW_CONFIG_METHOD_HW_DEVICE_CTX &&
            config->device_type == type) {
            hw_pix_fmt = config->pix_fmt;
            break;
        }
    }

    decoder_ctx = avcodec_alloc_context3(decoder);
    if (!decoder_ctx) {
        ret = AVERROR(12); // ENOMEM
        goto cleanup;
    }
    if ((ret = avcodec_parameters_to_context(decoder_ctx, codecpar)) < 0) {
        goto cleanup;
    }
    decoder_ctx->get_format = get_hw_format;
    if ((ret = hw_decoder_init(decoder_ctx, type)) < 0) {
        goto cleanup;
    }
    if ((ret = avcodec_open2(decoder_ctx, decoder, NULL)) < 0) {
        goto cleanup;
    }

    pkt = av_packet_alloc();
    frame = av_frame_alloc();
    sw_frame = av_frame_alloc();
    rgb_frame = av_frame_alloc();
    if (!pkt || !frame || !sw_frame || !rgb_frame) {
        ret = AVERROR(12);
        goto cleanup;
    }

    while (!done && (ret = av_read_frame(input_ctx, pkt)) >= 0) {
        if (pkt->stream_index == video_stream) {
            ret = avcodec_send_packet(decoder_ctx, pkt);
            if (ret == AVERROR(EAGAIN)) {
                ret = 0;
            } else if (ret < 0) {
                goto cleanup;
            }
            while ((ret = avcodec_receive_frame(decoder_ctx, frame)) >= 0) {
                AVFrame *src = frame;
                if (frame->format == hw_pix_fmt) {
                    if ((ret = av_hwframe_transfer_data(sw_frame, frame, 0)) < 0) {
                        goto cleanup;
                    }
                    src = sw_frame;
                }
                current++;
                if (current == target) {
                    AVFrame *convert = src;
                    if (src->format != AV_PIX_FMT_RGB24) {
                        sws = sws_getCachedContext(sws,
                            src->width, src->height, (enum AVPixelFormat)src->format,
                            src->width, src->height, AV_PIX_FMT_RGB24,
                            SWS_BILINEAR, NULL, NULL, NULL);
                        if (!sws) {
                            ret = AVERROR(ENOMEM);
                            goto cleanup;
                        }
                        av_frame_unref(rgb_frame);
                        rgb_frame->format = AV_PIX_FMT_RGB24;
                        rgb_frame->width = src->width;
                        rgb_frame->height = src->height;
                        if ((ret = av_frame_get_buffer(rgb_frame, 1)) < 0) {
                            goto cleanup;
                        }
                        if (sws_scale(sws, (const uint8_t * const*)src->data, src->linesize,
                                      0, src->height, rgb_frame->data, rgb_frame->linesize) <= 0) {
                            ret = AVERROR_EXTERNAL;
                            goto cleanup;
                        }
                        convert = rgb_frame;
                    }
                    int buf_size = av_image_get_buffer_size(AV_PIX_FMT_RGB24, convert->width, convert->height, 1);
                    if (buf_size <= 0) {
                        ret = AVERROR(EINVAL);
                        goto cleanup;
                    }
                    uint8_t *buffer = av_malloc(buf_size);
                    if (!buffer) {
                        ret = AVERROR(12);
                        goto cleanup;
                    }
                    if ((ret = av_image_copy_to_buffer(buffer, buf_size,
                            (const uint8_t * const*)convert->data, convert->linesize,
                            AV_PIX_FMT_RGB24, convert->width, convert->height, 1)) < 0) {
                        av_free(buffer);
                        goto cleanup;
                    }
                    *out_buf = buffer;
                    *out_size = buf_size;
                    *out_w = convert->width;
                    *out_h = convert->height;
                    done = 1;
                }
                av_frame_unref(frame);
                av_frame_unref(sw_frame);
                av_frame_unref(rgb_frame);
                if (done) {
                    break;
                }
            }
            if (ret == AVERROR(EAGAIN) || ret == AVERROR_EOF) {
                ret = 0;
            } else if (ret < 0) {
                goto cleanup;
            }
        }
        av_packet_unref(pkt);
        if (done) {
            break;
        }
    }

    if (!done) {
        ret = avcodec_send_packet(decoder_ctx, NULL);
        if (ret == AVERROR(EAGAIN)) {
            ret = 0;
        } else if (ret < 0) {
            goto cleanup;
        }
        while (!done && (ret = avcodec_receive_frame(decoder_ctx, frame)) >= 0) {
            AVFrame *src = frame;
            if (frame->format == hw_pix_fmt) {
                if ((ret = av_hwframe_transfer_data(sw_frame, frame, 0)) < 0) {
                    goto cleanup;
                }
                src = sw_frame;
            }
            current++;
            if (current == target) {
                AVFrame *convert = src;
                if (src->format != AV_PIX_FMT_RGB24) {
                    sws = sws_getCachedContext(sws,
                        src->width, src->height, (enum AVPixelFormat)src->format,
                        src->width, src->height, AV_PIX_FMT_RGB24,
                        SWS_BILINEAR, NULL, NULL, NULL);
                    if (!sws) {
                        ret = AVERROR(ENOMEM);
                        goto cleanup;
                    }
                    av_frame_unref(rgb_frame);
                    rgb_frame->format = AV_PIX_FMT_RGB24;
                    rgb_frame->width = src->width;
                    rgb_frame->height = src->height;
                    if ((ret = av_frame_get_buffer(rgb_frame, 1)) < 0) {
                        goto cleanup;
                    }
                    if (sws_scale(sws, (const uint8_t * const*)src->data, src->linesize,
                                  0, src->height, rgb_frame->data, rgb_frame->linesize) <= 0) {
                        ret = AVERROR_EXTERNAL;
                        goto cleanup;
                    }
                    convert = rgb_frame;
                }
                int buf_size = av_image_get_buffer_size(AV_PIX_FMT_RGB24, convert->width, convert->height, 1);
                if (buf_size <= 0) {
                    ret = AVERROR(EINVAL);
                    goto cleanup;
                }
                uint8_t *buffer = av_malloc(buf_size);
                if (!buffer) {
                    ret = AVERROR(12);
                    goto cleanup;
                }
                if ((ret = av_image_copy_to_buffer(buffer, buf_size,
                        (const uint8_t * const*)convert->data, convert->linesize,
                        AV_PIX_FMT_RGB24, convert->width, convert->height, 1)) < 0) {
                    av_free(buffer);
                    goto cleanup;
                }
                *out_buf = buffer;
                *out_size = buf_size;
                *out_w = convert->width;
                *out_h = convert->height;
                done = 1;
            }
            av_frame_unref(frame);
            av_frame_unref(sw_frame);
            av_frame_unref(rgb_frame);
        }
        if (ret == AVERROR(EAGAIN) || ret == AVERROR_EOF) {
            ret = 0;
        } else if (ret < 0) {
            goto cleanup;
        }
    }

    if (!done) {
        ret = AVERROR(EINVAL);
        goto cleanup;
    }

    ret = 0;

cleanup:
    if (ret != 0) {
        if (out_buf && *out_buf) {
            av_free(*out_buf);
            *out_buf = NULL;
            *out_size = 0;
            *out_w = 0;
            *out_h = 0;
        }
    }
    if (sws) {
        sws_freeContext(sws);
    }
    av_frame_free(&rgb_frame);
    av_frame_free(&sw_frame);
    av_frame_free(&frame);
    av_packet_free(&pkt);
    if (decoder_ctx) {
        avcodec_free_context(&decoder_ctx);
    }
    if (input_ctx) {
        avformat_close_input(&input_ctx);
    }
    return ret;
}
*/
import "C"

import (
	"bytes"
	"fmt"
	"unsafe"
)

// CUDAHWProbe summarizes a quick CUDA HW decode probe.
type CUDAHWProbe struct {
	Frames int
	Width  int
	Height int
}

// ProbeCUDAZeroCopy performs a minimal CUDA HW decode using AVHWDeviceContext and
// returns how many frames were decoded and the frame geometry of the first frame.
// It is a PoC and does not copy data back to host memory.
func ProbeCUDAZeroCopy(videoPath string, maxFrames int) (*CUDAHWProbe, error) {
	cpath := C.CString(videoPath)
	defer C.free(unsafe.Pointer(cpath))
	var cFrames, cW, cH C.int
	if ret := C.probe_cuda_decode(cpath, C.int(maxFrames), &cFrames, &cW, &cH); ret != 0 {
		return nil, fmt.Errorf("cuda hw decode probe failed: %d", int(ret))
	}
	return &CUDAHWProbe{Frames: int(cFrames), Width: int(cW), Height: int(cH)}, nil
}

func decodeFrameCUDA(videoPath string, index int) ([]byte, int, int, error) {
	cpath := C.CString(videoPath)
	defer C.free(unsafe.Pointer(cpath))
	var buf *C.uint8_t
	var size, width, height C.int
	if ret := C.decode_cuda_frame(cpath, C.int(index), &buf, &size, &width, &height); ret != 0 {
		return nil, 0, 0, fmt.Errorf("cuda decode frame failed: %d", int(ret))
	}
	if buf == nil || size == 0 {
		return nil, 0, 0, fmt.Errorf("cuda decode returned empty buffer")
	}
	data := C.GoBytes(unsafe.Pointer(buf), size)
	C.av_free(unsafe.Pointer(buf))
	return data, int(width), int(height), nil
}

func rgb24ToSegment(buf []byte, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	stride := width * 3
	if len(buf) < stride*height {
		return ""
	}
	res := make([]byte, 0, stride*height)
	for y := 0; y < height; y++ {
		offset := y * stride
		res = append(res, buf[offset:offset+stride]...)
	}
	res = bytes.TrimRight(res, "\x00")
	return string(res)
}

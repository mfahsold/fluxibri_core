#!/usr/bin/env bash
# env_check_common.sh - shared functions for environment check scripts

check_ffmpeg_dummy() {
  echo "## ffmpeg-dummy"
  if ./testbin/ffmpeg-dummy >/dev/null 2>&1; then
    echo "dummy ok"
  else
    echo "❌ ffmpeg-dummy missing or broken" >&2
    return 1
  fi
}

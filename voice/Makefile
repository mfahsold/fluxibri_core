# Fluxibri Voice verification. The active runtime uses the standard library;
# the optional local Parakeet worker runs in this checkout's virtualenv.

HERE := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))
ROOT := $(abspath $(HERE)..)
PY := $(HERE).venv/bin/python

.PHONY: test verify import client-build client-test

test:  ## voice tests, no model weights needed
	cd $(ROOT) && $(PY) -m pytest voice/tests -q

verify: test import client-test  ## the gate before a commit on macOS

import:  ## the active runtime imports and carries no Haru package
	cd $(ROOT) && $(PY) -c "import voice.fluxibri_voice as v, voice.asr_worker_process, voice.turn_worker_process, voice.gate; assert v.__file__.startswith('$(ROOT)/voice'); print('voice import ok')"

client-build:  ## rebuild the Swift CLI client
	mkdir -p $(HERE)client/.build
	cd $(HERE)client && xcrun swiftc -O -target arm64-apple-macos13.0 \
		Shared/*.swift CLI/main.swift -o .build/fluxibri-voice-client \
		-framework AudioToolbox -framework CoreAudio

client-test:  ## test native microphone, protocol and turn-detection audio paths without opening a device
	mkdir -p $(HERE)client/.build
	cd $(HERE)client && xcrun swiftc -O -target arm64-apple-macos13.0 \
		Shared/*.swift Tests/microphone.swift -o .build/fluxibri-microphone-test \
		-framework AudioToolbox -framework CoreAudio
	$(HERE)client/.build/fluxibri-microphone-test
	cd $(HERE)client && xcrun swiftc -O -target arm64-apple-macos13.0 \
		Shared/*.swift Tests/protocol.swift -o .build/fluxibri-protocol-test \
		-framework AudioToolbox -framework CoreAudio
	$(HERE)client/.build/fluxibri-protocol-test
	cd $(HERE)client && xcrun swiftc -O -target arm64-apple-macos13.0 \
		Shared/*.swift Tests/turn_audio.swift -o .build/fluxibri-turn-audio-test \
		-framework AudioToolbox -framework CoreAudio
	$(HERE)client/.build/fluxibri-turn-audio-test

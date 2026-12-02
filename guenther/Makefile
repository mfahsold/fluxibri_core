# Günther/Haru verification. Tests run with cwd = haru_mlx/, so the
# installed package wins over the source directory (a repo-root namespace
# package would shadow it and make assets silently vanish).

HERE := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))
PY := $(HERE).venv/bin/python

.PHONY: test verify import server client-build

test:  ## pytest without a checkpoint (no weights needed)
	cd $(HERE)haru_mlx && $(PY) -m pytest tests -q

verify: test import  ## the gate before a commit

import:  ## the module imports from the installed package, assets resolve
	cd $(HERE)haru_mlx && $(PY) -c "import haru_mlx.haru_server as n; n.bundled_assets(); print('assets ok')"

server:  ## start the voice server exactly like talk.sh does
	$(HERE)talk.sh

client-build:  ## rebuild the Swift CLI client
	mkdir -p $(HERE)haru_mlx/swift/.build
	cd $(HERE)haru_mlx/swift && xcrun swiftc -O -target arm64-apple-macos13.0 \
		Shared/*.swift CLI/main.swift -o .build/haru-client \
		-framework AudioToolbox -framework CoreAudio

---
title: Toolchain Install Commands
summary: Straightforward commands to install Fluxibri's build tools.
updated: 2027-07-27
---

*A quick flutter preps our toolkit.*

This short guide lists the commands needed to install the essential build tools on Ubuntu and macOS.
It complements the [System Requirements](System_Requirements.md) reference and the tool versions shown in the [README](../../README.md#required-tool-versions).

## Ubuntu 22.04+

```bash
sudo apt update
sudo apt install build-essential clang cmake shellcheck git curl gnupg
```

Verify the minimum versions:

```bash
gcc --version  # 11 or newer
clang --version  # 15 or newer
cmake --version  # 3.18 or newer
shellcheck --version  # 0.9 or newer
```

Run `./fluxibri install --yes` to pull additional packages like Docker and Go when required.

## macOS 12+

```bash
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
brew install gcc clang cmake shellcheck git curl gnupg
```

macOS ships with Clang via Xcode. Installing via Homebrew keeps the version up to date.

```bash
gcc --version
clang --version
cmake --version
shellcheck --version
```

*Takeaway: run the commands above to prepare a clean system for Fluxibri builds.*

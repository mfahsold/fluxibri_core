------------------------------------------------------------------------

title: "Developer Onboarding Barriers"title: "Developer Onboarding
Barriers"

summary: Remaining stumbling blocks for new developers and mitigation
strategiessummary: Remaining stumbling blocks for new developers and
mitigation strategies

updated: 2025-10-17updated: 2025-10-17

------------------------------------------------------------------------

# Developer Onboarding Barriers# Developer Onboarding Barriers

This document identifies remaining barriers for new developers cloning
Fluxibri and provides mitigation strategies.This document identifies
remaining barriers for new developers cloning Fluxibri and provides
mitigation strategies.

# # Critical Issues Fixed ✅## Critical Issues Fixed ✅

# ## HF_TOKEN Security Issue### HF_TOKEN Security Issue

**Problem**: Real HF_TOKEN was committed to `.env` file (security risk)
**Problem**: Real HF_TOKEN was committed to `.env` file (security risk)

**Solution**: Replaced with placeholder `hf_your_token_here`
**Solution**: Replaced with placeholder `hf_your_token_here`

**Impact**: Prevents accidental token exposure in commits**Impact**:
Prevents accidental token exposure in commits

# # Remaining Barriers 🚧## Remaining Barriers 🚧

# ## 1. Disk Space Requirements (High Priority)### 1. Disk Space Requirements (High Priority)

**Problem**: Model cache requires 50GB+ storage, not clearly documented
**Problem**: Model cache requires 50GB+ storage, not clearly documented

**Current State**: Documentation mentions "20GB free space" but actual
usage is 47GB+ for basic models **Current State**: Documentation
mentions "20GB free space" but actual usage is 47GB+ for basic models

**Impact**: New developers run out of disk space during setup**Impact**:
New developers run out of disk space during setup

**Evidence**:**Evidence**:

`bash`bash

\$ du -sh /home/codeai/fluxibri-models/\$ du -sh
/home/codeai/fluxibri-models/

47G /home/codeai/fluxibri-models/47G /home/codeai/fluxibri-models/

\`\`\`\`\`\`

**Mitigation Strategies**:**Mitigation Strategies**:

-   Add prominent disk space warnings in README.md and
    QUICKSTART_FRESH_CLONE.md- Add prominent disk space warnings in
    README.md and QUICKSTART_FRESH_CLONE.md

-   Create `--skip-models` flag for quickstart.sh to allow setup without
    downloads- Create `--skip-models` flag for quickstart.sh to allow
    setup without downloads

-   Document model sizes and provide selective download options-
    Document model sizes and provide selective download options

# ## 2. System Requirements Scattered### 2. System Requirements Scattered

**Problem**: Prerequisites are documented in multiple places with
inconsistent information **Problem**: Prerequisites are documented in
multiple places with inconsistent information

**Current State**:**Current State**:

-   README.md: Minimal requirements mentioned

-   QUICKSTART_FRESH_CLONE.md: Basic requirements listed- README.md:
    Minimal requirements mentioned

-   AGENTS.md: Detailed but not prominent- QUICKSTART_FRESH_CLONE.md:
    Basic requirements listed

-   Actual requirements: Go 1.21+, Docker, CMake, 16GB RAM, 50GB disk-
    AGENTS.md: Detailed but not prominent

-   Actual requirements: Go 1.21+, Docker, CMake, 16GB RAM, 50GB disk

**Mitigation Strategies**:

**Mitigation Strategies**:

-   Create centralized "System Requirements" section in README.md

-   Add prerequisite validation script that runs before setup- Create
    centralized "System Requirements" section in README.md

-   Improve error messages when requirements aren't met- Add
    prerequisite validation script that runs before setup

-   Improve error messages when requirements aren't met

# ## 3. No Selective Model Download Option

# ## 3. No Selective Model Download Option

**Problem**: All models download automatically, no way to skip for
initial testing

**Current State**: quickstart.sh downloads TinyLlama (1.1B), Phi-3.5
(3.8B), Mistral (7B) automatically **Problem**: All models download
automatically, no way to skip for initial testing

**Impact**: 50GB+ download even for developers who just want to test the
system**Current State**: quickstart.sh downloads TinyLlama (1.1B),
Phi-3.5 (3.8B), Mistral (7B) automatically

**Impact**: 50GB+ download even for developers who just want to test the
system

**Mitigation Strategies**:

**Mitigation Strategies**:

-   Add `--minimal-models` flag to quickstart.sh- Add `--minimal-models`
    flag to quickstart.sh

-   Create separate model download commands
    (`make download-models-tiny`)- Create separate model download
    commands (`make download-models-tiny`)

-   Document model sizes and use cases in setup guide- Document model
    sizes and use cases in setup guide

# ## 4. Complex Configuration Setup### 4. Complex Configuration Setup

**Problem**: Multiple environment files (.env, .env.local) with complex
GPU settings **Problem**: Multiple environment files (.env, .env.local)
with complex GPU settings

**Current State**: Developers need to understand Vulkan vs OpenCL vs
CPU-only configurations **Current State**: Developers need to understand
Vulkan vs OpenCL vs CPU-only configurations

**Impact**: Wrong GPU settings lead to build failures or poor
performance**Impact**: Wrong GPU settings lead to build failures or poor
performance

**Mitigation Strategies**:**Mitigation Strategies**:

-   Auto-detect hardware and suggest optimal configuration

-   Auto-detect hardware and suggest optimal configuration- Provide
    simplified setup modes (CPU-only, Auto-GPU, Manual)

-   Provide simplified setup modes (CPU-only, Auto-GPU, Manual)- Better
    validation and error messages for configuration issues

-   Better validation and error messages for configuration issues

# ## 5. Long Build Times Without Progress

# ## 5. Long Build Times Without Progress

**Problem**: quickstart.sh takes 15-30 minutes with minimal progress
feedback

**Problem**: quickstart.sh takes 15-30 minutes with minimal progress
feedback **Current State**: No progress bars or time estimates during
build

**Current State**: No progress bars or time estimates during build
**Impact**: Developers think the process is stuck and abort

**Impact**: Developers think the process is stuck and abort

**Mitigation Strategies**:

**Mitigation Strategies**:- Add progress indicators and time estimates

-   Break build into clear phases with status updates

-   Add progress indicators and time estimates- Allow resuming
    interrupted builds

-   Break build into clear phases with status updates

-   Allow resuming interrupted builds## Implementation Priority

# # Implementation Priority### Immediate (Security/Critical)

1.  ✅ **FIXED**: Remove committed HF_TOKEN from .env

# ## Immediate (Security/Critical)2. **HIGH**: Add disk space requirement warnings

3.  **HIGH**: Create selective model download option

4.  ✅ **FIXED**: Remove committed HF_TOKEN from .env

5.  **HIGH**: Add disk space requirement warnings### Short-term
    (Usability)

6.  **HIGH**: Create selective model download option4. **MEDIUM**:
    Centralize system requirements documentation

7.  **MEDIUM**: Improve configuration validation and error messages

# ## Short-term (Usability)

# ## Long-term (Polish)

1.  **MEDIUM**: Centralize system requirements documentation6. **LOW**:
    Add build progress indicators

2.  **MEDIUM**: Improve configuration validation and error messages7.
    **LOW**: Auto-detect hardware configuration

# ## Long-term (Polish)## Quick Wins

1.  **LOW**: Add build progress indicators### Disk Space Warning

2.  **LOW**: Auto-detect hardware configurationAdd to README.md Getting
    Started section:

# # Quick Wins\`\`\`markdown

⚠️ **Storage Requirements**: Fluxibri downloads \~50GB of AI models
during setup. Ensure you have sufficient disk space before starting.

# ## Disk Space Warning\`\`\`

Add to README.md Getting Started section:### Selective Download Option

Add to quickstart.sh:

`markdown`bash

⚠️ **Storage Requirements**: Fluxibri downloads \~50GB of AI models
during setup. Ensure you have sufficient disk space before
starting.--minimal-models Download only TinyLlama (1.1B) for testing

\`\`\`--skip-models Skip all model downloads (manual setup later)


# ## Selective Download Option

# ## System Requirements Checklist

    Add to quickstart.sh:Create prominent requirements section:

    ```bash```markdown

    --minimal-models    Download only TinyLlama (1.1B) for testing## System Requirements

    --skip-models       Skip all model downloads (manual setup later)

    ```- **RAM**: 16GB minimum (32GB recommended for 7B+ models)

    - **Storage**: 50GB+ free space for models and Docker images

# ## System Requirements Checklist- **Go**: 1.21 or later

    - **Docker**: 20.10 or later with docker-compose

    Create prominent requirements section:- **CMake**: 3.16 or later

    - **Internet**: For model downloads (3-4GB total)

    ```markdown```

# # System Requirements

# # Validation

    - **RAM**: 16GB minimum (32GB recommended for 7B+ models)

    - **Storage**: 50GB+ free space for models and Docker imagesAfter implementing fixes, verify:

    - **Go**: 1.21 or later- [ ] New clone can run with `--minimal-models` in <5GB storage

    - **Docker**: 20.10 or later with docker-compose- [ ] Clear error messages when disk space is insufficient

    - **CMake**: 3.16 or later- [ ] System requirements prominently displayed

    - **Internet**: For model downloads (3-4GB total)- [ ] No sensitive tokens in committed files

# # Validation

After implementing fixes, verify:

-   [ ] New clone can run with `--minimal-models` in \<5GB storage
-   [ ] Clear error messages when disk space is insufficient
-   [ ] System requirements prominently displayed
-   [ ] No sensitive tokens in committed files

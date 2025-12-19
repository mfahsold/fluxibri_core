---
title: "Llama Submodule (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

*A nimble flutter keeps our dependencies fresh.*

Follow this sequence to add or reset the `llama.cpp` submodule:

1.  **Remove old state** (only when fixing a broken submodule):

    ``` bash
    git submodule deinit -f third_party/llama.cpp
    rm -rf .git/modules/third_party/llama.cpp
    git rm -f third_party/llama.cpp
    ```

2.  **Add the repository** so Git records the default branch:

    ``` bash
    git submodule add https://github.com/ggerganov/llama.cpp.git third_party/llama.cpp
    ```

3.  **Track the remote master branch** for automatic updates:

    ``` bash
    git config -f .gitmodules submodule.third_party/llama.cpp.branch master
    git submodule sync third_party/llama.cpp
    ```

4.  **Initialise and update** to fetch the latest commit:

    ``` bash
    git submodule update --init --remote third_party/llama.cpp
    ```

    Later `git submodule update --remote` suffices to pull new commits.

**Takeaway:** Setting the branch ensures `git submodule update --remote`
always picks the newest `master` commit.

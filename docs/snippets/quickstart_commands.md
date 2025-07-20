```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
git submodule add https://github.com/ggerganov/llama.cpp.git third_party/llama.cpp
git config -f .gitmodules submodule.third_party/llama.cpp.branch master
git submodule sync third_party/llama.cpp
git submodule update --init --remote third_party/llama.cpp
bash scripts/quickstart.sh  # set FETCH_LATEST_LLAMA=0 to skip auto-update
```

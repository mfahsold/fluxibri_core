```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
bash scripts/quickstart.sh  # set FETCH_LATEST_LLAMA=0 to skip auto-update
```

---
title: "Hugging Face Token Setup (Archive)"
summary: Archived quick fix for HF token issues; the main guide now hosts the active instructions.
updated: 2025-10-30
---

# Hugging Face Token Setup & Troubleshooting

> Follow [docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md](../../../how-to/quickstart/COMPLETE_SETUP_GUIDE.md#hugging-face-token-setup-quick-fix) for the supported workflow.

**Problem:** Fluxibri downloads LLM models from Hugging Face, which
requires authentication via token.

------------------------------------------------------------------------

# # Quick Fix (2 minutes)

If you're seeing errors or hangs:

``` bash
# 1. Get your token (if you don't have one)
# Go to: https://huggingface.co/settings/tokens
# Create new token → Copy to clipboard

# 2. Add to .env.local
echo "HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxx" >> .env.local

# 3. Proceed with build (skip CLI verification)
./scripts/quickstart.sh

# Done! Token will be validated during model download
```

**That's it.** Don't spend time verifying via CLI - the build will
validate the token automatically.

------------------------------------------------------------------------

# # Step 1: Get Your Hugging Face Token

# ## Option A: Create New Token (Recommended)

1.  **Go to:** https://huggingface.co/settings/tokens
2.  **Click:** "New token" button
3.  **Settings:**
    - Name: `Fluxibri` (or your project name)
    - Type: **Read** (for downloading models)
    - Expiration: Never (or set to 1 year)
4.  **Create token** → Copy to clipboard
5.  **Keep it safe** - treat like a password

# ## Option B: Find Existing Token

If you already created a token:

1.  Go to: https://huggingface.co/settings/tokens
2.  Look for existing `Read` token (or `Read/Write`)
3.  Copy the token value

# ## Option C: Programmatic Token (From Cache)

If you've logged in before:

``` bash
# Check if HF has cached your token
cat ~/.cache/huggingface/token

# If empty, use Option A to create new token
```

------------------------------------------------------------------------

# # Step 2: Configure Token in Fluxibri

# ## Method 1: .env.local (Recommended)

``` bash
# Add to .env.local
echo "HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxx" >> .env.local

# Verify it was added
grep HF_TOKEN .env.local
# Should show: HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxx
```

# ## Method 2: Environment Variable (Temporary)

``` bash
# Export in current terminal session (temporary)
export HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxx

# Verify
echo $HF_TOKEN
# Should show your token

# Note: This only works in current terminal.
# To persist, add to .env.local instead.
```

# ## Method 3: Hugging Face CLI (If CLI works)

``` bash
# Login to HF locally
hf auth login

# Paste token when prompted
# Verify
hf auth whoami
# Should show your username
```

------------------------------------------------------------------------

# # Step 3: Verify Token Works (Optional)

# ## Quick Verification (30 seconds)

``` bash
# If HF CLI responds quickly:
timeout 10 hf auth whoami

# Expected output:
# username: "your_username_here"

# If it times out, that's OK - skip to build step
```

# ## During Build Verification (Recommended)

``` bash
# The build will automatically validate token:
./scripts/quickstart.sh

# Watch for HF model downloads:
# - If token valid: Models download successfully
# - If token invalid: Clear error like "401 Unauthorized"
```

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue 1: "huggingface-cli whoami hangs / times out"

**Cause:** Network connectivity issue with huggingface.co servers

**Solution:**

``` bash
# Skip CLI verification entirely
# Your token will be validated during docker build

# Add token to .env.local
echo "HF_TOKEN=hf_xxxxx" >> .env.local

# Start build (token validated automatically)
./scripts/quickstart.sh

# If token is bad, you'll get clear error:
# "ERROR: 401 Unauthorized: Invalid token"
```

# ## Issue 2: "401 Unauthorized during model download"

**Cause:** Token is invalid or expired

**Solution:**

``` bash
# 1. Create new token
# Go to: https://huggingface.co/settings/tokens
# Click "New token" → Copy

# 2. Update .env.local
echo "HF_TOKEN=hf_new_token" >> .env.local

# 3. Rebuild
./scripts/quickstart.sh --force-build

# If issue persists:
# - Check token has "Read" permission (not expired)
# - Try logging in manually: hf auth login
```

# ## Issue 3: "Model not found / 404 error"

**Cause:** Model name incorrect or model is private

**Solution:**

``` bash
# Verify model exists and is public:
# 1. Go to: https://huggingface.co/models
# 2. Search for model name (e.g., "mistralai/Mistral-7B-v0.1")
# 3. Check if "Public" (not "Private")

# Update model name in .env:
echo "ollama_MODEL=mistralai/Mistral-7B-v0.1" >> .env.local

# Rebuild
./scripts/quickstart.sh --force-build
```

# ## Issue 4: "Rate limited / too many requests"

**Cause:** Making too many download requests from same IP

**Solution:**

``` bash
# Wait 1-2 hours, then retry
sleep 3600  # Wait 1 hour

# Or use different network (VPN, mobile hotspot)

# If persistent, check:
# - Are other processes downloading from HF? (kill them)
# - Is token shared across multiple machines? (create separate tokens)
```

# ## Issue 5: "No space left on device during download"

**Cause:** Disk full

**Solution:**

``` bash
# Check disk space
df -h ~

# Free up space:
# 1. Delete old Docker images:
docker image prune -a

# 2. Delete old models (if any):
rm -rf ~/.cache/huggingface/

# 3. Delete container data:
docker volume prune

# 4. Check HF cache location:
du -sh ~/.cache/huggingface/

# Retry build
./scripts/quickstart.sh
```

------------------------------------------------------------------------

# # Advanced: Manual Token Verification

If you want to verify token without `hf` CLI:

``` bash
# Check token directly via curl
HF_TOKEN="hf_xxxxxxxxxxxxx"

curl -s -H "Authorization: Bearer $HF_TOKEN" \
  https://huggingface.co/api/user/info | jq

# Expected response (if token valid):
# {
# "username": "your_username",
# "email": "your@email.com",
# ...
# }

# If 401:
# {
# "error": "Invalid token"
# }
```

------------------------------------------------------------------------

# # Tokens Best Practices

✅ **Do:** - Create separate tokens for each project/machine - Use
Read-only tokens for downloading models - Store in `.env.local`
(gitignored) - Rotate tokens periodically - Keep expiration in mind

❌ **Don't:** - Commit tokens to git (security risk!) - Share tokens
across machines - Use Write tokens for just downloading - Keep tokens in
plaintext in code - Check token into version control

------------------------------------------------------------------------

# # Reference: Model Availability

Popular models available on Hugging Face:

    Open Models (No Login Required):
      - meta-llama/Llama-2-7b
      - mistralai/Mistral-7B-v0.1
      - TheBloke/Mistral-7B-v0.1-GGUF

    Gated Models (Requires Agreement):
      - meta-llama/Llama-2-70b (requires form approval)
      - bigcode/starcoder (requires form agreement)

    Models in Fluxibri (.env):
      - ollama_MODEL (default: mistralai/Mistral-7B-v0.1)
      - OLLAMA_MODEL (default: tinyllama)

------------------------------------------------------------------------

# # Timeline

  -------------------------------------------------------------------------------------
  Step              Duration                      Action
  ----------------- ----------------------------- -------------------------------------
  1\. Create token  2 min                         Get from
                                                  huggingface.co/settings/tokens

  2\. Add to .env   1 min                         `echo "HF_TOKEN=..." >> .env.local`

  3\. Build (first) 10-15 min                     `./scripts/quickstart.sh` + model
                                                  download

  4\. Build (warm)  \<2 min                       Uses cache

  **Total first     **\~20 min**                  Includes token creation + build
  time**                                          
  -------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Next Steps

Once token is configured:

``` bash
# Start building
./scripts/quickstart.sh

# Watch for model download in logs
# Should see: "Downloading model from huggingface.co..."

# If successful: Start using Fluxibri!
./fluxibri up --non-interactive --quick
```

------------------------------------------------------------------------

# # FAQ

**Q: Do I need a token?** A: Yes, to download models from Hugging Face.
Create at https://huggingface.co/settings/tokens

**Q: Can I use a shared token across machines?** A: Not recommended.
Create separate tokens for each machine/environment.

**Q: Is my token secure in .env.local?** A: Yes, `.env.local` is
gitignored. Never commit it to git.

**Q: What if I lose my token?** A: Create a new one. Old tokens become
invalid immediately.

**Q: Can I use SSH key instead of token?** A: Not for this use case.
Fluxibri requires bearer token format.

**Q: How often should I rotate tokens?** A: Recommended every 90 days.
Set expiration when creating.

# Junior Task: Clean Up Duplicate InferencePool Configuration

**Assignee**: Junior Developer **Priority**: HIGH **Estimated Time**:
1-1.5 hours **Skills**: YAML editing, Git basics **Difficulty**: ⭐⭐☆☆☆

------------------------------------------------------------------------

# # 🎯 **Objective**

Remove the **duplicate and conflicting** `inferencePools` configuration
section from `deploy/helm/fluxibri/values.yaml`. This section conflicts
with the newer `llmd` configuration and causes confusion.

**Problem**: The file has TWO different InferencePool configurations: -
**OLD** (lines 112-199): `inferencePools.*` (UNUSED by templates) -
**NEW** (lines 267-420): `llmd.*` (ACTUAL configuration used)

**Goal**: Keep ONLY the `llmd.*` section, delete the old
`inferencePools.*` section.

------------------------------------------------------------------------

# # 📋 **Prerequisites**

-   Git working copy of `fluxibri_core`
-   Text editor (VS Code, vim, nano)
-   Basic YAML knowledge

------------------------------------------------------------------------

# # 🔍 **Step 1: Verify the Problem**

**Understand what to delete:**

``` bash
cd /home/codeai/fluxibri_core

# Show the OLD section (lines 112-199)
sed -n '112,199p' deploy/helm/fluxibri/values.yaml

# You should see:
# llm-d InferencePools (multi-node distributed inference)
# inferencePools:
# enabled: true
# micro:
# enabled: true
# replicas: 3  # WRONG VALUE (should be 2)
# model: "qwen2.5:0.5b"
# ...
```

**Verify the NEW section exists:**

``` bash
# Show the NEW section (lines 267-420)
sed -n '267,280p' deploy/helm/fluxibri/values.yaml

# You should see:
# llm-d Distributed Inference Configuration
# llmd:
# enabled: true
# microTier:
# replicas: 2  # CORRECT VALUE
# modelUri: "hf://TinyLlama/..."
```

**Check which section templates use:**

``` bash
# Templates reference llmd.*, NOT inferencePools.*
grep -r "\.Values\.inferencePools" deploy/helm/fluxibri/templates/
# Should return: NO MATCHES (templates don't use old config)

grep -r "\.Values\.llmd" deploy/helm/fluxibri/templates/
# Should return: MANY MATCHES (templates use new config)
```

------------------------------------------------------------------------

# # ✂️ **Step 2: Delete the Duplicate Section**

**Option A: Using sed (automated)**

``` bash
cd /home/codeai/fluxibri_core

# Create backup first
cp deploy/helm/fluxibri/values.yaml deploy/helm/fluxibri/values.yaml.backup

# Delete lines 112-199 (OLD inferencePools section)
sed -i '112,199d' deploy/helm/fluxibri/values.yaml

# Verify deletion
grep -n "^inferencePools:" deploy/helm/fluxibri/values.yaml
# Should return: NO MATCHES
```

**Option B: Manual editing (safer for learning)**

1.  Open file:

    ``` bash
    code deploy/helm/fluxibri/values.yaml
# Or: vim deploy/helm/fluxibri/values.yaml
    ```

2.  Navigate to line 112 (search for
    `# llm-d InferencePools (multi-node`)

3.  Select and delete from line 112 to line 199 (inclusive)

4.  **What to delete** (exact lines):

    ``` yaml
# llm-d InferencePools (multi-node distributed inference)
    inferencePools:
      enabled: true  # Set to false to use HTTP backends instead

# Micro tier pool
      micro:
        enabled: true
        replicas: 3
        model: "qwen2.5:0.5b"
        resources:
          requests:
            memory: "1Gi"
            cpu: "500m"
          limits:
            memory: "2Gi"
            cpu: "2000m"
        backend: vllm  # or "ollama"

# Small tier pool
      small:
        enabled: true
        replicas: 3
        model: "tinyllama:latest"
        resources:
          requests:
            memory: "2Gi"
            cpu: "1000m"
            nvidia.com/gpu: "0"  # Set to 1 for GPU
          limits:
            memory: "4Gi"
            cpu: "4000m"
            nvidia.com/gpu: "0"
        backend: vllm

# Big tier pool
      big:
        enabled: true
        replicas: 2
        model: "mistral-7b"
        resources:
          requests:
            memory: "8Gi"
            cpu: "2000m"
            nvidia.com/gpu: "1"  # Requires GPU
          limits:
            memory: "16Gi"
            cpu: "8000m"
            nvidia.com/gpu: "1"
        backend: vllm

# HTTP Backends (fallback when inferencePools.enabled=false)
    httpBackends:
# LocalAI backend
      localai:
        enabled: false  # Enable if not using InferencePools
        image: quay.io/go-skynet/local-ai
        tag: latest
        port: 8080
        model: "mistral-7b"
        resources:
          requests:
            memory: "4Gi"
            cpu: "2000m"
          limits:
            memory: "8Gi"
            cpu: "4000m"

# Ollama backend
      ollama:
        enabled: false  # Enable if not using InferencePools
        image: ollama/ollama
        tag: latest
        port: 11434
        models:
          - "qwen2.5:0.5b"
          - "tinyllama:latest"
        resources:
          requests:
            memory: "2Gi"
            cpu: "1000m"
          limits:
            memory: "4Gi"
            cpu: "2000m"
    ```

5.  Save file and exit

------------------------------------------------------------------------

# # ✅ **Step 3: Validate Changes**

**Run these checks to confirm success:**

``` bash
cd /home/codeai/fluxibri_core

# 1. Check old config is gone
grep -n "^inferencePools:" deploy/helm/fluxibri/values.yaml
# Expected output: (empty - no matches)

grep -n "^httpBackends:" deploy/helm/fluxibri/values.yaml
# Expected output: (empty - no matches)

# 2. Check new config still exists
grep -n "^llmd:" deploy/helm/fluxibri/values.yaml
# Expected output: 267:llmd:

grep -n "microTier:" deploy/helm/fluxibri/values.yaml
# Expected output: 303:  microTier:

# 3. Verify YAML syntax is valid
helm template fluxibri deploy/helm/fluxibri --dry-run > /dev/null
# Expected output: (no errors)

# 4. Check file size reduced
wc -l deploy/helm/fluxibri/values.yaml
# Expected output: ~232 lines (was ~420 before)
```

**If errors occur**:

``` bash
# Restore backup
cp deploy/helm/fluxibri/values.yaml.backup deploy/helm/fluxibri/values.yaml

# Try again more carefully
```

------------------------------------------------------------------------

# # 📝 **Step 4: Git Commit**

**Create clean commit with explanation:**

``` bash
cd /home/codeai/fluxibri_core

# Stage changes
git add deploy/helm/fluxibri/values.yaml

# Commit with descriptive message
git commit -m "refactor(helm): Remove duplicate inferencePools configuration

- Delete unused inferencePools section (lines 112-199)
- Delete unused httpBackends section (localai/ollama fallbacks)
- Keep only llmd.* configuration (canonical source)

Rationale:
- inferencePools.* was unused by templates (no .Values.inferencePools refs)
- llmd.* is the actual configuration used by llmd-inferencepools.yaml
- Conflicting values caused confusion (replicas: 3 vs 2)
- Simplifies values.yaml (-188 lines, -45% size)

Task: Junior cleanup task from llm-d refactoring plan
See: docs/technical/tasks/LOCALAI_REMOVAL_AND_LLMD_INTEGRATION.md"

# Verify commit
git log --oneline -1
git show --stat
```

------------------------------------------------------------------------

# # 🎓 **Learning Outcomes**

After completing this task, you should understand:

1.  **Helm Values Hierarchy**: How `values.yaml` feeds into templates
    via `.Values.*`
2.  **Configuration DRY**: Why duplicate configs are dangerous
    (conflicting values)
3.  **Template Usage Analysis**: How to verify which values are actually
    used (`grep` for `.Values.*`)
4.  **Git Hygiene**: Writing descriptive commit messages with rationale

------------------------------------------------------------------------

# # ❓ **Common Issues & Solutions**

# ## Issue: "sed command not working"

**Symptom**: File unchanged after `sed -i` command

**Solution**:

``` bash
# macOS requires -i '' syntax
sed -i '' '112,199d' deploy/helm/fluxibri/values.yaml

# Or use manual editing (Option B)
```

# ## Issue: "Helm template fails after deletion"

**Symptom**: `helm template` shows errors

**Diagnosis**:

``` bash
# Check YAML syntax
yamllint deploy/helm/fluxibri/values.yaml

# Check indentation (should be 2 spaces)
cat -A deploy/helm/fluxibri/values.yaml | grep -E "^\s+\S" | head -20
```

**Solution**: Restore backup and re-edit carefully

# ## Issue: "Not sure which lines to delete"

**Solution**:

``` bash
# Show line numbers with context
cat -n deploy/helm/fluxibri/values.yaml | sed -n '110,202p'

# Line 112 starts with: "# llm-d InferencePools (multi-node"
# Line 199 ends with: "cpu: \"2000m\""
# Line 200 should be: "# Storage configuration"
```

------------------------------------------------------------------------

# # 📊 **Success Criteria**

-   [ ] `inferencePools:` section removed (grep finds no matches)
-   [ ] `httpBackends:` section removed (grep finds no matches)
-   [ ] `llmd:` section still present (grep finds at line \~267)
-   [ ] Helm template validates successfully (`helm template --dry-run`)
-   [ ] File reduced from \~420 lines to \~232 lines (-45%)
-   [ ] Clean git commit created with rationale

------------------------------------------------------------------------

# # 🚀 **Next Steps**

After completion:

1.  **Verify your work**: Run all validation checks above
2.  **Push to branch**: `git push origin feature/remove-localai-service`
3.  **Notify senior dev**: "Junior task complete - duplicate config
    removed"
4.  **Review senior's refactoring**: Learn from the DRY template
    patterns

------------------------------------------------------------------------

# # 📚 **References**

-   **Helm Values Documentation**:
    https://helm.sh/docs/chart_template_guide/values_files/
-   **Task Context**:
    `docs/technical/tasks/LOCALAI_REMOVAL_AND_LLMD_INTEGRATION.md`
-   **Full Review**: Phase 2 review report (senior dev has details)

------------------------------------------------------------------------

**Estimated Time**: 1-1.5 hours **Questions?** Ask senior dev before
making changes!

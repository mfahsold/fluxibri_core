---
title: "RLHF Feedback Monitoring Guide"
summary: Track and analyze user ratings from Open WebUI for model quality optimization
updated: 2025-11-04
---

# RLHF Feedback Monitoring Guide

**Purpose:** Analyze user feedback to improve Fluxibri model quality and tier selection
**Script:** `scripts/monitor_rlhf_feedback.sh`
**Prerequisites:** Open WebUI with `ENABLE_RLHF_ANNOTATION=true` (✅ already enabled)

---

## Quick Start

```bash
cd /home/codeai/fluxibri_core

# Show summary report
./scripts/monitor_rlhf_feedback.sh

# Export all feedback to JSON
./scripts/monitor_rlhf_feedback.sh --export-json

# Show 20 most recent feedback entries
./scripts/monitor_rlhf_feedback.sh --recent 20
```

---

## What is RLHF?

**RLHF (Reinforcement Learning from Human Feedback)** allows users to rate model responses:
- 👍/👎 Binary feedback (thumbs up/down)
- ⭐ 1-10 star rating (detailed feedback)
- 💬 Optional text comments

**Why it matters for Fluxibri:**
- Compare quality across tiers (micro vs small vs big)
- Identify when tier escalation is needed
- Measure user satisfaction per model
- Optimize energy efficiency vs quality trade-offs

---

## How Users Provide Feedback

### In Open WebUI:

1. **After each response:**
   - Click 👍 (good) or 👎 (bad) below the message
   - Or click message menu (⋮) → Rate → Select 1-10 stars

2. **What happens:**
   - Rating stored in SQLite database
   - Associated with: message, model, timestamp, user

3. **Privacy:**
   - Feedback is anonymous in reports
   - Only aggregated statistics shown

---

## Monitoring Script Usage

### Option 1: Summary Report (Default)

```bash
./scripts/monitor_rlhf_feedback.sh
```

**Output:**
```
═══════════════════════════════════════════════════════
   RLHF Feedback Monitor - Open WebUI
═══════════════════════════════════════════════════════

✅ Prerequisites check passed

📊 Feedback Statistics:
  Total Rated Messages: 45
  Positive Ratings (>5): 32
  Negative Ratings (<=5): 13
  Satisfaction Rate: 71.11%

📈 Model Performance:
  Model: qwen2-5-0-5b-ollama
    Total: 28 | Avg Rating: 7.5/10 | 👍 22 | 👎 6
  Model: tinyllama-1-1b-ollama
    Total: 17 | Avg Rating: 5.8/10 | 👍 10 | 👎 7

🎯 Insights & Recommendations:
  ⚠️  Low-rated models detected:
     - tinyllama-1-1b-ollama: 5.8/10
  💡 Consider tuning or replacing these models

✅ Done!
```

---

### Option 2: Export to JSON

```bash
./scripts/monitor_rlhf_feedback.sh --export-json
```

**Output:**
```
📦 Exporting feedback to JSON...
✅ Exported to: rlhf_feedback_20251104_162000.json
   File size: 12K
   Records: 45
```

**JSON Format:**
```json
[
  {
    "id": "msg_123",
    "chat_id": "chat_456",
    "user_id": "user_789",
    "timestamp": "2025-11-04 16:15:30",
    "rating": 8,
    "content": "{\"model\": \"qwen2-5-0-5b-ollama\", \"text\": \"Explain Docker\"}",
    "role": "assistant"
  },
  {
    "id": "msg_124",
    "chat_id": "chat_457",
    "user_id": "user_789",
    "timestamp": "2025-11-04 16:18:45",
    "rating": 4,
    "content": "{\"model\": \"tinyllama-1-1b-ollama\", \"text\": \"Explain quantum computing\"}",
    "role": "assistant"
  }
]
```

**Use Cases:**
- Import into spreadsheet for analysis
- Feed into ML pipeline for model tuning
- Generate visualizations (charts, graphs)
- Archive historical feedback

---

### Option 3: Recent Feedback

```bash
./scripts/monitor_rlhf_feedback.sh --recent 10
```

**Output:**
```
💬 Recent Feedback (last 10):
  😊 2025-11-04 16:18:45 | Rating: 8/10
    Preview: Docker is a containerization platform...

  😟 2025-11-04 16:15:30 | Rating: 4/10
    Preview: Quantum computing uses qubits...

  😊 2025-11-04 16:12:15 | Rating: 9/10
    Preview: Here's a Python example...
```

---

## Interpreting Results

### Satisfaction Rate

**Formula:** `(Positive Ratings / Total Ratings) * 100`

**Thresholds:**
- **90%+**: Excellent (users very satisfied)
- **70-90%**: Good (acceptable quality)
- **50-70%**: Fair (needs improvement)
- **<50%**: Poor (urgent action needed)

**Example:**
```
Total: 45, Positive (>5): 32
Satisfaction: 32/45 * 100 = 71.11% ✅ Good
```

---

### Model Performance

**Metrics:**
- **Avg Rating:** Overall quality (0-10 scale)
- **Positive/Negative:** Count of 👍/👎
- **Total:** Number of rated messages

**Fluxibri-Specific Analysis:**

| Model                           | Avg Rating | Interpretation                        |
| ------------------------------- | ---------- | ------------------------------------- |
| `tinyllama-1-1b-ollama` (micro) | 5.8/10     | ⚠️ Low (use for simple queries only)   |
| `qwen2-5-0-5b-ollama` (small)   | 7.5/10     | ✅ Good (balanced quality/speed)       |
| `mistral-7b` (big - future)     | 9.0/10     | ✅ Excellent (use for complex queries) |

**Insights:**
- Micro tier (tinyllama): 5.8/10 → OK for simple facts, struggles with complexity
- Small tier (qwen2-5): 7.5/10 → Good balance, handles most queries well
- **Action:** Tune tier selection to escalate earlier from micro to small

---

### Low-Rated Models

**If script shows:**
```
⚠️  Low-rated models detected:
   - tinyllama-1-1b-ollama: 5.8/10
💡 Consider tuning or replacing these models
```

**Actions:**
1. **Analyze use cases:**
   ```bash
   ./scripts/monitor_rlhf_feedback.sh --export-json
   cat rlhf_feedback_*.json | jq '.[] | select(.rating < 6) | .content'
   ```

2. **Common issues:**
   - Model too small for query complexity
   - Tier selection threshold too high (not escalating)
   - Model needs fine-tuning or replacement

3. **Solutions:**
   - Lower tier selection threshold (escalate earlier)
   - Replace model with better alternative
   - Add user guidance (system prompts explaining model capabilities)

---

## Integration with Evaluation Arena

**Cross-reference RLHF feedback with Arena results:**

```bash
# 1. Run Arena tests (see: docs/2_how-to/testing/Evaluation_Arena_Test_Prompts.md)
# Admin Panel → Workspace → Arena
# Test micro vs small on various prompts

# 2. Collect RLHF feedback
./scripts/monitor_rlhf_feedback.sh --export-json

# 3. Compare:
# Arena: Blind A/B test results (controlled)
# RLHF: Real-world user feedback (uncontrolled)
```

**Example Comparison:**

| Metric              | Arena (Controlled)                                       | RLHF (Real-World)                                                  |
| ------------------- | -------------------------------------------------------- | ------------------------------------------------------------------ |
| **Micro tier wins** | 85% on simple queries                                    | 60% overall satisfaction                                           |
| **Small tier wins** | 75% on medium queries                                    | 75% overall satisfaction                                           |
| **Insight**         | Micro performs well in controlled tests                  | Users rate it lower in real usage (likely getting complex queries) |
| **Action**          | Tune tier selection: escalate to small more aggressively |

---

## Automation & Scheduling

### Daily Report (Cron Job)

```bash
# Add to crontab
crontab -e

# Run daily at 9 AM, email results
0 9 * * * /home/codeai/fluxibri_core/scripts/monitor_rlhf_feedback.sh > /tmp/rlhf_report.txt && mail -s "Daily RLHF Report" admin@example.com < /tmp/rlhf_report.txt
```

### Weekly Export

```bash
# Export weekly, rotate logs
0 0 * * 0 /home/codeai/fluxibri_core/scripts/monitor_rlhf_feedback.sh --export-json && mv rlhf_feedback_*.json /backup/rlhf/weekly/
```

---

## Advanced Analysis

### Python Script for Visualization

```python
import json
import matplotlib.pyplot as plt

# Load exported feedback
with open('rlhf_feedback_20251104_162000.json') as f:
    feedback = json.load(f)

# Extract model ratings
model_ratings = {}
for entry in feedback:
    model = entry.get('content', {}).get('model', 'unknown')
    rating = entry.get('rating', 0)

    if model not in model_ratings:
        model_ratings[model] = []
    model_ratings[model].append(rating)

# Plot average ratings
models = list(model_ratings.keys())
avg_ratings = [sum(ratings)/len(ratings) for ratings in model_ratings.values()]

plt.bar(models, avg_ratings)
plt.ylabel('Average Rating (0-10)')
plt.title('Model Performance - RLHF Feedback')
plt.ylim(0, 10)
plt.savefig('rlhf_model_ratings.png')
print("✅ Chart saved: rlhf_model_ratings.png")
```

---

## Troubleshooting

### Issue: "No feedback found"

**Symptom:** Script shows `Total Rated Messages: 0`

**Cause:** Users haven't rated any messages yet

**Solution:**
1. Verify RLHF enabled:
   ```bash
   kubectl exec -n kubeai-system open-webui-0 -- env | grep ENABLE_RLHF
   # Expected: ENABLE_RLHF_ANNOTATION=true
   ```

2. Test in UI:
   - Send message
   - Click 👍 or 👎 below response
   - Run script again

---

### Issue: "SQLite not found"

**Symptom:** Script fails with database errors

**Cause:** SQLite not installed in Open WebUI pod

**Solution:**
```bash
# Check database exists
kubectl exec -n kubeai-system open-webui-0 -- ls -la /app/backend/data/webui.db

# If missing, database path is wrong
# Update script: DB_PATH="/correct/path/to/webui.db"
```

---

### Issue: "Permission denied"

**Symptom:** Script won't execute

**Solution:**
```bash
chmod +x /home/codeai/fluxibri_core/scripts/monitor_rlhf_feedback.sh
```

---

## Best Practices

### 1. Monitor Regularly
```bash
# Daily check
./scripts/monitor_rlhf_feedback.sh

# Weekly deep dive
./scripts/monitor_rlhf_feedback.sh --export-json
```

### 2. Act on Low Ratings
- **<6 avg rating:** Investigate immediately
- **6-7 avg rating:** Monitor closely
- **7-8 avg rating:** Good, optimize further
- **>8 avg rating:** Excellent

### 3. Combine with Metrics
- RLHF feedback (quality)
- Latency metrics (speed)
- Energy consumption (efficiency)

**Example Decision:**
```
Micro tier: 5.8/10 quality, 2s latency, 5W power
Small tier: 7.5/10 quality, 5s latency, 12W power
Big tier: 9.0/10 quality, 15s latency, 30W power

Decision: Use small tier for most queries (best balance)
```

### 4. Educate Users
- Explain tier system (via system prompts)
- Show which tier handled query (custom tool)
- Encourage specific feedback (not just 👍/👎)

---

## Environment Variables

```bash
# Kubernetes namespace
export KUBEAI_NAMESPACE=kubeai-system

# Export file path
export RLHF_EXPORT_FILE=/data/rlhf_backup_$(date +%Y%m%d).json

# Then run script
./scripts/monitor_rlhf_feedback.sh --export-json
```

---

## References

**Related Docs:**
- Quick Wins Guide: `docs/7_archive/work_logs/Open_WebUI_Quick_Wins_Phase_1_5.md`
- Evaluation Arena Test Prompts: `docs/2_how-to/testing/Evaluation_Arena_Test_Prompts.md`
- Community Tools: `docs/2_how-to/deploy/Open_WebUI_Community_Tools_Guide.md`

**External Resources:**
- RLHF Overview: https://huggingface.co/blog/rlhf
- Open WebUI Feedback: https://docs.openwebui.com/features/

---

## Next Steps

1. **Collect Baseline Data** (1 week)
   - Enable RLHF
   - Let users rate naturally
   - Run script daily

2. **Analyze Results** (Week 2)
   - Export JSON
   - Create visualizations
   - Identify patterns

3. **Optimize** (Week 3+)
   - Tune tier selection thresholds
   - Replace low-rated models
   - Re-test with Arena

4. **Iterate**
   - Monitor improvements
   - Collect new feedback
   - Continuous optimization

---

**Status:** ✅ Ready to use
**Next:** Test frontend, then start collecting feedback!

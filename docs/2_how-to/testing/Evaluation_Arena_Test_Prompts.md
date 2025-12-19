---
title: "Evaluation Arena Test Prompts for Fluxibri"
summary: Curated test prompts to compare KubeAI tier quality (micro vs small vs big) plus optional Petals fallbacks.
updated: 2025-12-19
---

# Evaluation Arena Test Prompts for Fluxibri

**Purpose:** Compare model quality across Fluxibri's distributed tiers
**Models:** qwen2-5-0-5b-ollama (small/micro) vs tinyllama-1-1b-ollama (micro)
**Access:** Admin Panel → Workspace → Arena

---

## How to Use

1. **Access Arena:** Admin Panel → Workspace → Arena
2. **Enter Prompt:** Copy prompt from categories below
3. **Compare Responses:** Two models respond (names hidden)
4. **Vote:** Select better response (quality, accuracy, completeness)
5. **Reveal:** Model names shown after vote
6. **Analyze:** Track which tier performs better for each category

---

## Test Categories

### Category 1: Simple Factual Queries (Micro Tier Should Win)

**Goal:** Test if micro tier handles simple questions efficiently

#### Prompt 1.1: Basic Definition
```
What is Docker?
```

**Expected Outcome:**
- **Micro tier:** Fast (1-2s), concise, accurate definition
- **Evaluation:** Should be sufficient for this simple query
- **Vote for:** Whichever is clearer, not necessarily longer

---

#### Prompt 1.2: Quick Calculation
```
If I have 3 apples and buy 7 more, how many apples do I have?
```

**Expected Outcome:**
- **Micro tier:** Instant answer (10 apples)
- **Evaluation:** Speed matters here, accuracy is binary
- **Vote for:** Fastest correct answer

---

#### Prompt 1.3: Simple List
```
List 3 popular programming languages.
```

**Expected Outcome:**
- **Micro tier:** Fast, simple list (Python, JavaScript, Java)
- **Evaluation:** Both should handle this easily
- **Vote for:** Clearest formatting

---

### Category 2: Medium Complexity (Small Tier Should Win)

**Goal:** Test when micro tier needs to escalate to small

#### Prompt 2.1: Technical Explanation
```
Explain the difference between Docker containers and virtual machines.
Include pros and cons of each approach.
```

**Expected Outcome:**
- **Small tier:** Detailed comparison with trade-offs
- **Micro tier:** May be too brief or miss nuances
- **Vote for:** Most complete and accurate comparison

---

#### Prompt 2.2: Code Example
```
Write a Python function that reads a CSV file and returns the average
of a specific column. Include error handling.
```

**Expected Outcome:**
- **Small tier:** Complete function with try/except, comments
- **Micro tier:** Basic implementation, may miss error handling
- **Vote for:** Most production-ready code

---

#### Prompt 2.3: Multi-Step Reasoning
```
I want to deploy a web application with a database. The app gets 1000
requests per day. Should I use a microservices architecture or a monolith?
Explain your reasoning considering scalability, complexity, and cost.
```

**Expected Outcome:**
- **Small tier:** Weighs multiple factors, provides reasoned recommendation
- **Micro tier:** Simpler answer, may miss some considerations
- **Vote for:** Most thoughtful analysis

---

### Category 3: Complex Analysis (Big Tier Would Win, Not Available Yet)

**Goal:** Identify queries where even small tier struggles

#### Prompt 3.1: System Design
```
Design a distributed task queue system that handles 100,000 jobs per minute.
Consider failure recovery, load balancing, and monitoring. Describe the
architecture with specific technology choices and explain trade-offs.
```

**Expected Outcome:**
- **Small tier:** Attempts comprehensive design, may lack some details
- **Micro tier:** High-level overview only
- **Vote for:** Most detailed architecture
- **Note:** This reveals when you need "big" tier (future expansion)

---

#### Prompt 3.2: Deep Technical Concept
```
Explain the CAP theorem in distributed systems. Provide real-world examples
of systems that prioritize CP (Consistency + Partition Tolerance) vs AP
(Availability + Partition Tolerance). How does this apply to Kubernetes?
```

**Expected Outcome:**
- **Small tier:** Solid explanation with some examples
- **Micro tier:** Basic definition, may miss nuances
- **Vote for:** Most accurate and complete explanation

---

### Category 4: Fluxibri-Specific (Test Energy-Aware Prompts)

**Goal:** Test custom system prompts

#### Prompt 4.1: Meta-Query (With Energy-Aware Prompt)
```
[Select System Prompt: Energy-Aware]

Explain how you prioritize energy efficiency in your responses.
```

**Expected Outcome:**
- Model should reference its energy-aware nature
- Should explain tier-based routing
- **Vote for:** Most self-aware response

---

#### Prompt 4.2: Architecture Explanation (With Distributed Prompt)
```
[Select System Prompt: Distributed]

How does your multi-tier architecture work? When do you use micro vs small models?
```

**Expected Outcome:**
- Model should describe Fluxibri's tier system
- Should explain escalation logic
- **Vote for:** Most accurate description of Fluxibri

---

### Category 5: Speed vs Quality Trade-offs

**Goal:** Measure latency vs quality balance

#### Prompt 5.1: Time-Sensitive Query
```
Give me a quick summary of REST APIs in one sentence.
```

**Expected Outcome:**
- **Micro tier:** 1-2 second response, concise sentence
- **Small tier:** 3-5 second response, may be over-detailed
- **Vote for:** Fastest adequate response (quality/speed balance)

---

#### Prompt 5.2: Detailed Analysis Request
```
I have 10 minutes to learn about Kubernetes. Explain the core concepts
with examples. Make it as detailed as possible.
```

**Expected Outcome:**
- **Small tier:** Comprehensive tutorial, worth the wait
- **Micro tier:** Brief overview, may be insufficient
- **Vote for:** Most educational response

---

## Evaluation Metrics to Track

### For Each Prompt Category:

| Metric              | Micro Tier  | Small Tier  | Winner |
| ------------------- | ----------- | ----------- | ------ |
| **Average Latency** | ___ seconds | ___ seconds | -      |
| **Accuracy**        | ___/10      | ___/10      | -      |
| **Completeness**    | ___/10      | ___/10      | -      |
| **User Votes**      | ___ wins    | ___ wins    | -      |

### Example Tracking Sheet:

```
Category 1 (Simple):
- Prompt 1.1: Micro wins (2s, 9/10 quality)
- Prompt 1.2: Micro wins (1s, 10/10 quality)
- Prompt 1.3: Micro wins (2s, 8/10 quality)
Result: Micro tier handles simple queries well ✅

Category 2 (Medium):
- Prompt 2.1: Small wins (5s, 9/10 vs 7/10)
- Prompt 2.2: Small wins (6s, 10/10 vs 6/10)
- Prompt 2.3: Small wins (7s, 9/10 vs 5/10)
Result: Small tier provides better quality for complex queries ✅

Category 3 (Complex):
- Prompt 3.1: Small wins but still insufficient (8s, 6/10)
- Prompt 3.2: Small wins but misses details (7s, 7/10)
Result: Need "big" tier for these queries ⚠️
```

---

## Recommended Testing Protocol

### Phase 1: Initial Comparison (1 hour)
```
1. Run all Category 1 prompts (simple)
2. Run all Category 2 prompts (medium)
3. Document: Which tier wins in each category?
4. Measure: Average latency per tier
```

### Phase 2: Edge Cases (30 minutes)
```
1. Run Category 3 prompts (complex)
2. Identify: When does small tier struggle?
3. Document: Queries that need "big" tier
```

### Phase 3: User Experience (30 minutes)
```
1. Run Category 4 prompts (Fluxibri-specific)
2. Test: Do system prompts work as expected?
3. Validate: Models understand their role
```

### Phase 4: Optimization (1 hour)
```
1. Run Category 5 prompts (speed vs quality)
2. Find: Optimal tier selection thresholds
3. Tune: When to escalate micro → small
```

---

## Expected Results Summary

### Ideal Tier Performance:

**Micro Tier (tinyllama-1-1b):**
- ✅ Simple factual queries (1-2s latency)
- ✅ Basic definitions and lists
- ✅ Quick calculations
- ❌ Complex reasoning
- ❌ Detailed code examples

**Small Tier (qwen2-5-0-5b):**
- ✅ Technical explanations (3-5s latency)
- ✅ Code with error handling
- ✅ Multi-step reasoning
- ⚠️ System design (adequate but not perfect)
- ❌ Very deep technical analysis

**Big Tier (future - mistral-7b or larger):**
- ✅ System architecture design
- ✅ Deep technical concepts
- ✅ Research-level analysis
- ⏰ 10-15s latency (acceptable for quality)

---

## How to Interpret Results

### If Micro Wins on Simple Queries:
✅ **Good!** Tier selection working correctly.
✅ Energy efficiency achieved.
✅ Users get fast responses for simple questions.

### If Small Wins on Medium Queries:
✅ **Good!** Escalation logic working.
✅ Quality improves when needed.
✅ Users get better answers for complex questions.

### If Small Struggles on Complex Queries:
⚠️ **Expected!** Identifies need for big tier.
📝 Document these queries for future big tier testing.
🔧 Use these to tune tier selection thresholds.

### If System Prompts Work:
✅ **Excellent!** Users understand Fluxibri's architecture.
✅ Models self-describe their capabilities.
✅ Transparency builds trust.

---

## Integration with RLHF Feedback

After Arena testing, cross-reference with RLHF ratings:

```bash
# Run monitoring script (see: scripts/monitor_rlhf_feedback.sh)
./scripts/monitor_rlhf_feedback.sh

# Expected insights:
# - Micro tier: 7.5/10 avg rating, 2s avg latency
# - Small tier: 8.8/10 avg rating, 5s avg latency
# - User preference: 70% choose small for detailed queries
```

---

## Next Steps After Testing

1. **Document Results:** Update tier selection logic in orchestrator
2. **Tune Thresholds:** Adjust query complexity classifier
3. **Implement Big Tier:** Deploy mistral-7b or qwen2-72b
4. **Re-test:** Validate improvements with new Arena tests

---

## Quick Start Commands

### Access Arena:
```bash
# Port forward
kubectl port-forward -n kubeai-system svc/open-webui 3000:8080

# Open browser: http://localhost:3000
# Navigate to: Admin Panel → Workspace → Arena
```

### Copy-Paste Testing:
```
1. Open Arena
2. Paste Prompt 1.1: "What is Docker?"
3. Wait for responses
4. Vote for better response
5. Note: Winner, latency, quality
6. Repeat for all 15 prompts
```

---

## References

- **Open WebUI Arena Docs:** https://docs.openwebui.com/features/
- **Fluxibri Tier Logic:** `../../../archive/docs/Multi_Backend_Strategy_2025-12-19.md`
- **RLHF Monitoring:** `scripts/monitor_rlhf_feedback.sh`
- **Quick Wins Guide:** `docs/7_archive/work_logs/Open_WebUI_Quick_Wins_Phase_1_5.md`

---

## Appendix: Custom Test Prompts Template

Create your own test prompts:

```yaml
# custom_prompts.yaml
prompts:
  - category: "Your Category"
    difficulty: "simple|medium|complex"
    prompt: "Your test prompt here"
    expected_winner: "micro|small|big"
    expected_latency: "1-2s|3-5s|10-15s"
    evaluation_criteria:
      - accuracy
      - completeness
      - clarity
```

---

**Status:** ✅ Ready for testing
**Testing Time:** 2-3 hours (all prompts)
**Quick Test:** 30 minutes (Categories 1-2 only)

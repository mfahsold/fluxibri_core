# Fluxibri User Guide 🚀

**Welcome to Fluxibri!** This guide explains how to use Fluxibri for
AI-powered questions and tasks.

------------------------------------------------------------------------

# # What is Fluxibri?

Fluxibri is a **local AI system** that runs on your computer or server.
It provides:

-   ✅ **Private AI** - Your data never leaves your machine
-   ✅ **Multiple models** - Automatically picks the best model for your
    question
-   ✅ **Energy-aware** - Uses small models for simple questions, big
    models for complex ones
-   ✅ **Fast streaming** - See answers appear word-by-word
-   ✅ **OpenAI-compatible** - Works with any OpenAI client

Think of it as "ChatGPT running on your own computer."

------------------------------------------------------------------------

# # Quick Start (5 Minutes)

# ## Step 1: Start Fluxibri

``` bash
# Start all services
./fluxibri up
```

Wait until you see:

    ✅ All services ready

# ## Step 2: Ask Your First Question

``` bash
# Ask a question
./fluxibri ask "What is the capital of France?"
```

**Output:**

    🤖 Fluxibri: The capital of France is Paris. Paris is located in the
    north-central part of the country and is the most populous city in
    France, known for landmarks like the Eiffel Tower and the Louvre Museum.

    [Response time: 2.3s | Model: micro | Tokens: 45]

**That's it!** You're now using Fluxibri.

------------------------------------------------------------------------

# # How to Use Fluxibri

There are **3 ways** to use Fluxibri:

1.  **Command Line (CLI)** - Simple, fast, perfect for quick questions
2.  **OpenAI-Compatible API** - Use with any app that supports OpenAI
3.  **Web Interface** - Visual interface (coming soon)

------------------------------------------------------------------------

# # Method 1: Command Line (CLI) 💻

# ## Basic Usage

``` bash
# Ask a question
./fluxibri ask "Your question here"

# Example: Simple question
./fluxibri ask "What is 2 + 2?"

# Example: Complex question
./fluxibri ask "Explain quantum computing in simple terms"

# Example: Coding question
./fluxibri ask "Write a Python function to reverse a string"
```

# ## Multi-line Questions

For longer questions, use quotes:

``` bash
./fluxibri ask "
I'm planning a trip to Japan.
Can you suggest:
1. Best time to visit
2. Must-see places in Tokyo
3. Estimated budget for 2 weeks
"
```

# ## System Prompts

Tell the AI how to behave:

``` bash
./fluxibri ask --system "You are a helpful Python tutor" \
  "How do I use list comprehensions?"
```

# ## Streaming (Live Responses)

See the answer appear word-by-word:

``` bash
./fluxibri ask --stream "Write a short story about a robot"
```

# ## Temperature Control

Control creativity:

``` bash
# Creative (temperature 1.0)
./fluxibri ask --temperature 1.0 "Write a creative poem"

# Factual (temperature 0.1)
./fluxibri ask --temperature 0.1 "What is the speed of light?"
```

------------------------------------------------------------------------

# # Method 2: OpenAI-Compatible API 🔌

Fluxibri works with **any application that supports OpenAI's API**.

# ## Step 1: Start the Middleware

``` bash
# Start Fluxibri services
./fluxibri up

# In another terminal, start the middleware
cd /home/codeai/fluxibri_core
go run ./cmd/localai-middleware \
  --port 8081 \
  --backend localai \
  --metrics
```

Or use the binary (after building):

``` bash
./localai-middleware --port 8081 --backend localai --metrics
```

# ## Step 2: Use with Your Favorite App

**Endpoint**: `http://localhost:8081/v1/chat/completions`

# ### Python (OpenAI Library)

``` python
import openai

# Point to Fluxibri instead of OpenAI
openai.api_base = "http://localhost:8081/v1"
openai.api_key = "not-needed"  # No key required for local use

# Chat with Fluxibri
response = openai.ChatCompletion.create(
    model="fluxibri",
    messages=[
        {"role": "system", "content": "You are a helpful assistant."},
        {"role": "user", "content": "What is machine learning?"}
    ]
)

print(response.choices[0].message.content)
```

# ### Python (Streaming)

``` python
import openai

openai.api_base = "http://localhost:8081/v1"
openai.api_key = "not-needed"

# Stream the response
for chunk in openai.ChatCompletion.create(
    model="fluxibri",
    messages=[{"role": "user", "content": "Write a haiku about AI"}],
    stream=True
):
    content = chunk.choices[0].delta.get("content", "")
    print(content, end="", flush=True)
```

# ### cURL (Command Line)

``` bash
curl http://localhost:8081/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "fluxibri",
    "messages": [
      {"role": "user", "content": "Hello, how are you?"}
    ]
  }'
```

# ### Node.js (JavaScript)

``` javascript
const OpenAI = require('openai');

const openai = new OpenAI({
  baseURL: 'http://localhost:8081/v1',
  apiKey: 'not-needed'
});

async function chat() {
  const response = await openai.chat.completions.create({
    model: 'fluxibri',
    messages: [
      { role: 'user', content: 'Explain Docker in simple terms' }
    ]
  });

  console.log(response.choices[0].message.content);
}

chat();
```

------------------------------------------------------------------------

# # Common Use Cases 📋

# ## 1. Answering Questions

``` bash
# General knowledge
./fluxibri ask "What causes seasons on Earth?"

# Technical questions
./fluxibri ask "What is the difference between TCP and UDP?"

# Historical questions
./fluxibri ask "Who built the Great Wall of China?"
```

# ## 2. Writing Code

``` bash
# Python
./fluxibri ask "Write a Python function to check if a number is prime"

# JavaScript
./fluxibri ask "Create a React component for a login form"

# Debugging
./fluxibri ask "Why is this code failing? [paste your code]"
```

# ## 3. Text Processing

``` bash
# Summarization
./fluxibri ask "Summarize this article: [paste article]"

# Translation
./fluxibri ask "Translate this to Spanish: Hello, how are you?"

# Proofreading
./fluxibri ask "Fix grammar: Me go store yesterday"
```

# ## 4. Creative Writing

``` bash
# Story writing
./fluxibri ask --temperature 0.9 "Write a sci-fi story about time travel"

# Poetry
./fluxibri ask "Write a poem about autumn"

# Brainstorming
./fluxibri ask "Give me 10 creative names for a coffee shop"
```

# ## 5. Learning & Education

``` bash
# Explanations
./fluxibri ask "Explain photosynthesis like I'm 10 years old"

# Step-by-step
./fluxibri ask "How do I solve quadratic equations? Show steps."

# Practice
./fluxibri ask "Give me 5 math problems about percentages"
```

------------------------------------------------------------------------

# # Understanding Responses 📊

# ## Response Format

When you ask a question, you'll see:

    🤖 Fluxibri: [Answer text here]

    [Response time: 2.3s | Model: micro | Tokens: 45]

**What does this mean?**

-   **Response time**: How long it took to generate the answer
-   **Model**: Which AI model was used (micro/small/big)
-   **Tokens**: How many words/pieces were generated

# ## Model Selection

Fluxibri automatically picks the best model:

  -----------------------------------------------------------------------
  Model        Size       Use Case          Speed        Quality
  ------------ ---------- ----------------- ------------ ----------------
  **Micro**    0.5B       Simple questions  ⚡ Very Fast ⭐⭐⭐ Good
                                            (1-2s)       

  **Small**    7B         General questions 🚀 Fast      ⭐⭐⭐⭐ Very
                                            (2-5s)       Good

  **Big**      70B        Complex reasoning 🐢 Slower    ⭐⭐⭐⭐⭐
                                            (5-15s)      Excellent
  -----------------------------------------------------------------------

**You don't need to choose** - Fluxibri picks automatically based on
your question.

------------------------------------------------------------------------

# # Advanced Features 🔧

# ## 1. Check System Status

``` bash
# Check if Fluxibri is running
./fluxibri self-check

# Expected output:
# ✅ Redis: healthy
# ✅ Orchestrator: healthy
# ✅ Workers: 3 active
```

# ## 2. View Metrics

If the middleware is running:

``` bash
curl http://localhost:8081/metrics
```

**Output includes:** - Total requests processed - Average response
time - Tokens generated - Estimated energy consumption

# ## 3. Check Health

``` bash
curl http://localhost:8081/health
```

**Output:**

``` json
{
  "status": "healthy",
  "uptime": "2h 34m"
}
```

# ## 4. List Available Models

``` bash
curl http://localhost:8081/v1/models
```

------------------------------------------------------------------------

# # Tips & Best Practices 💡

# ## 1. Be Specific

❌ **Vague**: "Tell me about computers" ✅ **Specific**: "What are the
main components of a computer and what do they do?"

# ## 2. Use System Prompts

``` bash
# For technical help
./fluxibri ask --system "You are an expert Linux administrator" \
  "How do I set up a firewall?"

# For creative writing
./fluxibri ask --system "You are a creative storyteller" \
  "Write a mystery story"
```

# ## 3. Break Down Complex Questions

Instead of:

``` bash
./fluxibri ask "Plan my entire vacation to Europe"
```

Try:

``` bash
./fluxibri ask "What are the must-visit cities in Europe for first-time travelers?"
./fluxibri ask "What's a realistic budget for 2 weeks in Europe?"
./fluxibri ask "Best time of year to visit Paris and Rome?"
```

# ## 4. Use Temperature Wisely

-   **Factual answers**: Use low temperature (0.1-0.3)
-   **Creative content**: Use high temperature (0.7-1.0)

``` bash
# Factual
./fluxibri ask --temperature 0.2 "What is the boiling point of water?"

# Creative
./fluxibri ask --temperature 0.9 "Write a creative product description"
```

------------------------------------------------------------------------

# # Troubleshooting 🔧

# ## Problem: "Connection refused" or "Service unavailable"

**Solution:**

``` bash
# Check if services are running
./fluxibri status

# If not running, start them
./fluxibri up

# Wait 30 seconds for startup
```

# ## Problem: "Request timeout"

**Solution:** - Your question might be too complex for the current
model - Try simplifying the question - Or wait longer (complex answers
take 10-15 seconds)

# ## Problem: "Model not found"

**Solution:**

``` bash
# Check environment setup
./fluxibri check

# Re-run setup if needed
./scripts/quickstart.sh
```

# ## Problem: Slow responses

**Solution:** - Simple questions should take 1-3 seconds - Complex
questions can take 5-15 seconds - If slower, check system resources:
\`\`\`bash \# Check CPU usage top

\# Check if models are loaded docker ps \`\`\`

# ## Problem: Quality is poor

**Solution:** - Try asking again with more context - Use a system prompt
to guide the AI - Break complex questions into smaller parts

------------------------------------------------------------------------

# # Examples for Different Users 👥

# ## For Developers

``` bash
# Debug code
./fluxibri ask "What's wrong with this Python code? [paste code]"

# Learn new tech
./fluxibri ask "Explain Docker containers vs virtual machines"

# Code review
./fluxibri ask "Review this function and suggest improvements: [paste code]"

# Generate tests
./fluxibri ask "Write unit tests for this function: [paste code]"
```

# ## For Students

``` bash
# Study help
./fluxibri ask "Explain the water cycle with examples"

# Homework help
./fluxibri ask "Solve this algebra problem: 2x + 5 = 13"

# Writing assistance
./fluxibri ask "Help me improve this essay paragraph: [paste text]"

# Practice questions
./fluxibri ask "Create 5 practice questions about World War 2"
```

# ## For Writers

``` bash
# Brainstorming
./fluxibri ask "Give me 10 plot ideas for a mystery novel"

# Character development
./fluxibri ask "Develop a backstory for a detective character"

# Editing
./fluxibri ask "Improve this sentence: [paste text]"

# Research
./fluxibri ask "What were common jobs in Victorian England?"
```

# ## For Business Users

``` bash
# Email drafting
./fluxibri ask "Write a professional email declining a meeting request"

# Market research
./fluxibri ask "What are current trends in sustainable fashion?"

# Content creation
./fluxibri ask "Write a LinkedIn post about remote work benefits"

# Data analysis
./fluxibri ask "Explain these sales figures: [paste data]"
```

------------------------------------------------------------------------

# # Privacy & Data 🔒

# ## Your Data Stays Local

✅ **Everything runs on your machine** - No data sent to external
servers - No cloud API calls - No internet required (after initial
setup)

✅ **No tracking or logging** (by default) - Your conversations are not
stored - No analytics sent to external services

✅ **Complete control** - You can inspect all code - You control the
models - You control the data

# ## What Data is Collected?

**If metrics are enabled**, the middleware collects: - Number of
requests - Response times - Token counts - Estimated compute time

**This data:** - ❌ Never sent to external services - ✅ Stays on your
machine - ✅ Can be disabled with `--metrics=false`

------------------------------------------------------------------------

# # Getting Help 🆘

# ## Documentation

-   **Quick Start**: `QUICK_START.md`
-   **Setup Guide**: `SETUP.md`
-   **Technical Docs**: `docs/technical/`

# ## Check Status

``` bash
# System health
./fluxibri self-check

# View logs
./fluxibri logs orchestrator

# Service status
docker ps
```

# ## Common Commands

``` bash
# Start services
./fluxibri up

# Stop services
./fluxibri down

# Restart services
./fluxibri restart

# View help
./fluxibri --help
./fluxibri ask --help
```

# ## Need More Help?

1.  Check the **QUICK_START.md** for setup issues
2.  Run `./fluxibri check` for environment validation
3.  View logs: `./fluxibri logs`
4.  Check GitHub issues:
    https://github.com/mfahsold/fluxibri_core/issues

------------------------------------------------------------------------

# # What's Next? 🎯

# ## Learn More

-   **Architecture**: Learn how Fluxibri works under the hood
    - See: `CLAUDE.md` and `docs/technical/architecture/`
-   **Advanced Configuration**: Customize models, timeouts, energy
    settings
    - See: `docs/technical/guides/Environment.md`
-   **Integration**: Use Fluxibri in your apps
    - See: `LOCALAI_MIDDLEWARE_COMPLETE.md`

# ## Try Advanced Features

``` bash
# Voice transcription (if enabled)
./fluxibri voice transcribe audio.wav

# Monitor in real-time
./fluxibri monitor

# Energy policy management
./fluxibri energy mode --mode eco
```

------------------------------------------------------------------------

# # Quick Reference Card 📇

# ## Essential Commands

``` bash
# Start
./fluxibri up

# Ask question
./fluxibri ask "Your question"

# Ask with streaming
./fluxibri ask --stream "Your question"

# Check status
./fluxibri self-check

# Stop
./fluxibri down
```

# ## Common Options

``` bash
# Control creativity
--temperature 0.7

# Set response length
--max-tokens 100

# Add system prompt
--system "You are a helpful assistant"

# Enable streaming
--stream
```

# ## OpenAI API Endpoint

    http://localhost:8081/v1/chat/completions

------------------------------------------------------------------------

# # Summary

**Fluxibri is your private AI assistant that:**

✅ Runs locally on your computer ✅ Answers questions in 1-15 seconds ✅
Automatically picks the best model ✅ Works with any OpenAI-compatible
app ✅ Keeps your data private ✅ Tracks energy usage

**Get started in 3 steps:** 1. `./fluxibri up` 2.
`./fluxibri ask "Hello!"` 3. Start exploring!

------------------------------------------------------------------------

**Welcome to Fluxibri!** 🚀

For technical details, see: - `QUICK_START.md` - Setup guide -
`LOCALAI_MIDDLEWARE_COMPLETE.md` - API details -
`INTEGRATION_PROGRESS_2025-10-22.md` - Recent updates

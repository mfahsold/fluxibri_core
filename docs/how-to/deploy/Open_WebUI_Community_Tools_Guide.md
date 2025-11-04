---
title: "Open WebUI Community Tools - Curated Recommendations"
summary: Best community tools for Open WebUI with installation guide and use cases
updated: 2025-11-04
---

# Open WebUI Community Tools - Curated Recommendations

**Purpose:** Essential tools to enhance Open WebUI productivity
**Prerequisites:** `ENABLE_TOOLS=true` in configuration (✅ already enabled)
**Tool Library:** https://openwebui.com/tools

---

## Quick Start

1. **Access:** Admin Panel → Workspace → Tools
2. **Browse:** Click "Discover Tools" → https://openwebui.com/tools
3. **Install:** Click tool → "Get" → "Import to WebUI"
4. **Enable:** Toggle tool on/off per user or globally
5. **Use:** Tools appear automatically in chat when relevant

---

## Priority Levels

- 🔴 **HIGH** - Essential for most users, install immediately
- 🟡 **MEDIUM** - Useful for specific workflows, install as needed
- 🟢 **LOW** - Niche use cases, optional

---

## Category 1: Web & Research Tools 🔴 HIGH PRIORITY

### 1.1 Web Search Tool
**Priority:** 🔴 HIGH
**Use Case:** Real-time information, current events, fact-checking

**What it does:**
- Searches the web via SearxNG/DuckDuckGo/Google
- Injects results directly into LLM context
- Provides citations and sources

**Installation:**
```
1. Admin Panel → Workspace → Tools → Discover Tools
2. Search: "Web Search" or "SearxNG"
3. Click: "Get" → "Import to WebUI"
4. Configure: Set SEARXNG_URL (already configured: http://searxng:8080)
```

**Example Usage:**
```
User: "What are the latest developments in AI in 2025?"
Assistant: *Uses web search tool*
          "Based on recent articles from [sources], here are the latest..."
```

**Note:** Fluxibri already has SearxNG integrated at `http://searxng:8080`

---

### 1.2 URL Reader / Web Scraper
**Priority:** 🔴 HIGH
**Use Case:** Extract content from specific websites, summarize articles

**What it does:**
- Fetches content from any URL
- Extracts main text (removes ads, navigation)
- Summarizes or analyzes content

**Installation:**
```
Search: "URL Reader" or "Web Scraper"
Popular tools:
- "Webpage QA" by community
- "URL Fetcher" by open-webui
```

**Example Usage:**
```
User: "Summarize this article: https://example.com/article"
Assistant: *Uses URL reader*
          "The article discusses... Key points: ..."
```

---

### 1.3 Wikipedia Tool
**Priority:** 🟡 MEDIUM
**Use Case:** Quick factual lookups, historical information

**What it does:**
- Searches Wikipedia articles
- Extracts summaries or full content
- Provides structured information

**Example Usage:**
```
User: "Tell me about the Roman Empire"
Assistant: *Uses Wikipedia tool*
          "The Roman Empire (27 BC – 476 AD) was..."
```

---

## Category 2: File Processing Tools 🔴 HIGH PRIORITY

### 2.1 PDF Reader & Analyzer
**Priority:** 🔴 HIGH
**Use Case:** Extract text from PDFs, analyze documents

**What it does:**
- Reads PDF files uploaded to chat
- Extracts text, tables, metadata
- Answers questions about PDF content

**Installation:**
```
Search: "PDF Reader" or "Document Analyzer"
Recommended: "PDF QA Tool"
```

**Example Usage:**
```
User: [Uploads contract.pdf] "What are the key terms in this contract?"
Assistant: *Uses PDF reader*
          "Key terms: 1. Duration: 12 months, 2. Payment: ..."
```

---

### 2.2 File Format Converter
**Priority:** 🟡 MEDIUM
**Use Case:** Convert between CSV, JSON, XML, YAML formats

**What it does:**
- Converts data between formats
- Validates syntax
- Formats output

**Installation:**
```
Search: "File Converter" or "Data Format Tool"
```

**Example Usage:**
```
User: "Convert this CSV to JSON: [data]"
Assistant: *Uses converter*
          "Here's your JSON: { ... }"
```

---

### 2.3 Image Analysis Tool
**Priority:** 🟡 MEDIUM
**Use Case:** Describe images, extract text (OCR), analyze charts

**What it does:**
- Describes image content
- Extracts text from images (OCR)
- Analyzes charts and graphs

**Installation:**
```
Search: "Image Analyzer" or "OCR Tool"
Requires: Vision-capable model (GPT-4o, LLaVA)
```

**Example Usage:**
```
User: [Uploads chart.png] "What does this chart show?"
Assistant: *Uses image analyzer*
          "This bar chart shows sales growth over 5 years..."
```

**Note:** Requires vision model. Fluxibri currently uses text-only models.
**Recommendation:** Add LLaVA or Qwen2-VL in Phase 2 for vision capabilities.

---

## Category 3: Data & Calculation Tools 🟡 MEDIUM PRIORITY

### 3.1 Calculator / Math Tool
**Priority:** 🟡 MEDIUM
**Use Case:** Complex calculations, math equations, unit conversions

**What it does:**
- Evaluates mathematical expressions
- Solves equations
- Converts units (meters to feet, etc.)

**Installation:**
```
Search: "Calculator" or "Math Tool"
Recommended: "Scientific Calculator"
```

**Example Usage:**
```
User: "Calculate the compound interest on $10,000 at 5% for 10 years"
Assistant: *Uses calculator*
          "Result: $16,288.95"
```

---

### 3.2 Data Visualization Tool
**Priority:** 🟡 MEDIUM
**Use Case:** Generate charts, graphs, plots from data

**What it does:**
- Creates charts (bar, line, pie, scatter)
- Visualizes data trends
- Exports as PNG/SVG

**Installation:**
```
Search: "Chart Tool" or "Visualization"
Recommended: "Data Plotter"
```

**Example Usage:**
```
User: "Create a bar chart of: [sales data]"
Assistant: *Uses visualization tool*
          [Displays bar chart image]
```

---

### 3.3 CSV/Excel Analyzer
**Priority:** 🟡 MEDIUM
**Use Case:** Analyze spreadsheets, compute statistics, filter data

**What it does:**
- Reads CSV/Excel files
- Computes stats (avg, sum, median)
- Filters and sorts data

**Example Usage:**
```
User: [Uploads sales.csv] "What's the average monthly revenue?"
Assistant: *Uses CSV analyzer*
          "Average monthly revenue: $45,230"
```

---

## Category 4: Coding & Development Tools 🟡 MEDIUM PRIORITY

### 4.1 Code Formatter & Linter
**Priority:** 🟡 MEDIUM
**Use Case:** Format code, check syntax, apply best practices

**What it does:**
- Formats code (Python, JS, Go, etc.)
- Checks syntax errors
- Suggests improvements

**Installation:**
```
Search: "Code Formatter" or "Linter"
```

**Example Usage:**
```
User: "Format this Python code: [messy code]"
Assistant: *Uses formatter*
          "Formatted code:\n```python\ndef hello():\n    ..."
```

---

### 4.2 Git Tool
**Priority:** 🟢 LOW
**Use Case:** Git commands, repository info, commit history

**What it does:**
- Executes git commands
- Shows repo status
- Explains git workflows

**Installation:**
```
Search: "Git Helper" or "Version Control Tool"
```

**Example Usage:**
```
User: "How do I undo the last commit?"
Assistant: *Uses git tool*
          "Use: git reset --soft HEAD~1"
```

---

### 4.3 API Testing Tool
**Priority:** 🟢 LOW
**Use Case:** Test REST APIs, make HTTP requests

**What it does:**
- Sends HTTP requests (GET, POST, etc.)
- Displays responses
- Validates API behavior

**Example Usage:**
```
User: "Test this API: GET https://api.example.com/users"
Assistant: *Uses API tool*
          "Response: 200 OK\n[JSON data]"
```

---

## Category 5: Productivity & Utility Tools 🟡 MEDIUM PRIORITY

### 5.1 Weather Tool
**Priority:** 🟡 MEDIUM
**Use Case:** Current weather, forecasts, climate data

**What it does:**
- Fetches weather for any location
- Provides forecasts (3-7 days)
- Shows temperature, precipitation, wind

**Installation:**
```
Search: "Weather Tool"
Requires: API key (OpenWeatherMap or WeatherAPI)
```

**Example Usage:**
```
User: "What's the weather in Berlin?"
Assistant: *Uses weather tool*
          "Berlin: 15°C, partly cloudy, 20% chance of rain"
```

---

### 5.2 Time Zone Converter
**Priority:** 🟢 LOW
**Use Case:** Convert between time zones, schedule meetings

**What it does:**
- Converts time zones
- Calculates time differences
- Suggests meeting times

**Example Usage:**
```
User: "What time is 3pm EST in Tokyo?"
Assistant: *Uses timezone tool*
          "3pm EST = 5am JST (next day)"
```

---

### 5.3 Translation Tool
**Priority:** 🟡 MEDIUM
**Use Case:** Translate text between languages

**What it does:**
- Translates between 100+ languages
- Preserves formatting
- Detects source language

**Installation:**
```
Search: "Translation Tool" or "LibreTranslate"
Requires: LibreTranslate server (can use public instance)
```

**Example Usage:**
```
User: "Translate to German: Hello, how are you?"
Assistant: *Uses translation tool*
          "Hallo, wie geht es dir?"
```

---

## Category 6: Fluxibri-Specific Tools 🔴 HIGH PRIORITY (Custom)

### 6.1 Fluxibri Tier Monitor Tool (Custom - To Be Created)
**Priority:** 🔴 HIGH
**Use Case:** Monitor which tier handled a query

**What it does:**
- Shows which tier (micro/small/big) responded
- Displays latency and token count
- Helps users understand tier routing

**Installation:**
```
Status: Not yet available (custom development needed)
Location: tools/fluxibri_tier_monitor.py
```

**Example Usage:**
```
User: "Explain Docker" [sets preference: show_tier_info=true]
Assistant: "Docker is a containerization platform..."
          [Tier: micro | Latency: 2.1s | Tokens: 87]
```

**Implementation:** See `docs/how-to/develop/Create_Custom_Fluxibri_Tools.md` (to be created)

---

### 6.2 Energy Usage Monitor Tool (Custom)
**Priority:** 🟡 MEDIUM
**Use Case:** Track energy consumption per query

**What it does:**
- Estimates watts used per query
- Compares tier energy efficiency
- Visualizes energy savings

**Status:** Future development

---

## Installation Quick Reference

### Method 1: Via Web UI (Recommended)
```
1. http://localhost:3000 → Login
2. Admin Panel → Workspace → Tools
3. Click "Discover Tools"
4. Browse by category or search
5. Click "Get" on desired tool
6. Click "Import to WebUI"
7. Configure tool settings (if needed)
8. Enable tool (toggle switch)
```

### Method 2: Via URL (Advanced)
```
1. Find tool on https://openwebui.com/tools
2. Copy tool URL (e.g., https://openwebui.com/t/username/tool-name)
3. Admin Panel → Workspace → Tools → "Import via URL"
4. Paste URL → Import
```

### Method 3: Via Code (Developers)
```python
# Create custom tool: tools/my_tool.py
"""
title: My Custom Tool
author: Your Name
version: 1.0.0
"""

class Tools:
    def __init__(self):
        self.name = "my_tool"

    def run(self, input_text: str) -> str:
        # Tool logic here
        return result
```

---

## Recommended Starter Pack (Top 5 Tools)

Install these first for immediate productivity:

1. **Web Search Tool** 🔴 - Real-time information
2. **PDF Reader** 🔴 - Document analysis
3. **Calculator** 🟡 - Math calculations
4. **Weather Tool** 🟡 - Practical utility
5. **URL Reader** 🔴 - Article summarization

**Total setup time:** 10-15 minutes

---

## Tool Configuration Best Practices

### 1. Enable Tools Selectively
```
- Default: All tools enabled for all users
- Better: Enable per-user based on role
- Admin Panel → Users → [User] → Permissions → Tools
```

### 2. Set API Keys Securely
```
- Admin Panel → Settings → Tools → [Tool Name] → API Key
- Use environment variables for production:
  WEATHER_API_KEY=your_key_here
```

### 3. Rate Limit External APIs
```
- Some tools call external APIs (weather, translation)
- Set rate limits to prevent abuse:
  MAX_REQUESTS_PER_MINUTE=10
```

### 4. Test Tools Before Enabling Globally
```
1. Enable tool for admin user only
2. Test with sample queries
3. Verify responses are correct
4. Then enable for all users
```

---

## Troubleshooting

### Issue: Tool Not Appearing in Chat

**Symptom:** Tool installed but never triggers

**Cause:** Tool activation conditions not met

**Solution:**
```
1. Check tool configuration:
   Admin Panel → Tools → [Tool] → Settings
2. Verify activation trigger:
   - Some tools activate on keywords
   - Some activate automatically
   - Some require explicit mention
3. Test explicitly:
   "Use [tool_name] to [task]"
```

---

### Issue: Tool Returns Error

**Symptom:** Tool executes but returns error message

**Common Causes:**
1. Missing API key
2. External service down
3. Invalid input format

**Solution:**
```
1. Check logs:
   kubectl logs -n kubeai-system open-webui-0 --tail=100
2. Verify API key:
   Admin Panel → Tools → [Tool] → Configuration
3. Test external service:
   curl https://api.example.com/test
```

---

### Issue: Tool Slows Down Responses

**Symptom:** Chat responses much slower with tool enabled

**Cause:** Tool makes external API calls

**Solution:**
```
1. Check tool timeout settings:
   Increase TOOL_TIMEOUT_MS=30000 (30 seconds)
2. Cache results:
   Enable TOOL_CACHE=true
3. Disable slow tools for speed-critical users
```

---

## Tool Security Considerations

### 1. Code Execution Tools ⚠️
```
- Tools that execute Python/JS code can be dangerous
- Only install from trusted sources
- Review code before enabling
- Consider sandboxing (Docker container)
```

### 2. External API Tools 🔐
```
- Tools that call external APIs may leak data
- Check privacy policy of API provider
- Use self-hosted alternatives when possible
- Example: SearxNG (self-hosted) vs Google Search API
```

### 3. File Upload Tools 📁
```
- Tools that process uploaded files may be vulnerable
- Limit file size: MAX_FILE_SIZE=10MB
- Scan for malware if processing user files
- Isolate file processing from main application
```

---

## Community Tool Resources

**Official Tool Library:**
- https://openwebui.com/tools

**GitHub Repositories:**
- https://github.com/Haervwe/open-webui-tools (15+ curated tools)
- https://github.com/open-webui/pipelines/tree/main/examples

**Community Discord:**
- https://discord.gg/5rJgQTnV4s (OpenWebUI community)
- #tools channel for recommendations

**Documentation:**
- https://docs.openwebui.com/features/plugin/

---

## Creating Custom Fluxibri Tools (Advanced)

See dedicated guide: `docs/how-to/develop/Create_Custom_Fluxibri_Tools.md`

**Custom tool ideas:**
1. **Tier Monitor** - Show which tier handled query
2. **Energy Tracker** - Display energy consumption
3. **Load Balancer Info** - Show worker node status
4. **Model Switcher** - Force specific tier for testing
5. **Latency Profiler** - Break down response time

---

## Next Steps

1. **Install Starter Pack** (5 tools, 15 minutes)
2. **Test Tools** (15 minutes with sample queries)
3. **Enable for Team** (5 minutes configuration)
4. **Monitor Usage** (check logs, user feedback)
5. **Expand Tool Library** (add specialized tools as needed)

---

## Maintenance Schedule

**Weekly:**
- Check for tool updates
- Review tool usage logs
- Disable unused tools

**Monthly:**
- Test all critical tools
- Update API keys (if rotated)
- Review new community tools

**Quarterly:**
- Security audit of installed tools
- Performance optimization
- User feedback collection

---

**Status:** ✅ Ready to install tools
**Starter Pack Setup Time:** 15 minutes
**Full Setup Time:** 1-2 hours (all recommended tools)

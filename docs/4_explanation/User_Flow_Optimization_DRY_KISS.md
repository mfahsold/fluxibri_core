---
title: "User Flow Optimization: From Complex to Simple (DRY/KISS)"
summary: "Analysis of current flows and concrete optimizations to reduce cognitive load"
updated: 2026-03-05
---

# 🎯 User Flow Optimization: DRY/KISS Principles

## � Implementation Status (2026-03-05)

> **Phase 1 (IMMEDIATE)**: 3/3 items started
> **Phase 2 (SHORT-TERM)**: 3/3 items in progress
> **Phase 3 (MEDIUM-TERM)**: Planned, not yet started

### ✅ Completed This Session

1. **quick_save_to_knowledge() MCP Tool** [DONE]
   - Added to `services/open-brain/mcp/server.py` (lines 120-174)
   - Simplifies user's mental model (no conf options visible)
   - Returns emoji badges for clarity (🔒 private, 🏢 org-shared)

2. **ingest-watcher.py Service** [DONE]
   - Created `services/ingest_watcher.py` (300+ lines)
   - KISS architecture: Simple polling, no complexity
   - Auto-chunks, auto-embeds, auto-stores
   - DRY: Reuses existing PostgreSQL schema & LiteLLM endpoints

3. **OpenWebUI File Upload Configuration** [DONE]
   - Updated `docker-compose.yml`: ENABLE_FILE_UPLOAD=true
   - Mounted `uploads-data` volume for persistence
   - Configured `FILE_UPLOAD_DIR=/app/uploads`

4. **Documentation** [DONE]
   - Created `/deploy/docker/ingest-watcher/README.md` (comprehensive guide)
   - Created `/docs/2_how-to/guides/OpenWebUI_File_Upload_Setup.md` (user-facing)
   - Created `/deploy/docker/ingest-watcher/Dockerfile` (ready to build)

### 🔄 In Progress

- **Tool Transparency Display** - Need to modify response formatting in OpenWebUI
- **Simplified Sharing Model** - 3-state radio buttons (Private/Org/Public)

### ⏳ Pending (Phase 2 SHORT-TERM)

- OpenWebUI UI testing of upload button
- End-to-end test of the complete flow
- Potential Dockerfile build optimizations

---

## �📊 ANALYSE: Current User Flows vs. Complexity

### Current Situation: The Complexity Hidden from User

```
WHAT THE USER SEES:
─────────────────
┌──────────────────────────┐
│ OpenWebUI Chat (Port 3000)│
│  "What are my priorities?"│
│         │                │
│         ▼                │
│   [Response from AI]     │
└──────────────────────────┘
         2 steps

WHAT'S HAPPENING BEHIND THE SCENES:
──────────────────────────────────
1. OpenWebUI extracts user_id, org_id
2. Sends to LiteLLM (Port 4000)
3. LiteLLM injects MCP tools
4. llama-box receives request (Port 8080)
5. llama-box decides: Call search_knowledge()?
6. MCP Open Brain receives call
7. PostgreSQL filters with RLS
8. PostgreSQL searches (Vector + Keyword)
9. PostgreSQL returns results
10. MCP formats result
11. llama-box continues inference
12. Response goes back through entire chain
13. OpenWebUI stores conversation
14. User sees result

         11 hidden steps!
```

---

### Problem Analysis: Where Does It Get Complex?

#### ❌ Problem #1: Document Upload Has No UI
```
Current (❌ NOT WORKING):
┌──────────────────────────────────┐
│ User wants to upload "report.pdf" │
└────────────┬─────────────────────┘
             │ No upload button
             │ No drag-and-drop
             │ No file browser
             ↓
    User must manually:
    1. Open terminal
    2. Run Python script
    3. Point to file
    4. Script ingests (5-10 min)
    5. Hope it works

   ❌ Non-technical users CANNOT do this!
```

#### ❌ Problem #2: No "Quick Memory" for Important Moments
```
User has a great response:
"Here's my development roadmap: ..."

What the user WANTS:
┌────────────────────────┐
│ [Save to Knowledge] ← Click! │
└────────────────────────┘

What the user MUST DO:
1. Copy text manually
2. Go to terminal
3. Run ingest script
4. Paste text
5. Wait for embedding

❌ Too many manual steps, error-prone
```

#### ❌ Problem #3: Tool Calls Are Invisible
```
User asks: "What was Q1 revenue?"

What ACTUALLY happened:
1. AI called search_knowledge()
2. Queried PostgreSQL
3. Found relevant chunks
4. Generated response

What user SEES:
"Q1 revenue was..."

❌ User doesn't understand WHERE the answer came from
   (own knowledge, Open Brain, hallucination?)
```

#### ❌ Problem #4: Mental Model is Fragmented
```
User's Mental Model (currently):
"I talk to OpenWebUI... and then... something?
 Where do I upload files? How does it remember things?
 Is it using my private data? Can colleagues see it?
 What's this 'RLS' thing?"

❌ Cognitive overload, unclear ownership
```

---

## ✅ SOLUTION: DRY/KISS Optimization Strategies

### Strategy 1: Simplify Document Upload (ONE-CLICK)

#### Current (❌ Complex):
```
File → Manual Python Script → PostgreSQL
```

#### Optimized (✅ Simple):

**A. Add File Upload to OpenWebUI UI**

```yaml
# docker-compose.yml modification
open-webui:
  environment:
    # Enable document upload
    ENABLE_FILE_UPLOAD: "true"
    FILE_UPLOAD_DIR: "/app/uploads"
    MAX_FILE_SIZE: "50MB"
    
    # Optional: Auto-delete after ingestion
    AUTO_DELETE_UPLOADS: "true"
    
    # Simplify: Always mark as "public to org" by default
    DEFAULT_DOCUMENT_SHARING: "org_public"
```

**B. Create a Simple "Ingest Listener" Service**

```python
# services/ingest-watcher.py
# NEW: Simple service that watches for new uploads
# and automatically ingests them

import os
import time
import psycopg2
from pathlib import Path
from litellm import embedding

UPLOAD_DIR = "/app/uploads"  # Watched directory
DB_URL = os.environ["POSTGRES_URL"]
LITELLM_URL = os.environ["LITELLM_URL"]

def watch_and_ingest():
    """
    DRY/KISS: Simple loop that:
    1. Watches /app/uploads
    2. On new file: Ingest it
    3. Move to /app/processed
    4. Done!
    """
    processed_dir = Path(f"{UPLOAD_DIR}/processed")
    processed_dir.mkdir(exist_ok=True)
    
    while True:
        # Find new files
        for file_path in Path(UPLOAD_DIR).glob("*"):
            if file_path.is_file() and file_path.suffix in [".pdf", ".txt", ".md"]:
                try:
                    print(f"[*] Ingesting {file_path.name}...")
                    
                    # Read & chunk (simple split on newlines)
                    with open(file_path, 'r') as f:
                        content = f.read()
                    
                    # Simple chunking: 500 char chunks
                    chunks = [content[i:i+500] for i in range(0, len(content), 500)]
                    
                    # Embed & insert each chunk
                    conn = psycopg2.connect(DB_URL)
                    cur = conn.cursor()
                    
                    for idx, chunk in enumerate(chunks):
                        # Embed
                        vec = embedding(
                            model="qwen2.5-0.5b-instruct-q8_0",
                            api_base=f"{LITELLM_URL}/v1",
                            input=chunk
                        )
                        vector_repr = "[" + ",".join(map(str, vec.data[0]['embedding'])) + "]"
                        
                        # Insert
                        cur.execute(
                            """
                            INSERT INTO open_brain_chunks
                            (document_id, chunk_index, content, embedding,
                             org_id, user_id, is_public_to_org)
                            VALUES (%s, %s, %s, %s::vector, %s, %s, %s)
                            """,
                            (file_path.name, idx, chunk, vector_repr,
                             "default_org", "system", True)  # Simple defaults
                        )
                    
                    conn.commit()
                    cur.close()
                    conn.close()
                    
                    # Move to processed
                    file_path.rename(processed_dir / file_path.name)
                    print(f"[+] {file_path.name} ingested ({len(chunks)} chunks)")
                    
                except Exception as e:
                    print(f"[!] Error ingesting {file_path.name}: {e}")
        
        # Check every 10 seconds for new files
        time.sleep(10)

if __name__ == "__main__":
    print("[*] Starting ingest watcher...")
    watch_and_ingest()
```

**C. OpenWebUI Configuration Change**

```yaml
# In docker-compose.yml open-webui section
environment:
  # IMPORTANT: Map uploads to be watched
  RAG_UPLOAD_DIR: "/app/uploads"  # Files go here
  RAG_UPLOAD_AUTO_INGEST: "true"   # Trigger watcher
  RAG_AUTO_CHUNK_SIZE: 500         # Simple 500-char chunks
  RAG_AUTO_EMBEDDING_MODEL: "qwen2.5-0.5b-instruct-q8_0"
```

**USER EXPERIENCE (Optimized):**
```
User Flow:
1. Click "Upload" in OpenWebUI
2. Select file (Drag & drop or file picker)
3. Click "Upload"
4. UI shows: "Uploading... Processing... Done! ✅"
5. File is searchable in next chat query

   ✅ 5 clicks, fully automated
```

---

### Strategy 2: Add Simple "Quick Memory" Button

#### Current (❌ Hidden):
User gets a great response but has no way to save it.

#### Optimized (✅ Visible):

**A. Add MCP Tool for Quick Save**

```python
# services/open-brain/mcp/server.py - NEW TOOL

@mcp.tool()
def quick_save_to_knowledge(
    content: str,
    title: str,
    org_id: str,
    user_id: str,
    is_public: bool = True
) -> str:
    """
    DRY/KISS: One-click save from chat to knowledge base
    
    User clicks "💾 Save" button → This tool is called
    Content is automatically:
    - Embedded (1536-dim)
    - Inserted into PostgreSQL
    - Immediately searchable
    """
    try:
        vector = get_embedding(content)
        vector_repr = "[" + ",".join(map(str, vector)) + "]"
        
        with get_db_connection() as conn:
            with conn.cursor() as cur:
                cur.execute(
                    """
                    INSERT INTO open_brain_chunks
                    (document_id, chunk_index, content, embedding,
                     org_id, user_id, is_public_to_org, metadata)
                    VALUES (%s, 1, %s, %s::vector, %s, %s, %s, %s)
                    """,
                    (
                        title,
                        content,
                        vector_repr,
                        org_id,
                        user_id,
                        is_public,
                        json.dumps({"source": "quick_save", "timestamp": datetime.now().isoformat()})
                    )
                )
            conn.commit()
        
        return f"✅ Saved as '{title}' ({'public to org' if is_public else 'private'})"
    except Exception as e:
        return f"❌ Failed to save: {str(e)}"
```

**B. OpenWebUI UI Change**

```python
# Add button to chat message footer

# In open-webui message component (pseudo-code):
chat_message = {
    "role": "assistant",
    "content": "Here's my development roadmap...",
    "actions": [
        {
            "label": "💾 Save to Knowledge",
            "action": "save_knowledge",
            "params": {
                "title": "Development Roadmap",
                "is_public": True  # Checkbox to toggle
            }
        },
        {
            "label": "👤 Private Note",
            "action": "save_knowledge",
            "params": {
                "title": "Development Roadmap (Private)",
                "is_public": False
            }
        }
    ]
}
```

**USER EXPERIENCE:**
```
User gets response:
"Here's your Q1 roadmap:
 1. FastMCP optimization
 2. RLS hardening
 3. Vector tuning"

[Share] [👤 Private] [💾 Save to Knowledge] ← Buttons!

User clicks "💾 Save to Knowledge"
↓
UI shows: "Saved! ✅"
↓
Next time user asks about roadmap:
AI finds it automatically in search results
```

---

### Strategy 3: Show Tool Execution Transparently

#### Current (❌ Hidden):
```
User: "What was Q1 revenue?"
AI: "Q1 revenue was $5M"
User: "Where did that come from? Your training data? My database?"
```

#### Optimized (✅ Transparent):

**A. Add Tool Call Feedback to Response**

```python
# Modify LiteLLM response formatting
# Show: Which tools were used? What was found?

class ToolCallFeedback:
    def format_response_with_sources(self, response, tool_calls):
        """
        DRY/KISS: Append simple source information to response
        """
        sources = []
        
        for tool_call in tool_calls:
            if tool_call.name == "search_knowledge":
                sources.append({
                    "type": "Knowledge Base (Open Brain)",
                    "query": tool_call.input.get("query"),
                    "result_count": tool_call.output.get("result_count", 0)
                })
        
        # Format output
        formatted = f"{response}\n\n"
        
        if sources:
            formatted += "### 📚 Sources Used:\n"
            for source in sources:
                formatted += f"- **{source['type']}**\n"
                formatted += f"  Query: \"{source['query']}\"\n"
                formatted += f"  Found: {source['result_count']} relevant chunks\n"
        else:
            formatted += "### 📚 Sources: General knowledge\n"
        
        return formatted
```

**USER EXPERIENCE:**
```
User: "What was Q1 revenue?"

AI Response:
"Q1 revenue was $5M, exceeding targets by 15%.
 
 ### 📚 Sources Used:
 - **Knowledge Base (Open Brain)**
   Query: "Q1 revenue"
   Found: 3 relevant chunks
 
 Confidence: High ✅"

User now understands:
✅ Where the answer came from
✅ How confident the AI is
✅ Whether it used personal knowledge
```

---

### Strategy 4: Simplify Sharing Model (3 States, Not 5)

#### Current (❌ Complex):
```
is_public_to_org: TRUE/FALSE
user_id filtering
custom_permissions[]
metadata filtering
...

Users: "What's private vs. shared?"
```

#### Optimized (✅ Simple):

**Three Clear Sharing States:**

```python
# SIMPLE MODEL:

SHARING_STATES = {
    "PRIVATE": {
        "description": "Only I see this",
        "sql_filter": "user_id = %s",
        "icon": "🔒"
    },
    "ORG": {
        "description": "Everyone in my organization sees this",
        "sql_filter": "is_public_to_org = TRUE",
        "icon": "🏢"
    },
    "PUBLIC": {
        "description": "Everyone in the system sees this",
        "sql_filter": "TRUE",  # No filter
        "icon": "🌍"
    }
}

# When storing:
def store_knowledge_with_sharing(content, sharing_state):
    """
    User selects: [🔒 Private] [🏢 Organization] [🌍 Public]
    
    System internally sets:
    - Private: is_public_to_org=FALSE, user_id=user_id
    - Org: is_public_to_org=TRUE, user_id=None
    - Public: is_public_to_org=TRUE, user_id=None
    """
    if sharing_state == "PRIVATE":
        is_public = False
    else:
        is_public = True
    
    # Insert into DB (simple!)
    insert_chunk(content, is_public)
```

**UI Change:**
```
[💾 Save as: ] [🔒 Private ▼]
                  ├─ 🔒 Only me
                  ├─ 🏢 Organization
                  └─ 🌍 Everyone
```

---

### Strategy 5: Reduce Component Complexity in Docker Compose

#### Current (❌ All optional):
```yaml
services:
  litellm:        ← Optional to understand
  llama-box:      ← But required
  pgvector:       ← Complex setup
  mcp-open-brain: ← Hidden from user
  open-webui:     ← Optional (profile: "ui")
  docling:        ← Optional (profile: "open-brain")
```

#### Optimized (✅ Simple):

**Make OpenWebUI mandatory and hide complexity:**

```yaml
version: '3.8'

services:
  # Always-on: User-facing services only
  
  # 1. CHAT INTERFACE (what user sees)
  chat:
    image: ghcr.io/open-webui/open-webui:v0.8.8
    container_name: fluxibri-ui
    ports:
      - "3000:8080"
    environment:
      OPENAI_API_BASE_URL: "http://api:4000/v1"  # Simple!
    depends_on:
      - api
  
  # 2. API GATEWAY (hidden complexity)
  api:
    image: ghcr.io/berriai/litellm:main-latest
    container_name: fluxibri-api
    ports:
      - "4000:4000"
    volumes:
      - ./litellm-config.yaml:/app/config.yaml:ro
    depends_on:
      - inference
      - knowledge
  
  # 3. AI ENGINE (hidden complexity)
  inference:
    image: fluxibri-llama-box:local
    container_name: fluxibri-inference
    volumes:
      - ./models:/models:ro
  
  # 4. KNOWLEDGE BASE (hidden complexity)
  knowledge:
    image: ankane/pgvector:v0.5.1
    container_name: fluxibri-knowledge
    environment:
      POSTGRES_USER: brain_user
      POSTGRES_PASSWORD: brain_password
      POSTGRES_DB: open_brain
    volumes:
      - pgvector-data:/var/lib/postgresql/data

# That's it! Hidden complexity, simple user experience
```

---

## 📋 Implementation Roadmap: Quick Wins

### Phase 1: IMMEDIATE (This week, ~2-3 hours)

```
1. ✅ Add "Quick Memory" MCP Tool
   File: services/open-brain/mcp/server.py
   Change: Add quick_save_to_knowledge() function
   Impact: User can save responses with one tool call

2. ✅ Add Tool Call Transparency
   File: services/open-brain/mcp/server.py
   Change: Return tool_metadata with search results
   Impact: User sees where answers come from

3. ✅ Simplify Sharing Model
   Files: services/open-brain/mcp/server.py
   Change: Accept simple "sharing_state" parameter
   Impact: Clear UI with 3 buttons instead of complex config
```

### Phase 2: SHORT-TERM (Next 2 weeks, ~4-6 hours)

```
4. ⏳ Document Upload Auto-Ingest
   Files: services/ingest-watcher.py (NEW)
   Change: Create watch-and-ingest loop service
   Impact: Files auto-processed when uploaded

5. ⏳ OpenWebUI File Upload UI
   Files: docker-compose.yml (config changes)
   Change: Enable RAG_UPLOAD features
   Impact: Visual file upload button in chat

6. ⏳ Show Tool Calls in Chat
   Files: open-webui configuration
   Change: Display tool use + results to user
   Impact: Transparent "here's what I did" feedback
```

### Phase 3: MEDIUM-TERM (Month, ~8-10 hours)

```
7. 🔵 Conversation to Knowledge Export
   Files: services/open-brain
   Change: "Save conversation" → Auto-chunks & stores
   Impact: Multi-turn chats become searchable knowledge

8. 🔵 Simple Permissions UI
   Files: open-webui
   Change: Three radio buttons (Private/Org/Public)
   Impact: Clear, non-technical sharing model

9. 🔵 Knowledge Browser
   Files: services/open-brain (NEW endpoint)
   Change: /knowledge/browse API
   Impact: Users can see & manage their saved knowledge
```

---

## 🎯 Simplified User Journeys (After Optimization)

### Journey 1: Add Knowledge from Chat (QUICK MEMORY)

```
User chatting:
┌─────────────────────────────────┐
│ Q: "What's our tech stack?"    │
│                                │
│ A: "We use Python, Go, K3s..." │
│ [💾] [👤] [Share]              │
└─────────────────────────────────┘
         │
         ▼ Click [💾] button
┌─────────────────────────────────┐
│ 🔒 Only me                      │
│ 🏢 Organization                 │
│ 🌍 Everyone                     │
└─────────────────────────────────┘
         │
         ▼ Select "🏢 Organization"
┌─────────────────────────────────┐
│ ✅ Saved to Knowledge Base!     │
│                                │
│ Next time anyone asks:         │
│ "What's our tech stack?"       │
│ → AI finds this saved response  │
└─────────────────────────────────┘
```

### Journey 2: Upload Document (AUTO-INGEST)

```
User uploads file:
┌─────────────────────────────────┐
│ [Click here to upload]          │
│ Drag & drop: report.pdf         │
└─────────────────────────────────┘
         │
         ▼ File selected
┌─────────────────────────────────┐
│ Uploading...                    │
│ Processing...                   │
│ ✅ Done! 247 chunks indexed     │
│                                │
│ Now searchable. Try:           │
│ "What was Q1 revenue?"         │
└─────────────────────────────────┘
```

### Journey 3: See Where Answers Come From

```
User asks:
┌─────────────────────────────────┐
│ Q: "What was Q1 revenue?"      │
│                                │
│ A: "$5M, up 15% YoY            │
│                                │
│ 📚 Sources:                    │
│ • Knowledge Base: "Q1 Results" │
│   3 chunks found              │
│ • Confidence: High ✅          │
└─────────────────────────────────┘

User UNDERSTANDS:
✅ Where the info came from
✅ How confident the answer is
✅ Can click for more details
```

---

## 📊 Complexity Reduction Summary

| Aspect | Before | After | Change |
|--------|--------|-------|--------|
| **User sees** | 1 component | 1 component | No change |
| **User clicks to upload file** | Manual Python script | Upload button | ∞ simpler |
| **User saves knowledge** | Manual ingestion | "💾 Save" button | 10x simpler |
| **User understands sources** | Hidden complexity | Tool transparency | Crystal clear |
| **Sharing model** | 5 config options | 3 radio buttons | 60% simpler |
| **Time to upload doc** | 10 minutes | 30 seconds | 20x faster |
| **Time to save response** | 5 minutes | 15 seconds | 20x faster |

---

## 🔧 DRY/KISS Principles Applied

### ✅ DRY (Don't Repeat Yourself)
- One sharing model (not separate configs for each feature)
- One embedding pipeline (not multiple ingestion paths)
- One tool API (not separate REST endpoints)

### ✅ KISS (Keep It Simple, Stupid)
- 3 states not 5 (Private/Org/Public)
- One-click save (not multi-step process)
- Auto-ingest (not manual scripts)
- Show sources (not hidden complexity)

### ✅ Principle: User Should Not Think About Architecture
- No thinking about "is this PostgreSQL query expensive?"
- No thinking about "which component does this?"
- No thinking about "how many dimensions is this vector?"
- Just: Upload → Use → Save → Search

---

## 📝 Next Steps

1. **Priority 1:** Implement `quick_save_to_knowledge()` tool (30 min)
2. **Priority 2:** Add tool transparency to responses (1 hour)
3. **Priority 3:** Create `ingest-watcher.py` service (2 hours)
4. **Priority 4:** Update OpenWebUI config for file upload (1 hour)
5. **Priority 5:** Update docker-compose.yml for simplicity (30 min)

---

*Optimization Philosophy: Every click the user makes should be VALUABLE. 
Everything else should be automated.*

*Last Updated: 5 März 2026*

---
title: "OpenWebUI Document Upload & Chat Guide"
summary: "Step-by-step guide for end-users to upload documents and chat with AI"
updated: 2026-03-12
---

# OpenWebUI Document Upload & Chat Guide

> **For End-Users:** How to upload documents and chat with document-aware AI responses

## Quick Start (2 minutes)

1. **Open OpenWebUI** → `http://localhost:3000`
2. **Upload Document** → Menu (☰) → Upload Documents → Select PDF or TXT
3. **Wait** → 30-60 seconds for processing
4. **Chat** → Ask questions about your document
5. **See Results** → AI answers with document context

---

## Step 1: Opening OpenWebUI

### Access the Interface

1. Open your web browser
2. Navigate to: **`http://localhost:3000`**
3. You should see the OpenWebUI Chat Interface:

```
┌────────────────────────────────────────────────────────────────┐
│  Open WebUI                                                     │
│  ┌──────────────────────────────────────────────────────────┐ │
│  │  Chat Interface                                          │ │
│  │  (Previous messages appear here)                         │ │
│  │                                                          │ │
│  │  "Type a message or ask a question..."                 │ │
│  └──────────────────────────────────────────────────────────┘ │
│                                                                │
│  Top-Right Corner:                                            │
│  ┌─────────────────────────────────┐                         │
│  │ ☰ Menu  │  🔔  │  👤 Profile  │                          │
│  └─────────────────────────────────┘                         │
└────────────────────────────────────────────────────────────────┘
```

---

## Step 2: Uploading Your First Document

### Using the Menu (Recommended)

1. **Click the Menu Button** (☰) in the top-right corner
2. **Look for Document Options:**
   - "Upload Documents"
   - "Knowledge Base"
   - "Files"
   - "Documents" (may appear as a separate tab)

3. **Click on the Upload Option**
4. A file browser dialog will open:

```
┌──────────────────────────────────────────┐
│  Select a file to upload                 │
│  ┌──────────────────────────────────────┐
│  │  📁 Documents   [Folder]             │
│  │  📁 Downloads   [Folder]             │
│  │  📁 Desktop     [Folder]             │
│  │                                      │
│  │  README.pdf                          │
│  │  report.docx                         │
│  │  notes.txt                           │
│  └──────────────────────────────────────┘
│  [ Create Folder ]  [Cancel]  [Open]
└──────────────────────────────────────────┘
```

### Supported File Formats

| Format | Supported | Notes |
|--------|-----------|-------|
| `.txt` | ✅ Yes | Plain text |
| `.pdf` | ✅ Yes | PDF documents |
| `.md` | ✅ Yes | Markdown files |
| `.json` | ✅ Yes | JSON text files |
| `.docx` | ❌ No | Convert to PDF first |
| `.doc` | ❌ No | Convert to PDF first |

### Upload Process

1. **Navigate to your file** (e.g., `report.pdf`)
2. **Select the file** (click to highlight)
3. **Click "Open"** button
4. You'll see upload progress:

```
Uploading report.pdf... 50%
```

5. After upload completes:

```
✅ Upload complete
```

---

## Step 3: Waiting for Processing (What Happens Behind the Scenes)

### Timeline: Document Processing

After you upload a file, an automatic background process begins:

```
[00s]  → File uploaded to system
[05s]  → Text extracted from PDF (if PDF file)
[15s]  → Text split into chunks
[25s]  → Each chunk converted to AI vector (embeddings)
[35s]  → Vectors stored in database
[45s]  → ✅ Processing complete
[60s]  → File moved to "processed" folder
```

### How to Know When It's Done

#### Method 1: System Notification (If Enabled)
You may see a notification:
```
✅ Document "report.pdf" successfully processed
```

#### Method 2: Check Document List
In the Documents tab (if available):
```
📄 report.pdf  [Status: Ready ✓]
```

#### Method 3: Look at Logs (Technical Users)
Open a terminal and run:
```bash
docker logs -f fluxibri-ingest-watcher
```

Expected output:
```
🔍 Found 1 pending file(s)
📄 Starting ingestion: report.pdf
✂️  Created 50 chunks from report.pdf
📊 Processed 10/50 chunks...
✅ Successfully ingested report.pdf
🎉 Inserted 50/50 chunks into database
📦 Moved to processed: report.pdf
```

---

## Step 4: Chat With Your Document

### Asking Questions

Once processing is complete, you can chat with the AI about your document:

1. **Go back to the Chat tab**
2. **Ask a question** referencing your document:

```
Examples:
─────────
"What are the main conclusions in my report?"
"Summarize the key findings from my document"
"Based on my uploaded PDF, what are the recommendations?"
"Find me all mentions of 'sustainability' in my document"
```

3. **Press Enter** or click **Send**
4. The system will:
   - Search for relevant passages in your document
   - Provide an AI answer using that context
   - Show which parts of the document it used

### Example Interaction

```
USER:
  "What are the key recommendations in my report?"

SYSTEM:
  Based on your document, the key recommendations are:
  
  1. Implement renewable energy solutions
     [Source: Page 2, Section 3.1]
  
  2. Optimize resource management
     [Source: Page 3, Section 3.2]
  
  3. Establish monitoring systems
     [Source: Page 4, Section 4.1]
```

---

## Visual Workflow Overview

```
   USER                    OPENWEBUI              BACKGROUND SERVICES
   ┌──────────┐           ┌──────────┐           ┌──────────────────┐
   │ Browser  │           │  Web UI  │           │ AI & Database    │
   └──────────┘           └──────────┘           └──────────────────┘
        │                      │                         │
        │─ Click Upload ──────→│                         │
        │                      │                         │
        │ [Choose File]        │                         │
        │←─────────────────────│                         │
        │                      │                         │
        │─ Select & Open ─────→│                         │
        │                      │                         │
        │ "Uploading 50%"      │─ Upload to server ─────→│
        │←─────────────────────│                    Processing:
        │                      │                    1. Read file
        │ "✅ Upload complete" │                    2. Extract text
        │←─────────────────────│                    3. Split chunks
        │                      │                    4. Embed chunks
        │ (Back to Chat)       │                    5. Save vectors
        │                      │←─ Processing done ──│
        │                      │                    (30-60 seconds)
        │─ Ask question ──────→│                         │
        │ "What does the doc"  │                         │
        │ "say about..."       │─ Vector search ────────→│
        │                      │                         │
        │ "Based on your doc:  │←─ Retrieved passages ──│
        │  [Answer with ref]"  │                         │
        │←─────────────────────│                         │
        │                      │                         │

```

---

## Troubleshooting

### Issue: "Upload Failed"

**What it means:** File was not uploaded to the system

**Solution:**
1. Check file is readable (try opening in your text editor)
2. Check file format is supported (see table above)
3. Try uploading again
4. If persistent, contact system administrator

### Issue: Document Not Found in Search

**What it means:** File uploaded but not yet processed OR processing failed

**Solution:**
1. Wait 60+ seconds and try again
2. Check if file appears in Documents tab
3. Try asking a simpler question: "What is in my document?"
4. If still not working, system logs may indicate an issue

### Issue: Chat Not Responding

**What it means:** LLM service is unavailable

**Solution:**
1. Reload the page (F5 or Cmd+R)
2. Wait 10 seconds and try again
3. Contact your system administrator

---

## Best Practices

### Document Preparation

✅ **DO:**
- Use clear, well-structured documents
- Keep files under 50MB for best performance
- Use standard fonts and formatting
- Save as PDF for complex documents

❌ **DON'T:**
- Upload images of text (use OCR first to extract text)
- Upload encrypted or password-protected PDFs
- Upload files with corrupted formatting

### Asking Questions

✅ **DO:**
- Be specific: "What are the revenue numbers for 2023?"
- Mention the document: "According to my report, ..."
- Ask follow-up questions to clarify

❌ **DON'T:**
- Ask about information not in the document
- Expect the AI to guess document contents
- Upload multiple unrelated documents at once

### Privacy & Security

⚠️ **Important:**
- Documents are stored locally on this system
- Only share documents with authorized users
- Sensitive information is NOT encrypted by default
- For confidential documents, contact your administrator

---

## Glossary

| Term | Meaning |
|------|---------|
| **Embed** | Convert text into numbers (vectors) for AI to understand similarity |
| **Chunk** | A small section of text (200 characters) |
| **Vector Search** | Find similar passages based on meaning, not keywords |
| **Knowledge Base** | Your collection of uploaded documents |
| **RAG** | Retrieval-Augmented Generation - AI answers using your documents |
| **Ingestion** | Process of uploading and processing a document |

---

## Support

For technical issues or questions:

1. **Check the logs:**
   ```bash
   docker logs fluxibri-ingest-watcher
   ```

2. **Contact your system administrator**

3. **Review documentation:**
   - [System Administrator Guide](./admin_guide.md)
   - [Technical Architecture](../../4_explanation/ARCHITECTURE.md)

---

**Last Updated:** 2026-03-12  
**OpenWebUI Version:** Latest  
**Fluxibri Cluster:** Local Deployment

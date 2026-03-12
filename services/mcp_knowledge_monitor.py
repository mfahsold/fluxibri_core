import os
import json
import logging
import asyncio
from typing import List, Optional
from fastapi import FastAPI, Request
from fastapi.responses import StreamingResponse
from pydantic import BaseModel, Field
import httpx

# Configure logging
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger("mcp-knowledge-monitor")

app = FastAPI(title="Knowledge Monitor MCP Server")

COGNEE_URL = os.environ.get("COGNEE_API_URL", "http://cognee-mcp.default:8000")

@app.get("/health")
async def health():
    return {"status": "ok"}

@app.get("/sse")
async def sse(request: Request):
    """MCP SSE Endpoint"""
    async def event_generator():
        # MCP Initialized event
        yield "event: message\ndata: " + json.dumps({
            "jsonrpc": "2.0",
            "method": "notifications/initialized",
            "params": {}
        }) + "\n\n"
        
        while not await request.is_disconnected():
            await asyncio.sleep(1)
            
    return StreamingResponse(event_generator(), media_type="text/event-stream")

@app.post("/call")
async def call_tool(request: Request):
    """MCP Tool Call Endpoint"""
    body = await request.json()
    method = body.get("method")
    params = body.get("params", {})
    
    if method == "tools/list":
        return {
            "jsonrpc": "2.0",
            "id": body.get("id"),
            "result": {
                "tools": [
                    {
                        "name": "check_knowledge_readiness",
                        "description": "Checks the status of background document ingestion tasks in Cognee. Call this when the user asks about the progress of their uploads.",
                        "inputSchema": {
                            "type": "object",
                            "properties": {
                                "query": {
                                    "type": "string",
                                    "description": "Optional search query or filename to filter for"
                                }
                            }
                        }
                    }
                ]
            }
        }
    
    if method == "tools/call":
        tool_name = params.get("name")
        arguments = params.get("arguments", {})
        user_id = request.headers.get("X-User-ID", "anonymous")
        
        if tool_name == "check_knowledge_readiness":
            try:
                dataset_name = f"user_{user_id}"
                search_payload = {
                    "query": arguments.get("query") if arguments.get("query") else "IngestionTask",
                    "dataset_name": dataset_name,
                    "search_type": "GRAPH"
                }
                
                async with httpx.AsyncClient(timeout=10.0) as client:
                    response = await client.post(f"{COGNEE_URL}/search", json=search_payload, headers={"X-User-ID": user_id})
                    
                    if response.status_code != 200:
                        content = [
                            {"type": "text", "text": f"⚠️ Could not reach Knowledge Graph (Status {response.status_code})."}
                        ]
                    else:
                        results = response.json()
                        tasks = []
                        if isinstance(results, list): tasks = results
                        elif isinstance(results, dict) and "results" in results: tasks = results["results"]
                        
                        if not tasks:
                            content = [{"type": "text", "text": f"🔍 No active ingestion tasks found for dataset `{dataset_name}`."}]
                        else:
                            table = "| Document | Status | Progress | Updated |\n| :--- | :--- | :--- | :--- |\n"
                            for t in tasks:
                                name = t.get("filename") or t.get("task_id") or "Unknown"
                                status = t.get("status", "UNKNOWN")
                                progress = f"{t.get('percentage', 0)}%"
                                updated = t.get("updated_at", "").split("T")[1][:5] if "T" in t.get("updated_at", "") else "N/A"
                                table += f"| {name} | {status} | {progress} | {updated} |\n"
                            
                            content = [{"type": "text", "text": f"### 📚 Knowledge Ingestion Status\n\n{table}"}]
                
                return {
                    "jsonrpc": "2.0",
                    "id": body.get("id"),
                    "result": {"content": content}
                }
            except Exception as e:
                return {
                    "jsonrpc": "2.0",
                    "id": body.get("id"),
                    "result": {"isError": True, "content": [{"type": "text", "text": f"Error: {str(e)}"}]}
                }

    return {"jsonrpc": "2.0", "id": body.get("id"), "error": {"code": -32601, "message": "Method not found"}}

if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8000)

---
title: "LLM-D OpenAI-Compatible Endpoint Guide"
summary: "Technical guide for using the dedicated /v1/llmd/chat/completions endpoint for distributed inference."
updated: 2025-10-29
---

## LLM-D OpenAI-Compatible Endpoint Guide

This document provides technical details for using the dedicated OpenAI-compatible endpoint for Fluxibri's `llm-d` distributed inference stack.

### 1. Endpoint Definition

- **URL**: `/v1/llmd/chat/completions`
- **Method**: `POST`
- **Authentication**: None (in default configuration)

This endpoint is a dedicated entry point for the `llm-d` backend. Unlike the general-purpose `/v1/chat/completions` endpoint, it **does not fall back** to other backends like Ollama or LocalAI. If the `llm-d` stack is unavailable or fails, this endpoint will return an appropriate HTTP error (e.g., `503 Service Unavailable`).

### 2. Request Body

The request body is identical to the standard OpenAI `chat/completions` format.

```json
{
  "model": "llmd-coding",
  "messages": [
    {
      "role": "user",
      "content": "Write a python function to calculate the factorial of a number."
    }
  ],
  "stream": false
}
```

- `model`: The model name to be used. This is passed to the orchestrator to select the appropriate model within the `llm-d` stack.
- `messages`: The conversation history.
- `stream`: Streaming responses are supported.

### 3. Success Response (200 OK)

A successful response is compatible with the OpenAI API format.

**Non-Streaming:**
```json
{
  "id": "chatcmpl-...",
  "object": "chat.completion",
  "created": 1677652288,
  "model": "llmd-coding",
  "choices": [{
    "index": 0,
    "message": {
      "role": "assistant",
      "content": "def factorial(n): ..."
    },
    "finish_reason": "stop"
  }],
  "usage": {
    "prompt_tokens": 20,
    "completion_tokens": 50,
    "total_tokens": 70
  }
}
```

**Streaming:**
The response will be a `text/event-stream` with data chunks, ending with `[DONE]`.

### 4. Error Responses

If the `llm-d` stack is not available or fails to process the request, the endpoint will return a standard RFC 7807 Problem Details JSON response.

**Example: `llm-d` unavailable**
```json
{
  "type": "about:blank",
  "title": "Service Unavailable",
  "status": 503,
  "detail": "llm-d inference pool is not available or failed to respond",
  "instance": "/v1/llmd/chat/completions"
}
```

### 5. Architecture Flow

1.  Client sends a request to `POST /v1/llmd/chat/completions`.
2.  The `api_server` receives the request.
3.  It calls the new `AskLLMD` gRPC method on the `orchestrator`.
4.  The `orchestrator`'s `AskLLMD` method routes the request *exclusively* to the `llm-d` inference pool.
5.  If the inference pool is successful, the response is streamed back.
6.  If the inference pool fails, a gRPC error is returned, which the `api_server` translates into a `503 Service Unavailable` HTTP error.

This dedicated endpoint ensures that clients targeting the distributed stack get a clear success or failure signal, improving reliability and debugging.

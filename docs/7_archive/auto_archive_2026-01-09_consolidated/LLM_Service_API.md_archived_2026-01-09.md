---
title: "# Overview"
updated: 2026-01-09
---

# # Overview

The `LLMService` is a core internal component in the Fluxibri
architecture responsible for handling the actual inference process. The
Orchestrator delegates generation tasks to this service, which runs on
the worker nodes. It is defined in `proto/fluxibri/llm/llm.proto`.

# # Service Definition

# ## `Generate` RPC

The `Generate` method takes a prompt and returns a stream of generated
text.

`rpc Generate(LLMRequest) returns (stream LLMResponse);`

**Request: `LLMRequest`**

  -----------------------------------------------------------------------
  Field                   Type                    Description
  ----------------------- ----------------------- -----------------------
  `job_id`                `string`                A unique identifier for
                                                  the generation task.
                                                  This is used for
                                                  tracking and potential
                                                  backchannel
                                                  communication.

  `prompt`                `string`                The full prompt text to
                                                  be sent to the language
                                                  model.

  `model_id`              `uint32`                An identifier for the
                                                  specific model to be
                                                  used for this request.

  `max_tokens`            `uint32`                The maximum number of
                                                  tokens to generate in
                                                  the response.
  -----------------------------------------------------------------------

**Response Stream: `LLMResponse`**

The response is a stream of `LLMResponse` messages. This allows the
client (the Orchestrator) to receive the generated text token by token,
enabling real-time streaming to the end-user.

  -----------------------------------------------------------------------
  Field                   Type                    Description
  ----------------------- ----------------------- -----------------------
  `job_id`                `string`                Echoes the `job_id`
                                                  from the request for
                                                  correlation.

  `content`               `string`                A chunk of the
                                                  generated text. This
                                                  could be a single token
                                                  or a small group of
                                                  tokens.
  -----------------------------------------------------------------------

**Workflow:**

1.  The Orchestrator sends a `Generate` request to a selected LLM
    worker.
2.  The LLM worker's `LLMService` implementation receives the request.
3.  It loads the specified `model_id` (if not already loaded) and begins
    the inference process with the given `prompt`.
4.  As the model generates tokens, the service immediately sends them
    back to the Orchestrator as a stream of `LLMResponse` messages.
5.  The stream is closed once the model finishes generating (e.g., by
    reaching `max_tokens` or an end-of-sequence token).

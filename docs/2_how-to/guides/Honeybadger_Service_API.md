---
title: "# Overview"
updated: 2026-01-09
---

# # Overview

The Honeybadger service (also known as the `HoneyNegotiator`) is a
specialized component within the Fluxibri architecture that makes
decisions about task execution based on energy consumption, latency, and
quality of service. Workers "bid" for the right to execute a task, and
the Honeybadger decides whether to grant permission based on a global
energy budget.

The service is defined in `proto/fluxibri/honeybadger/honey.proto`.

# # Service Definition

# ## `SubmitBid` RPC

Workers use this RPC to request permission to execute a job. The bid
contains the worker's estimate of the resources required.

`rpc SubmitBid(Bid) returns (Decision);`

**Request: `Bid`**

  -----------------------------------------------------------------------
  Field                   Type                    Description
  ----------------------- ----------------------- -----------------------
  `worker_id`             `string`                The unique identifier
                                                  of the worker
                                                  submitting the bid.

  `energy_j`              `double`                The estimated energy
                                                  consumption for the
                                                  task in Joules.

  `latency_ms`            `double`                The estimated time to
                                                  complete the task in
                                                  milliseconds.

  `quality`               `double`                A score (0.0 to 1.0)
                                                  representing the
                                                  expected quality of the
                                                  result (e.g., based on
                                                  model size or
                                                  quantization level).
  -----------------------------------------------------------------------

**Response: `Decision`**

  -----------------------------------------------------------------------
  Field                   Type                    Description
  ----------------------- ----------------------- -----------------------
  `granted`               `bool`                  `true` if the worker is
                                                  permitted to execute
                                                  the task, `false`
                                                  otherwise.

  -----------------------------------------------------------------------

# ## `UpdateBudget` RPC

This RPC allows an external process (like the `energy_manager`) to set
the global energy budget.

`rpc UpdateBudget(UpdateBudgetRequest) returns (UpdateBudgetReply);`

**Request: `UpdateBudgetRequest`**

  -----------------------------------------------------------------------
  Field                   Type                    Description
  ----------------------- ----------------------- -----------------------
  `budget`                `double`                The total energy budget
                                                  available, typically in
                                                  Joules.

  -----------------------------------------------------------------------

**Response: `UpdateBudgetReply`**

  Field   Type     Description
  ------- -------- ------------------------------------------------
  `ok`    `bool`   `true` if the budget was successfully updated.

**Workflow:**

1.  An `energy_manager` or similar component monitors the system's power
    source (e.g., solar panels, battery level) and periodically calls
    `UpdateBudget` to inform the Honeybadger of the available energy.
2.  When the Orchestrator wants to dispatch a task, it may ask one or
    more workers to estimate the cost.
3.  Each worker constructs a `Bid` with its estimated `energy_j`,
    `latency_ms`, and `quality`.
4.  The worker sends the `Bid` to the `SubmitBid` RPC.
5.  The Honeybadger checks if the bid's `energy_j` fits within the
    current global budget.
6.  It returns a `Decision`. If `granted` is `true`, the worker proceeds
    with the task. If `false`, the worker informs the Orchestrator that
    it cannot take the job, and the Orchestrator may try a different
    worker or queue the task.

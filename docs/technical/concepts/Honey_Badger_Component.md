---
title: Honey Badger Negotiator
summary: Energy-aware scheduler for Fluxibri's worker swarm with BFT-style coordination.
updated: 2027-12-12
---
*Our nimble hummingbird surveys the field, ready to barter watts for wisdom.*

## Overview

Honey Badger controls GPU workers like a thrifty referee. It tracks real-time watt usage via NVML, bargains for GPU time slices and KV-cache slots and still aims for quality. The component mixes energy budgeting with small auctions so heavy jobs do not crowd out lean ones.

## Mathematical Foundation

A multi-objective utility guides each decision:

```
U(j) = α Q(j) - β E(j) - γ D(j)
```

The weights adapt via multiplicative updates so the system reacts to daily load swings. Workers submit bids with expected energy, latency and quality. A greedy knapsack approximation grants slices until the power budget would be exceeded.

**Takeaway:** The scheduler balances accuracy against power caps while staying light enough for edge devices.

## System Architecture

1. **Power sensors** stream NVML watts into the core.
2. **RL layer** tunes α, β, γ with a small DQN.
3. **Knapsack auction** ranks bids by marginal utility.
4. **Decision RPC** tells workers whether they may run.

## Implementation Plan

1. **Prototype** Go package `pkg/honeybadger` with NVML polling and a bid struct.
2. **gRPC service** `HoneyNegotiator` returns slices or rejections.
3. **Unit tests** spawn mock workers to test budget enforcement.
4. **Integration** connect to the existing `scheduler` package.
5. **Benchmark** energy savings versus the current flat scheduler.

**Takeaway:** An incremental Go module lets us evaluate the concept without disrupting existing jobs.

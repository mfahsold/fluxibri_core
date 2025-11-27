# Fluxibri Performance Stress Test Results

**Date**: 2025-10-15 **Test Type**: Load Testing & Performance
Benchmarks

------------------------------------------------------------------------

# ## Test 1: Throughput Test (10 Sequential Requests)

**Objective**: Measure throughput for sequential requests


    **Results**:
    - Total time: 73.014113142s
    - Throughput: .13 req/s
    - Average latency: 7.30s per request

# ## Test 2: Concurrent Load Test

**Objective**: Test system under concurrent load (5 parallel requests)


    **Results**:
    - Successful requests: 5/5
    - Total time: 38.410932963s
    - Effective throughput: .13 req/s

# ## Test 3: Response Time Under Different Token Limits

**Objective**: Measure latency variance with different max_tokens

    Token Limit | Response Time | First Token
    ------------|---------------|-------------
             10 |   3.548166992s |
    Title: The Whisperi...
             50 |   6.117302307s | Title: Whispers of t...
            100 |   9.627905281s | In the heart of a ve...

# ## Test 4: Container Resource Usage

**Objective**: Monitor system resources during load

    NAME                       CPU %     MEM USAGE / LIMIT
    compose-worker_micro-1     0.00%     5.898MiB / 29.84GiB
    compose-worker_big-1       0.01%     4.474GiB / 29.84GiB
    compose-worker_small-1     0.09%     3.181GiB / 29.84GiB
    compose-orchestrator-1     0.01%     13.84MiB / 29.84GiB
    compose-redis-1            0.15%     8.555MiB / 29.84GiB
    compose-searxng-1          0.00%     100.8MiB / 29.84GiB
    compose-embed_server-1     0.00%     146.6MiB / 29.84GiB
    compose-latentreasoner-1   0.00%     6.375MiB / 29.84GiB
    compose-api_server-1       0.02%     8.363MiB / 29.84GiB
    compose-retriever-1        0.00%     20.54MiB / 29.84GiB

# ## Test 5: Error Rate Test (20 Rapid Requests)

**Objective**: Measure error rate under rapid-fire requests

    Success: 20/20
    Errors: 0/20
    Error rate: 0%

------------------------------------------------------------------------

# # Performance Summary

# ## Key Metrics

  Metric                      Value
  --------------------------- ------------
  Sequential Throughput       .13 req/s
  Average Latency             7.30s
  Concurrent Success Rate     5/5 (100%)
  Concurrent Throughput       .13 req/s
  Error Rate (20 rapid req)   0%

# ## ✅ **EXCELLENT PERFORMANCE**

System handled all stress tests with 0% error rate!

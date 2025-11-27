# External ANN Harness

The external ANN harness lets us launch FAISS, ScaNN, and HNSW reference
benchmarks from the Fluxibri repository so we can compare Warp-Core
against industry baselines without leaving the repo.

# # Requirements

-   Prebuilt FAISS / ScaNN / HNSW binaries or scripts that accept
    dataset and query paths via environment variables.
-   SIFT1M (or another supported dataset) extracted locally.
-   Go toolchain (`go test`) with access to the binaries in `$PATH`.

# # Environment Variables

  ---------------------------------------------------------------------
  Variable                           Description
  ---------------------------------- ----------------------------------
  `ANN_FAISS_CMD`                    Command to run the FAISS baseline.
                                     Executed via `bash -lc`.

  `ANN_SCANN_CMD`                    Command to run the ScaNN baseline.
                                     Optional.

  `ANN_HNSW_CMD`                     Command to run the HNSW baseline.
                                     Optional.

  `ANN_DATASET`                      Path to the base vector file
                                     (e.g., `sift_base.fvecs`).

  `ANN_QUERIES`                      Path to the query vectors (e.g.,
                                     `sift_query.fvecs`).

  `ANN_K`                            Target number of neighbours (`k`).
                                     Optional.

  `ANN_TIMEOUT_SECONDS`              Per-command timeout in seconds
                                     (default 300s).
  ---------------------------------------------------------------------

The harness exports `ANN_DATASET`, `ANN_QUERIES`, and `ANN_K` to each
command so you can consume them from shell scripts or binaries directly.

# # Running the Harness

``` bash
export ANN_DATASET=$HOME/datasets/sift/sift_base.fvecs
export ANN_QUERIES=$HOME/datasets/sift/sift_query.fvecs
export ANN_FAISS_CMD="python3 benchmarks/run_faiss.py"
go test ./tests -run ExternalANNBaselines -v
```

You can supply multiple commands; results are logged in the test output
with the elapsed time and combined stdout/stderr of each command.

If no commands are configured the test skips automatically.

# # Notes

-   Commands run sequentially with a per-command timeout; the overall
    test timeout scales with the number of commands.
-   Failures from external binaries propagate as test failures so CI can
    catch regressions.
-   The harness does not attempt to parse metric output yet; it captures
    logs for manual review and future parsing.

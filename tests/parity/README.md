# Shared parity fixtures

`source_url_cases.json` is the shared evidence URL policy matrix. Both
`fluxibri/answer_sources.py` (`tests/session/test_answer_sources.py`) and
`app/src/answer_sources.rs` (`cargo test --manifest-path app/Cargo.toml`)
check it, so the Python authority and the native client reject the same local,
special-purpose and malformed links.

The incremental Rust gate's own parity tests live next to the Rust code in
`rust-gate/tests/` (policy, telemetry, fleet scheduler and voice grants) and
run through `make verify-rust`. An earlier Python-only `test_parity.py` here
did not execute Rust and drifted from the real suites; it was removed rather
than kept as a second, misleading verification path.

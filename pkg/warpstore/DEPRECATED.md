# DEPRECATED

This package is deprecated and will be replaced by **LanceDB** in the v2 stack.

## Migration Status (2025-12-17)

**LanceDB Adapter**: ✅ Implemented (stub)

- Location: `pkg/retriever/lancedb/retriever.go`
- Integration: `pkg/retriever/service.go` (CTX_STORE=lancedb)
- Status: Compiles successfully, vector search stubbed pending SDK maturity

## Why LanceDB?

| Feature | Warp-Core | LanceDB |
|---------|-----------|---------|
| Maintenance | Custom code | Standard library |
| Format | Custom MP4 | Apache Arrow/Parquet |
| Performance | SIMD optimized | GPU-accelerated |
| Ecosystem | Isolated | Rich (Python, Rust, Go) |
| Hybrid Search | Limited | Native support |
| Versioning | Manual | Built-in |

## Timeline

1. **Current**: Warp-Core active, LanceDB stub ready
2. **When lancedb-go stable**: Implement vector search
3. **Data migration**: Re-index or convert from Warp-Core
4. **Cutover**: Set `CTX_STORE=lancedb`
5. **Archive**: Move warpstore to `archive/`

## Fallback Chain

Current retrieval order (configurable via `CTX_STORE`):

```
Warp-Core → Memvid → RediSearch
```

Future (when LanceDB ready):

```
LanceDB → Memvid → RediSearch
```

## Preservation

This package will be **archived, not deleted**:

- Historical reference
- Emergency rollback
- Performance benchmarking baseline

Location after migration: `archive/warpstore/`

## References

- Migration plan: `docs/5_development/migration_to_v2_stack.md`
- LanceDB adapter: `pkg/retriever/lancedb/retriever.go`
- Retriever service: `pkg/retriever/service.go:577-579`

---

**Deprecated**: 2025-12-17
**Removal Target**: After LanceDB production-ready

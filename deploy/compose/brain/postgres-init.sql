CREATE EXTENSION IF NOT EXISTS vector;

-- Enable standard text search tools
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Nodes for Knowledge Graph Entities
CREATE TABLE IF NOT EXISTS open_brain_nodes (
    id SERIAL PRIMARY KEY,
    name TEXT UNIQUE,
    entity_type TEXT,
    observations TEXT[],
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Relations for the Graph edges
CREATE TABLE IF NOT EXISTS open_brain_relations (
    id SERIAL PRIMARY KEY,
    source_node TEXT,
    target_node TEXT,
    relation_type TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Chunks for Layout-aware BM25 + Vector Hybrid Search (SOTA)
CREATE TABLE IF NOT EXISTS open_brain_chunks (
    id SERIAL PRIMARY KEY,
    document_id TEXT NOT NULL,
    chunk_index INT,
    content TEXT NOT NULL,
    
    -- SOTA: BM25/Text search column
    content_tsvector tsvector GENERATED ALWAYS AS (to_tsvector('english', coalesce(content, ''))) STORED,
    
    -- Multi-Tenancy (Org and User isolation)
    org_id TEXT NOT NULL DEFAULT 'default_org',
    user_id TEXT NOT NULL DEFAULT 'default_user',
    is_public_to_org BOOLEAN NOT NULL DEFAULT TRUE,
    
    -- SOTA: We use 1536 typically for e.g. OpenAI/Qwen high-dim models. 
    -- Alternatively vector(768) depending on the embedding model.
    embedding vector(1536),
    
    -- Extracted via IBM Docling (headings, bounding boxes, tables)
    metadata JSONB,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- SOTA: Create HNSW index on the embedding for fast semantic search (L2 distance used here, cosine also possible)
-- Requires specifying vector_cosine_ops or vector_l2_ops
CREATE INDEX ON open_brain_chunks USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64);

-- Index for fast BM25 text search
CREATE INDEX ON open_brain_chunks USING GIN (content_tsvector);

-- Indexes for Multi-Tenancy
CREATE INDEX ON open_brain_chunks (org_id);
CREATE INDEX ON open_brain_chunks (user_id);

-- Index on metadata to allow fast pre-filtering (e.g., matching document_id, type)
CREATE INDEX ON open_brain_chunks USING GIN (metadata);

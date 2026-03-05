CREATE EXTENSION IF NOT EXISTS vector;
CREATE TABLE IF NOT EXISTS open_brain_nodes (
    id SERIAL PRIMARY KEY,
    name TEXT UNIQUE,
    entityType TEXT,
    observations TEXT[]
);
CREATE TABLE IF NOT EXISTS open_brain_relations (
    id SERIAL PRIMARY KEY,
    "from" TEXT,
    "to" TEXT,
    "relationType" TEXT
);
CREATE TABLE IF NOT EXISTS open_brain_chunks (
    id SERIAL PRIMARY KEY,
    content TEXT,
    embedding vector(1536),
    metadata JSONB
);

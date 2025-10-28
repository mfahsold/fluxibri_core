*A bright flutter chases the latest buzz.* Fluxibri peers at new
projects that rise quickly in the AI community. This table highlights
notable contenders and how they differ from our current approach.

# # Vector databases

  -----------------------------------------------------------------------------------------------
  Project        Language    Notes                                                 License
  -------------- ----------- ----------------------------------------------------- --------------
  **Qdrant**     Rust / gRPC Efficient HNSW search, good CPU performance. Chosen   Apache-2.0
                             for our prototype.                                    

  **Chroma**     Python      Simple local DB with embeddings stored on disk. Works Apache-2.0
                             well for small datasets but lacks gRPC.               

  **Weaviate**   Go          Mature REST and GraphQL APIs, supports hybrid search  BSD-3-Clause
                             and distributed clusters. Heavier footprint.          

  **Milvus**     C++ / Go    Large-scale system with GPU acceleration and many     Apache-2.0
                             features. Requires more resources than Qdrant.        

  **PGVector**   C extension Adds vector search to PostgreSQL. Convenient when a   PostgreSQL
                             relational DB already exists, but slower for large    
                             corpora.                                              
  -----------------------------------------------------------------------------------------------

# # Retrieval frameworks

  ---------------------------------------------------------------------------------
  Project          Focus                                              Integration
                                                                      style
  ---------------- -------------------------------------------------- -------------
  **LangChain**    Chains LLM calls with Python helpers. Huge         
                   ecosystem but heavy dependencies.                  

  **LlamaIndex**   Document loaders and query pipelines in Python.    
                   Works with many vector stores.                     

  **Haystack**     Modular RAG pipelines, strong Elasticsearch        
                   support. Python heavy.                             

  **Jina**         Multimodal routing framework written in Python.    
                   Suited for microservices.                          
  ---------------------------------------------------------------------------------

Fluxibri currently opts for minimal Go services with Redis Streams for
queuing. The Qdrant backend aims to add fuzzy search without adopting a
full Python stack. Future experiments may explore the other options when
we evaluate distributed setups.

**Takeaway:** Staying lightweight keeps the hummingbird agile, yet these
projects provide inspiration and potential building blocks when our
needs grow.

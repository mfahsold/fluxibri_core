# 1) Erstelle vorab alle Zielunterordner, falls noch nicht vorhanden
mkdir -p llm_local/orchestrator
mkdir -p llm_local/retriever
mkdir -p llm_local/llm_service
mkdir -p llm_local/common
mkdir -p llm_local/prompt_composer
mkdir -p llm_local/context_builder
mkdir -p llm_local/embeddings/models
mkdir -p llm_local/infra

# 2) Verschiebe Orchestrator-Module
mv orchestrator/src/orchestrator/* llm_local/orchestrator/

# 3) Verschiebe Retriever-Module
mv retriever/src/retriever/* llm_local/retriever/

# 4) Verschiebe LLM-Service-Module (small & big)
mv llm_service/src/llm_service/* llm_local/llm_service/

# 5) Verschiebe Common-Module (Settings, Metrics, WOL)
mv common/src/common/* llm_local/common/

# 6) Verschiebe Prompt-Composer-Module (CLI)
mv prompt_composer/src/prompt_composer/* llm_local/prompt_composer/

# 7) Verschiebe Context-Builder-Module
mv src/llm_local/llm_local/context_builder/* llm_local/context_builder/

# 8) Verschiebe Embeddings-Module
mv src/llm_local/llm_local/embeddings/models/* llm_local/embeddings/models/
echo "__init__.py" > llm_local/embeddings/__init__.py

# 9) Verschiebe Infra-Module
mv src/llm_local/llm_local/infra/* llm_local/infra/

# 10) Füge __init__.py in allen Package-Ordnern hinzu, falls nicht existent
touch llm_local/__init__.py
for sub in orchestrator retriever llm_service common prompt_composer context_builder embeddings infra; do
  initf="llm_local/$sub/__init__.py"
  [ -f "$initf" ] || touch "$initf"
done

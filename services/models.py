from pydantic import BaseModel, Field
from datetime import datetime
from typing import Optional

class IngestionTask(BaseModel):
    """
    Represents an ingestion task in the Cognee Knowledge Graph.
    Used for tracking document processing status for the LLM.
    """
    task_id: str = Field(..., description="Unique ID for the ingestion task (usually filename)")
    filename: str = Field(..., description="Original filename")
    status: str = Field(..., description="Current status: PENDING, PARSING, COGNIFYING, COMPLETED, FAILED")
    percentage: float = Field(default=0.0, description="Processing percentage")
    owner: str = Field(default="anonymous", description="User ID who uploaded the file")
    updated_at: str = Field(default_factory=lambda: datetime.now().isoformat())
    error: Optional[str] = None

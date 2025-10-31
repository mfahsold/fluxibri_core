package main

// NPURequest defines the structure for requests sent to the NPU process.
// This matches the Python npu_process.py expected format.
type NPURequest struct {
	Model      string `json:"model"`
	Prompt     string `json:"prompt"`
	SequenceID uint64 `json:"sequence_id,omitempty"`
}

// NPUResponse defines the structure for responses received from the NPU process.
// The output_data field contains hex-encoded response text.
type NPUResponse struct {
	SequenceID uint64 `json:"sequence_id"`
	OutputData string `json:"output_data"` // hex-encoded string
	Error      string `json:"error,omitempty"`
}

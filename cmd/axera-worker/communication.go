package main

import "encoding/json"

// NPURequest defines the structure for a request sent to the NPU process.
type NPURequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	// Add other parameters like temperature, top_p, etc. as needed.
}

// NPUResponse defines the structure for a response received from the NPU process.
type NPUResponse struct {
	Content string `json:"content"`
	Error   string `json:"error,omitempty"`
}

// ToJSON converts an NPURequest to its JSON representation.
func (r *NPURequest) ToJSON() ([]byte, error) {
	return json.Marshal(r)
}

// FromJSON parses an NPUResponse from its JSON representation.
func NPUResponseFromJSON(data []byte) (*NPUResponse, error) {
	var res NPUResponse
	err := json.Unmarshal(data, &res)
	return &res, err
}

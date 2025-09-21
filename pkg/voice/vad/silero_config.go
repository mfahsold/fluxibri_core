package vad

// SileroConfig configures the Silero VAD backend.
type SileroConfig struct {
	ModelPath    string
	SampleRate   int
	Threshold    float32
	MinSpeechMs  int
	MinSilenceMs int
	SpeechPadMs  int
}

package voicesvc

// HasWebRTC reports whether the binary was compiled with WebRTC support.
func HasWebRTC() bool {
	return compiledWithWebRTC
}

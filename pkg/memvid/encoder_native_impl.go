//go:build memvid_native

package memvid

func defaultEncoder() videoEncoder { return qrNativeEncoder{} }

//go:build !darwin && !linux

package app

func openAudioStream(_ int, _ func([]int16) int) (audioStream, error) {
	return nil, errAudioUnavailable
}

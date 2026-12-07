//go:build darwin

package app

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	darwinAudioToolboxPath = "/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox"

	// CoreAudio Linear PCM format constants (CoreAudioBaseTypes.h).
	kAudioFormatLinearPCM               uint32 = 0x6C70636D // 'lpcm'
	kLinearPCMFormatFlagIsSignedInteger uint32 = 1 << 2
	kLinearPCMFormatFlagIsPacked        uint32 = 1 << 3

	darwinBufferCount  = 3
	darwinBufferFrames = 2048
	darwinChannels     = 2
	darwinBytesSample  = 2
	darwinBufferBytes  = darwinBufferFrames * darwinChannels * darwinBytesSample
)

// audioStreamBasicDescription matches CoreAudio's AudioStreamBasicDescription (40 bytes).
type audioStreamBasicDescription struct {
	sampleRate       float64
	formatID         uint32
	formatFlags      uint32
	bytesPerPacket   uint32
	framesPerPacket  uint32
	bytesPerFrame    uint32
	channelsPerFrame uint32
	bitsPerChannel   uint32
	_                uint32
}

// audioQueueBuffer matches AudioToolbox's AudioQueueBuffer on 64-bit darwin.
type audioQueueBuffer struct {
	audioDataBytesCapacity uint32
	_                      uint32
	audioData              unsafe.Pointer
	audioDataByteSize      uint32
	_                      uint32
	_                      unsafe.Pointer // mUserData
	_                      uint32         // mPacketDescriptionCapacity
	_                      uint32
	_                      unsafe.Pointer // mPacketDescriptions
	_                      uint32         // mPacketDescriptionCount
	_                      uint32
}

var (
	darwinAudioOnce sync.Once
	darwinAudioErr  error

	aqNewOutput      func(inFormat *audioStreamBasicDescription, inCallbackProc, inUserData, inCallbackRunLoop, inCallbackRunLoopMode uintptr, inFlags uint32, outAQ *uintptr) int32
	aqAllocateBuffer func(inAQ uintptr, inBufferByteSize uint32, outBuffer **audioQueueBuffer) int32
	aqEnqueueBuffer  func(inAQ uintptr, inBuffer *audioQueueBuffer, inNumPacketDescs uint32, inPacketDescs uintptr) int32
	aqStart          func(inAQ, inStartTime uintptr) int32
	aqPause          func(inAQ uintptr) int32
	aqStop           func(inAQ uintptr, inImmediate uint8) int32
	aqDispose        func(inAQ uintptr, inImmediate uint8) int32
	aqCallbackPtr    uintptr

	darwinStreamsMu sync.Mutex
	darwinStreams   = make(map[uintptr]*darwinStream)
	darwinNextID    uintptr
)

func initDarwinAudio() error {
	darwinAudioOnce.Do(func() {
		lib, err := purego.Dlopen(darwinAudioToolboxPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			darwinAudioErr = err
			return
		}
		purego.RegisterLibFunc(&aqNewOutput, lib, "AudioQueueNewOutput")
		purego.RegisterLibFunc(&aqAllocateBuffer, lib, "AudioQueueAllocateBuffer")
		purego.RegisterLibFunc(&aqEnqueueBuffer, lib, "AudioQueueEnqueueBuffer")
		purego.RegisterLibFunc(&aqStart, lib, "AudioQueueStart")
		purego.RegisterLibFunc(&aqPause, lib, "AudioQueuePause")
		purego.RegisterLibFunc(&aqStop, lib, "AudioQueueStop")
		purego.RegisterLibFunc(&aqDispose, lib, "AudioQueueDispose")
		// Allocate a single process-wide callback trampoline to avoid leaking
		// purego's bounded callback table across songs.
		aqCallbackPtr = purego.NewCallback(darwinAudioCallback)
	})
	return darwinAudioErr
}

// darwinAudioCallback runs on AudioToolbox's internal audio thread whenever a
// queued buffer finishes playing.
func darwinAudioCallback(userData, aq uintptr, buf *audioQueueBuffer) uintptr {
	darwinStreamsMu.Lock()
	stream := darwinStreams[userData]
	darwinStreamsMu.Unlock()
	if stream == nil || stream.closed.Load() {
		return 0
	}
	stream.fillAndEnqueue(aq, buf)
	return 0
}

type darwinStream struct {
	id     uintptr
	aq     uintptr
	bufs   [darwinBufferCount]*audioQueueBuffer
	fill   func([]int16) int
	closed atomic.Bool
	mu     sync.Mutex
	primed bool
}

func openAudioStream(sampleRate int, fill func([]int16) int) (audioStream, error) {
	if err := initDarwinAudio(); err != nil {
		return nil, errAudioUnavailable
	}
	format := audioStreamBasicDescription{
		sampleRate:       float64(sampleRate),
		formatID:         kAudioFormatLinearPCM,
		formatFlags:      kLinearPCMFormatFlagIsSignedInteger | kLinearPCMFormatFlagIsPacked,
		bytesPerPacket:   darwinChannels * darwinBytesSample,
		framesPerPacket:  1,
		bytesPerFrame:    darwinChannels * darwinBytesSample,
		channelsPerFrame: darwinChannels,
		bitsPerChannel:   darwinBytesSample * 8,
	}

	darwinStreamsMu.Lock()
	darwinNextID++
	id := darwinNextID
	stream := &darwinStream{
		id:   id,
		fill: fill,
	}
	darwinStreams[id] = stream
	darwinStreamsMu.Unlock()

	var aq uintptr
	if status := aqNewOutput(&format, aqCallbackPtr, id, 0, 0, 0, &aq); status != 0 {
		darwinStreamsMu.Lock()
		delete(darwinStreams, id)
		darwinStreamsMu.Unlock()
		return nil, fmt.Errorf("AudioQueueNewOutput failed: OSStatus %d", status)
	}
	stream.aq = aq

	for i := range darwinBufferCount {
		var buf *audioQueueBuffer
		if status := aqAllocateBuffer(aq, darwinBufferBytes, &buf); status != 0 {
			stream.Close()
			return nil, fmt.Errorf("AudioQueueAllocateBuffer failed: OSStatus %d", status)
		}
		stream.bufs[i] = buf
	}
	return stream, nil
}

func (s *darwinStream) fillAndEnqueue(aq uintptr, buf *audioQueueBuffer) {
	if s.closed.Load() || buf == nil {
		return
	}
	if buf.audioData == nil || buf.audioDataBytesCapacity < darwinBufferBytes {
		return
	}
	// #nosec G103 -- audioData points to AudioToolbox's buffer memory of at least darwinBufferBytes bytes.
	samples := unsafe.Slice((*int16)(buf.audioData), darwinBufferFrames*darwinChannels)
	frames := s.fill(samples)
	if frames <= 0 {
		return
	}
	if frames > darwinBufferFrames {
		frames = darwinBufferFrames
	}
	// #nosec G115 -- frames is clamped to darwinBufferFrames (2048).
	buf.audioDataByteSize = uint32(frames * darwinChannels * darwinBytesSample)
	if s.closed.Load() {
		return
	}
	aqEnqueueBuffer(aq, buf, 0, 0)
}

func (s *darwinStream) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() {
		return nil
	}
	if !s.primed {
		for _, bufPtr := range s.bufs {
			s.fillAndEnqueue(s.aq, bufPtr)
		}
		s.primed = true
	}
	if status := aqStart(s.aq, 0); status != 0 {
		return fmt.Errorf("AudioQueueStart failed: OSStatus %d", status)
	}
	return nil
}

func (s *darwinStream) Pause() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() {
		return nil
	}
	if status := aqPause(s.aq); status != 0 {
		return fmt.Errorf("AudioQueuePause failed: OSStatus %d", status)
	}
	return nil
}

func (s *darwinStream) Close() {
	if !s.closed.CompareAndSwap(false, true) {
		return
	}
	darwinStreamsMu.Lock()
	delete(darwinStreams, s.id)
	darwinStreamsMu.Unlock()

	s.mu.Lock()
	aq := s.aq
	s.aq = 0
	s.mu.Unlock()

	// Stop and dispose outside locks: AudioQueueStop(immediate=1) synchronously
	// waits for any in-flight callback to return.
	if aq != 0 {
		aqStop(aq, 1)
		aqDispose(aq, 1)
	}
}

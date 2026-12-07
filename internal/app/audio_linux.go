//go:build linux

package app

import (
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	paStreamPlayback uint32 = 1
	paSampleS16LE    uint32 = 3

	linuxBufferFrames = 2048
	linuxChannels     = 2
	linuxBytesSample  = 2
)

// paSampleSpec matches PulseAudio's pa_sample_spec (12 bytes).
type paSampleSpec struct {
	format   uint32
	rate     uint32
	channels uint8
	_        [3]byte
}

var (
	linuxAudioOnce sync.Once
	linuxAudioErr  error

	paSimpleNew   func(server, name *byte, dir uint32, dev, streamName *byte, ss *paSampleSpec, channelMap, attr uintptr, errCode *int32) uintptr
	paSimpleWrite func(s uintptr, data unsafe.Pointer, bytes uintptr, errCode *int32) int32
	paSimpleFree  func(s uintptr)
)

func initLinuxAudio() error {
	linuxAudioOnce.Do(func() {
		lib, err := purego.Dlopen("libpulse-simple.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			linuxAudioErr = err
			return
		}
		purego.RegisterLibFunc(&paSimpleNew, lib, "pa_simple_new")
		purego.RegisterLibFunc(&paSimpleWrite, lib, "pa_simple_write")
		purego.RegisterLibFunc(&paSimpleFree, lib, "pa_simple_free")
	})
	return linuxAudioErr
}

type linuxStream struct {
	handle uintptr
	fill   func([]int16) int
	paused atomic.Bool
	closed atomic.Bool
	done   chan struct{}
	once   sync.Once
}

func openAudioStream(sampleRate int, fill func([]int16) int) (audioStream, error) {
	if err := initLinuxAudio(); err != nil {
		return nil, errAudioUnavailable
	}
	spec := paSampleSpec{
		format:   paSampleS16LE,
		rate:     uint32(sampleRate), // #nosec G115 -- sampleRate is 44100.
		channels: linuxChannels,
	}
	appName := append([]byte("FEBuilderGBA"), 0)
	streamName := append([]byte("m4a"), 0)
	var errCode int32
	handle := paSimpleNew(nil, &appName[0], paStreamPlayback, nil, &streamName[0], &spec, 0, 0, &errCode)
	if handle == 0 {
		return nil, errAudioUnavailable
	}
	st := &linuxStream{
		handle: handle,
		fill:   fill,
		done:   make(chan struct{}),
	}
	st.paused.Store(true)
	go st.loop()
	return st, nil
}

func (s *linuxStream) loop() {
	defer close(s.done)
	buf := make([]int16, linuxBufferFrames*linuxChannels)
	var errCode int32
	for !s.closed.Load() {
		if s.paused.Load() {
			time.Sleep(15 * time.Millisecond)
			continue
		}
		frames := s.fill(buf)
		if frames <= 0 {
			time.Sleep(15 * time.Millisecond)
			continue
		}
		byteLen := uintptr(frames * linuxChannels * linuxBytesSample)
		// #nosec G103 -- passes Go slice backing buffer to synchronous pa_simple_write.
		if paSimpleWrite(s.handle, unsafe.Pointer(&buf[0]), byteLen, &errCode) < 0 {
			return
		}
	}
}

func (s *linuxStream) Start() error {
	s.paused.Store(false)
	return nil
}

func (s *linuxStream) Pause() error {
	s.paused.Store(true)
	return nil
}

func (s *linuxStream) Close() {
	s.once.Do(func() {
		s.closed.Store(true)
		<-s.done
		if s.handle != 0 {
			paSimpleFree(s.handle)
			s.handle = 0
		}
	})
}

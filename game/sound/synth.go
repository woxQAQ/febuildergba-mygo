package sound

import (
	"math"
	"sync"
	"time"

	"github.com/woxQAQ/febuildergba-mygo/gba"
)

// SynthSampleRate is the stereo PCM sample rate the built-in m4a mixer outputs.
const SynthSampleRate = 44100

const (
	// GBA hardware VBlank rate (16.78 MHz / 280896 cycles), which drives m4a
	// ADSR envelopes and LFO modulation.
	gbaFrameRate = 59.7275

	// Default m4a tempo when a track starts before any 0xBB TEMPO command.
	m4aDefaultBPM = 150.0

	// Voice pool and safety caps keep corrupted tracks bounded.
	synthMaxVoices    = 48
	synthMaxCommands  = 256
	synthMaxCallDepth = 4
	synthMaxScanSecs  = 600.0
)

type envStage uint8

const (
	envAttack envStage = iota
	envDecay
	envSustain
	envRelease
)

type synthVoiceKind uint8

const (
	voiceDirectSound synthVoiceKind = iota
	voiceSquare
	voicePSGWave
	voiceNoise
)

type synthVoice struct {
	active    bool
	track     int
	tied      bool
	noteKey   int
	playKey   int
	velocity  float64
	gateTicks int
	age       uint64

	kind synthVoiceKind

	// DirectSound sample state.
	wave   *Wave
	fixed  bool
	pos    float64
	attack float64
	decay  float64
	sust   float64
	rel    float64

	// PSG oscillator state.
	duty      int
	wave32    [32]float32
	lfsr      uint16
	noise7Bit bool
	noiseOut  float32
	phase     float64
	psgA      int
	psgD      int
	psgS      int
	psgR      int
	psgStep   int
	psgLevel  int
	hwLen     int

	// Envelope and pan.
	stage     envStage
	env       float64
	forcedPan bool
	pan       int
}

type seqTrack struct {
	start       int
	pc          int
	wait        int
	callStack   []int
	repeatCount int
	runningCmd  byte
	lastKey     int
	lastVel     int
	voice       int
	vol         int
	pan         int
	bend        int
	bendRange   int
	tune        int
	keyShift    int
	lfoSpeed    int
	lfoDelay    int
	lfoPhase    float64
	lfoDelayRem int
	modDepth    int
	modType     int
	ended       bool
	looped      bool
	muted       bool
}

func newSeqTrack(start int) seqTrack {
	return seqTrack{
		start:     start,
		pc:        start,
		lastKey:   60,
		lastVel:   100,
		vol:       100,
		pan:       64,
		bend:      64,
		bendRange: 2,
		tune:      64,
		lfoSpeed:  22,
	}
}

// Synth renders a GBA m4a song or single voice-group tone to interleaved stereo
// 16-bit PCM in real time using the ROM's own tracks, voice groups, DirectSound
// samples and PSG instruments.
type Synth struct {
	mu sync.Mutex

	data       []byte
	sampleRate int
	reverb     int
	singleTone bool
	tone       Tone
	toneKey    int
	toneVel    int

	groupAddr int
	groups    map[int]*Group
	waves     map[int]*Wave

	tracks []seqTrack
	voices [synthMaxVoices]synthVoice
	ageSeq uint64

	bpm           float64
	tickAccum     float64
	frameAccum    float64
	renderedFrame int64

	duration  time.Duration
	loopStart time.Duration
	hasLoop   bool
	loop      bool
	volume    float64
	finished  bool

	// Short stereo delay line approximating GBA m4a reverb.
	revBufL []float32
	revBufR []float32
	revPos  int
	revGain float32
}

// NewSynth prepares a real-time m4a synthesizer for song using an immutable ROM
// snapshot. Callers may render immediately and control loop, volume, seek and
// per-track mute concurrently from UI and audio threads.
func NewSynth(data []byte, song Song, sampleRate int) (*Synth, error) {
	if sampleRate <= 0 {
		sampleRate = SynthSampleRate
	}
	if song.Empty || song.Err != nil || len(song.TrackSlots) == 0 {
		return nil, ErrTrack
	}
	starts := make([]int, 0, len(song.TrackSlots))
	for _, slot := range song.TrackSlots {
		if at, ok := gba.Pointer(data, slot); ok {
			starts = append(starts, at)
		}
	}
	if len(starts) == 0 {
		return nil, ErrTrack
	}
	s := &Synth{
		data:       data,
		sampleRate: sampleRate,
		reverb:     song.Reverb & 0x7F,
		groupAddr:  song.VoiceGroup,
		groups:     make(map[int]*Group),
		waves:      make(map[int]*Wave),
		tracks:     make([]seqTrack, len(starts)),
		loop:       true,
		volume:     0.85,
	}
	for i, start := range starts {
		s.tracks[i] = newSeqTrack(start)
	}
	s.initReverb()
	s.scanTiming()
	s.resetLocked()
	return s, nil
}

// NewToneSynth prepares a short audition synth for a single voice-group tone at
// the given MIDI key and velocity.
func NewToneSynth(
	data []byte,
	tone Tone,
	key, velocity, sampleRate int,
) (*Synth, error) {
	if sampleRate <= 0 {
		sampleRate = SynthSampleRate
	}
	if tone.Err != nil || tone.Kind == ToneUnknown {
		return nil, ErrTone
	}
	if key < 0 || key > 127 {
		key = 60
	}
	if velocity <= 0 || velocity > 127 {
		velocity = 110
	}
	s := &Synth{
		data:       data,
		sampleRate: sampleRate,
		singleTone: true,
		tone:       tone,
		toneKey:    key,
		toneVel:    velocity,
		groups:     make(map[int]*Group),
		waves:      make(map[int]*Wave),
		tracks:     []seqTrack{newSeqTrack(0)},
		duration:   1500 * time.Millisecond,
		volume:     0.85,
	}
	s.initReverb()
	s.resetLocked()
	return s, nil
}

func (s *Synth) initReverb() {
	// GBA m4a reverb mixes back a delayed buffer roughly one frame (~17ms) behind.
	delaySamples := max(64, int(float64(s.sampleRate)/gbaFrameRate))
	s.revBufL = make([]float32, delaySamples)
	s.revBufR = make([]float32, delaySamples)
	s.revPos = 0
	if s.reverb > 0 {
		s.revGain = float32(s.reverb) / 256.0
	}
}

// Duration returns the non-looping duration of one pass of the song.
func (s *Synth) Duration() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.duration
}

// HasLoop reports whether at least one track declares a 0xB2 loop jump.
func (s *Synth) HasLoop() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hasLoop
}

// LoopStart returns the timestamp where the song's loop begins when HasLoop is true.
func (s *Synth) LoopStart() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loopStart
}

// Position returns the current playback timestamp.
func (s *Synth) Position() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.positionLocked()
}

func (s *Synth) positionLocked() time.Duration {
	secs := float64(s.renderedFrame) / float64(s.sampleRate)
	return time.Duration(secs * float64(time.Second))
}

// Finished reports whether playback has completed (all tracks ended and voices silent).
func (s *Synth) Finished() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finished
}

// Loop reports whether 0xB2 looping is enabled.
func (s *Synth) Loop() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loop
}

// SetLoop enables or disables 0xB2 looping.
func (s *Synth) SetLoop(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loop = enabled
}

// Volume returns the master volume in [0, 1].
func (s *Synth) Volume() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.volume
}

// SetVolume clamps and updates master gain in [0, 1].
func (s *Synth) SetVolume(v float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volume = max(0.0, min(1.0, v))
}

// TrackCount returns the number of active sequencer tracks.
func (s *Synth) TrackCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.tracks)
}

// TrackMuted reports whether track index is muted.
func (s *Synth) TrackMuted(index int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if index < 0 || index >= len(s.tracks) {
		return false
	}
	return s.tracks[index].muted
}

// SetTrackMuted mutes or unmutes track index in real time.
func (s *Synth) SetTrackMuted(index int, muted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if index < 0 || index >= len(s.tracks) {
		return
	}
	s.tracks[index].muted = muted
}

// Reset rewinds the synthesizer to the start of the song while keeping loop,
// volume and track mute settings.
func (s *Synth) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetLocked()
}

func (s *Synth) resetLocked() {
	s.bpm = m4aDefaultBPM
	s.tickAccum = 0
	s.frameAccum = 0
	s.renderedFrame = 0
	s.finished = false
	s.voices = [synthMaxVoices]synthVoice{}
	clear(s.revBufL)
	clear(s.revBufR)
	s.revPos = 0

	for i := range s.tracks {
		muted := s.tracks[i].muted
		s.tracks[i] = newSeqTrack(s.tracks[i].start)
		s.tracks[i].muted = muted
	}
	if s.singleTone {
		s.tracks[0].ended = true
		s.triggerTone(&s.tracks[0], 0, s.tone, s.toneKey, s.toneVel, 48, false)
	}
}

// Seek repositions playback to target by re-running the sequencer silently up
// to the target timestamp.
func (s *Synth) Seek(target time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.singleTone {
		s.resetLocked()
		return
	}
	if target < 0 {
		target = 0
	}
	if s.duration > 0 && target > s.duration {
		target = s.duration
	}
	s.resetLocked()
	targetFrames := int64(target.Seconds() * float64(s.sampleRate))
	if targetFrames <= 0 {
		return
	}
	// Advance sequencer tick-by-tick without triggering audio mixing until we
	// reach targetFrames; track voice/controller state stays intact.
	samplesPerFrame := float64(s.sampleRate) / gbaFrameRate
	for s.renderedFrame < targetFrames && !s.finished {
		samplesPerTick := s.samplesPerTick()
		step := targetFrames - s.renderedFrame
		if s.tickAccum <= 0 {
			s.stepTick(false)
			s.tickAccum += samplesPerTick
			if s.allTracksEnded() {
				s.finished = true
				break
			}
			continue
		}
		advance := min(max(int64(math.Ceil(s.tickAccum)), 1), step)
		s.tickAccum -= float64(advance)
		s.frameAccum -= float64(advance)
		for s.frameAccum <= 0 {
			s.frameAccum += samplesPerFrame
		}
		s.renderedFrame += advance
	}
	// Clear any residual voices that would not have been sounding before target.
	s.voices = [synthMaxVoices]synthVoice{}
}

// Render fills dst with interleaved stereo 16-bit signed PCM frames and returns
// the number of stereo frames written.
func (s *Synth) Render(dst []int16) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	frames := len(dst) / 2
	if frames == 0 {
		return 0
	}
	if s.finished {
		clear(dst[:frames*2])
		return frames
	}

	samplesPerFrame := float64(s.sampleRate) / gbaFrameRate
	master := float32(s.volume)
	revLen := len(s.revBufL)
	revGain := s.revGain

	for f := range frames {
		for s.tickAccum <= 0 {
			s.stepTick(true)
			s.tickAccum += s.samplesPerTick()
		}
		s.tickAccum -= 1.0

		s.frameAccum -= 1.0
		if s.frameAccum <= 0 {
			s.stepEnvelopes()
			s.frameAccum += samplesPerFrame
		}

		var mixL, mixR float32
		activeVoices := 0
		for i := range s.voices {
			v := &s.voices[i]
			if !v.active {
				continue
			}
			activeVoices++
			sample := s.sampleVoice(v)
			if v.track >= 0 && v.track < len(s.tracks) && s.tracks[v.track].muted {
				continue
			}
			gainL, gainR := s.voiceGains(v)
			mixL += sample * gainL
			mixR += sample * gainR
		}

		// Simple GBA m4a stereo feedback reverb (cross-channel feedback adds width).
		if revGain > 0 && revLen > 0 {
			delayedL := s.revBufL[s.revPos]
			delayedR := s.revBufR[s.revPos]
			outL := mixL + delayedR*revGain
			outR := mixR + delayedL*revGain
			s.revBufL[s.revPos] = outL
			s.revBufR[s.revPos] = outR
			s.revPos++
			if s.revPos >= revLen {
				s.revPos = 0
			}
			mixL, mixR = outL, outR
		}

		// Scale down slightly for multi-track headroom, then soft-limit.
		outL := softClip(mixL * 0.45 * master)
		outR := softClip(mixR * 0.45 * master)
		dst[f*2] = floatToInt16(outL)
		dst[f*2+1] = floatToInt16(outR)

		s.renderedFrame++
		if s.allTracksEnded() && activeVoices == 0 {
			s.finished = true
			clear(dst[(f+1)*2 : frames*2])
			break
		}
	}
	return frames
}

func softClip(x float32) float32 {
	if x > 0.85 || x < -0.85 {
		return float32(math.Tanh(float64(x)))
	}
	return x
}

func floatToInt16(x float32) int16 {
	if x >= 1.0 {
		return 32767
	}
	if x <= -1.0 {
		return -32768
	}
	return int16(x * 32767.0)
}

func (s *Synth) samplesPerTick() float64 {
	bpm := s.bpm
	if bpm < 1 {
		bpm = m4aDefaultBPM
	}
	// 24 ticks per quarter note -> ticksPerSec = bpm * 24 / 60 = bpm * 0.4.
	return float64(s.sampleRate) / (bpm * 0.4)
}

func (s *Synth) allTracksEnded() bool {
	for i := range s.tracks {
		if !s.tracks[i].ended {
			return false
		}
	}
	return true
}

// scanTiming performs a fast non-audio pass to learn the song's duration and
// whether it contains a 0xB2 loop point.
func (s *Synth) scanTiming() {
	s.bpm = m4aDefaultBPM
	for i := range s.tracks {
		s.tracks[i] = newSeqTrack(s.tracks[i].start)
	}
	loopSaved := s.loop
	s.loop = false
	defer func() {
		s.loop = loopSaved
	}()

	// Record first timestamp where each PC is visited on track 0 so we can map
	// a 0xB2 loop target offset back to a timestamp.
	pcTimes := make(map[int]float64, 128)
	var elapsed float64
	loopTarget := -1

	for elapsed < synthMaxScanSecs {
		allDone := true
		for i := range s.tracks {
			if !s.tracks[i].ended {
				allDone = false
				break
			}
		}
		if allDone {
			break
		}
		// Find minimum pending wait among active tracks.
		minWait := math.MaxInt
		for i := range s.tracks {
			t := &s.tracks[i]
			if !t.ended && t.wait < minWait {
				minWait = t.wait
			}
		}
		if minWait > 0 && minWait < math.MaxInt {
			tickSec := 1.0 / (max(1.0, s.bpm) * 0.4)
			elapsed += float64(minWait) * tickSec
			for i := range s.tracks {
				if !s.tracks[i].ended {
					s.tracks[i].wait -= minWait
				}
			}
		}
		for i := range s.tracks {
			t := &s.tracks[i]
			if t.ended || t.wait > 0 {
				continue
			}
			steps := 0
			for !t.ended && t.wait == 0 && steps < synthMaxCommands {
				steps++
				if i == 0 {
					if _, exists := pcTimes[t.pc]; !exists {
						pcTimes[t.pc] = elapsed
					}
				}
				if target := s.execCommand(t, i, false); target >= 0 && !s.hasLoop {
					s.hasLoop = true
					if i == 0 {
						loopTarget = target
					}
				}
			}
			if steps >= synthMaxCommands {
				t.ended = true
			}
		}
	}
	if elapsed < 0.25 {
		elapsed = 0.25
	}
	s.duration = time.Duration(elapsed * float64(time.Second))
	if s.hasLoop && loopTarget >= 0 {
		if ts, ok := pcTimes[loopTarget]; ok {
			s.loopStart = time.Duration(ts * float64(time.Second))
		}
	}
}

func (s *Synth) stepTick(emitVoices bool) {
	if s.singleTone {
		for i := range s.voices {
			v := &s.voices[i]
			if !v.active || v.gateTicks < 0 {
				continue
			}
			v.gateTicks--
			if v.gateTicks <= 0 && v.stage != envRelease {
				v.stage = envRelease
			}
		}
		return
	}

	// Decrement active note gates.
	for i := range s.voices {
		v := &s.voices[i]
		if !v.active || v.gateTicks < 0 {
			continue
		}
		v.gateTicks--
		if v.gateTicks <= 0 && v.stage != envRelease {
			v.stage = envRelease
		}
	}

	// Advance each track.
	for i := range s.tracks {
		t := &s.tracks[i]
		if t.ended {
			continue
		}
		if t.wait > 0 {
			t.wait--
		}
		steps := 0
		for !t.ended && t.wait == 0 && steps < synthMaxCommands {
			steps++
			s.execCommand(t, i, emitVoices)
		}
		if steps >= synthMaxCommands {
			t.ended = true
		}
	}

	// When looping is active and playback looped back on track 0, keep Position()
	// wrapped to the song's musical timeline so the seek bar reflects the loop.
	if s.loop && s.hasLoop && len(s.tracks) > 0 && s.tracks[0].looped {
		s.tracks[0].looped = false
		s.renderedFrame = int64(s.loopStart.Seconds() * float64(s.sampleRate))
	}
}

// execCommand executes one command from track t. When a 0xB2 GOTO is seen, it
// returns the resolved target ROM offset (>= 0); otherwise -1.
func (s *Synth) execCommand(t *seqTrack, trackIdx int, emitVoices bool) int {
	if t.pc < 0 || t.pc >= len(s.data) {
		t.ended = true
		return -1
	}
	b := s.data[t.pc]
	switch {
	case b >= waitStart && b <= waitEnd:
		t.wait = waitTicks[b-waitStart]
		t.pc++
		return -1
	case b == fine:
		t.ended = true
		t.pc++
		return -1
	case b == 0xB2: // GOTO (loop)
		if !gba.Within(s.data, t.pc, 5) {
			t.ended = true
			return -1
		}
		target, ok := gba.Pointer(s.data, t.pc+1)
		if !ok {
			t.ended = true
			return -1
		}
		if s.loop {
			t.pc = target
			t.looped = true
			return target
		}
		// Non-looping pass ends cleanly at the loop point.
		t.ended = true
		return target
	case b == 0xB3: // PATT (call subroutine)
		if !gba.Within(s.data, t.pc, 5) {
			t.ended = true
			return -1
		}
		target, ok := gba.Pointer(s.data, t.pc+1)
		if !ok || len(t.callStack) >= synthMaxCallDepth {
			t.pc += 5
			return -1
		}
		t.callStack = append(t.callStack, t.pc+5)
		t.pc = target
		return -1
	case b == 0xB4: // PEND (return from subroutine)
		if len(t.callStack) > 0 {
			ret := t.callStack[len(t.callStack)-1]
			t.callStack = t.callStack[:len(t.callStack)-1]
			t.pc = ret
		} else {
			t.pc++
		}
		return -1
	case b == 0xB5: // REPT <count> <ptr>
		if !gba.Within(s.data, t.pc, 6) {
			t.ended = true
			return -1
		}
		count := int(s.data[t.pc+1])
		target, ok := gba.Pointer(s.data, t.pc+2)
		if !ok {
			t.pc += 6
			return -1
		}
		if count == 0 {
			if s.loop {
				t.pc = target
				t.looped = true
			} else {
				t.ended = true
			}
			return target
		}
		t.repeatCount++
		if t.repeatCount < count {
			t.pc = target
		} else {
			t.repeatCount = 0
			t.pc += 6
		}
		return -1
	case b == memAcc:
		if !gba.Within(s.data, t.pc, 4) {
			t.ended = true
			return -1
		}
		t.pc += 4
		return -1
	case b == 0xBA: // PRIO
		if !gba.Within(s.data, t.pc, 2) {
			t.ended = true
			return -1
		}
		t.pc += 2
		return -1
	case b == 0xBB: // TEMPO
		if !gba.Within(s.data, t.pc, 2) {
			t.ended = true
			return -1
		}
		bpm := float64(s.data[t.pc+1]) * 2.0
		if bpm >= 1 {
			s.bpm = bpm
		}
		t.pc += 2
		return -1
	case b == 0xBC: // KEYSH
		if !gba.Within(s.data, t.pc, 2) {
			t.ended = true
			return -1
		}
		t.keyShift = int(int8(s.data[t.pc+1])) // #nosec G115 -- signed m4a keyshift byte.
		t.pc += 2
		return -1
	case b == 0xBD: // VOICE
		if !gba.Within(s.data, t.pc, 2) {
			t.ended = true
			return -1
		}
		t.voice = int(s.data[t.pc+1] & 0x7F)
		t.pc += 2
		return -1
	case b >= 0xBE && b <= 0xC8:
		if !gba.Within(s.data, t.pc, 2) {
			t.ended = true
			return -1
		}
		val := int(s.data[t.pc+1])
		t.pc += 2
		t.runningCmd = b
		s.applyController(t, b, val)
		return -1
	case b == eot:
		t.pc++
		t.runningCmd = b
		s.execEOT(t, trackIdx, emitVoices)
		return -1
	case b >= tie && b <= noteEnd:
		t.pc++
		t.runningCmd = b
		s.execNote(t, trackIdx, b, emitVoices)
		return -1
	case b < 0x80:
		// Running status: repeat last command (0xBE..0xC8, 0xCE, 0xCF..0xFF).
		cmd := t.runningCmd
		switch {
		case cmd >= 0xBE && cmd <= 0xC8:
			val := int(b)
			t.pc++
			s.applyController(t, cmd, val)
		case cmd == eot:
			s.execEOT(t, trackIdx, emitVoices)
		case cmd >= tie && cmd <= noteEnd:
			s.execNote(t, trackIdx, cmd, emitVoices)
		default:
			t.pc++
		}
		return -1
	default:
		t.pc++
		return -1
	}
}

func (s *Synth) applyController(t *seqTrack, cmd byte, val int) {
	switch cmd {
	case 0xBE: // VOL
		t.vol = val & 0x7F
	case 0xBF: // PAN
		t.pan = val & 0x7F
	case 0xC0: // BEND
		t.bend = val & 0x7F
	case 0xC1: // BENDR
		t.bendRange = val & 0x7F
	case 0xC2: // LFOS
		t.lfoSpeed = val
	case 0xC3: // LFODL
		t.lfoDelay = val
	case 0xC4: // MOD
		t.modDepth = val & 0x7F
	case 0xC5: // MODT
		t.modType = val & 0x03
	case 0xC8: // TUNE
		t.tune = val & 0x7F
	}
}

func (s *Synth) execEOT(t *seqTrack, trackIdx int, emitVoices bool) {
	key := -1
	if t.pc < len(s.data) && s.data[t.pc] < 0x80 {
		key = int(s.data[t.pc])
		t.lastKey = key
		t.pc++
	}
	if !emitVoices {
		return
	}
	for i := range s.voices {
		v := &s.voices[i]
		if !v.active || v.track != trackIdx || !v.tied || v.stage == envRelease {
			continue
		}
		if key < 0 || v.noteKey == key {
			v.stage = envRelease
			v.tied = false
			if key >= 0 {
				break
			}
		}
	}
}

func (s *Synth) execNote(t *seqTrack, trackIdx int, cmd byte, emitVoices bool) {
	if t.pc < len(s.data) && s.data[t.pc] < 0x80 {
		t.lastKey = int(s.data[t.pc])
		t.pc++
		if t.pc < len(s.data) && s.data[t.pc] < 0x80 {
			t.lastVel = int(s.data[t.pc])
			t.pc++
			if cmd >= noteStart && t.pc < len(s.data) && s.data[t.pc] < 0x80 {
				gate := int(s.data[t.pc])
				t.pc++
				if emitVoices {
					s.startNote(t, trackIdx, cmd, gate)
				}
				return
			}
		}
	}
	if emitVoices {
		s.startNote(t, trackIdx, cmd, 0)
	}
}

func (s *Synth) startNote(t *seqTrack, trackIdx int, cmd byte, gate int) {
	if t.lastVel <= 0 {
		return
	}
	tied := cmd == tie
	gateTicks := -1
	if !tied {
		idx := int(cmd) - int(tie)
		if idx >= 0 && idx < len(waitTicks) {
			gateTicks = waitTicks[idx] + gate
		} else {
			gateTicks = 1
		}
		if gateTicks < 1 {
			gateTicks = 1
		}
	}
	tone, ok := s.resolveTone(s.groupAddr, t.voice, t.lastKey, 0)
	if !ok {
		return
	}
	playKey := t.lastKey + t.keyShift
	if tone.overrideKey >= 0 {
		playKey = tone.overrideKey
	}
	t.lfoPhase = 0
	t.lfoDelayRem = t.lfoDelay
	s.triggerTone(t, trackIdx, tone.tone, playKey, t.lastVel, gateTicks, tied)
}

type resolvedTone struct {
	tone        Tone
	overrideKey int
}

func (s *Synth) loadGroup(addr int) *Group {
	if g, ok := s.groups[addr]; ok {
		return g
	}
	group, err := ReadGroup(s.data, addr)
	if err != nil {
		s.groups[addr] = nil
		return nil
	}
	s.groups[addr] = &group
	return &group
}

func (s *Synth) loadWave(addr int) *Wave {
	if w, ok := s.waves[addr]; ok {
		return w
	}
	wave, err := ReadWave(s.data, addr)
	if err != nil {
		s.waves[addr] = nil
		return nil
	}
	s.waves[addr] = &wave
	return &wave
}

func (s *Synth) resolveTone(
	groupAddr, voiceIdx, noteKey, depth int,
) (resolvedTone, bool) {
	if depth > 2 {
		return resolvedTone{}, false
	}
	group := s.loadGroup(groupAddr)
	if group == nil || voiceIdx < 0 || voiceIdx >= len(group.Tones) {
		return resolvedTone{}, false
	}
	tone := group.Tones[voiceIdx]
	if tone.Err != nil {
		return resolvedTone{}, false
	}
	switch tone.Kind {
	case ToneKeysplit:
		mapOffset, ok := gba.Pointer(s.data, tone.At+toneWords+4)
		if !ok || !gba.Within(s.data, mapOffset+noteKey, 1) {
			return resolvedTone{}, false
		}
		subIdx := int(s.data[mapOffset+noteKey] & 0x7F)
		return s.resolveTone(int(tone.Words[0]), subIdx, noteKey, depth+1)
	case ToneDrum:
		res, ok := s.resolveTone(int(tone.Words[0]), noteKey, noteKey, depth+1)
		if !ok {
			return resolvedTone{}, false
		}
		// Drum sub-tones carry their own playback key in tone.Key.
		if res.overrideKey < 0 {
			res.overrideKey = int(res.tone.Key)
		}
		return res, true
	case ToneUnknown:
		return resolvedTone{}, false
	default:
		return resolvedTone{
			tone:        tone,
			overrideKey: -1,
		}, true
	}
}

func (s *Synth) allocVoice() *synthVoice {
	for i := range s.voices {
		if !s.voices[i].active {
			return &s.voices[i]
		}
	}
	// Steal quietest releasing voice first, otherwise oldest voice.
	best := 0
	bestScore := math.MaxFloat64
	for i := range s.voices {
		v := &s.voices[i]
		score := float64(v.age)
		if v.stage == envRelease {
			score = -1e12 + v.env
		}
		if score < bestScore {
			bestScore = score
			best = i
		}
	}
	return &s.voices[best]
}

func (s *Synth) triggerTone(
	t *seqTrack,
	trackIdx int,
	tone Tone,
	playKey, velocity, gateTicks int,
	tied bool,
) {
	if playKey < 0 {
		playKey = 0
	}
	if playKey > 127 {
		playKey = 127
	}
	adsr := tone.Words[1]
	a := byte(adsr & 0xFF)
	d := byte((adsr >> 8) & 0xFF)
	su := byte((adsr >> 16) & 0xFF)
	r := byte((adsr >> 24) & 0xFF)

	v := s.allocVoice()
	s.ageSeq++
	*v = synthVoice{
		active:    true,
		track:     trackIdx,
		tied:      tied,
		noteKey:   t.lastKey,
		playKey:   playKey,
		velocity:  float64(velocity) / 127.0,
		gateTicks: gateTicks,
		age:       s.ageSeq,
		forcedPan: (tone.Pan & 0x80) != 0,
		pan:       int(tone.Pan & 0x7F),
	}

	switch tone.Kind {
	case ToneDirectSound:
		wave := s.loadWave(int(tone.Words[0]))
		if wave == nil || len(wave.Samples) == 0 {
			v.active = false
			return
		}
		v.kind = voiceDirectSound
		v.wave = wave
		v.fixed = (tone.Type & 0x08) != 0
		v.attack = float64(a)
		v.decay = float64(d)
		v.sust = float64(su)
		v.rel = float64(r)
		if a == 0xFF || a == 0 {
			v.env = 255
			v.stage = envDecay
		} else {
			v.env = float64(a)
			v.stage = envAttack
		}
	case ToneSquare:
		v.kind = voiceSquare
		v.duty = int(tone.Words[0] & 0x03)
		s.initPSGEnvelope(v, a, d, su, r, tone.Length)
	case ToneWave:
		// PSG programmable 4-bit wave (16 bytes = 32 nibbles). Some ROMs also
		// point 0x03/0x0B to a DirectSound wave; check whether a valid Wave header
		// exists or fall back to 16-byte 4-bit PSG wavetable.
		at, ok := resolve(s.data, int(tone.Words[0]))
		if !ok || !gba.Within(s.data, at, 16) {
			v.active = false
			return
		}
		v.kind = voicePSGWave
		for i := range 16 {
			octet := s.data[at+i]
			v.wave32[i*2] = (float32(octet>>4) - 7.5) / 7.5
			v.wave32[i*2+1] = (float32(octet&0x0F) - 7.5) / 7.5
		}
		s.initPSGEnvelope(v, a, d, su, r, tone.Length)
	case ToneNoise:
		v.kind = voiceNoise
		v.noise7Bit = (tone.Words[0] & 1) != 0
		v.lfsr = 0x7FFF
		if v.noise7Bit {
			v.lfsr = 0x7F
		}
		v.noiseOut = 1
		s.initPSGEnvelope(v, a, d, su, r, tone.Length)
	default:
		v.active = false
	}
}

func (s *Synth) initPSGEnvelope(v *synthVoice, a, d, su, r, length byte) {
	v.psgA = int(a & 0x07)
	v.psgD = int(d & 0x07)
	v.psgS = int(su & 0x0F)
	v.psgR = int(r & 0x07)
	if length > 0 {
		v.hwLen = int(length)
	}
	if v.psgA == 0 {
		v.psgLevel = 15
		v.stage = envDecay
	} else {
		v.psgLevel = 0
		v.stage = envAttack
	}
	v.env = float64(v.psgLevel)
}

func (s *Synth) stepEnvelopes() {
	// Step track LFOs.
	for i := range s.tracks {
		t := &s.tracks[i]
		if t.ended || t.modDepth == 0 {
			continue
		}
		if t.lfoDelayRem > 0 {
			t.lfoDelayRem--
			continue
		}
		t.lfoPhase += float64(t.lfoSpeed) / 256.0
		if t.lfoPhase >= 1.0 {
			t.lfoPhase -= math.Floor(t.lfoPhase)
		}
	}

	for i := range s.voices {
		v := &s.voices[i]
		if !v.active {
			continue
		}
		if v.kind == voiceDirectSound {
			s.stepDirectSoundEnv(v)
		} else {
			s.stepPSGEnv(v)
		}
	}
}

func (s *Synth) stepDirectSoundEnv(v *synthVoice) {
	switch v.stage {
	case envAttack:
		v.env += v.attack
		if v.env >= 255 {
			v.env = 255
			v.stage = envDecay
		}
	case envDecay:
		if v.decay == 0 {
			v.env = v.sust
			v.stage = envSustain
		} else {
			v.env = v.env * v.decay / 256.0
			if v.env <= v.sust {
				v.env = v.sust
				v.stage = envSustain
			}
		}
		if v.env < 1 && v.sust == 0 {
			v.active = false
		}
	case envSustain:
		if v.env < 1 {
			v.active = false
		}
	case envRelease:
		if v.rel == 0 {
			v.active = false
			return
		}
		v.env = v.env * v.rel / 256.0
		if v.env < 1 {
			v.active = false
		}
	}
}

func (s *Synth) stepPSGEnv(v *synthVoice) {
	if v.hwLen > 0 {
		v.hwLen--
		if v.hwLen == 0 {
			v.active = false
			return
		}
	}
	v.psgStep++
	switch v.stage {
	case envAttack:
		if v.psgA == 0 || v.psgStep >= v.psgA {
			v.psgStep = 0
			v.psgLevel++
			if v.psgLevel >= 15 {
				v.psgLevel = 15
				v.stage = envDecay
			}
		}
	case envDecay:
		if v.psgD == 0 {
			v.psgLevel = v.psgS
			v.stage = envSustain
		} else if v.psgStep >= v.psgD {
			v.psgStep = 0
			if v.psgLevel > v.psgS {
				v.psgLevel--
			}
			if v.psgLevel <= v.psgS {
				v.psgLevel = v.psgS
				v.stage = envSustain
			}
		}
		if v.psgLevel <= 0 && v.psgS == 0 {
			v.active = false
		}
	case envSustain:
		if v.psgLevel <= 0 {
			v.active = false
		}
	case envRelease:
		if v.psgR == 0 {
			v.active = false
			return
		}
		if v.psgStep >= v.psgR {
			v.psgStep = 0
			v.psgLevel--
			if v.psgLevel <= 0 {
				v.active = false
			}
		}
	}
	v.env = float64(v.psgLevel)
}

func (s *Synth) pitchModSemitones(t *seqTrack) float64 {
	bend := (float64(t.bend) - 64.0) / 64.0 * float64(t.bendRange)
	tune := (float64(t.tune) - 64.0) / 64.0
	lfo := 0.0
	if t.modType == 0 && t.modDepth > 0 && t.lfoDelayRem == 0 {
		// Standard m4a pitch LFO depth scales smoothly up to ~1 semitone at depth 127.
		lfo = math.Sin(t.lfoPhase*2*math.Pi) * (float64(t.modDepth) / 128.0) * 0.5
	}
	return bend + tune + lfo
}

func (s *Synth) sampleVoice(v *synthVoice) float32 {
	var t *seqTrack
	if v.track >= 0 && v.track < len(s.tracks) {
		t = &s.tracks[v.track]
	}
	semiMod := 0.0
	if t != nil {
		semiMod = s.pitchModSemitones(t)
	}

	switch v.kind {
	case voiceDirectSound:
		wave := v.wave
		samples := wave.Samples
		n := len(samples)
		if n == 0 {
			v.active = false
			return 0
		}
		idx := int(v.pos)
		if idx >= n {
			if wave.Looped && wave.LoopStart < n {
				loopLen := float64(n - wave.LoopStart)
				if loopLen > 0 {
					v.pos = float64(wave.LoopStart) + math.Mod(v.pos-float64(wave.LoopStart), loopLen)
					idx = int(v.pos)
				}
			} else {
				v.active = false
				return 0
			}
		}
		nextIdx := idx + 1
		if nextIdx >= n {
			if wave.Looped && wave.LoopStart < n {
				nextIdx = wave.LoopStart
			} else {
				nextIdx = n - 1
			}
		}
		frac := float32(v.pos - float64(idx))
		s0 := (float32(samples[idx]) - 128.0) / 128.0
		s1 := (float32(samples[nextIdx]) - 128.0) / 128.0
		out := s0 + (s1-s0)*frac

		rate := wave.ExactRate
		if rate <= 0 {
			rate = float64(wave.Rate)
		}
		if !v.fixed {
			rate *= math.Pow(2.0, (float64(v.playKey-60)+semiMod)/12.0)
		}
		v.pos += rate / float64(s.sampleRate)
		return out * float32(v.env/255.0)

	case voiceSquare:
		freq := 440.0 * math.Pow(2.0, (float64(v.playKey-69)+semiMod)/12.0)
		v.phase += freq / float64(s.sampleRate)
		if v.phase >= 1.0 {
			v.phase -= math.Floor(v.phase)
		}
		threshold := [4]float64{0.125, 0.25, 0.5, 0.75}[v.duty&3]
		var sq float32 = -1.0
		if v.phase < threshold {
			sq = 1.0
		}
		// PSG channels sit slightly quieter than full-scale DirectSound.
		return sq * float32(v.env/15.0) * 0.4

	case voicePSGWave:
		freq := 440.0 * math.Pow(2.0, (float64(v.playKey-69)+semiMod)/12.0)
		v.phase += freq / float64(s.sampleRate)
		if v.phase >= 1.0 {
			v.phase -= math.Floor(v.phase)
		}
		idx := int(v.phase*32.0) & 31
		return v.wave32[idx] * float32(v.env/15.0) * 0.45

	case voiceNoise:
		// Approximate GBA noise frequency curve across MIDI keys.
		freq := 440.0 * math.Pow(2.0, (float64(v.playKey-60)+semiMod)/12.0) * 8.0
		if freq > float64(s.sampleRate) {
			freq = float64(s.sampleRate)
		}
		v.phase += freq / float64(s.sampleRate)
		for v.phase >= 1.0 {
			v.phase -= 1.0
			xorBit := (v.lfsr & 1) ^ ((v.lfsr >> 1) & 1)
			v.lfsr >>= 1
			if v.noise7Bit {
				v.lfsr = (v.lfsr &^ (1 << 6)) | (xorBit << 6)
			} else {
				v.lfsr = (v.lfsr &^ (1 << 14)) | (xorBit << 14)
			}
			if (v.lfsr & 1) == 0 {
				v.noiseOut = 1.0
			} else {
				v.noiseOut = -1.0
			}
		}
		return v.noiseOut * float32(v.env/15.0) * 0.35
	}
	return 0
}

func (s *Synth) voiceGains(v *synthVoice) (float32, float32) {
	vol := v.velocity
	pan := 64
	if v.track >= 0 && v.track < len(s.tracks) {
		t := &s.tracks[v.track]
		vol *= float64(t.vol) / 127.0
		pan = t.pan
		if t.modDepth > 0 && t.lfoDelayRem == 0 {
			lfo := math.Sin(t.lfoPhase * 2 * math.Pi)
			switch t.modType {
			case 1: // Volume tremolo
				vol *= max(0.0, 1.0+lfo*float64(t.modDepth)/256.0)
			case 2: // Pan auto-pan
				pan = int(max(0, min(127, float64(pan)+lfo*float64(t.modDepth)*0.5)))
			}
		}
	}
	if v.forcedPan {
		pan = v.pan
	}
	// Equal-power-like linear stereo balance centered at 64.
	right := float64(pan) / 127.0
	left := 1.0 - right
	return float32(vol * left * 1.414), float32(vol * right * 1.414)
}

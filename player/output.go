package player

import "sync/atomic"

// OutputDevice is one playback endpoint. An empty ID means the system default.
type OutputDevice struct {
	ID   string
	Name string
}

// outputSwitcher can retarget an open device without dropping the streams
// already playing through it.
type outputSwitcher interface {
	UseDevice(id string) error
}

// wantedOutput is the endpoint the next open should use. Empty follows the
// system default. Every Player shares one device, so the choice is
// process-wide. The value is always a string once Store has run.
var wantedOutput atomic.Value

// UseOutputDevice plays through the endpoint id. An empty id follows the
// device the system is using. The choice is remembered before the device
// opens, and an open device is retargeted when it can be. A failed retarget
// leaves the previous endpoint playing.
func (p *Player) UseOutputDevice(id string) error {
	previous, _ := wantedOutput.Load().(string)
	wantedOutput.Store(id)
	if p == nil || p.audio == nil || !p.audio.opened() {
		return nil
	}
	dev, err := p.audio.context()
	if err != nil || dev == nil {
		wantedOutput.Store(previous)
		return err
	}
	switcher, ok := dev.(outputSwitcher)
	if !ok {
		return nil
	}
	if err := switcher.UseDevice(id); err != nil {
		wantedOutput.Store(previous)
		return err
	}
	return nil
}

// OutputDeviceID is the endpoint UseOutputDevice last stored. Empty means
// the system default.
func (p *Player) OutputDeviceID() string {
	id, _ := wantedOutput.Load().(string)
	return id
}

// defaultBufferMS is the shared-mode buffer a playback device asks for
// when the settings do not name one of 50, 100, 150 or 200.
const defaultBufferMS = 100

// outputBufferMS is the shared-mode buffer, in milliseconds. 0 means the
// default. Every Player shares one device, so the choice is process-wide.
var outputBufferMS atomic.Int32

// outputBuffered can reopen the shared device at the current buffer length.
type outputBuffered interface {
	SetBuffer() error
}

// bufferMS is the shared-mode buffer the next open should ask for.
func bufferMS() int {
	switch ms := int(outputBufferMS.Load()); ms {
	case 50, 100, 150, 200:
		return ms
	default:
		return defaultBufferMS
	}
}

// outputQueueBytes is how much decoded PCM one player holds ahead of the
// device: four buffer periods, and at least a fifth of a second.
func outputQueueBytes() int {
	ms := bufferMS() * 4
	if ms < 200 {
		ms = 200
	}
	if ms > 1000 {
		ms = 1000
	}
	return bytesPerSecond * ms / 1000
}

// SetOutputBuffer keeps ms milliseconds of audio in the device buffer.
// 50, 100, 150 and 200 are the lengths on offer; anything else uses the
// default. An open device is reopened when the platform can do that.
func (p *Player) SetOutputBuffer(ms int) error {
	switch ms {
	case 50, 100, 150, 200:
	default:
		ms = defaultBufferMS
	}
	outputBufferMS.Store(int32(ms))
	if p == nil || p.audio == nil || !p.audio.opened() {
		return nil
	}
	dev, err := p.audio.context()
	if err != nil || dev == nil {
		return err
	}
	setter, ok := dev.(outputBuffered)
	if !ok {
		return nil
	}
	return setter.SetBuffer()
}

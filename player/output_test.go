package player

import "testing"

func TestSetOutputBufferRemembersTheChoice(t *testing.T) {
	previous := outputBufferMS.Load()
	t.Cleanup(func() { outputBufferMS.Store(previous) })
	p := New(WithNullAudio())
	if err := p.SetOutputBuffer(200); err != nil {
		t.Fatal(err)
	}
	if bufferMS() != 200 || outputQueueBytes() != bytesPerSecond*800/1000 {
		t.Fatalf("buffer %d, queue %d", bufferMS(), outputQueueBytes())
	}
	if err := p.SetOutputBuffer(12); err != nil {
		t.Fatal(err)
	}
	if bufferMS() != 100 {
		t.Fatalf("an unknown length uses 100 ms, got %d", bufferMS())
	}
}

func TestUseOutputDeviceRemembersTheChoice(t *testing.T) {
	t.Cleanup(func() { wantedOutput.Store("") })
	p := New(WithNullAudio())
	if err := p.UseOutputDevice("speakers"); err != nil {
		t.Fatal(err)
	}
	if p.OutputDeviceID() != "speakers" {
		t.Fatalf("player stored %q", p.OutputDeviceID())
	}
	if err := p.UseOutputDevice(""); err != nil {
		t.Fatal(err)
	}
	if p.OutputDeviceID() != "" {
		t.Fatalf("an empty id is the system default, got %q", p.OutputDeviceID())
	}
}

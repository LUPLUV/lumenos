package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func synthKick(samples []float32, sampleRate int, atSec, amp float64) {
	start := int(atSec * float64(sampleRate))
	dur := int(0.12 * float64(sampleRate))
	for i := 0; i < dur && start+i < len(samples); i++ {
		t := float64(i) / float64(sampleRate)
		env := math.Exp(-t * 28.0)
		// Sweep from 130 Hz down to 50 Hz like an electronic kick.
		freq := 50.0 + 80.0*math.Exp(-t*35.0)
		samples[start+i] += float32(amp * env * math.Sin(2.0*math.Pi*freq*t))
	}
}

func synthHiHat(samples []float32, sampleRate int, atSec, amp float64) {
	start := int(atSec * float64(sampleRate))
	dur := int(0.05 * float64(sampleRate))
	for i := 0; i < dur && start+i < len(samples); i++ {
		t := float64(i) / float64(sampleRate)
		env := math.Exp(-t * 60.0)
		// Mix high frequencies (>5 kHz) for treble energy.
		sig := 0.5*math.Sin(2.0*math.Pi*5500.0*t) + 0.5*math.Sin(2.0*math.Pi*7800.0*t)
		samples[start+i] += float32(amp * env * sig)
	}
}

func makeBeatTrack(bpm float64, durationSec float64, sampleRate int) []float32 {
	samples := make([]float32, int(durationSec*float64(sampleRate)))
	beatSec := 60.0 / bpm
	for beat := 0; float64(beat)*beatSec < durationSec-0.2; beat++ {
		t := float64(beat) * beatSec
		synthKick(samples, sampleRate, t, 0.85)
		if t+beatSec*0.5 < durationSec-0.1 {
			synthHiHat(samples, sampleRate, t+beatSec*0.5, 0.35)
		}
	}
	return samples
}

func writePCM16WAV(t *testing.T, path string, samples []float32, sampleRate int) {
	t.Helper()
	var buf bytes.Buffer
	dataSize := uint32(len(samples) * 2)
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // mono
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, dataSize)
	for _, s := range samples {
		clamped := math.Max(-1, math.Min(1, float64(s)))
		_ = binary.Write(&buf, binary.LittleEndian, int16(clamped*32767.0))
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnalyzePCMTempoAndBeats(t *testing.T) {
	const sr = 22050
	for _, targetBPM := range []float64{120.0, 128.0} {
		samples := makeBeatTrack(targetBPM, 10.0, sr)
		an := AnalyzePCM(samples, sr)

		if math.Abs(an.BPM-targetBPM) > 1.0 {
			t.Errorf("target BPM %.1f: got %.1f", targetBPM, an.BPM)
		}
		if an.DurationMs < 9950 || an.DurationMs > 10050 {
			t.Errorf("duration = %d ms", an.DurationMs)
		}
		if len(an.EnergyProfile) != 20 {
			t.Errorf("expected 20 500ms energy points, got %d", len(an.EnergyProfile))
		}
		expectedBeats := int(10.0 * targetBPM / 60.0)
		if len(an.BeatTimestampsMs) < expectedBeats-2 || len(an.BeatTimestampsMs) > expectedBeats+2 {
			t.Errorf("target BPM %.1f: got %d beats (expected ~%d)", targetBPM, len(an.BeatTimestampsMs), expectedBeats)
		}
		// Check beats are monotonically increasing and spaced close to 60000/BPM.
		for i := 1; i < len(an.BeatTimestampsMs); i++ {
			diff := float64(an.BeatTimestampsMs[i] - an.BeatTimestampsMs[i-1])
			want := 60000.0 / an.BPM
			if math.Abs(diff-want) > 5.0 {
				t.Fatalf("beat interval[%d] = %.1f ms, want %.1f ms", i, diff, want)
			}
		}
	}
}

func TestAnalyzePCMLowHighSeparationAndDynamics(t *testing.T) {
	const sr = 22050
	// Build a 10s track:
	// 0..3s: full kick + bass (high RMS, high Low)
	// 3..6s: quiet breakdown (only light high-hat/pad)
	// 6..10s: drop with heavy bass + treble
	samples := make([]float32, 10*sr)
	for i := 0; i < len(samples); i++ {
		sec := float64(i) / float64(sr)
		switch {
		case sec < 3.0:
			// 80 Hz bass tone + kick pulse every 0.5s
			samples[i] = float32(0.75 * math.Sin(2.0*math.Pi*80.0*sec))
		case sec < 6.0:
			// Quiet high-frequency shimmer (6000 Hz)
			samples[i] = float32(0.12 * math.Sin(2.0*math.Pi*6000.0*sec))
		default:
			// Heavy drop: 70 Hz bass + 5500 Hz treble
			samples[i] = float32(0.85*math.Sin(2.0*math.Pi*70.0*sec) + 0.5*math.Sin(2.0*math.Pi*5500.0*sec))
		}
	}

	an := AnalyzePCM(samples, sr)

	// 0..3s (bins 0..5): Low should dominate High.
	for b := 0; b <= 4; b++ {
		pt := an.EnergyProfile[b]
		if pt.Low <= pt.High*3 {
			t.Errorf("bin %d (bass section): expected Low >> High, got low=%.3f high=%.3f", b, pt.Low, pt.High)
		}
	}
	// 3.5..5.5s (bins 7..10): breakdown, High should exceed Low and RMS should be low.
	for b := 7; b <= 10; b++ {
		pt := an.EnergyProfile[b]
		if pt.High <= pt.Low {
			t.Errorf("bin %d (treble breakdown): expected High > Low, got low=%.3f high=%.3f", b, pt.Low, pt.High)
		}
		if pt.RMS > 0.35 {
			t.Errorf("bin %d (breakdown): expected low RMS, got %.3f", b, pt.RMS)
		}
	}
	// 6.5..9.5s (bins 13..18): drop, both Low and High should be active.
	dropBin := an.EnergyProfile[14]
	if dropBin.Low < 0.5 || dropBin.High < 0.25 {
		t.Errorf("drop bin energy too low: %+v", dropBin)
	}
	if len(an.BreakdownsMs) == 0 {
		t.Errorf("expected at least one breakdown detected, profile=%+v", an.EnergyProfile)
	}
	if len(an.DropsMs) == 0 {
		t.Errorf("expected at least one drop detected, profile=%+v", an.EnergyProfile)
	}
	promptText := FormatForPrompt(an)
	if len(promptText) == 0 {
		t.Error("FormatForPrompt returned empty text")
	}
}

func TestWAVDecodeRoundTrip(t *testing.T) {
	const sr = 22050
	samples := makeBeatTrack(125.0, 4.0, sr)
	wavPath := filepath.Join(t.TempDir(), "test_125bpm.wav")
	writePCM16WAV(t, wavPath, samples, sr)

	an, err := AnalyzeFile(context.Background(), wavPath)
	if err != nil {
		t.Fatalf("AnalyzeFile wav failed: %v", err)
	}
	if math.Abs(an.BPM-125.0) > 1.5 {
		t.Errorf("decoded WAV BPM = %.1f, want ~125.0", an.BPM)
	}
	if DetectMIME("song.mp3") != "audio/mpeg" || DetectMIME("song.WAV") != "audio/wav" {
		t.Error("unexpected MIME detection")
	}
}

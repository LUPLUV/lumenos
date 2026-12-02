package timeline

import (
	"testing"

	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

func TestCompileSkipsAudioTracksCleanly(t *testing.T) {
	vol := 0.9
	tl := showfile.Timeline{
		ID:         1,
		Name:       "Audio Show",
		BPM:        120,
		DurationMs: 30_000,
		Tracks: []showfile.Track{
			{
				ID:   1,
				Name: "Audio",
				Kind: showfile.TrackAudio,
				Clips: []showfile.Clip{
					{
						ID:         1,
						Name:       "Track 1",
						StartMs:    0,
						DurationMs: 15_000,
						AudioPath:  "/tmp/demo.wav",
						Volume:     &vol,
					},
				},
			},
		},
	}

	rig := &programmer.Rig{Profiles: map[int]*programmer.Profile{}}
	compiled := Compile(&tl, nil, rig)
	if len(compiled.Problems) != 0 {
		t.Fatalf("expected no compile problems for audio track, got: %v", compiled.Problems)
	}
	if len(compiled.tracks) != 0 {
		t.Fatalf("expected audio tracks to be skipped in DMX compilation, got %d tracks", len(compiled.tracks))
	}
}

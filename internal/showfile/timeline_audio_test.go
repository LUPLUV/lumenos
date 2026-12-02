package showfile

import "testing"

func TestTimelineAudioTrackValidation(t *testing.T) {
	tl := NewTimeline(1, "Song")
	audioIdx := -1
	for i, tr := range tl.Tracks {
		if tr.Kind == TrackAudio {
			audioIdx = i
			break
		}
	}
	if audioIdx < 0 {
		t.Fatalf("NewTimeline should include a default %q track", TrackAudio)
	}

	vol := 0.8
	tl.Tracks[audioIdx].Clips = []Clip{{
		ID:            1,
		Name:          "Backing Track",
		StartMs:       0,
		DurationMs:    12000,
		FadeInMs:      500,
		FadeOutMs:     1000,
		AudioPath:     "/tmp/song.wav",
		AudioOffsetMs: 250,
		Volume:        &vol,
	}}
	if err := tl.Validate(); err != nil {
		t.Fatalf("expected valid audio clip, got error: %v", err)
	}

	// Missing audioPath should fail.
	bad := tl
	bad.Tracks = []Track{{
		ID:   1,
		Name: "Audio",
		Kind: TrackAudio,
		Clips: []Clip{{
			ID:         1,
			StartMs:    0,
			DurationMs: 5000,
		}},
	}}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected error for audio clip without audioPath")
	}

	// Negative audioOffsetMs should fail.
	bad.Tracks[0].Clips[0].AudioPath = "/tmp/song.wav"
	bad.Tracks[0].Clips[0].AudioOffsetMs = -10
	if err := bad.Validate(); err == nil {
		t.Fatal("expected error for negative audioOffsetMs")
	}

	// Volume > 1 should fail.
	bad.Tracks[0].Clips[0].AudioOffsetMs = 0
	over := 1.5
	bad.Tracks[0].Clips[0].Volume = &over
	if err := bad.Validate(); err == nil {
		t.Fatal("expected error for volume > 1")
	}
}

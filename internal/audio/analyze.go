// Package audio decodes local audio files and extracts beat grids, tempo (BPM),
// 500 ms energy profiles (RMS, low/bass, high/treble), drops, and breakdowns
// for Beat- and Song-to-Show AI choreography.
package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	// targetSampleRate is used when decoding audio with ffmpeg.
	targetSampleRate = 22050

	energyStepMs = 500
	onsetWinMs   = 20
	onsetHopMs   = 10

	minBPM = 70.0
	maxBPM = 180.0
)

// EnergyPoint holds normalised (0..1) energy levels for one 500 ms slice.
type EnergyPoint struct {
	TimeMs int     `json:"timeMs"`
	RMS    float64 `json:"rms"`
	Low    float64 `json:"low"`
	High   float64 `json:"high"`
}

// Analysis describes the musical structure extracted from an audio file.
type Analysis struct {
	DurationMs       int           `json:"durationMs"`
	SampleRate       int           `json:"sampleRate"`
	BPM              float64       `json:"bpm"`
	BeatTimestampsMs []int         `json:"beatTimestampsMs"`
	EnergyProfile    []EnergyPoint `json:"energyProfile"`
	DropsMs          []int         `json:"dropsMs"`
	BreakdownsMs     []int         `json:"breakdownsMs"`
}

// SupportedExtensions lists audio extensions accepted by LumenOS.
var SupportedExtensions = []string{".mp3", ".wav", ".ogg", ".flac", ".m4a", ".aac", ".webm"}

// IsSupportedAudioExt reports whether the path's extension is a known audio format.
func IsSupportedAudioExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range SupportedExtensions {
		if ext == e {
			return true
		}
	}
	return false
}

// DetectMIME returns the MIME type for an audio filename.
func DetectMIME(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".ogg":
		return "audio/ogg"
	case ".flac":
		return "audio/flac"
	case ".m4a", ".mp4":
		return "audio/mp4"
	case ".aac":
		return "audio/aac"
	case ".webm":
		return "audio/webm"
	default:
		return "application/octet-stream"
	}
}

// DecodeAudioFile decodes path to mono float32 PCM samples in [-1, 1] and its
// sample rate. Standard PCM/IEEE-float WAV files are decoded directly in Go;
// all other formats (or compressed WAVs) use ffmpeg.
func DecodeAudioFile(ctx context.Context, path string) ([]float32, int, error) {
	if strings.EqualFold(filepath.Ext(path), ".wav") {
		if samples, sr, err := decodeWAVFile(path); err == nil {
			return samples, sr, nil
		}
	}

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		if strings.EqualFold(filepath.Ext(path), ".wav") {
			// Re-run WAV decoder to surface its specific error if ffmpeg is also absent.
			return decodeWAVFile(path)
		}
		return nil, 0, fmt.Errorf("ffmpeg is required to decode %s files (not found in PATH)", filepath.Ext(path))
	}

	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-v", "error",
		"-i", path,
		"-f", "s16le",
		"-ac", "1",
		"-ar", fmt.Sprintf("%d", targetSampleRate),
		"pipe:1",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, 0, fmt.Errorf("ffmpeg decode %s: %s", filepath.Base(path), msg)
	}

	raw := stdout.Bytes()
	n := len(raw) / 2
	samples := make([]float32, n)
	for i := 0; i < n; i++ {
		s := int16(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
		samples[i] = float32(s) / 32768.0
	}
	return samples, targetSampleRate, nil
}

// AnalyzeFile decodes path and runs AnalyzePCM on its samples.
func AnalyzeFile(ctx context.Context, path string) (Analysis, error) {
	samples, sr, err := DecodeAudioFile(ctx, path)
	if err != nil {
		return Analysis{}, err
	}
	return AnalyzePCM(samples, sr), nil
}

// decodeWAVFile decodes a standard RIFF/WAVE PCM (8/16/24/32-bit) or 32-bit float
// file into mono float32 samples.
func decodeWAVFile(path string) ([]float32, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, 0, err
	}
	return decodeWAVBytes(data)
}

func decodeWAVBytes(data []byte) ([]float32, int, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, errors.New("not a RIFF/WAVE file")
	}

	var (
		audioFormat   uint16
		channels      uint16
		sampleRate    uint32
		bitsPerSample uint16
		fmtFound      bool
		pcmData       []byte
	)

	pos := 12
	for pos+8 <= len(data) {
		chunkID := string(data[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		pos += 8
		if chunkSize < 0 || pos+chunkSize > len(data) {
			break
		}
		chunk := data[pos : pos+chunkSize]
		switch chunkID {
		case "fmt ":
			if len(chunk) < 16 {
				return nil, 0, errors.New("invalid wav fmt chunk")
			}
			audioFormat = binary.LittleEndian.Uint16(chunk[0:2])
			channels = binary.LittleEndian.Uint16(chunk[2:4])
			sampleRate = binary.LittleEndian.Uint32(chunk[4:8])
			bitsPerSample = binary.LittleEndian.Uint16(chunk[14:16])
			// WAVE_FORMAT_EXTENSIBLE (0xFFFE): read SubFormat GUID first uint16 if present.
			if audioFormat == 0xFFFE && len(chunk) >= 26 {
				audioFormat = binary.LittleEndian.Uint16(chunk[24:26])
			}
			fmtFound = true
		case "data":
			pcmData = chunk
		}
		pos += chunkSize
		if chunkSize%2 == 1 && pos < len(data) {
			pos++ // RIFF chunks are word-aligned
		}
	}

	if !fmtFound || pcmData == nil {
		return nil, 0, errors.New("missing wav fmt or data chunk")
	}
	if channels == 0 || sampleRate == 0 {
		return nil, 0, errors.New("invalid wav channel count or sample rate")
	}
	if audioFormat != 1 && audioFormat != 3 {
		return nil, 0, fmt.Errorf("unsupported wav format %d (expected PCM or IEEE float)", audioFormat)
	}

	bytesPerSample := int(bitsPerSample) / 8
	frameSize := bytesPerSample * int(channels)
	if frameSize <= 0 {
		return nil, 0, fmt.Errorf("unsupported wav bit depth %d", bitsPerSample)
	}
	numFrames := len(pcmData) / frameSize
	out := make([]float32, numFrames)

	for i := 0; i < numFrames; i++ {
		var sum float64
		base := i * frameSize
		for ch := 0; ch < int(channels); ch++ {
			off := base + ch*bytesPerSample
			var v float64
			switch {
			case audioFormat == 1 && bitsPerSample == 8:
				v = (float64(pcmData[off]) - 128.0) / 128.0
			case audioFormat == 1 && bitsPerSample == 16:
				v = float64(int16(binary.LittleEndian.Uint16(pcmData[off:off+2]))) / 32768.0
			case audioFormat == 1 && bitsPerSample == 24:
				val := int32(pcmData[off]) | int32(pcmData[off+1])<<8 | int32(int8(pcmData[off+2]))<<16
				v = float64(val) / 8388608.0
			case audioFormat == 1 && bitsPerSample == 32:
				v = float64(int32(binary.LittleEndian.Uint32(pcmData[off:off+4]))) / 2147483648.0
			case audioFormat == 3 && bitsPerSample == 32:
				v = float64(math.Float32frombits(binary.LittleEndian.Uint32(pcmData[off : off+4])))
			default:
				return nil, 0, fmt.Errorf("unsupported wav format=%d bits=%d", audioFormat, bitsPerSample)
			}
			sum += v
		}
		out[i] = float32(sum / float64(channels))
	}
	return out, int(sampleRate), nil
}

// AnalyzePCM extracts duration, BPM, beat timestamps, 500 ms energy profile
// (RMS, low/bass, high/treble), drops, and breakdowns from mono PCM samples.
func AnalyzePCM(samples []float32, sampleRate int) Analysis {
	res := Analysis{
		SampleRate:       sampleRate,
		BeatTimestampsMs: []int{},
		EnergyProfile:    []EnergyPoint{},
		DropsMs:          []int{},
		BreakdownsMs:     []int{},
	}
	if len(samples) == 0 || sampleRate <= 0 {
		return res
	}

	res.DurationMs = int(math.Round(float64(len(samples)) * 1000.0 / float64(sampleRate)))

	// Filter samples into low (<250 Hz) and high (>2500 Hz) bands for energy & onset analysis.
	lowBand, highBand := splitBands(samples, sampleRate)

	// 1. 500 ms energy profile.
	res.EnergyProfile = computeEnergyProfile(samples, lowBand, highBand, sampleRate)

	// 2. Drops and breakdowns from the 500 ms energy curve.
	res.DropsMs, res.BreakdownsMs = detectDynamics(res.EnergyProfile)

	// 3. Onset energy flux (20 ms window, 10 ms hop) and BPM + beat grid.
	bpm, beats := estimateTempoAndBeats(samples, lowBand, sampleRate, res.DurationMs)
	res.BPM = bpm
	res.BeatTimestampsMs = beats

	return res
}

// splitBands applies 1-pole IIR low-pass (250 Hz) and high-pass (2500 Hz) filters.
func splitBands(samples []float32, sampleRate int) (low, high []float32) {
	low = make([]float32, len(samples))
	high = make([]float32, len(samples))

	dt := 1.0 / float64(sampleRate)
	rcLP := 1.0 / (2.0 * math.Pi * 250.0)
	alphaLP := dt / (rcLP + dt)

	rcHP := 1.0 / (2.0 * math.Pi * 2500.0)
	alphaHP := rcHP / (rcHP + dt)

	var lpPrev, hpPrev, prevX float64
	for i, s := range samples {
		x := float64(s)
		lp := lpPrev + alphaLP*(x-lpPrev)
		hp := alphaHP * (hpPrev + x - prevX)
		lpPrev = lp
		hpPrev = hp
		prevX = x
		low[i] = float32(lp)
		high[i] = float32(hp)
	}
	return low, high
}

func computeEnergyProfile(full, low, high []float32, sampleRate int) []EnergyPoint {
	stepSamples := max(1, (sampleRate*energyStepMs)/1000)
	numBins := (len(full) + stepSamples - 1) / stepSamples
	rawRMS := make([]float64, numBins)
	rawLow := make([]float64, numBins)
	rawHigh := make([]float64, numBins)

	var peak float64
	for b := 0; b < numBins; b++ {
		start := b * stepSamples
		end := min(len(full), start+stepSamples)
		n := float64(end - start)
		var sumF, sumL, sumH float64
		for i := start; i < end; i++ {
			f := float64(full[i])
			l := float64(low[i])
			h := float64(high[i])
			sumF += f * f
			sumL += l * l
			sumH += h * h
		}
		rmsF := math.Sqrt(sumF / n)
		rmsL := math.Sqrt(sumL / n)
		rmsH := math.Sqrt(sumH / n)
		rawRMS[b] = rmsF
		rawLow[b] = rmsL
		rawHigh[b] = rmsH
		if rmsF > peak {
			peak = rmsF
		}
		if rmsL > peak {
			peak = rmsL
		}
		if rmsH > peak {
			peak = rmsH
		}
	}

	out := make([]EnergyPoint, numBins)
	for b := 0; b < numBins; b++ {
		pt := EnergyPoint{TimeMs: b * energyStepMs}
		if peak > 1e-9 {
			pt.RMS = round3(clamp01(rawRMS[b] / peak))
			pt.Low = round3(clamp01(rawLow[b] / peak))
			pt.High = round3(clamp01(rawHigh[b] / peak))
		}
		out[b] = pt
	}
	return out
}

func detectDynamics(profile []EnergyPoint) (drops, breakdowns []int) {
	drops = []int{}
	breakdowns = []int{}
	if len(profile) < 4 {
		return drops, breakdowns
	}

	const debounceMs = 4000
	lastDrop := -debounceMs
	lastBreak := -debounceMs

	// Peak energy seen so far (running reference for breakdowns).
	runningPeak := profile[0].RMS
	for i := 1; i < len(profile); i++ {
		if profile[i].RMS > runningPeak {
			runningPeak = profile[i].RMS
		}

		// Check for drops: low energy in the preceding 1.5s (3 bins) followed by a sharp jump in Low & RMS.
		if i >= 3 {
			var preRMS, preLow float64
			for k := i - 3; k < i; k++ {
				preRMS += profile[k].RMS
				preLow += profile[k].Low
			}
			preRMS /= 3.0
			preLow /= 3.0

			cur := profile[i]
			// Also check combined 1s landing energy in case drop straddles a boundary.
			landRMS := cur.RMS
			landLow := cur.Low
			if i+1 < len(profile) {
				landRMS = math.Max(landRMS, (cur.RMS+profile[i+1].RMS)/2.0)
				landLow = math.Max(landLow, (cur.Low+profile[i+1].Low)/2.0)
			}

			if preLow < 0.45 && preRMS < 0.55 &&
				landLow >= 0.55 &&
				(landLow-preLow) >= 0.28 &&
				(landRMS-preRMS) >= 0.22 {
				if cur.TimeMs-lastDrop >= debounceMs {
					drops = append(drops, cur.TimeMs)
					lastDrop = cur.TimeMs
				}
			}
		}

		// Check for breakdowns: sustained drop (>= 2 bins = 1s) in Low and RMS after energetic section.
		if i >= 2 && i+1 < len(profile) && runningPeak >= 0.55 {
			prevEnergy := math.Max(profile[i-1].RMS, profile[i-2].RMS)
			curLowAvg := (profile[i].Low + profile[i+1].Low) / 2.0
			curRMSAvg := (profile[i].RMS + profile[i+1].RMS) / 2.0
			if prevEnergy >= 0.50 && curRMSAvg <= 0.35 && curLowAvg <= 0.30 {
				if profile[i].TimeMs-lastBreak >= debounceMs {
					breakdowns = append(breakdowns, profile[i].TimeMs)
					lastBreak = profile[i].TimeMs
				}
			}
		}
	}
	return drops, breakdowns
}

func estimateTempoAndBeats(full, low []float32, sampleRate, durationMs int) (float64, []int) {
	winSamples := max(1, (sampleRate*onsetWinMs)/1000)
	hopSamples := max(1, (sampleRate*onsetHopMs)/1000)
	if len(full) < winSamples+hopSamples {
		return 120.0, []int{}
	}

	numFrames := (len(full)-winSamples)/hopSamples + 1
	energies := make([]float64, numFrames)
	for f := 0; f < numFrames; f++ {
		start := f * hopSamples
		var sumF, sumL float64
		for i := start; i < start+winSamples; i++ {
			v := float64(full[i])
			l := float64(low[i])
			sumF += v * v
			sumL += l * l
		}
		// Weight low band alongside full band so kick transients stand out clearly.
		rmsF := math.Sqrt(sumF / float64(winSamples))
		rmsL := math.Sqrt(sumL / float64(winSamples))
		energies[f] = 0.4*rmsF + 0.6*rmsL
	}

	// Half-wave rectified onset energy flux.
	onset := make([]float64, numFrames)
	var onsetEnergySum float64
	for f := 1; f < numFrames; f++ {
		delta := energies[f] - energies[f-1]
		if delta > 0 {
			onset[f] = delta
			onsetEnergySum += delta
		}
	}
	if onsetEnergySum <= 1e-9 {
		return 120.0, buildBeatGrid(120.0, 0, durationMs)
	}

	hopSec := float64(hopSamples) / float64(sampleRate)
	minLag := max(1, int(math.Floor(60.0/(maxBPM*hopSec))))
	maxLag := min(numFrames/2, int(math.Ceil(60.0/(minBPM*hopSec))))
	if maxLag <= minLag {
		return 120.0, buildBeatGrid(120.0, 0, durationMs)
	}

	// Normalized autocorrelation over lags covering 70..180 BPM.
	acf := make([]float64, maxLag+2)
	for lag := max(1, minLag-1); lag <= min(numFrames-1, maxLag+1); lag++ {
		var sum float64
		count := numFrames - lag
		for i := 0; i < count; i++ {
			sum += onset[i] * onset[i+lag]
		}
		if count > 0 {
			acf[lag] = sum / float64(count)
		}
	}

	bestLag := minLag
	bestScore := -1.0
	for lag := minLag; lag <= maxLag; lag++ {
		if acf[lag] > bestScore {
			bestScore = acf[lag]
			bestLag = lag
		}
	}
	if bestScore <= 0 {
		return 120.0, buildBeatGrid(120.0, 0, durationMs)
	}

	// Resolve octave ambiguity toward 95..155 BPM when harmonic lags are nearly tied.
	bestBPM := lagToBPM(float64(bestLag), hopSec)
	if bestBPM < 95.0 || bestBPM > 155.0 {
		candidates := []int{bestLag / 2, (bestLag + 1) / 2, bestLag * 2}
		for _, cLag := range candidates {
			if cLag < minLag || cLag > maxLag {
				continue
			}
			cBPM := lagToBPM(float64(cLag), hopSec)
			if cBPM >= 95.0 && cBPM <= 155.0 && acf[cLag] >= 0.85*bestScore {
				bestLag = cLag
				bestScore = acf[cLag]
				break
			}
		}
	}

	// Parabolic interpolation around bestLag for sub-frame BPM accuracy.
	interpLag := float64(bestLag)
	if bestLag > minLag && bestLag < maxLag {
		y0, y1, y2 := acf[bestLag-1], acf[bestLag], acf[bestLag+1]
		denom := 2.0 * (y0 - 2.0*y1 + y2)
		if math.Abs(denom) > 1e-12 {
			shift := (y0 - y2) / denom
			if shift > -0.6 && shift < 0.6 {
				interpLag += shift
			}
		}
	}

	// Also evaluate small fractional BPM grid around the interpolated estimate using comb alignment
	// so non-integer-frame tempos like 128 BPM (46.875 frames @ 10 ms) lock tightly.
	approxBPM := clampBPM(lagToBPM(interpLag, hopSec))
	refinedBPM := refineBPMComb(onset, hopSec, approxBPM)
	bpm := math.Round(refinedBPM*10.0) / 10.0

	phaseMs := bestBeatPhaseMs(onset, hopSec, bpm, durationMs)
	beats := buildBeatGrid(bpm, phaseMs, durationMs)
	return bpm, beats
}

func lagToBPM(lag float64, hopSec float64) float64 {
	if lag <= 0 || hopSec <= 0 {
		return 120.0
	}
	return 60.0 / (lag * hopSec)
}

func clampBPM(bpm float64) float64 {
	if bpm < minBPM {
		return minBPM
	}
	if bpm > maxBPM {
		return maxBPM
	}
	return bpm
}

func refineBPMComb(onset []float64, hopSec, approxBPM float64) float64 {
	bestBPM := approxBPM
	bestScore := -1.0
	lowBPM := math.Max(minBPM, approxBPM-4.0)
	highBPM := math.Min(maxBPM, approxBPM+4.0)

	for cand := lowBPM; cand <= highBPM; cand += 0.25 {
		periodFrames := (60.0 / cand) / hopSec
		if periodFrames < 2 {
			continue
		}
		// Test phases in coarse 2-frame steps to find best comb alignment for this candidate BPM.
		maxPhase := int(math.Ceil(periodFrames))
		for p := 0; p < maxPhase; p++ {
			var score float64
			var hits int
			for pos := float64(p); int(math.Round(pos)) < len(onset); pos += periodFrames {
				idx := int(math.Round(pos))
				// Small +/-1 frame tolerance around grid beat.
				local := onset[idx]
				if idx > 0 && onset[idx-1] > local {
					local = onset[idx-1]
				}
				if idx+1 < len(onset) && onset[idx+1] > local {
					local = onset[idx+1]
				}
				score += local
				hits++
			}
			if hits > 0 {
				score /= float64(hits)
				if score > bestScore {
					bestScore = score
					bestBPM = cand
				}
			}
		}
	}
	return bestBPM
}

func bestBeatPhaseMs(onset []float64, hopSec, bpm float64, durationMs int) int {
	beatMs := 60000.0 / bpm
	stepMs := 10
	bestPhase := 0
	bestScore := -1.0

	limit := int(math.Ceil(beatMs))
	for phase := 0; phase < limit; phase += stepMs {
		var score float64
		for t := float64(phase); int(math.Round(t)) < durationMs; t += beatMs {
			idx := int(math.Round((t / 1000.0) / hopSec))
			if idx < 0 || idx >= len(onset) {
				continue
			}
			peak := onset[idx]
			if idx > 0 && onset[idx-1] > peak {
				peak = onset[idx-1]
			}
			if idx+1 < len(onset) && onset[idx+1] > peak {
				peak = onset[idx+1]
			}
			score += peak
		}
		if score > bestScore {
			bestScore = score
			bestPhase = phase
		}
	}
	return bestPhase
}

func buildBeatGrid(bpm float64, phaseMs, durationMs int) []int {
	if bpm <= 0 || durationMs <= 0 {
		return []int{}
	}
	beatMs := 60000.0 / bpm
	beats := make([]int, 0, int(float64(durationMs)/beatMs)+2)
	for t := float64(phaseMs); int(math.Round(t)) < durationMs; t += beatMs {
		beats = append(beats, int(math.Round(t)))
	}
	return beats
}

// FormatForPrompt formats an Analysis into a compact, readable summary
// suitable for LLM Song-to-Timeline prompts.
func FormatForPrompt(a Analysis) string {
	var b strings.Builder
	totalBeats := float64(a.DurationMs) * a.BPM / 60000.0
	fmt.Fprintf(&b, "AUDIO ANALYSIS:\n")
	fmt.Fprintf(&b, "- Duration: %d ms (%.1f s), Estimated BPM: %.1f, Total Beats: %.1f\n",
		a.DurationMs, float64(a.DurationMs)/1000.0, a.BPM, totalBeats)
	if len(a.BeatTimestampsMs) > 0 {
		fmt.Fprintf(&b, "- First beat at %d ms; %d beats detected\n", a.BeatTimestampsMs[0], len(a.BeatTimestampsMs))
	}
	if len(a.BreakdownsMs) > 0 {
		fmt.Fprintf(&b, "- Detected breakdowns (ms): %v\n", a.BreakdownsMs)
	}
	if len(a.DropsMs) > 0 {
		fmt.Fprintf(&b, "- Detected drops (ms): %v\n", a.DropsMs)
	}
	if len(a.EnergyProfile) > 0 {
		b.WriteString("- 500ms Energy Timeline (time_ms [beat]: rms / low / high):\n")
		// Keep prompt compact on very long songs by coalescing step stride above 240 points.
		stride := 1
		if len(a.EnergyProfile) > 240 {
			stride = (len(a.EnergyProfile) + 239) / 240
		}
		for i := 0; i < len(a.EnergyProfile); i += stride {
			pt := a.EnergyProfile[i]
			beat := float64(pt.TimeMs) * a.BPM / 60000.0
			fmt.Fprintf(&b, "  %6dms [b%.1f]: rms=%.2f low=%.2f high=%.2f\n",
				pt.TimeMs, beat, pt.RMS, pt.Low, pt.High)
		}
	}
	return b.String()
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func round3(v float64) float64 {
	return math.Round(v*1000.0) / 1000.0
}

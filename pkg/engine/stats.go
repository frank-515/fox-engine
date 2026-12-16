package engine

// frameHistory is how many frames the FPS curve keeps.
const frameHistory = 120

// FrameStats records per-frame timings. The debug overlay reads it; nothing in
// the engine branches on it, so an unused FrameStats costs nothing.
type FrameStats struct {
	// FPS is a smoothed frames-per-second estimate.
	FPS float64
	// FixedMS is the time spent in FixedUpdate this frame.
	FixedMS float64
	// UpdateMS is the time spent in Update this frame.
	UpdateMS float64
	// DrawMS is the time spent in module Draw calls this frame.
	DrawMS float64
	// PresentMS is the time spent blitting the canvas to the window.
	PresentMS float64
	// Steps is how many fixed steps ran this frame.
	Steps int
	// TotalSteps counts fixed steps since start.
	TotalSteps int64

	history [frameHistory]float32
	cursor  int
}

// minSampleDelta is the smallest frame delta treated as real. Ebiten can call
// Update several times within microseconds while it is starting up; folding
// those into the smoothed estimate poisons it for hundreds of frames (a capture
// once reported 247000 FPS). Nothing sane renders faster than 1000 FPS.
const minSampleDelta = 1e-3

// Record folds one frame's real delta into the FPS estimate and the curve.
func (f *FrameStats) Record(rawDelta float64) {
	if rawDelta < minSampleDelta {
		return
	}
	inst := 1.0 / rawDelta
	if f.FPS == 0 {
		f.FPS = inst
	} else {
		f.FPS = f.FPS*0.9 + inst*0.1
	}
	f.history[f.cursor] = float32(inst)
	f.cursor = (f.cursor + 1) % frameHistory
}

// History returns the FPS samples of the last 120 frames, oldest first.
func (f *FrameStats) History() []float32 {
	out := make([]float32, 0, frameHistory)
	for i := 0; i < frameHistory; i++ {
		out = append(out, f.history[(f.cursor+i)%frameHistory])
	}
	return out
}

// HistoryPeak returns the highest sample in the current window, which is what
// a sparkline needs for its vertical scale.
func (f *FrameStats) HistoryPeak() float32 {
	var peak float32
	for _, v := range f.history {
		if v > peak {
			peak = v
		}
	}
	return peak
}

package main

// Percentages relative to the selected factory preset. No vehicle controls.
// Only synthesis is affected; speed/gear mapping and output ceilings remain unchanged.
type tuning struct {
	Bass       int `json:"bass"`
	Clarity    int `json:"clarity"`
	Pops       int `json:"pops"`
	Tail       int `json:"tail"`
	Turbo      int `json:"turbo"`
	Intake     int `json:"intake"`
	GearWhine  int `json:"gear_whine"`
	Mechanical int `json:"mechanical"`
	Shift      int `json:"shift"`
}

func defaultTuning() tuning { return tuning{100, 100, 100, 100, 100, 100, 100, 100, 100} }
func (t tuning) valid() bool {
	for _, v := range []int{t.Bass, t.Clarity, t.Pops, t.Turbo, t.Intake, t.GearWhine, t.Mechanical} {
		if v < 0 || v > 150 {
			return false
		}
	}
	return t.Tail >= 50 && t.Tail <= 150 && t.Shift >= 50 && t.Shift <= 150
}
func pct(v int) float64 { return float64(v) / 100 }
func tunedVoice(tb timbre, t tuning, seed uint32) *sportVoice {
	if !t.valid() {
		t = defaultTuning()
	}
	bass, clarity, pop := pct(t.Bass), pct(t.Clarity), pct(t.Pops)
	tb.WBass *= bass
	tb.WRumble *= bass
	tb.Crank3 *= bass
	tb.Raw15 *= clarity
	tb.Raw20 *= clarity
	tb.Raw40 *= clarity
	tb.H3 *= clarity
	tb.H4 *= clarity
	tb.H6 *= clarity
	tb.RaspW *= clarity
	tb.PulseW *= clarity
	tb.PopW *= pop
	tb.PopDuck *= clamp(pop, 0, 1)
	tb.TickW *= pct(t.Mechanical)
	e := newSportVoiceTuned(tb, seed)
	e.mix = t
	return e
}

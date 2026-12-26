package rules

// Volume is how loud speakers and headphones may get, in percent of full volume; 100 is no limit.
// Android has the same in VolumeLimits.kt.
type Volume struct {
	Speaker    int `json:"speaker"`
	Headphones int `json:"headphones"`
}

// Volume is what the policies want, or nil without a limit.
func (c *Child) Volume() *Volume {
	v := Volume{c.Int("device.volume_speaker_max", 100), c.Int("device.volume_headphones_max", 100)}
	if v.Speaker >= 100 && v.Headphones >= 100 {
		return nil
	}
	return &v
}

// For is the limit of one of both, 0 to 100.
func (v Volume) For(headphones bool) int {
	if headphones {
		return min(max(v.Headphones, 0), 100)
	}
	return min(max(v.Speaker, 0), 100)
}

// Highest is the same, 0 to 1.
func (v Volume) Highest(headphones bool) float32 { return float32(v.For(headphones)) / 100 }

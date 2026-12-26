package soloist

// Sound is what is done to the program's audio on its way to the speakers.
type Sound struct {
	// Gains is the equalizer's, in dB, one for each of eq.BandFrequencies;
	// none is flat.
	Gains []float64
	Mono  bool
}

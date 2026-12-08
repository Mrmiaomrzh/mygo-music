package app

import "testing"

// TestLoudnessSettingsFromTheOldOnes checks that the two settings that
// evening out loudness had before become the three switches it has now.
func TestLoudnessSettingsFromTheOldOnes(t *testing.T) {
	for _, tc := range []struct {
		name string
		json string
		src  bool
		an   bool
		auto bool
	}{
		{"defaults", "{}", true, true, false},
		{"off", `{"normalize":false}`, false, false, false},
		{"source", `{"normalize":true,"loudness":"source"}`, true, false, false},
		{"analyze", `{"normalize":true,"loudness":"analyze"}`, false, true, false},
		{"hybrid", `{"normalize":true,"loudness":"hybrid"}`, true, true, false},
		{"new switches", `{"sourceGain":false,"analyzeLoudness":false,"autoGain":true}`, false, false, true},
		{"new switches win", `{"normalize":true,"loudness":"hybrid","sourceGain":false,"autoGain":true}`, false, true, true},
	} {
		s := readSettings([]byte(tc.json))
		if s.SourceGain != tc.src || s.AnalyzeLoudness != tc.an || s.AutoGain != tc.auto {
			t.Errorf("%s: %v %v %v, want %v %v %v", tc.name, s.SourceGain, s.AnalyzeLoudness, s.AutoGain, tc.src, tc.an, tc.auto)
		}
	}
}

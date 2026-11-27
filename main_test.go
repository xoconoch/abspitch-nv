package main

import "testing"

func TestTrackNeighborSimilarity(t *testing.T) {
	calibrated := 0.83
	tests := []struct {
		name string
		t    trackNeighbor
		want float64
	}{
		{
			name: "prefers calibrated similarity",
			t:    trackNeighbor{Distance: 0.9, Similarity: &calibrated},
			want: 0.83,
		},
		{
			name: "falls back to distance",
			t:    trackNeighbor{Distance: 0.25},
			want: 0.75,
		},
		{
			name: "zero calibrated similarity is not treated as missing",
			t:    trackNeighbor{Distance: 0.9, Similarity: float64Ptr(0)},
			want: 0,
		},
		{
			name: "clamps legacy values",
			t:    trackNeighbor{Distance: -0.5},
			want: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.t.similarity(); got != tt.want {
				t.Fatalf("similarity() = %v, want %v", got, tt.want)
			}
		})
	}
}

func float64Ptr(v float64) *float64 { return &v }

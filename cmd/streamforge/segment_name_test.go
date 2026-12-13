package main

import (
	"math"
	"testing"
)

func TestPaddedName(t *testing.T) {
	tests := []struct {
		name  string
		input uint64
		want  string
	}{
		{
			name:  "zero",
			input: 0,
			want:  "00000000000000000000",
		},
		{
			name:  "small offset",
			input: 42,
			want:  "00000000000000000042",
		},
		{
			name:  "large offset",
			input: 123456,
			want:  "00000000000000123456",
		},
		{
			name:  "maximum uint64",
			input: math.MaxUint64,
			want:  "18446744073709551615",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PaddedName(tt.input)

			if got != tt.want {
				t.Errorf("PaddedName(%d) = %q, want %q",
					tt.input, got, tt.want)
			}
		})
	}
}

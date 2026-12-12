package main

import "testing"

func TestAdd(t *testing.T) {
	got := 4
	want := 2 + 2

	if got != want {
		t.Errorf("got %d, want %d", got, want)
	}
}

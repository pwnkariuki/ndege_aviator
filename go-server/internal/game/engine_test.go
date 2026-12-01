package game

import (
	"math"
	"testing"
)

func TestCrashPointWithinBounds(t *testing.T) {
	for i := 0; i < 5000; i++ {
		crash := GenerateCrashPoint()
		if crash < 1.01 || crash > 30 {
			t.Fatalf("crash point out of range: %f", crash)
		}
		rounded := math.Round(crash * 100)
		if math.Abs(crash*100-rounded) > 1e-6 {
			t.Fatalf("crash point not 2dp: %f", crash)
		}
	}
}

func TestCrashPointDistribution(t *testing.T) {
	early := 0
	for i := 0; i < 5000; i++ {
		if GenerateCrashPoint() < 2 {
			early++
		}
	}
	if rate := float64(early) / 5000; rate < 0.4 || rate > 0.65 {
		t.Fatalf("unexpected early crash rate: %f", rate)
	}
}

func TestMultiplierGrows(t *testing.T) {
	if multiplierAt(0) != 1 {
		t.Fatalf("multiplier at 0 should be 1")
	}
	if multiplierAt(1000) < multiplierAt(0) {
		t.Fatalf("multiplier should grow")
	}
	if multiplierAt(5000) <= multiplierAt(1000) {
		t.Fatalf("multiplier should grow over time")
	}
	if multiplierAt(30000) <= 20 {
		t.Fatalf("multiplier should be high enough at 30s")
	}
}

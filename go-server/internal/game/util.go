package game

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"
)

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func randomUnit() float64 {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 0.5
	}
	value := float64(binary.BigEndian.Uint32(buf[:])) / 4294967296.0
	if value < 1e-8 {
		value = 1e-8
	}
	return value
}

func GenerateCrashPoint() float64 {
	raw := math.Pow(randomUnit(), -1/1.35)
	if raw > 30 {
		raw = 30
	}
	if raw < 1.01 {
		raw = 1.01
	}
	return round2(raw)
}

func multiplierAt(elapsedMS int64) float64 {
	return round2(math.Exp(float64(elapsedMS) * 0.00015))
}

func randomHex(bytes int) string {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())[:bytes*2]
	}
	return fmt.Sprintf("%x", buf)
}

func RoundID() string {
	return fmt.Sprintf("AV-%s-%s", time.Now().Format("20060102"), strings.ToUpper(randomHex(3)))
}

func Reference(prefix string) string {
	return fmt.Sprintf("%s-%s-%s", prefix, strings.ToUpper(strconvBase36(time.Now().UnixNano())), strings.ToUpper(randomHex(4)))
}

func strconvBase36(value int64) string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append(digits, alphabet[value%36])
		value /= 36
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}

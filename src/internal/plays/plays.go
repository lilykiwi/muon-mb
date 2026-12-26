// Package plays counts what's listened to in muon, in tenths of a track.
package plays

import (
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"muon/internal/library"
)

// Meter follows one play of one track. a tenth counts as soon as it's been heard,
// so skipping off or shutting down loses nothing.
type Meter struct {
	Length   float64 // seconds
	heard    float64
	counted  int // tenths already handed out
	position float64
	at       time.Time
}

// Jumped forgets where playback was, so a seek isn't counted as listening.
func (m *Meter) Jumped() { m.at = time.Time{} }

// Sample takes where playback is now, and returns how many new tenths were earned.
func (m *Meter) Sample(position float64, playing bool, now time.Time) int {
	moved := position - m.position
	// it can't have played more than the time that's gone by
	if playing && !m.at.IsZero() && moved > 0 && moved <= now.Sub(m.at).Seconds()+0.3 {
		m.heard += moved
	}
	m.position, m.at = position, now
	if m.Length <= 0 {
		return 0
	}
	// to the nearest tenth, so crossfading off the last seconds is still a whole play
	earned := int(math.Round(m.heard/m.Length*10)) - m.counted
	m.counted += earned
	return earned
}

// Track is one song's count, found the same way tauon's stats are.
type Track struct {
	Artist   string  `json:"artist"`
	Title    string  `json:"title"`
	Filename string  `json:"filename"`
	Plays    float64 `json:"plays"` // like 5.2
}

// Book is the file the counts are kept in.
type Book struct {
	Path string
	mu   sync.Mutex
}

// All reads every count. a file that isn't there yet is just empty.
func (b *Book) All() (map[[3]string]float64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[[3]string]float64{}
	var list []Track
	if err := library.ReadJSON(b.Path, &list); err != nil {
		return out, err
	}
	for _, t := range list {
		out[[3]string{t.Artist, t.Title, t.Filename}] = t.Plays
	}
	return out, nil
}

// Add puts tenths on a song and returns its new count. a file that can't be
// read is left alone rather than written over.
func (b *Book) Add(artist, title, filename string, tenths int) (float64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var list []Track
	if err := library.ReadJSON(b.Path, &list); err != nil {
		return 0, err
	}
	i := 0
	for i < len(list) && (list[i].Artist != artist || list[i].Title != title || list[i].Filename != filename) {
		i++
	}
	if i == len(list) {
		list = append(list, Track{Artist: artist, Title: title, Filename: filename})
	}
	list[i].Plays = math.Round(list[i].Plays*10+float64(tenths)) / 10
	if err := os.MkdirAll(filepath.Dir(b.Path), 0o755); err != nil {
		return 0, err
	}
	return list[i].Plays, library.WriteJSON(b.Path, list)
}

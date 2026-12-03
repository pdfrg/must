package widgets

import (
	"testing"

	"github.com/pdfrg/must/internal/models"
)

func TestAlbumIsMultiDiscUsesAlbumArtist(t *testing.T) {
	mk := func(artist string, disc, track int) models.Track {
		return models.Track{
			Artist:      artist,
			AlbumArtist: "Various Artists",
			Album:       "Concert Album",
			DiscNum:     disc,
			TrackNum:    track,
		}
	}
	p := Playlist{tracks: []models.Track{
		mk("Artist A", 1, 1),
		mk("Artist B", 1, 2),
		mk("Artist C", 1, 3),
		mk("Artist A", 2, 1),
	}}

	multi := p.albumIsMultiDisc()
	for _, tr := range p.tracks {
		if !multi[albumKey(tr)] {
			t.Errorf("track by %q (disc %d) not detected as multi-disc", tr.Artist, tr.DiscNum)
		}
	}

	// A disc 1 track whose artist never appears on disc 2 still gets a prefix.
	got := formatTrackNum(p.tracks[1], 1, multi[albumKey(p.tracks[1])])
	if got != "1/2" {
		t.Errorf("formatTrackNum = %q, want %q", got, "1/2")
	}
}

func TestAlbumIsMultiDiscSingleDisc(t *testing.T) {
	p := Playlist{tracks: []models.Track{
		{Artist: "A", AlbumArtist: "A", Album: "X", DiscNum: 1, TrackNum: 1},
		{Artist: "A", AlbumArtist: "A", Album: "X", DiscNum: 1, TrackNum: 2},
	}}
	if p.albumIsMultiDisc()[albumKey(p.tracks[0])] {
		t.Error("single-disc album should not be flagged multi-disc")
	}
}

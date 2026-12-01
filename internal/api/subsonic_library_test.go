package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

func TestGetMusicFoldersParsesNumericIDs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"subsonic-response": {
				"status": "ok",
				"version": "1.16.1",
				"musicFolders": {
					"musicFolder": [
						{"id": 1, "name": "Music"},
						{"id": 2, "name": "Playlists"}
					]
				}
			}
		}`))
	}))
	defer srv.Close()

	c, err := NewSubsonicClient(srv.URL, "u", "p", "Navidrome", "ND")
	if err != nil {
		t.Fatal(err)
	}
	folders, err := c.GetMusicFolders()
	if err != nil {
		t.Fatalf("GetMusicFolders: %v", err)
	}
	want := []MusicFolder{{ID: 1, Name: "Music"}, {ID: 2, Name: "Playlists"}}
	if !reflect.DeepEqual(folders, want) {
		t.Fatalf("folders = %#v, want %#v", folders, want)
	}
}

func TestFilteredSearchSendsRepeatedMusicFolderIDs(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{}}}`))
	}))
	defer srv.Close()

	c, err := NewSubsonicClient(srv.URL, "u", "p", "Navidrome", "ND")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Search3Filtered("q", 1, 2, 3, []int{1, 3}); err != nil {
		t.Fatalf("Search3Filtered: %v", err)
	}
	if got == nil {
		t.Fatal("no request received")
	}
	if ids := got["musicFolderId"]; !reflect.DeepEqual(ids, []string{"1", "3"}) {
		t.Fatalf("musicFolderId = %v, want [1 3]", ids)
	}
}

func TestFilteredArtistsOmitsMusicFolderIDWhenEmpty(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","artists":{"index":[]}}}`))
	}))
	defer srv.Close()

	c, err := NewSubsonicClient(srv.URL, "u", "p", "Navidrome", "ND")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetArtistsFiltered(nil); err != nil {
		t.Fatalf("GetArtistsFiltered: %v", err)
	}
	if got == nil {
		t.Fatal("no request received")
	}
	if _, ok := got["musicFolderId"]; ok {
		t.Fatalf("unexpected musicFolderId: %v", got["musicFolderId"])
	}
}

func TestGetAlbumList2PageFilteredPaginates(t *testing.T) {
	var offsets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		offsets = append(offsets, q.Get("offset"))
		if got := q["musicFolderId"]; !reflect.DeepEqual(got, []string{"2"}) {
			t.Errorf("musicFolderId = %v, want [2]", got)
		}
		page := 2
		if q.Get("offset") == "2" {
			page = 1
		}
		albums := ""
		for i := 0; i < page; i++ {
			if albums != "" {
				albums += ","
			}
			albums += fmt.Sprintf(`{"id":"a%d","name":"Album %d","artist":"Artist","songCount":1}`, i, i)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[` + albums + `]}}}`))
	}))
	defer srv.Close()

	c, err := NewSubsonicClient(srv.URL, "u", "p", "Navidrome", "ND")
	if err != nil {
		t.Fatal(err)
	}
	albums, err := c.GetAlbumList2PageFiltered("alphabeticalByName", 0, 2, []int{2})
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(albums) != 2 {
		t.Fatalf("first page len = %d, want 2", len(albums))
	}
	albums, err = c.GetAlbumList2PageFiltered("alphabeticalByName", 2, 2, []int{2})
	if err != nil {
		t.Fatalf("second page: %v", err)
	}
	if len(albums) != 1 {
		t.Fatalf("second page len = %d, want 1", len(albums))
	}
	if !reflect.DeepEqual(offsets, []string{"", "2"}) {
		t.Fatalf("offsets = %v, want [\"\" \"2\"]", offsets)
	}
}

func TestGetScanStatusParsesResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != "/rest/getScanStatus.view" {
			t.Errorf("path = %q, want /rest/getScanStatus.view", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"subsonic-response": {
				"status": "ok",
				"version": "1.16.1",
				"scanStatus": {
					"scanning": false,
					"count": 42,
					"lastScan": "2026-08-01T10:00:00Z"
				}
			}
		}`))
	}))
	defer srv.Close()

	c, err := NewSubsonicClient(srv.URL, "u", "p", "Navidrome", "ND")
	if err != nil {
		t.Fatal(err)
	}
	status, err := c.GetScanStatus()
	if err != nil {
		t.Fatalf("GetScanStatus: %v", err)
	}
	want := &ScanStatus{Scanning: false, Count: 42, LastScan: "2026-08-01T10:00:00Z"}
	if !reflect.DeepEqual(status, want) {
		t.Fatalf("status = %#v, want %#v", status, want)
	}
}

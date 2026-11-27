package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/metadata"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"nmft-plugin/sonicsimilarity"
)

const (
	configAPIUrl           = "apiUrl"
	defaultAPIUrl          = "http://localhost:8100"
	configMinSimilarity    = "minSimilarity"
	defaultMinSimilarity   = 0.5
	configMode             = "mode"
	defaultMode            = "hybrid"
	configArtistCap        = "artistCap"
	defaultArtistCap       = 0
	configDiversify        = "diversify"
	defaultDiversify       = false
	configDuplicateThresh  = "duplicateThreshold"
	defaultDuplicateThresh = 0.995
)

// Compile-time check that we implement necessary interfaces
var _ metadata.SimilarSongsByTrackProvider = (*nmftPlugin)(nil)
var _ metadata.SimilarArtistsProvider = (*nmftPlugin)(nil)
var _ sonicsimilarity.SonicSimilarity = (*nmftPlugin)(nil)

// ---- API Response Structs (from OpenAPI spec) ----

type trackNeighbor struct {
	SubsonicID string   `json:"subsonic_id"`
	Title      string   `json:"title"`
	AlbumName  string   `json:"album_name"`
	ArtistID   string   `json:"artist_id"`
	ArtistName string   `json:"artist_name"`
	Distance   float64  `json:"distance"`
	Similarity *float64 `json:"similarity,omitempty"`
}

// similarity prefers the calibrated field returned by current abspitch
// servers and falls back to the legacy distance interpretation.
func (t trackNeighbor) similarity() float64 {
	if t.Similarity != nil {
		return clamp01(*t.Similarity)
	}
	return clamp01(1 - t.Distance)
}

type artistNeighbor struct {
	ArtistID   string   `json:"artist_id"`
	Distance   float64  `json:"distance"`
	Similarity *float64 `json:"similarity,omitempty"`
}

type trackOut struct {
	SubsonicID string `json:"subsonic_id"`
	Title      string `json:"title"`
	AlbumName  string `json:"album_name"`
	ArtistID   string `json:"artist_id"`
	ArtistName string `json:"artist_name"`
}

type nmftPlugin struct{}

func init() {
	metadata.Register(&nmftPlugin{})
	sonicsimilarity.Register(&nmftPlugin{})
}

func getConfigString(key, defaultValue string) string {
	if value, ok := pdk.GetConfig(key); ok && value != "" {
		return value
	}
	return defaultValue
}

func getConfigFloat(key string, defaultValue float64) float64 {
	if value, ok := pdk.GetConfig(key); ok && value != "" {
		if val, err := strconv.ParseFloat(value, 64); err == nil {
			return val
		}
	}
	return defaultValue
}

func getConfigInt(key string, defaultValue int) int {
	if value, ok := pdk.GetConfig(key); ok && value != "" {
		if val, err := strconv.Atoi(value); err == nil {
			return val
		}
	}
	return defaultValue
}

func getConfigBool(key string, defaultValue bool) bool {
	if value, ok := pdk.GetConfig(key); ok && value != "" {
		if val, err := strconv.ParseBool(value); err == nil {
			return val
		}
	}
	return defaultValue
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func apiBase() string {
	return getConfigString(configAPIUrl, defaultAPIUrl)
}

// neighborQuery builds the shared query string for track similarity calls.
// It always sends the current knobs so that setting a value to zero disables
// the corresponding filter instead of falling back to the server default.
func neighborQuery(count int) url.Values {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(count))
	q.Set("deduplicate", "true")
	q.Set("mode", getConfigString(configMode, defaultMode))
	q.Set("min_similarity", strconv.FormatFloat(getConfigFloat(configMinSimilarity, defaultMinSimilarity), 'f', -1, 64))
	q.Set("artist_cap", strconv.Itoa(getConfigInt(configArtistCap, defaultArtistCap)))
	q.Set("duplicate_threshold", strconv.FormatFloat(getConfigFloat(configDuplicateThresh, defaultDuplicateThresh), 'f', -1, 64))
	q.Set("diversify", strconv.FormatBool(getConfigBool(configDiversify, defaultDiversify)))
	return q
}

func fetchLimit(count int) int {
	// Over-fetch so that similarity and duplicate filtering can still fill the
	// requested number of results.
	return count*2 + 10
}

func httpGetJSON(url string, dst any) error {
	pdk.Log(pdk.LogInfo, fmt.Sprintf("[Absolute Pitch] GET %s", url))
	resp, err := host.HTTPSend(host.HTTPRequest{
		Method: "GET",
		URL:    url,
		Headers: map[string]string{
			"Accept": "application/json",
		},
	})
	if err != nil {
		pdk.Log(pdk.LogError, fmt.Sprintf("[Absolute Pitch] HTTP request failed: %v", err))
		return err
	}
	if resp.StatusCode != 200 {
		errMsg := fmt.Sprintf("[Absolute Pitch] API returned status %d: %s", resp.StatusCode, resp.Body)
		pdk.Log(pdk.LogError, errMsg)
		return fmt.Errorf("%s", errMsg)
	}
	return json.Unmarshal(resp.Body, dst)
}

// ---- MetadataAgent Implementations ----

// GetSimilarSongsByTrack -> Subsonic getSimilarSongs
func (p *nmftPlugin) GetSimilarSongsByTrack(input metadata.SimilarSongsByTrackRequest) (*metadata.SimilarSongsResponse, error) {
	count := int(input.Count)
	if count <= 0 {
		count = 20
	}
	threshold := getConfigFloat(configMinSimilarity, defaultMinSimilarity)
	params := neighborQuery(fetchLimit(count))

	endpoint := fmt.Sprintf("%s/tracks/%s/neighbors?%s", apiBase(), url.PathEscape(input.ID), params.Encode())

	var apiResp []trackNeighbor
	if err := httpGetJSON(endpoint, &apiResp); err != nil {
		return &metadata.SimilarSongsResponse{Songs: []metadata.SongRef{}}, nil // Fail gracefully
	}

	songs := make([]metadata.SongRef, 0, count)
	for _, t := range apiResp {
		if t.similarity() < threshold {
			continue
		}
		songs = append(songs, metadata.SongRef{
			ID:     t.SubsonicID,
			Name:   t.Title,
			Artist: t.ArtistName,
			Album:  t.AlbumName,
		})
		if len(songs) >= count {
			break
		}
	}
	return &metadata.SimilarSongsResponse{Songs: songs}, nil
}

// GetSimilarArtists -> Subsonic getSimilarArtists
func (p *nmftPlugin) GetSimilarArtists(input metadata.SimilarArtistsRequest) (*metadata.SimilarArtistsResponse, error) {
	limit := int(input.Limit)
	if limit <= 0 {
		limit = 10
	}
	url := fmt.Sprintf("%s/artists/%s/neighbors?limit=%d", apiBase(), url.PathEscape(input.ID), limit)

	var apiResp []artistNeighbor
	if err := httpGetJSON(url, &apiResp); err != nil {
		return &metadata.SimilarArtistsResponse{Artists: []metadata.ArtistRef{}}, nil
	}

	artists := make([]metadata.ArtistRef, 0, len(apiResp))
	for _, a := range apiResp {
		artists = append(artists, metadata.ArtistRef{
			ID:   a.ArtistID,
			Name: "", // Left empty; host resolves name and other metadata from DB using ID
		})
	}
	return &metadata.SimilarArtistsResponse{Artists: artists}, nil
}

// ---- SonicSimilarity Implementations ----

func (p *nmftPlugin) GetSonicSimilarTracks(input sonicsimilarity.GetSonicSimilarTracksRequest) (sonicsimilarity.SonicSimilarityResponse, error) {
	if input.Song.ID == "" {
		return sonicsimilarity.SonicSimilarityResponse{}, fmt.Errorf("song.id is required")
	}

	count := int(input.Count)
	if count <= 0 {
		count = 10
	}
	threshold := getConfigFloat(configMinSimilarity, defaultMinSimilarity)
	params := neighborQuery(fetchLimit(count))

	endpoint := fmt.Sprintf("%s/tracks/%s/neighbors?%s", apiBase(), url.PathEscape(input.Song.ID), params.Encode())

	var apiResp []trackNeighbor
	if err := httpGetJSON(endpoint, &apiResp); err != nil {
		return sonicsimilarity.SonicSimilarityResponse{}, err
	}

	matches := make([]sonicsimilarity.SonicMatch, 0, count)
	for _, t := range apiResp {
		sim := t.similarity()
		if sim < threshold {
			continue
		}
		matches = append(matches, sonicsimilarity.SonicMatch{
			Song: metadata.SongRef{
				ID:     t.SubsonicID,
				Name:   t.Title,
				Artist: t.ArtistName,
				Album:  t.AlbumName,
			},
			Similarity: sim,
		})
		if len(matches) >= count {
			break
		}
	}

	return sonicsimilarity.SonicSimilarityResponse{Matches: matches}, nil
}

func (p *nmftPlugin) FindSonicPath(input sonicsimilarity.FindSonicPathRequest) (sonicsimilarity.SonicSimilarityResponse, error) {
	if input.StartSong.ID == "" || input.EndSong.ID == "" {
		return sonicsimilarity.SonicSimilarityResponse{}, fmt.Errorf("startSong.id and endSong.id are required")
	}

	url := fmt.Sprintf("%s/sonic-path?start=%s&end=%s", apiBase(), url.QueryEscape(input.StartSong.ID), url.QueryEscape(input.EndSong.ID))

	var apiResp []trackOut
	if err := httpGetJSON(url, &apiResp); err != nil {
		return sonicsimilarity.SonicSimilarityResponse{}, err
	}

	matches := make([]sonicsimilarity.SonicMatch, 0, len(apiResp))
	for i, t := range apiResp {
		// Assign a progressive similarity score from 1.0 down to 0.5 to preserve ordering
		similarity := 1.0
		if len(apiResp) > 1 {
			similarity = 1.0 - (float64(i)/float64(len(apiResp)-1))*0.5
		}
		matches = append(matches, sonicsimilarity.SonicMatch{
			Song: metadata.SongRef{
				ID:     t.SubsonicID,
				Name:   t.Title,
				Artist: t.ArtistName,
				Album:  t.AlbumName,
			},
			Similarity: similarity,
		})
	}

	return sonicsimilarity.SonicSimilarityResponse{Matches: matches}, nil
}

func main() {}

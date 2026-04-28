package speedtest

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// StreamingPlatformDef describes a streaming service and its quality tiers.
type StreamingPlatformDef struct {
	Name      string
	Host      string
	Qualities []struct {
		Label   string
		MinMbps float64
	}
}

// StreamingPlatforms is the list of services tested in streaming mode.
var StreamingPlatforms = []StreamingPlatformDef{
	{Name: "Netflix", Host: "www.netflix.com", Qualities: []struct {
		Label   string
		MinMbps float64
	}{
		{"4K Ultra HD", 25}, {"4K", 15}, {"1080p", 5}, {"720p", 3}, {"SD", 1},
	}},
	{Name: "YouTube", Host: "www.youtube.com", Qualities: []struct {
		Label   string
		MinMbps float64
	}{
		{"4K 60fps", 20}, {"4K", 15}, {"1080p 60fps", 8}, {"1080p", 5}, {"720p", 2.5}, {"480p", 1.1},
	}},
	{Name: "Disney+", Host: "www.disneyplus.com", Qualities: []struct {
		Label   string
		MinMbps float64
	}{
		{"4K HDR", 25}, {"4K", 15}, {"1080p", 5}, {"720p", 5},
	}},
	{Name: "Amazon Prime", Host: "www.primevideo.com", Qualities: []struct {
		Label   string
		MinMbps float64
	}{
		{"4K HDR", 25}, {"4K", 15}, {"1080p", 5}, {"SD", 1},
	}},
	{Name: "Apple TV+", Host: "tv.apple.com", Qualities: []struct {
		Label   string
		MinMbps float64
	}{
		{"4K HDR", 25}, {"4K", 15}, {"1080p", 8},
	}},
	{Name: "Twitch", Host: "www.twitch.tv", Qualities: []struct {
		Label   string
		MinMbps float64
	}{
		{"1080p 60fps", 6}, {"720p 60fps", 4.5}, {"480p", 2}, {"360p", 1},
	}},
	{Name: "Spotify", Host: "www.spotify.com", Qualities: []struct {
		Label   string
		MinMbps float64
	}{
		{"Lossless HiFi", 0.5}, {"Very High", 0.32}, {"High", 0.16},
	}},
}

type StreamingPlatformResult struct {
	Name    string  `json:"name"`
	Quality string  `json:"quality"`
	MinMbps float64 `json:"min_mbps"`
	Latency float64 `json:"latency_ms"`
	OK      bool    `json:"reachable"`
}

type StreamingResult struct {
	Timestamp time.Time                 `json:"timestamp"`
	Download  float64                   `json:"download_mbps"`
	Upload    float64                   `json:"upload_mbps"`
	Platforms []StreamingPlatformResult `json:"platforms"`
	ISP       string                    `json:"isp"`
	City      string                    `json:"city"`
	Country   string                    `json:"country"`
}

type StreamingTester struct {
	Progress chan Progress
	client   *http.Client
}

func NewStreaming() *StreamingTester {
	return &StreamingTester{
		Progress: make(chan Progress, 100),
		client:   &http.Client{Timeout: 120 * time.Second},
	}
}

func (t *StreamingTester) Run(ctx context.Context) (StreamingResult, error) {
	defer close(t.Progress)

	inner := &Tester{client: t.client, bbClient: t.client, Progress: make(chan Progress, 1)}
	t.Progress <- Progress{Phase: PhaseMeta}
	meta, _ := inner.getMeta(ctx)

	result := StreamingResult{
		Timestamp: time.Now(),
		ISP:       meta.ISP,
		City:      meta.City,
		Country:   meta.Country,
	}

	dl, err := t.measureDownload(ctx)
	if err != nil {
		return result, fmt.Errorf("download: %w", err)
	}
	result.Download = dl

	ul, _ := t.measureUpload(ctx)
	result.Upload = ul

	t.Progress <- Progress{Phase: PhasePlatforms, Percent: 0}
	result.Platforms = t.measurePlatforms(ctx, dl)
	t.Progress <- Progress{Phase: PhasePlatforms, Percent: 100}

	return result, nil
}

func (t *StreamingTester) measureDownload(ctx context.Context) (float64, error) {
	const (
		chunkSize = 10_000_000
		numChunks = 3
	)
	var speeds []float64
	for i := 0; i < numChunks; i++ {
		req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s?bytes=%d", downURL, chunkSize), nil)
		if err != nil {
			return 0, err
		}
		start := time.Now()
		resp, err := t.client.Do(req)
		if err != nil {
			return 0, err
		}
		n, err := io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if err != nil {
			return 0, err
		}
		speeds = append(speeds, float64(n)*8/time.Since(start).Seconds()/1e6)
		t.Progress <- Progress{Phase: PhaseDownload, Percent: float64(i+1) / numChunks * 100, Speed: avgOf(speeds)}
	}
	return avgOf(speeds), nil
}

func (t *StreamingTester) measureUpload(ctx context.Context) (float64, error) {
	const (
		chunkSize = 3_000_000
		numChunks = 3
	)
	data := make([]byte, chunkSize)
	rand.Read(data)
	var speeds []float64
	for i := 0; i < numChunks; i++ {
		req, err := http.NewRequestWithContext(ctx, "POST", upURL, bytes.NewReader(data))
		if err != nil {
			return 0, err
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		start := time.Now()
		resp, err := t.client.Do(req)
		if err != nil {
			return 0, err
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		speeds = append(speeds, float64(chunkSize)*8/time.Since(start).Seconds()/1e6)
		t.Progress <- Progress{Phase: PhaseUpload, Percent: float64(i+1) / numChunks * 100, Speed: avgOf(speeds)}
	}
	return avgOf(speeds), nil
}

func (t *StreamingTester) measurePlatforms(ctx context.Context, dlMbps float64) []StreamingPlatformResult {
	type res struct {
		idx int
		r   StreamingPlatformResult
	}
	ch := make(chan res, len(StreamingPlatforms))
	latClient := &http.Client{Timeout: 5 * time.Second}
	var wg sync.WaitGroup

	for i, p := range StreamingPlatforms {
		wg.Add(1)
		go func(idx int, def StreamingPlatformDef) {
			defer wg.Done()
			lat, ok := measureHostLatency(ctx, latClient, def.Host)
			quality, minMbps := bestQuality(def, dlMbps)
			ch <- res{idx, StreamingPlatformResult{
				Name: def.Name, Quality: quality, MinMbps: minMbps, Latency: lat, OK: ok,
			}}
		}(i, p)
	}
	go func() { wg.Wait(); close(ch) }()

	results := make([]StreamingPlatformResult, len(StreamingPlatforms))
	for r := range ch {
		results[r.idx] = r.r
	}
	return results
}

func bestQuality(def StreamingPlatformDef, dlMbps float64) (string, float64) {
	for _, q := range def.Qualities {
		if dlMbps >= q.MinMbps {
			return q.Label, q.MinMbps
		}
	}
	if len(def.Qualities) > 0 {
		last := def.Qualities[len(def.Qualities)-1]
		return last.Label + " (insufficient bandwidth)", last.MinMbps
	}
	return "Unknown", 0
}

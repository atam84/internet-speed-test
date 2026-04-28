package speedtest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"time"
)

const (
	baseURL = "https://speed.cloudflare.com"
	metaURL = "http://ip-api.com/json"
	downURL = baseURL + "/__down"
	upURL   = baseURL + "/__up"
)

// Shared phase names used by all testers.
const (
	PhaseServers   Phase = "servers"
	PhasePlatforms Phase = "platforms"
)

type Phase = string

const (
	PhaseMeta        Phase = "meta"
	PhasePing        Phase = "ping"
	PhaseDNS         Phase = "dns"
	PhaseDownload    Phase = "download"
	PhaseUpload      Phase = "upload"
	PhaseBufferbloat Phase = "bufferbloat"
)

type Progress struct {
	Phase   Phase
	Percent float64
	Speed   float64 // ms for ping/bufferbloat, Mbps for download/upload
}

type DNSResult struct {
	System     float64 `json:"system_ms"`
	Cloudflare float64 `json:"cloudflare_ms"`
	Google     float64 `json:"google_ms"`
}

// GradeCause explains why a specific metric is pulling the overall grade down.
type GradeCause struct {
	Metric string `json:"metric"`
	Value  string `json:"value"`
	Grade  string `json:"grade"`
	Reason string `json:"reason"`
}

type Result struct {
	Timestamp   time.Time    `json:"timestamp"`
	Ping        float64      `json:"ping_ms"`
	Jitter      float64      `json:"jitter_ms"`
	PacketLoss  float64      `json:"packet_loss_pct"`
	Download    float64      `json:"download_mbps"`
	Upload      float64      `json:"upload_mbps"`
	Bufferbloat float64      `json:"bufferbloat_ms"`
	DNS         DNSResult    `json:"dns"`
	Grade       string       `json:"grade"`
	Causes      []GradeCause `json:"grade_causes"`
	ISP         string       `json:"isp"`
	City        string       `json:"city"`
	Country     string       `json:"country"`
}

type Tester struct {
	Progress chan Progress
	client   *http.Client
	bbClient *http.Client // long-lived client for bufferbloat background download
}

func New() *Tester {
	return &Tester{
		Progress: make(chan Progress, 50),
		client:   &http.Client{Timeout: 120 * time.Second},
		bbClient: &http.Client{Timeout: 30 * time.Second},
	}
}

type cfMeta struct {
	ISP     string `json:"isp"`
	City    string `json:"city"`
	Country string `json:"country"`
}

func (t *Tester) getMeta(ctx context.Context) (cfMeta, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", metaURL, nil)
	if err != nil {
		return cfMeta{}, err
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return cfMeta{}, err
	}
	defer resp.Body.Close()
	var meta cfMeta
	json.NewDecoder(resp.Body).Decode(&meta)
	return meta, nil
}

func (t *Tester) Run(ctx context.Context) (Result, error) {
	defer close(t.Progress)

	t.Progress <- Progress{Phase: PhaseMeta}
	meta, _ := t.getMeta(ctx)

	result := Result{
		Timestamp: time.Now(),
		ISP:       meta.ISP,
		City:      meta.City,
		Country:   meta.Country,
	}

	ping, jitter, loss, err := t.measurePing(ctx)
	if err != nil {
		return result, fmt.Errorf("ping: %w", err)
	}
	result.Ping = ping
	result.Jitter = jitter
	result.PacketLoss = loss

	dns, err := t.measureDNS(ctx)
	if err == nil {
		result.DNS = dns
	}

	dl, err := t.measureDownload(ctx)
	if err != nil {
		return result, fmt.Errorf("download: %w", err)
	}
	result.Download = dl

	ul, err := t.measureUpload(ctx)
	if err != nil {
		return result, fmt.Errorf("upload: %w", err)
	}
	result.Upload = ul

	bb, err := t.measureBufferbloat(ctx, ping)
	if err == nil {
		result.Bufferbloat = bb
	}

	result.Grade = computeGrade(result)
	result.Causes = GradeCauses(result)
	return result, nil
}

func (t *Tester) measurePing(ctx context.Context) (ping, jitter, loss float64, err error) {
	const rounds = 20
	pingClient := &http.Client{Timeout: 3 * time.Second}
	var samples []float64
	var failed int

	for i := 0; i < rounds; i++ {
		req, e := http.NewRequestWithContext(ctx, "GET", downURL+"?bytes=0", nil)
		if e != nil {
			return 0, 0, 0, e
		}
		start := time.Now()
		resp, e := pingClient.Do(req)
		if e != nil {
			failed++
			t.Progress <- Progress{Phase: PhasePing, Percent: float64(i+1) / rounds * 100, Speed: avgOf(samples)}
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		ms := float64(time.Since(start).Microseconds()) / 1000.0
		samples = append(samples, ms)

		t.Progress <- Progress{Phase: PhasePing, Percent: float64(i+1) / rounds * 100, Speed: avgOf(samples)}

		if i < rounds-1 {
			select {
			case <-ctx.Done():
				return 0, 0, 0, ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
	}

	return avgOf(samples), stddev(samples), float64(failed) / rounds * 100, nil
}

func (t *Tester) measureDNS(ctx context.Context) (DNSResult, error) {
	var result DNSResult

	servers := []struct {
		addr string
		dest *float64
	}{
		{"", &result.System},
		{"1.1.1.1:53", &result.Cloudflare},
		{"8.8.8.8:53", &result.Google},
	}

	for i, s := range servers {
		ms, _ := dnsLookup(ctx, s.addr, "cloudflare.com")
		*s.dest = ms
		t.Progress <- Progress{Phase: PhaseDNS, Percent: float64(i+1) / float64(len(servers)) * 100}
	}

	return result, nil
}

func dnsLookup(ctx context.Context, server, host string) (float64, error) {
	var r *net.Resolver
	if server == "" {
		r = net.DefaultResolver
	} else {
		r = &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "udp", server)
			},
		}
	}
	start := time.Now()
	_, err := r.LookupHost(ctx, host)
	return float64(time.Since(start).Microseconds()) / 1000.0, err
}

func (t *Tester) measureDownload(ctx context.Context) (float64, error) {
	const (
		chunkSize = 5_000_000
		numChunks = 5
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

func (t *Tester) measureUpload(ctx context.Context) (float64, error) {
	const (
		chunkSize = 3_000_000
		numChunks = 5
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

func (t *Tester) measureBufferbloat(ctx context.Context, baseline float64) (float64, error) {
	dlCtx, dlCancel := context.WithCancel(ctx)
	defer dlCancel()

	// Saturate the download link in the background
	go func() {
		req, err := http.NewRequestWithContext(dlCtx, "GET", downURL+"?bytes=100000000", nil)
		if err != nil {
			return
		}
		resp, err := t.bbClient.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		io.Copy(io.Discard, resp.Body)
	}()

	time.Sleep(400 * time.Millisecond) // let download ramp up

	const rounds = 12
	pingClient := &http.Client{Timeout: 5 * time.Second}
	var samples []float64

	for i := 0; i < rounds; i++ {
		req, err := http.NewRequestWithContext(ctx, "GET", downURL+"?bytes=0", nil)
		if err != nil {
			return 0, err
		}
		start := time.Now()
		resp, err := pingClient.Do(req)
		if err != nil {
			t.Progress <- Progress{Phase: PhaseBufferbloat, Percent: float64(i+1) / rounds * 100}
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		ms := float64(time.Since(start).Microseconds()) / 1000.0
		samples = append(samples, ms)
		t.Progress <- Progress{Phase: PhaseBufferbloat, Percent: float64(i+1) / rounds * 100, Speed: avgOf(samples)}

		if i < rounds-1 {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}

	dlCancel()
	increase := avgOf(samples) - baseline
	if increase < 0 {
		increase = 0
	}
	return increase, nil
}

// computeGrade returns an overall A–F grade based on ping, jitter, packet loss, and bufferbloat.
func computeGrade(r Result) string {
	scores := []int{
		gradeByThresholds(r.Ping, 20, 50, 100, 200),
		gradeByThresholds(r.Jitter, 5, 15, 30, 50),
		gradePacketLoss(r.PacketLoss),
		gradeByThresholds(r.Bufferbloat, 5, 30, 60, 200),
	}
	worst := 0
	for _, s := range scores {
		if s > worst {
			worst = s
		}
	}
	return []string{"A", "B", "C", "D", "F"}[worst]
}

// gradeByThresholds returns 0(A)–4(F) based on ascending thresholds.
func gradeByThresholds(val, a, b, c, d float64) int {
	switch {
	case val < a:
		return 0
	case val < b:
		return 1
	case val < c:
		return 2
	case val < d:
		return 3
	default:
		return 4
	}
}

func gradePacketLoss(loss float64) int {
	switch {
	case loss == 0:
		return 0
	case loss < 0.5:
		return 1
	case loss < 2:
		return 2
	case loss < 5:
		return 3
	default:
		return 4
	}
}

func GradeLabel(g string) string {
	return map[string]string{
		"A": "Excellent",
		"B": "Good",
		"C": "Fair",
		"D": "Poor",
		"F": "Very poor",
	}[g]
}

// scoreToGrade converts a 0–4 score to an A–F letter.
func scoreToGrade(s int) string { return []string{"A", "B", "C", "D", "F"}[s] }

// GradeCauses returns a human-readable explanation for every metric that is
// dragging the overall grade below A.
func GradeCauses(r Result) []GradeCause {
	var out []GradeCause

	if s := gradeByThresholds(r.Ping, 20, 50, 100, 200); s > 0 {
		out = append(out, GradeCause{
			Metric: "Ping",
			Value:  fmt.Sprintf("%.1f ms", r.Ping),
			Grade:  scoreToGrade(s),
			Reason: pingReason(r.Ping, s),
		})
	}
	if s := gradeByThresholds(r.Jitter, 5, 15, 30, 50); s > 0 {
		out = append(out, GradeCause{
			Metric: "Jitter",
			Value:  fmt.Sprintf("%.1f ms", r.Jitter),
			Grade:  scoreToGrade(s),
			Reason: jitterReason(r.Jitter, s),
		})
	}
	if s := gradePacketLoss(r.PacketLoss); s > 0 {
		out = append(out, GradeCause{
			Metric: "Packet loss",
			Value:  fmt.Sprintf("%.1f%%", r.PacketLoss),
			Grade:  scoreToGrade(s),
			Reason: packetLossReason(r.PacketLoss, s),
		})
	}
	if s := gradeByThresholds(r.Bufferbloat, 5, 30, 60, 200); s > 0 {
		out = append(out, GradeCause{
			Metric: "Bufferbloat",
			Value:  fmt.Sprintf("+%.0f ms", r.Bufferbloat),
			Grade:  scoreToGrade(s),
			Reason: bufferbloatReason(r.Bufferbloat, s),
		})
	}
	if len(out) == 0 {
		out = append(out, GradeCause{
			Metric: "All metrics",
			Grade:  "A",
			Reason: "All connection metrics are within excellent range",
		})
	}
	return out
}

func pingReason(v float64, s int) string {
	switch s {
	case 1:
		return fmt.Sprintf("%.0f ms is acceptable for most uses but may be felt in competitive games and video calls", v)
	case 2:
		return fmt.Sprintf("%.0f ms causes perceptible delay in real-time apps — games feel sluggish, calls have noticeable lag", v)
	case 3:
		return fmt.Sprintf("%.0f ms is too high for smooth gaming or calls — try a wired connection or a closer server", v)
	default:
		return fmt.Sprintf("%.0f ms makes real-time apps barely usable — likely a severe routing or geographic issue", v)
	}
}

func jitterReason(v float64, s int) string {
	switch s {
	case 1:
		return fmt.Sprintf("%.1f ms jitter occasionally causes micro-stutters in video streams and games", v)
	case 2:
		return fmt.Sprintf("%.1f ms jitter causes visible stuttering in video calls and rubber-banding in games", v)
	case 3:
		return fmt.Sprintf("%.1f ms jitter makes calls break up and games unpredictable — check for WiFi interference or congestion", v)
	default:
		return fmt.Sprintf("%.1f ms jitter is extremely unstable — likely WiFi interference, an overloaded router, or faulty hardware", v)
	}
}

func packetLossReason(v float64, s int) string {
	switch s {
	case 1:
		return fmt.Sprintf("%.1f%% packet loss is minimal but may cause occasional hitches in sensitive applications", v)
	case 2:
		return fmt.Sprintf("%.1f%% packet loss causes micro-freezes in video calls and hitches in online games", v)
	case 3:
		return fmt.Sprintf("%.1f%% packet loss significantly degrades streaming and gaming — check your router and cables", v)
	default:
		return fmt.Sprintf("%.1f%% packet loss makes the connection unreliable — downloads stall, calls drop frequently", v)
	}
}

func bufferbloatReason(v float64, s int) string {
	switch s {
	case 1:
		return fmt.Sprintf("+%.0f ms — latency rises slightly when other devices on your network are downloading", v)
	case 2:
		return fmt.Sprintf("+%.0f ms — gaming and calls degrade when downloads run concurrently; enable QoS on your router", v)
	case 3:
		return fmt.Sprintf("+%.0f ms is severe — router queue is overloaded; enable SQM/fq_codel or upgrade router firmware", v)
	default:
		return fmt.Sprintf("+%.0f ms makes the connection unusable under any load — router needs QoS configuration or replacement", v)
	}
}

// measureHostLatency makes a HEAD request to https://host and returns RTT in ms.
// Used by gaming and streaming tests to check platform reachability.
func measureHostLatency(ctx context.Context, client *http.Client, host string) (float64, bool) {
	req, err := http.NewRequestWithContext(ctx, "HEAD", "https://"+host, nil)
	if err != nil {
		return 0, false
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return float64(time.Since(start).Microseconds()) / 1000.0, true
}

func avgOf(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

func stddev(vals []float64) float64 {
	if len(vals) < 2 {
		return 0
	}
	mean := avgOf(vals)
	var sum float64
	for _, v := range vals {
		d := v - mean
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(vals)))
}

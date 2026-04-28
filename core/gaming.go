package speedtest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// GameServers is the list of platforms tested in gaming mode.
var GameServers = []struct{ Name, Host string }{
	{"Steam", "store.steampowered.com"},
	{"Battle.net", "us.battle.net"},
	{"PlayStation", "www.playstation.com"},
	{"Xbox Live", "www.xbox.com"},
	{"Epic Games", "store.epicgames.com"},
	{"Riot Games", "www.riotgames.com"},
	{"EA", "www.ea.com"},
}

type GameServer struct {
	Name    string  `json:"name"`
	Latency float64 `json:"latency_ms"`
	OK      bool    `json:"reachable"`
}

// GamingSuitability describes whether the connection suits a gaming category.
type GamingSuitability struct {
	Label string `json:"label"`
	OK    bool   `json:"ok"`
}

type GamingResult struct {
	Timestamp   time.Time           `json:"timestamp"`
	Ping        float64             `json:"ping_ms"`
	Jitter      float64             `json:"jitter_ms"`
	PacketLoss  float64             `json:"packet_loss_pct"`
	Bufferbloat float64             `json:"bufferbloat_ms"`
	Servers     []GameServer        `json:"servers"`
	Grade       string              `json:"grade"`
	Causes      []string            `json:"grade_causes"`
	Suitability []GamingSuitability `json:"suitability"`
	ISP         string              `json:"isp"`
	City        string              `json:"city"`
	Country     string              `json:"country"`
}

type GamingTester struct {
	Progress chan Progress
	client   *http.Client
	bbClient *http.Client
}

func NewGaming() *GamingTester {
	return &GamingTester{
		Progress: make(chan Progress, 100),
		client:   &http.Client{Timeout: 60 * time.Second},
		bbClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (t *GamingTester) Run(ctx context.Context) (GamingResult, error) {
	defer close(t.Progress)

	// Reuse getMeta via a minimal inner tester (no channel needed).
	inner := &Tester{client: t.client, bbClient: t.bbClient, Progress: make(chan Progress, 1)}
	t.Progress <- Progress{Phase: PhaseMeta}
	meta, _ := inner.getMeta(ctx)

	result := GamingResult{
		Timestamp: time.Now(),
		ISP:       meta.ISP,
		City:      meta.City,
		Country:   meta.Country,
	}

	ping, jitter, loss, err := t.measurePing(ctx)
	if err != nil {
		return result, err
	}
	result.Ping = ping
	result.Jitter = jitter
	result.PacketLoss = loss

	t.Progress <- Progress{Phase: PhaseServers, Percent: 0}
	result.Servers = t.measureServers(ctx)
	t.Progress <- Progress{Phase: PhaseServers, Percent: 100}

	bb, err := t.measureBufferbloat(ctx, ping)
	if err == nil {
		result.Bufferbloat = bb
	}

	result.Grade = computeGamingGrade(result)
	result.Causes = gamingGradeCauses(result)
	result.Suitability = gamingSuitability(result)
	return result, nil
}

func (t *GamingTester) measurePing(ctx context.Context) (ping, jitter, loss float64, err error) {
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

func (t *GamingTester) measureServers(ctx context.Context) []GameServer {
	type res struct {
		idx int
		gs  GameServer
	}
	ch := make(chan res, len(GameServers))
	latClient := &http.Client{Timeout: 5 * time.Second}
	var wg sync.WaitGroup

	for i, s := range GameServers {
		wg.Add(1)
		go func(idx int, name, host string) {
			defer wg.Done()
			lat, ok := measureHostLatency(ctx, latClient, host)
			ch <- res{idx, GameServer{Name: name, Latency: lat, OK: ok}}
		}(i, s.Name, s.Host)
	}
	go func() { wg.Wait(); close(ch) }()

	servers := make([]GameServer, len(GameServers))
	for r := range ch {
		servers[r.idx] = r.gs
	}
	return servers
}

func (t *GamingTester) measureBufferbloat(ctx context.Context, baseline float64) (float64, error) {
	dlCtx, dlCancel := context.WithCancel(ctx)
	defer dlCancel()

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

	time.Sleep(400 * time.Millisecond)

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
	inc := avgOf(samples) - baseline
	if inc < 0 {
		inc = 0
	}
	return inc, nil
}

func computeGamingGrade(r GamingResult) string {
	scores := []int{
		gradeByThresholds(r.Ping, 30, 60, 100, 150),
		gradeByThresholds(r.Jitter, 3, 10, 25, 50),
		gradePacketLoss(r.PacketLoss),
		gradeByThresholds(r.Bufferbloat, 5, 20, 50, 150),
	}
	worst := 0
	for _, s := range scores {
		if s > worst {
			worst = s
		}
	}
	return []string{"A", "B", "C", "D", "F"}[worst]
}

type gamingCategory struct {
	Label     string
	MaxPing   float64
	MaxJitter float64
	MaxLoss   float64
	MaxBB     float64
}

var gamingCategories = []gamingCategory{
	{"Competitive FPS / Battle Royale", 30, 3, 0, 5},
	{"Casual FPS / Online Racing", 60, 10, 0.5, 20},
	{"MMO / RPG / Online Co-op", 100, 25, 1, 50},
	{"Turn-based / Strategy / Card games", 200, 50, 5, 150},
}

func gamingSuitability(r GamingResult) []GamingSuitability {
	out := make([]GamingSuitability, len(gamingCategories))
	for i, cat := range gamingCategories {
		out[i] = GamingSuitability{
			Label: cat.Label,
			OK: r.Ping <= cat.MaxPing &&
				r.Jitter <= cat.MaxJitter &&
				r.PacketLoss <= cat.MaxLoss &&
				r.Bufferbloat <= cat.MaxBB,
		}
	}
	return out
}

func gamingGradeCauses(r GamingResult) []string {
	var causes []string

	if s := gradeByThresholds(r.Ping, 30, 60, 100, 150); s > 0 {
		causes = append(causes, fmt.Sprintf("Ping %.0fms [%s] — %s", r.Ping, scoreToGrade(s), gamingPingReason(r.Ping, s)))
	}
	if s := gradeByThresholds(r.Jitter, 3, 10, 25, 50); s > 0 {
		causes = append(causes, fmt.Sprintf("Jitter %.1fms [%s] — %s", r.Jitter, scoreToGrade(s), gamingJitterReason(r.Jitter, s)))
	}
	if s := gradePacketLoss(r.PacketLoss); s > 0 {
		causes = append(causes, fmt.Sprintf("Packet loss %.1f%% [%s] — %s", r.PacketLoss, scoreToGrade(s), gamingLossReason(r.PacketLoss, s)))
	}
	if s := gradeByThresholds(r.Bufferbloat, 5, 20, 50, 150); s > 0 {
		causes = append(causes, fmt.Sprintf("Bufferbloat +%.0fms [%s] — %s", r.Bufferbloat, scoreToGrade(s), gamingBBReason(r.Bufferbloat, s)))
	}
	if len(causes) == 0 {
		causes = append(causes, "All metrics are in the excellent range for online gaming")
	}
	return causes
}

func gamingPingReason(v float64, s int) string {
	switch s {
	case 1:
		return fmt.Sprintf("%.0fms is on the edge for competitive play — you may notice input delay in FPS games", v)
	case 2:
		return fmt.Sprintf("%.0fms causes noticeable input lag — fine for MMOs and casual games, not for competitive FPS", v)
	case 3:
		return fmt.Sprintf("%.0fms will feel sluggish in most online games — consider switching to a wired connection", v)
	default:
		return fmt.Sprintf("%.0fms is too high for any real-time online game", v)
	}
}

func gamingJitterReason(v float64, s int) string {
	switch s {
	case 1:
		return fmt.Sprintf("%.1fms jitter may cause occasional micro-stutters during fast-paced matches", v)
	case 2:
		return fmt.Sprintf("%.1fms jitter causes rubber-banding and hit registration issues in online games", v)
	case 3:
		return fmt.Sprintf("%.1fms jitter makes games highly unpredictable — check for WiFi interference or background downloads", v)
	default:
		return fmt.Sprintf("%.1fms jitter is extreme — the connection is too unstable for any online game", v)
	}
}

func gamingLossReason(v float64, s int) string {
	switch s {
	case 1:
		return fmt.Sprintf("%.1f%% loss causes occasional missed inputs or brief lag spikes", v)
	case 2:
		return fmt.Sprintf("%.1f%% loss leads to frequent hitches, rubberbanding, and possible disconnects", v)
	default:
		return fmt.Sprintf("%.1f%% loss will cause frequent game disconnections", v)
	}
}

func gamingBBReason(v float64, s int) string {
	switch s {
	case 1:
		return fmt.Sprintf("+%.0fms latency spike when bandwidth is saturated — avoid large downloads while gaming", v)
	case 2:
		return fmt.Sprintf("+%.0fms spike causes severe lag when others stream or download — enable QoS on your router", v)
	default:
		return fmt.Sprintf("+%.0fms spike completely disrupts gaming under any network load — router QoS urgently needed", v)
	}
}

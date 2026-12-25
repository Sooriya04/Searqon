package scraper

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

type AgentRules struct {
	DisallowedPaths []string
	AllowedPaths    []string
	CrawlDelay      time.Duration
}

type RobotsData struct {
	Rules map[string]*AgentRules
}

type cachedRobots struct {
	data      *RobotsData
	timestamp time.Time
}

var robotsCache = make(map[string]cachedRobots)
var robotsMu sync.RWMutex
var robotsSF singleflight.Group
var robotsCleanupOnce sync.Once

const (
	robotsTTL             = 24 * time.Hour
	maxRobotsCacheEntries = 2000
)

func startRobotsCleanup() {
	robotsCleanupOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(1 * time.Hour)
			for range ticker.C {
				now := time.Now()
				robotsMu.Lock()
				for host, entry := range robotsCache {
					if now.Sub(entry.timestamp) > 48*time.Hour {
						delete(robotsCache, host)
					}
				}
				robotsMu.Unlock()
			}
		}()
	})
}

var robotsHttpClient = &http.Client{
	Timeout: 5 * time.Second,
	Transport: &http.Transport{
		DialContext: SafeDialContext(&net.Dialer{Timeout: 5 * time.Second}),
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		if _, err := ValidateScrapeURL(req.URL.String()); err != nil {
			return fmt.Errorf("redirect blocked by SSRF protection: %w", err)
		}
		return nil
	},
}

var agentUserAgents = map[string]string{
	"googlebot":   "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
	"bingbot":     "Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)",
	"slurp":       "Mozilla/5.0 (compatible; Yahoo! Slurp; http://help.yahoo.com/help/us/ysearch/slurp)",
	"duckduckbot": "Mozilla/5.0 (compatible; DuckDuckBot-Https/1.1; +http://duckduckgo.com/duckduckbot.html)",
	"baiduspider": "Mozilla/5.0 (compatible; Baiduspider/2.0; +http://www.baidu.com/search/spider.html)",
	"yandexbot":   "Mozilla/5.0 (compatible; YandexBot/3.0; +http://yandex.com/bots)",
}

const maxRobotsTxtBytes = 512 << 10 // 512 KB

func getRobotsData(baseURL *url.URL) *RobotsData {
	startRobotsCleanup()
	host := baseURL.Host
	robotsMu.RLock()
	entry, exists := robotsCache[host]
	robotsMu.RUnlock()
	if exists && time.Since(entry.timestamp) < robotsTTL {
		return entry.data
	}

	res, _, _ := robotsSF.Do(host, func() (interface{}, error) {
		robotsMu.RLock()
		if entry, exists := robotsCache[host]; exists && time.Since(entry.timestamp) < robotsTTL {
			robotsMu.RUnlock()
			return entry.data, nil
		}
		robotsMu.RUnlock()

		d := fetchRobotsData(baseURL)
		robotsMu.Lock()
		robotsCache[host] = cachedRobots{
			data:      d,
			timestamp: time.Now(),
		}
		robotsMu.Unlock()
		return d, nil
	})

	if rd, ok := res.(*RobotsData); ok {
		return rd
	}
	return &RobotsData{Rules: make(map[string]*AgentRules)}
}

func fetchRobotsData(baseURL *url.URL) *RobotsData {
	host := baseURL.Host
	robotsMu.RLock()
	entry, exists := robotsCache[host]
	robotsMu.RUnlock()
	if exists && time.Since(entry.timestamp) < robotsTTL {
		return entry.data
	}

	robotsURL := fmt.Sprintf("%s://%s/robots.txt", baseURL.Scheme, host)
	if _, err := ValidateScrapeURL(robotsURL); err != nil {
		return &RobotsData{Rules: make(map[string]*AgentRules)}
	}
	data := &RobotsData{
		Rules: make(map[string]*AgentRules),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET", robotsURL, nil)
	if err == nil {
		req.Header.Set("User-Agent", "SearqonBot/1.0 (+https://sooriya04.github.io/Searqon/)")
		resp, rerr := robotsHttpClient.Do(req)
		if rerr == nil {
			defer resp.Body.Close()
			if resp.StatusCode == 200 {
				body, berr := io.ReadAll(io.LimitReader(resp.Body, maxRobotsTxtBytes))
				if berr == nil {
					data = parseRobotsTxt(string(body))
				}
			}
		}
	}

	robotsMu.Lock()
	if _, exists := robotsCache[host]; !exists && len(robotsCache) >= maxRobotsCacheEntries {
		now := time.Now()
		for h, entry := range robotsCache {
			if now.Sub(entry.timestamp) > robotsTTL {
				delete(robotsCache, h)
			}
		}
		for h := range robotsCache {
			if len(robotsCache) < maxRobotsCacheEntries {
				break
			}
			delete(robotsCache, h)
		}
	}
	robotsCache[host] = cachedRobots{
		data:      data,
		timestamp: time.Now(),
	}
	robotsMu.Unlock()
	return data
}

func parseRobotsTxt(content string) *RobotsData {
	data := &RobotsData{
		Rules: make(map[string]*AgentRules),
	}
	lines := strings.Split(content, "\n")
	var activeAgents []string
	lastWasAgent := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) < 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		val := strings.TrimSpace(parts[1])

		if key == "user-agent" {
			if !lastWasAgent {
				activeAgents = []string{}
			}
			agent := strings.ToLower(val)
			activeAgents = append(activeAgents, agent)
			if _, exists := data.Rules[agent]; !exists {
				data.Rules[agent] = &AgentRules{}
			}
			lastWasAgent = true
		} else {
			lastWasAgent = false
			for _, agent := range activeAgents {
				rules := data.Rules[agent]
				if key == "disallow" {
					if val != "" {
						rules.DisallowedPaths = append(rules.DisallowedPaths, val)
					}
				} else if key == "allow" {
					if val != "" {
						rules.AllowedPaths = append(rules.AllowedPaths, val)
					}
				} else if key == "crawl-delay" {
					var delaySec float64
					if _, derr := fmt.Sscanf(val, "%f", &delaySec); derr == nil {
						d := time.Duration(delaySec * float64(time.Second))
						if d > 3*time.Second {
							d = 3 * time.Second
						}
						rules.CrawlDelay = d
					}
				}
			}
		}
	}
	return data
}

func isAgentAllowed(targetURL string, agent string, robotsData *RobotsData) (bool, time.Duration) {
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return false, 0
	}
	path := parsed.Path
	if path == "" {
		path = "/"
	}

	rules, exists := robotsData.Rules[agent]
	if !exists {
		return true, 0
	}

	longestAllow := -1
	for _, allow := range rules.AllowedPaths {
		if strings.HasPrefix(path, allow) {
			if len(allow) > longestAllow {
				longestAllow = len(allow)
			}
		}
	}

	longestDisallow := -1
	for _, disallow := range rules.DisallowedPaths {
		if strings.HasPrefix(path, disallow) {
			if len(disallow) > longestDisallow {
				longestDisallow = len(disallow)
			}
		}
	}

	if longestAllow > longestDisallow {
		return true, rules.CrawlDelay
	}
	if longestDisallow > longestAllow {
		return false, rules.CrawlDelay
	}

	return true, rules.CrawlDelay
}

func findAllowedAgent(targetURL string, robotsData *RobotsData) (string, time.Duration, bool) {
	if allowed, delay := isAgentAllowed(targetURL, "*", robotsData); allowed {
		ua := PickRandomPersona().UserAgent
		return ua, delay, true
	}

	if allowed, delay := isAgentAllowed(targetURL, "searqonbot", robotsData); allowed {
		return "SearqonBot/1.0 (+https://sooriya04.github.io/Searqon/)", delay, true
	}
	if allowed, delay := isAgentAllowed(targetURL, "searqon", robotsData); allowed {
		return "SearqonBot/1.0 (+https://sooriya04.github.io/Searqon/)", delay, true
	}

	searchAgents := []string{"googlebot", "bingbot", "slurp", "duckduckbot", "baiduspider", "yandexbot"}
	for _, agent := range searchAgents {
		if _, exists := robotsData.Rules[agent]; exists {
			if allowed, delay := isAgentAllowed(targetURL, agent, robotsData); allowed {
				ua := agentUserAgents[agent]
				return ua, delay, true
			}
		}
	}

	for agent, ua := range agentUserAgents {
		if allowed, delay := isAgentAllowed(targetURL, agent, robotsData); allowed {
			return ua, delay, true
		}
	}

	return "", 0, false
}

// IsAllowed checks if a target URL is allowed by robots.txt.
func IsAllowed(targetURL string) bool {
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return false
	}
	robotsData := getRobotsData(parsed)
	_, _, allowed := findAllowedAgent(targetURL, robotsData)
	return allowed
}

// GetRobotsDataAndAgent parses the robots.txt rules for the domain and returns the appropriate User-Agent, delay, and whether scraping is allowed.
func GetRobotsDataAndAgent(targetURL string) (string, time.Duration, bool) {
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return "", 0, false
	}
	robotsData := getRobotsData(parsed)
	return findAllowedAgent(targetURL, robotsData)
}

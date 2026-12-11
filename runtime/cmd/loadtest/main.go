// loadtest 是接入面的压测工具：按并发打 MCP 的 tools/call，量吞吐与尾延迟。
//
// 只依赖标准库；不写任何业务数据到仓库（打的是本地起的 serve）。
//
//	go run ./cmd/loadtest -url http://127.0.0.1:8791/mcp -c 500 -d 10s -who alice
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type result struct {
	ok    int64
	fail  int64
	lat   []time.Duration
	codes map[string]int64
}

func main() {
	url := flag.String("url", "http://127.0.0.1:8791/mcp", "MCP 端点")
	tool := flag.String("tool", "anc_send_envelope", "工具名")
	who := flag.String("who", "alice", "信封的 who")
	conc := flag.Int("c", 100, "并发")
	dur := flag.Duration("d", 10*time.Second, "持续时长")
	timeout := flag.Duration("timeout", 10*time.Second, "单请求超时")
	total := flag.Int64("n", 0, "总请求数（>0 时按总数跑，跑完即停）")
	flag.Parse()

	client := &http.Client{
		Timeout: *timeout,
		Transport: &http.Transport{
			MaxIdleConns:        *conc * 2,
			MaxIdleConnsPerHost: *conc * 2,
			MaxConnsPerHost:     0,
			IdleConnTimeout:     30 * time.Second,
			DisableCompression:  true,
		},
	}
	var seq int64
	var res result
	res.codes = map[string]int64{}
	var mu sync.Mutex
	deadline := time.Now().Add(*dur)
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < *conc; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			var local []time.Duration
			for time.Now().Before(deadline) {
				n := atomic.AddInt64(&seq, 1)
				if *total > 0 && n > *total {
					break
				}
				body := map[string]any{
					"jsonrpc": "2.0",
					"id":      n,
					"method":  "tools/call",
					"params": map[string]any{
						"name": *tool,
						"arguments": map[string]any{
							"who":  *who,
							"body": fmt.Sprintf("loadtest %d from worker %d", n, worker),
						},
					},
				}
				b, _ := json.Marshal(body)
				t0 := time.Now()
				code, err := post(client, *url, b)
				d := time.Since(t0)
				if err != nil {
					atomic.AddInt64(&res.fail, 1)
					mu.Lock()
					res.codes["err:"+short(err)]++
					mu.Unlock()
					continue
				}
				if code != 200 {
					atomic.AddInt64(&res.fail, 1)
					mu.Lock()
					res.codes[fmt.Sprintf("http:%d", code)]++
					mu.Unlock()
					continue
				}
				atomic.AddInt64(&res.ok, 1)
				local = append(local, d)
			}
			mu.Lock()
			res.lat = append(res.lat, local...)
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(start)

	sort.Slice(res.lat, func(i, j int) bool { return res.lat[i] < res.lat[j] })
	pct := func(p float64) time.Duration {
		if len(res.lat) == 0 {
			return 0
		}
		i := int(float64(len(res.lat)) * p)
		if i >= len(res.lat) {
			i = len(res.lat) - 1
		}
		return res.lat[i]
	}
	sent := res.ok + res.fail
	fmt.Printf("并发 %d · 时长 %.0fs · 请求 %d\n", *conc, elapsed.Seconds(), sent)
	fmt.Printf("  成功 %d · 失败 %d · RPS %.1f\n", res.ok, res.fail, float64(res.ok)/elapsed.Seconds())
	fmt.Printf("  延迟 p50 %v · p95 %v · p99 %v · max %v\n",
		pct(0.50).Round(time.Millisecond), pct(0.95).Round(time.Millisecond),
		pct(0.99).Round(time.Millisecond), pct(0.999).Round(time.Millisecond))
	if len(res.codes) > 0 {
		fmt.Println("  失败分布：")
		type kv struct {
			k string
			v int64
		}
		var xs []kv
		for k, v := range res.codes {
			xs = append(xs, kv{k, v})
		}
		sort.Slice(xs, func(i, j int) bool { return xs[i].v > xs[j].v })
		for i, x := range xs {
			if i >= 5 {
				break
			}
			fmt.Printf("    %s × %d\n", x.k, x.v)
		}
	}
	if res.fail > 0 {
		os.Exit(1)
	}
}

func post(c *http.Client, url string, body []byte) (int, error) {
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, nil
}

func short(err error) string {
	s := err.Error()
	if len(s) > 60 {
		s = s[:60]
	}
	return s
}

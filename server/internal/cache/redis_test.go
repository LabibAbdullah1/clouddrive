package cache

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseURL(t *testing.T) {
	netw, addr, pw, db, err := ParseURL("unix:///home/example/redis/redis.sock")
	if err != nil || netw != "unix" || addr != "/home/example/redis/redis.sock" || pw != "" || db != 0 {
		t.Fatalf("unexpected unix parse: %s %s %s %d %v", netw, addr, pw, db, err)
	}

	netw, addr, pw, db, err = ParseURL("redis://:secret@127.0.0.1:6380/2")
	if err != nil || netw != "tcp" || addr != "127.0.0.1:6380" || pw != "secret" || db != 2 {
		t.Fatalf("unexpected tcp parse: %s %s %s %d %v", netw, addr, pw, db, err)
	}

	if c, err := NewClient(""); c != nil || err != nil {
		t.Fatalf("expected (nil, nil) for empty url, got (%v, %v)", c, err)
	}
}

func startMockRedis(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	kv := map[string]string{}
	counts := map[string]int64{}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil || !strings.HasPrefix(line, "*") {
						return
					}
					n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
					args := make([]string, 0, n)
					for i := 0; i < n; i++ {
						_, _ = r.ReadString('\n')
						val, _ := r.ReadString('\n')
						args = append(args, strings.TrimSpace(val))
					}
					if len(args) == 0 {
						continue
					}
					cmd := strings.ToUpper(args[0])
					mu.Lock()
					switch cmd {
					case "PING":
						_, _ = fmt.Fprint(c, "+PONG\r\n")
					case "SETEX":
						kv[args[1]] = args[3]
						_, _ = fmt.Fprint(c, "+OK\r\n")
					case "GET":
						v, ok := kv[args[1]]
						if !ok {
							_, _ = fmt.Fprint(c, "$-1\r\n")
						} else {
							_, _ = fmt.Fprintf(c, "$%d\r\n%s\r\n", len(v), v)
						}
					case "DEL":
						for _, k := range args[1:] {
							delete(kv, k)
							delete(counts, k)
						}
						_, _ = fmt.Fprint(c, ":1\r\n")
					case "INCR":
						counts[args[1]]++
						_, _ = fmt.Fprintf(c, ":%d\r\n", counts[args[1]])
					case "EXPIRE":
						_, _ = fmt.Fprint(c, ":1\r\n")
					case "TTL":
						if _, ok := kv[args[1]]; ok {
							_, _ = fmt.Fprint(c, ":60\r\n")
						} else {
							_, _ = fmt.Fprint(c, ":-2\r\n")
						}
					default:
						_, _ = fmt.Fprint(c, "+OK\r\n")
					}
					mu.Unlock()
				}
			}(conn)
		}
	}()

	return "redis://" + ln.Addr().String(), func() { _ = ln.Close() }
}

func TestClientOperations(t *testing.T) {
	rawURL, stop := startMockRedis(t)
	defer stop()

	c, err := NewClient(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Ping(context.Background()); err != nil {
		t.Fatalf("ping failed: %v", err)
	}
	if err := c.SetEX("k1", "hello", 30*time.Second); err != nil {
		t.Fatalf("setex failed: %v", err)
	}
	if got, ok := c.Get("k1"); !ok || got != "hello" {
		t.Fatalf("expected hello, got %q (%v)", got, ok)
	}
	if ttl, ok := c.TTL("k1"); !ok || ttl != 60 {
		t.Fatalf("expected ttl 60, got %d (%v)", ttl, ok)
	}
	n1, err := c.IncrWithTTL("cnt", time.Minute)
	if err != nil || n1 != 1 {
		t.Fatalf("expected incr 1, got %d (%v)", n1, err)
	}
	n2, err := c.IncrWithTTL("cnt", time.Minute)
	if err != nil || n2 != 2 {
		t.Fatalf("expected incr 2, got %d (%v)", n2, err)
	}
	if err := c.Del("k1", "cnt"); err != nil {
		t.Fatalf("del failed: %v", err)
	}
	if _, ok := c.Get("k1"); ok {
		t.Fatal("expected k1 deleted")
	}
}

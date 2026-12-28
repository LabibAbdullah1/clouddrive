package cache

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client is a minimal, zero-dependency RESP2 Redis client supporting both
// TCP (redis://[:pass@]host:port[/db]) and Unix sockets (unix:///path/to/redis.sock).
// All operations fail fast with short timeouts so callers can safely fall back to memory/SQLite.
type Client struct {
	network  string
	addr     string
	password string
	db       int
	timeout  time.Duration

	mu        sync.Mutex
	available bool
	lastCheck time.Time
}

// ParseURL parses a Redis connection string into network, address, password, and DB index.
func ParseURL(raw string) (network, addr, password string, dbIndex int, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", "", 0, errors.New("empty redis url")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", "", "", 0, fmt.Errorf("invalid redis url: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "unix":
		path := u.Path
		if path == "" {
			return "", "", "", 0, errors.New("missing unix socket path")
		}
		network = "unix"
		addr = path
	case "redis":
		host := u.Host
		if host == "" {
			return "", "", "", 0, errors.New("missing redis host")
		}
		if _, _, splitErr := net.SplitHostPort(host); splitErr != nil {
			host = net.JoinHostPort(host, "6379")
		}
		network = "tcp"
		addr = host
		if p := strings.TrimPrefix(u.Path, "/"); p != "" {
			n, convErr := strconv.Atoi(p)
			if convErr != nil || n < 0 {
				return "", "", "", 0, fmt.Errorf("invalid redis db index %q", p)
			}
			dbIndex = n
		}
	default:
		return "", "", "", 0, fmt.Errorf("unsupported redis scheme %q", u.Scheme)
	}
	if u.User != nil {
		if pw, ok := u.User.Password(); ok {
			password = pw
		} else if u.User.Username() != "" {
			password = u.User.Username()
		}
	}
	return network, addr, password, dbIndex, nil
}

// NewClient initializes a Redis client without blocking on network errors.
// Returns (nil, nil) when rawURL is empty so callers can treat Redis as optional.
func NewClient(rawURL string) (*Client, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, nil
	}
	network, addr, password, dbIndex, err := ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	c := &Client{
		network:  network,
		addr:     addr,
		password: password,
		db:       dbIndex,
		timeout:  250 * time.Millisecond,
	}
	return c, nil
}

func (c *Client) setAvailable(ok bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.available = ok
	c.lastCheck = time.Now()
	c.mu.Unlock()
}

// IsAvailable reports whether the last check/command succeeded.
// If unavailable for more than 10s, callers may retry automatically.
func (c *Client) IsAvailable() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.available {
		return true
	}
	return time.Since(c.lastCheck) > 10*time.Second
}

// Status returns whether Redis is configured and currently connected.
func (c *Client) Status() (enabled bool, connected bool) {
	if c == nil {
		return false, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return true, c.available
}

func (c *Client) dial(ctx context.Context) (net.Conn, *bufio.Reader, error) {
	d := net.Dialer{Timeout: c.timeout}
	conn, err := d.DialContext(ctx, c.network, c.addr)
	if err != nil {
		c.setAvailable(false)
		return nil, nil, err
	}
	deadline := time.Now().Add(c.timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)
	r := bufio.NewReader(conn)

	if c.password != "" {
		if _, err := execCmd(conn, r, "AUTH", c.password); err != nil {
			_ = conn.Close()
			c.setAvailable(false)
			return nil, nil, err
		}
	}
	if c.db > 0 {
		if _, err := execCmd(conn, r, "SELECT", strconv.Itoa(c.db)); err != nil {
			_ = conn.Close()
			c.setAvailable(false)
			return nil, nil, err
		}
	}
	c.setAvailable(true)
	return conn, r, nil
}

func writeCmd(w io.Writer, args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func readReply(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if len(line) < 3 {
		return nil, errors.New("short resp reply")
	}
	prefix := line[0]
	payload := strings.TrimSuffix(strings.TrimSuffix(line[1:], "\n"), "\r")
	switch prefix {
	case '+':
		return payload, nil
	case '-':
		return nil, errors.New("redis error: " + payload)
	case ':':
		return strconv.ParseInt(payload, 10, 64)
	case '$':
		n, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	default:
		return nil, fmt.Errorf("unexpected resp prefix %q", prefix)
	}
}

func execCmd(conn net.Conn, r *bufio.Reader, args ...string) (any, error) {
	if err := writeCmd(conn, args...); err != nil {
		return nil, err
	}
	return readReply(r)
}

func (c *Client) do(args ...string) (any, error) {
	if c == nil {
		return nil, errors.New("redis disabled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	conn, r, err := c.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rep, err := execCmd(conn, r, args...)
	if err != nil {
		c.setAvailable(false)
		return nil, err
	}
	c.setAvailable(true)
	return rep, nil
}

// Ping verifies connectivity to Redis.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil {
		return errors.New("redis disabled")
	}
	conn, r, err := c.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = execCmd(conn, r, "PING")
	if err != nil {
		c.setAvailable(false)
		return err
	}
	c.setAvailable(true)
	return nil
}

// Get returns (value, true) on cache hit, or ("", false) on miss/error.
func (c *Client) Get(key string) (string, bool) {
	if !c.IsAvailable() {
		return "", false
	}
	rep, err := c.do("GET", key)
	if err != nil || rep == nil {
		return "", false
	}
	s, ok := rep.(string)
	return s, ok
}

// SetEX stores a string value with TTL in seconds.
func (c *Client) SetEX(key, val string, ttl time.Duration) error {
	if !c.IsAvailable() {
		return errors.New("redis unavailable")
	}
	sec := int(ttl.Seconds())
	if sec < 1 {
		sec = 1
	}
	_, err := c.do("SETEX", key, strconv.Itoa(sec), val)
	return err
}

// Del deletes one or more keys.
func (c *Client) Del(keys ...string) error {
	if len(keys) == 0 || !c.IsAvailable() {
		return nil
	}
	args := append([]string{"DEL"}, keys...)
	_, err := c.do(args...)
	return err
}

// TTL returns remaining TTL in seconds (> 0) if the key exists with an expiry.
func (c *Client) TTL(key string) (int, bool) {
	if !c.IsAvailable() {
		return 0, false
	}
	rep, err := c.do("TTL", key)
	if err != nil {
		return 0, false
	}
	n, ok := rep.(int64)
	if !ok || n <= 0 {
		return 0, false
	}
	return int(n), true
}

// IncrWithTTL atomically increments a counter and applies ttl when the key is created.
func (c *Client) IncrWithTTL(key string, ttl time.Duration) (int64, error) {
	if !c.IsAvailable() {
		return 0, errors.New("redis unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	conn, r, err := c.dial(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	rep, err := execCmd(conn, r, "INCR", key)
	if err != nil {
		c.setAvailable(false)
		return 0, err
	}
	count, ok := rep.(int64)
	if !ok {
		return 0, errors.New("unexpected INCR reply")
	}
	if count == 1 {
		sec := int(ttl.Seconds())
		if sec < 1 {
			sec = 1
		}
		_, _ = execCmd(conn, r, "EXPIRE", key, strconv.Itoa(sec))
	}
	c.setAvailable(true)
	return count, nil
}

package torrentd

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	MiB              int64 = 1 << 20
	GiB              int64 = 1 << 30
	cacheDiskReserve       = GiB
)

// Config is independent of the main Playback API configuration.
type Config struct {
	Addr                  string
	DataDir               string
	CacheBytes            int64
	RemuxCacheBytes       int64
	RemuxRetentionSeconds int
	MaxConnections        int
	AllowedOrigins        []string
	Token                 string
	DisableDHT            bool
	Seed                  bool
	ReadaheadBytes        int64
	ListenPort            int
}

func ParseConfig(args []string, getenv func(string) string, output io.Writer) (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil && getenv("TORRENTD_DATA_DIR") == "" {
		return Config{}, fmt.Errorf("find home directory: %w", err)
	}
	cfg := Config{}
	var origins string
	var readaheadMB int64
	var envErr error
	value := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}
	integer := func(key string, fallback int64) int64 {
		s := getenv(key)
		if s == "" {
			return fallback
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil && envErr == nil {
			envErr = fmt.Errorf("%s must be an integer", key)
		}
		return n
	}
	boolean := func(key string, fallback bool) bool {
		s := getenv(key)
		if s == "" {
			return fallback
		}
		v, err := strconv.ParseBool(s)
		if err != nil && envErr == nil {
			envErr = fmt.Errorf("%s must be a boolean", key)
		}
		return v
	}
	fs := flag.NewFlagSet("torrentd", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.StringVar(&cfg.Addr, "addr", value("TORRENTD_ADDR", "127.0.0.1:9091"), "loopback HTTP address")
	fs.StringVar(&cfg.DataDir, "data-dir", value("TORRENTD_DATA_DIR", filepath.Join(home, ".cache", "playback-torrentd")), "daemon cache directory")
	fs.Int64Var(&cfg.CacheBytes, "cache-bytes", integer("TORRENTD_CACHE_BYTES", 4*GiB), "total piece and remux cache budget in bytes")
	fs.Int64Var(&cfg.RemuxCacheBytes, "remux-cache-bytes", integer("TORRENTD_REMUX_CACHE_BYTES", 0), "portion of total cache reserved for remux (0 derives a default)")
	fs.IntVar(&cfg.RemuxRetentionSeconds, "remux-retention-seconds", int(integer("TORRENTD_REMUX_RETENTION_SECONDS", 120)), "maximum retained HLS media duration")
	fs.IntVar(&cfg.MaxConnections, "max-connections", int(integer("TORRENTD_MAX_CONNECTIONS", 80)), "established peer connection budget")
	fs.StringVar(&origins, "allowed-origin", value("TORRENTD_ALLOWED_ORIGIN", "http://localhost:3000,http://127.0.0.1:3000"), "comma-separated browser origins")
	fs.StringVar(&cfg.Token, "token", "", "optional local API token (or TORRENTD_TOKEN)")
	fs.BoolVar(&cfg.DisableDHT, "disable-dht", boolean("TORRENTD_DISABLE_DHT", false), "disable BitTorrent DHT")
	fs.BoolVar(&cfg.Seed, "seed", boolean("TORRENTD_SEED", false), "allow seeding while a session remains open")
	fs.Int64Var(&readaheadMB, "readahead-mb", integer("TORRENTD_READAHEAD_MB", 64), "reader lookahead in MiB")
	fs.IntVar(&cfg.ListenPort, "listen-port", int(integer("TORRENTD_LISTEN_PORT", 0)), "BitTorrent port (0 selects an available port)")
	if envErr != nil {
		return Config{}, envErr
	}
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if cfg.Token == "" {
		cfg.Token = getenv("TORRENTD_TOKEN")
	}
	if fs.NArg() != 0 {
		return Config{}, errors.New("unexpected positional arguments")
	}
	if readaheadMB < 1 || readaheadMB > 512 {
		return Config{}, errors.New("readahead-mb must be between 1 and 512")
	}
	cfg.ReadaheadBytes = readaheadMB * MiB
	for _, origin := range strings.Split(origins, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, origin)
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) Validate() error {
	host, port, err := net.SplitHostPort(c.Addr)
	if err != nil {
		return errors.New("addr must be a loopback IP address and port")
	}
	if host == "localhost" {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errors.New("HTTP address must use a loopback IP")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 0 || p > 65535 {
		return errors.New("invalid HTTP port")
	}
	c.Addr = net.JoinHostPort(host, port)
	if c.DataDir == "" {
		return errors.New("data-dir must not be empty")
	}
	if strings.HasPrefix(c.DataDir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		c.DataDir = filepath.Join(home, c.DataDir[2:])
	}
	c.DataDir, err = filepath.Abs(c.DataDir)
	if err != nil {
		return err
	}
	if c.CacheBytes < 3*MiB {
		return errors.New("cache-bytes must be at least 3 MiB")
	}
	if c.RemuxCacheBytes == 0 {
		c.RemuxCacheBytes = min(2*GiB, c.CacheBytes/3)
	}
	if c.RemuxCacheBytes < MiB || c.CacheBytes-c.RemuxCacheBytes < 2*MiB {
		return errors.New("remux-cache-bytes must leave at least 2 MiB for torrent pieces")
	}
	if c.RemuxRetentionSeconds == 0 {
		c.RemuxRetentionSeconds = 120
	}
	if c.RemuxRetentionSeconds < 8 || c.RemuxRetentionSeconds > 600 {
		return errors.New("remux-retention-seconds must be between 8 and 600")
	}
	if c.MaxConnections < 1 || c.MaxConnections > 512 {
		return errors.New("max-connections must be between 1 and 512")
	}
	if c.ReadaheadBytes < MiB || c.ReadaheadBytes > 512*MiB {
		return errors.New("readahead must be between 1 and 512 MiB")
	}
	if c.ListenPort < 0 || c.ListenPort > 65535 {
		return errors.New("invalid BitTorrent listen port")
	}
	for _, raw := range c.AllowedOrigins {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("allowed origins must be HTTP(S) origins without paths")
		}
	}
	return nil
}

// PieceCacheBytes is the shared disk budget for all BitTorrent sessions.
func (c Config) PieceCacheBytes() int64 { return c.CacheBytes - c.RemuxCacheBytes }

// LimitCacheToDisk reserves free space for the operating system and limits both
// cache partitions before the daemon initializes its storage.
func (c *Config) LimitCacheToDisk() error {
	if err := os.MkdirAll(c.DataDir, 0700); err != nil {
		return fmt.Errorf("create cache directory: %w", err)
	}
	free, err := diskFreeBytes(c.DataDir)
	if err != nil {
		return fmt.Errorf("measure available cache disk space: %w", err)
	}
	return c.limitCacheToFreeBytes(free)
}

func (c *Config) limitCacheToFreeBytes(free int64) error {
	budget := min(c.CacheBytes, free-cacheDiskReserve)
	if budget < 3*MiB {
		return errors.New("insufficient disk space for cache (requires 1 GiB free reserve)")
	}
	if budget < c.CacheBytes {
		c.CacheBytes = budget
		c.RemuxCacheBytes = min(c.RemuxCacheBytes, budget/3)
	}
	return c.Validate()
}

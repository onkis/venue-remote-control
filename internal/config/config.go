// Package config reads connection settings from the environment, falling
// back to a local .env file (git-ignored) for values the environment
// does not set.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// DefaultVersion is the VENUE version whose templates are used when
// VENUE_VERSION is not set.
const DefaultVersion = "3.1.1.286"

type Config struct {
	Addr     string // VENUE_VNC_ADDR, host:port of the ECx VNC server
	Password string // VENUE_VNC_PASSWORD
	Version  string // VENUE_VERSION
	Bind     string // VENUE_VNC_BIND, optional network interface to dial from
}

// Load reads the settings. A missing dotEnv file is not an error.
func Load(dotEnv string) (Config, error) {
	file, err := readDotEnv(dotEnv)
	if err != nil {
		return Config{}, err
	}
	get := func(key string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return file[key]
	}
	c := Config{
		Addr:     get("VENUE_VNC_ADDR"),
		Password: get("VENUE_VNC_PASSWORD"),
		Version:  get("VENUE_VERSION"),
		Bind:     get("VENUE_VNC_BIND"),
	}
	if c.Version == "" {
		c.Version = DefaultVersion
	}
	if c.Addr == "" {
		return Config{}, errors.New("VENUE_VNC_ADDR is not set (environment or .env)")
	}
	return c, nil
}

func readDotEnv(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	vals := map[string]string{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected KEY=value", path, n)
		}
		vals[strings.TrimSpace(key)] = strings.TrimSpace(val)
	}
	return vals, sc.Err()
}

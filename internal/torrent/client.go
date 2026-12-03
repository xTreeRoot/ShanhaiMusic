// Package torrent connects plugin-scoped callers to the generic local BT engine.
package torrent

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// Client owns one serialized native session and its separate data directory.
type Client struct {
	mu        sync.Mutex
	directory string
	cmd       *exec.Cmd
	input     io.WriteCloser
	output    *bufio.Reader
	closed    bool
	stream    streamServer
}

func New(directory string) *Client { return &Client{directory: directory} }

// EnginePath may be set by the app to its packaged resource path.
var EnginePath string

func (c *Client) Request(request json.RawMessage) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, errors.New("BT session closed")
	}
	if len(request) > 128<<10 || !json.Valid(request) {
		return nil, errors.New("invalid BT request")
	}
	if c.cmd == nil {
		path := EnginePath
		if path == "" {
			if exe, err := os.Executable(); err == nil {
				packaged := filepath.Join(filepath.Dir(exe), "..", "Resources", "bt-engine", "mb-bt-engine")
				if _, err := os.Stat(packaged); err == nil {
					path = packaged
				}
			}
		}
		if path == "" {
			path = filepath.Join("resources", "darwin-arm64", "bt-engine", "mb-bt-engine")
		}
		if _, err := os.Stat(path); err != nil {
			return nil, errors.New("The BT download component is missing. Install a complete Shanhai build with BT support.")
		}
		if err := os.MkdirAll(c.directory, 0o700); err != nil {
			return nil, err
		}
		cmd := exec.Command(path, c.directory)
		input, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		output, err := cmd.StdoutPipe()
		if err != nil {
			input.Close()
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			input.Close()
			output.Close()
			return nil, err
		}
		c.cmd, c.input, c.output = cmd, input, bufio.NewReader(output)
	}
	if _, err := c.input.Write(append(append([]byte(nil), request...), '\n')); err != nil {
		c.stop()
		return nil, err
	}
	line, err := c.output.ReadBytes('\n')
	if err != nil {
		c.stop()
		return nil, fmt.Errorf("BT download component exited unexpectedly: %w", err)
	}
	var answer struct {
		Value json.RawMessage `json:"value"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal(line, &answer); err != nil {
		return nil, err
	}
	if answer.Error != "" {
		return nil, errors.New(answer.Error)
	}
	return answer.Value, nil
}

func (c *Client) stop() {
	if c.cmd == nil {
		return
	}
	c.input.Close()
	c.cmd.Wait()
	c.cmd, c.input, c.output = nil, nil, nil
}

func (c *Client) Close() {
	c.stream.mu.Lock()
	c.stream.closed = true
	if c.stream.server != nil {
		_ = c.stream.server.Close()
		c.stream.files = nil
	}
	c.stream.mu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.stop()
}

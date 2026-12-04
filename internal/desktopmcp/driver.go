package desktopmcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"time"
)

const maxDriverResponse = 24 << 20

func (c Config) request(ctx context.Context, method string, params any, result any) error {
	if !c.Enabled() {
		return errors.New("enable MCP in Shanhai Settings and restart Shanhai")
	}
	if err := c.checkDirectory(); err != nil {
		return err
	}
	info, err := os.Lstat(c.socket())
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("open Shanhai with MCP enabled to connect")
	}
	if err != nil {
		return err
	}
	if info.Mode().Type() != os.ModeSocket || !privateMode(info) {
		return errors.New("Shanhai's automation socket is not private to this account")
	}
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", c.socket())
	if err != nil {
		return errors.New("Shanhai is not reachable; restart it from MCP settings")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := conn.SetDeadline(time.Now().Add(22 * time.Second)); err != nil {
		return err
	}
	message := struct {
		ID     int    `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params,omitempty"`
	}{1, method, params}
	if err := json.NewEncoder(conn).Encode(message); err != nil {
		return err
	}
	reader := bufio.NewScanner(conn)
	reader.Buffer(make([]byte, 4096), maxDriverResponse)
	if !reader.Scan() {
		if err := reader.Err(); err != nil {
			return fmt.Errorf("Shanhai did not answer %s: %w", method, err)
		}
		return errors.New("Shanhai closed the automation connection")
	}
	var response struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(reader.Bytes(), &response); err != nil {
		return err
	}
	if response.Error != nil {
		if response.Error.Code == "unsupported" {
			return errors.New("finish the external sign-in or system dialog in Shanhai, then list its windows again")
		}
		return fmt.Errorf("%s: %s", response.Error.Code, response.Error.Message)
	}
	if response.ID != 1 || len(response.Result) == 0 {
		return errors.New("invalid response from Shanhai")
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(response.Result, result)
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 45 * time.Second}

func readJSON(ctx context.Context, method, endpoint, key string, body any, out any) error {
	return readJSONWithClient(ctx,client,method,endpoint,key,body,out)
}
func readJSONWithClient(ctx context.Context, hc *http.Client, method, endpoint, key string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return e
		}
		r = strings.NewReader(string(b))
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, r)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "StockPilot/0.1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, e := hc.Do(req)
	if e != nil {
		return errors.New("外部服务连接失败")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("外部服务 HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

var client = &http.Client{Timeout: 45 * time.Second}

var eastmoneyGate=struct{sync.Mutex;next map[string]time.Time}{next:map[string]time.Time{}}
func waitEastmoneySlot(ctx context.Context,host string)error{
 eastmoneyGate.Lock();now:=time.Now();slot:=now
 if next:=eastmoneyGate.next[host];next.After(slot){slot=next}
 eastmoneyGate.next[host]=slot.Add(120*time.Millisecond);eastmoneyGate.Unlock()
 wait:=time.Until(slot);if wait<=0{return nil}
 timer:=time.NewTimer(wait);defer timer.Stop()
 select{case <-ctx.Done():return ctx.Err();case <-timer.C:return nil}
}

func readJSON(ctx context.Context, method, endpoint, key string, body any, out any) error {
	if method!="GET"{return readJSONWithClient(ctx,client,method,endpoint,key,body,out)}
 // Only idempotent market reads are retried; never replay AI or notification POSTs.
 err:=readJSONWithClient(ctx,client,method,endpoint,key,body,out)
 if err==nil||ctx.Err()!=nil{return err}
 var status *httpStatusError
 if errors.As(err,&status)&&status.code<500&&status.code!=429{return err}
 if !errors.As(err,&status)&&!errors.Is(err,errExternalConnection){return err}
 timer:=time.NewTimer(600*time.Millisecond);defer timer.Stop()
 select{case <-ctx.Done():return ctx.Err();case <-timer.C:}
 return readJSONWithClient(ctx,client,method,endpoint,key,body,out)
}
func readJSONWithClient(ctx context.Context, hc *http.Client, method, endpoint, key string, body any, out any) (err error) {
	start:=time.Now();defer func(){recordSource(sourceCategory(endpoint,hc==aiHTTPClient),start,err)}()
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
	req.Header.Set("Accept","application/json")
	if strings.HasSuffix(strings.ToLower(req.URL.Hostname()),"eastmoney.com"){
		req.Header.Set("Referer","https://quote.eastmoney.com/")
		if e:=waitEastmoneySlot(ctx,req.URL.Hostname());e!=nil{return e}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if key!="" {
		// Do not forward credentials or paid POSTs through redirects.
		copyClient:=*hc;copyClient.CheckRedirect=func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse};hc=&copyClient
	}
	res, e := hc.Do(req)
	if e != nil {
		return errExternalConnection
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return &httpStatusError{code:res.StatusCode}
	}
	return decodeExternalJSON(res.Body,out,4<<20)
}

var errExternalConnection=errors.New("外部服务连接失败")
type httpStatusError struct{code int}
func(e *httpStatusError)Error()string{return fmt.Sprintf("外部服务 HTTP %d",e.code)}

func decodeExternalJSON(body io.Reader,out any,max int64)error{
 limited:=&io.LimitedReader{R:body,N:max+1}
 dec:=json.NewDecoder(limited)
 if e:=dec.Decode(out);e!=nil{return errors.New("外部服务 JSON 响应无效")}
 var extra any
 if e:=dec.Decode(&extra);e!=io.EOF||limited.N<=0{return errors.New("外部服务响应过大或含多余数据")}
 return nil
}

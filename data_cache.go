package main

import (
 "sync"
 "time"
)

// Bounded, in-process cache. Values are immutable after insertion.
// Expired data is never returned as current data.
type cacheEntry[T any] struct { value T; expires time.Time }
type ttlCache[T any] struct {
 mu sync.Mutex
 entries map[string]cacheEntry[T]
 capacity int
 ttl time.Duration
}
func(c *ttlCache[T])get(key string,now time.Time)(T,bool){
 c.mu.Lock();defer c.mu.Unlock()
 if v,ok:=c.entries[key];ok{
  if now.Before(v.expires){return v.value,true}
  delete(c.entries,key)
 }
 var zero T
 return zero,false
}
func(c *ttlCache[T])put(key string,v T,now time.Time){
 c.mu.Lock();defer c.mu.Unlock()
 if c.capacity<=0||c.ttl<=0{return}
 if c.entries==nil{c.entries=make(map[string]cacheEntry[T])}
 for k,e:=range c.entries{if !now.Before(e.expires){delete(c.entries,k)}}
 if _,ok:=c.entries[key];!ok&&len(c.entries)>=c.capacity{
  var oldest string
  var expires time.Time
  for k,e:=range c.entries{if expires.IsZero()||e.expires.Before(expires){oldest,expires=k,e.expires}}
  delete(c.entries,oldest)
 }
 c.entries[key]=cacheEntry[T]{v,now.Add(c.ttl)}
}
var marketContextCache=ttlCache[*MarketContext]{capacity:64,ttl:30*time.Second}
var companyContextCache=ttlCache[*CompanyContext]{capacity:64,ttl:10*time.Minute}
var stockSearchCache=ttlCache[[]Stock]{capacity:256,ttl:5*time.Minute}

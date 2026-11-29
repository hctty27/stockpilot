package main
import("testing";"time")
func TestTTLCacheBounded(t *testing.T){
 c:=ttlCache[int]{capacity:2,ttl:time.Minute}
 now:=time.Now()
 c.put("a",1,now);c.put("b",2,now.Add(time.Second));c.put("c",3,now.Add(2*time.Second))
 if _,ok:=c.get("a",now.Add(3*time.Second));ok{t.Fatal("oldest was not evicted")}
 if v,ok:=c.get("b",now.Add(3*time.Second));!ok||v!=2{t.Fatal("missing live entry")}
 if _,ok:=c.get("b",now.Add(61*time.Second));ok{t.Fatal("expired entry returned")}
 if len(c.entries)>2{t.Fatal("capacity exceeded")}
}

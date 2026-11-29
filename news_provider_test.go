package main
import("context";"errors";"testing")
func TestCleanNews(t *testing.T){
 rows:=[]News{{Title:"新闻一",URL:"https://example.com/a?utm_source=x"},{Title:"另一标题",URL:"https://example.com/a#anchor"},{Title:"新闻一",URL:"https://example.com/b"},{Title:"无效",URL:"javascript:alert(1)"},{Title:"新闻二",URL:"https://example.com/c"}}
 out:=cleanNews(rows,"Brave");if len(out)!=2||out[0].URL!="https://example.com/a"||out[0].Provider!="Brave"{t.Fatalf("%+v",out)}
}
func TestNewsFallback(t *testing.T){
 primary:=func(context.Context,Stock,string)([]News,error){return nil,errors.New("failure")}
 backup:=func(context.Context,Stock,string)([]News,error){return []News{{Title:"news",URL:"https://example.com/a"}},nil}
 out,source,e:=searchNewsWithFallback(context.Background(),Stock{},RuntimeConfig{TavilyKey:"a",BraveKey:"b"},primary,backup)
 if e!=nil||source!="Brave"||len(out)!=1{t.Fatalf("%+v %s %v",out,source,e)}
 _,source,e=searchNewsWithFallback(context.Background(),Stock{},RuntimeConfig{TavilyKey:"a",BraveKey:"b"},backup,primary)
 if e!=nil||source!="Tavily"{t.Fatal(source,e)}
}

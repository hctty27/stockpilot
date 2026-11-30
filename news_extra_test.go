package main
import("context";"errors";"strings";"testing";"time")

func TestNewsOrderAndConfigured(t *testing.T){
 t.Setenv("SEARXNG_URL","http://searxng:8080")
 c:=RuntimeConfig{BochaKey:"x",MiniMaxKey:"y",NewsOrder:"searxng, minimax,bocha,brave,serpapi,tavily"}
 p:=configuredNewsSources(c)
 if len(p)!=3||p[0].id!="searxng"||p[1].id!="minimax"||p[2].id!="bocha"||!newsConfigured(c){t.Fatalf("%+v",p)}
 if _,e:=parseNewsOrder("tavily,tavily,bocha,serpapi,minimax,searxng");e==nil{t.Fatal("duplicate")}
 if searxngEndpoint()!="http://searxng:8080/search"{t.Fatal("endpoint")}
 t.Setenv("SEARXNG_URL","https://user:password@host");if searxngEndpoint()!=""{t.Fatal("userinfo accepted")}
}
func TestExtendedNewsFallback(t *testing.T){
 bad:=func(context.Context,Stock,string)([]News,error){return nil,errors.New("secret")}
 good:=func(context.Context,Stock,string)([]News,error){return []News{{Title:"title",URL:"https://example.com/a"}},nil}
 rows,name,e:=runNewsSources(context.Background(),Stock{},[]newsSource{{"bocha","博查","x",bad},{"serpapi","SerpAPI","y",good}})
 if e!=nil||name!="SerpAPI"||len(rows)!=1||rows[0].Provider!="SerpAPI"{t.Fatalf("%s %v",name,e)}
 _,_,e=runNewsSources(context.Background(),Stock{},[]newsSource{{"bocha","博查","x",bad}})
 if e==nil||strings.Contains(e.Error(),"secret"){t.Fatal("credential error leaked")}
}
func TestNewsDateBounds(t *testing.T){
 now:=time.Date(2026,11,30,1,0,0,0,time.UTC)
 for _,s:=range []string{"2026-11-30","2026-11-16","2 days ago","","2026-11-29T10:00:00+08:00"}{if !newsDateUsable(s,now){t.Fatal(s)}}
 for _,s:=range []string{"2026-11-15","2026-12-01","2026-11-30T12:00:00+08:00"}{if newsDateUsable(s,now){t.Fatal(s)}}
}

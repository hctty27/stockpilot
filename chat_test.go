package main
import(
 "context"
 "database/sql"
 "errors"
 "strings"
 "testing"
 "time"
)
func TestChatPersistenceCAS(t *testing.T){
 a:=testApp(t);ctx:=context.Background()
 s:=ChatSession{ID:strings.Repeat("a",32),Stock:Stock{Code:"600105",Name:"测试"},Revision:1,Updated:time.Now(),Rounds:[]ChatRound{{Question:"问题",Answer:"回答",DataDate:"2026-11-30"}}}
 ok,e:=saveChat(ctx,a.db,s,0);if e!=nil||!ok{t.Fatal(ok,e)}
 got,e:=readChat(ctx,a.db,s.ID);if e!=nil||len(got.Rounds)!=1||got.Rounds[0].Answer!="回答"{t.Fatal(got,e)}
 list,e:=listChat(ctx,a.db);if e!=nil||len(list)!=1||len(list[0].Rounds)!=0{t.Fatal(list,e)}
 s.Revision=2;ok,e=saveChat(ctx,a.db,s,1);if e!=nil||!ok{t.Fatal(ok,e)}
 ok,e=saveChat(ctx,a.db,s,1);if e!=nil||ok{t.Fatal("stale CAS accepted",ok,e)}
 if _,e=a.db.Exec("DELETE FROM chat_sessions WHERE id=?",s.ID);e!=nil{t.Fatal(e)}
 ok,e=saveChat(ctx,a.db,s,2);if e!=nil||ok{t.Fatal("deleted session recreated",ok,e)}
 _,e=readChat(ctx,a.db,s.ID);if !errors.Is(e,sql.ErrNoRows){t.Fatal(e)}
}
func TestChatInputAndScopedHistory(t *testing.T){
 v:=ChatInput{Code:"600105",Question:"问题",SkillID:"bull_trend"}
 if !validChatInput(v){t.Fatal("valid input rejected")}
 v.Code="AAPL";if validChatInput(v){t.Fatal("invalid code accepted")}
 v=ChatInput{Code:"600105",Question:"问题",SkillIDs:[]string{"bull_trend","ma_golden_cross"}}
 if !validChatInput(v){t.Fatal("valid debate input rejected")}
 v.SkillIDs=[]string{"bull_trend","bull_trend"};if validChatInput(v){t.Fatal("duplicate debate strategy accepted")}
 v.SkillIDs=[]string{"bull_trend"};if validChatInput(v){t.Fatal("single item debate accepted")}
 v.SkillIDs=[]string{"bull_trend","ma_golden_cross"};v.SkillID="growth_quality";if validChatInput(v){t.Fatal("mixed single and debate mode accepted")}
 v.SkillID="";v.SkillIDs=[]string{"bull_trend","ma_golden_cross","growth_quality","wave_theory"};if validChatInput(v){t.Fatal("more than three strategies accepted")}
 r:=decisionFixture();r.Stock=Stock{Code:"600105"}
 s:=ChatSession{Rounds:[]ChatRound{{Question:"oldest",Answer:"a"},{Question:"q2",Answer:"a2"},{Question:"q3",Answer:"a3"},{Question:"q4",Answer:"a4"}}}
 m,e:=chatMessages(s,r,nil,"new question");if e!=nil||len(m)!=9||m[2].Content!="q2"||m[8].Content!="new question"{t.Fatal(m,e)}
 if strings.Contains(m[1].Content,"\"position\""){t.Fatal("position leaked")}
 registry,_,e:=loadSkillRegistry("");if e!=nil{t.Fatal(e)}
 skill,_:=registry.Get("wave_theory");r.Bars=nil
 if _,e=chatMessages(s,r,&skill,"question");e==nil{t.Fatal("missing evidence accepted")}
}

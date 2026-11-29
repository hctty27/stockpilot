package main

import (
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
)
func testApp(t *testing.T)*App{
 t.Helper()
 dir:=t.TempDir()
 db,s,e:=openState(filepath.Join(dir,"stockpilot.db"),filepath.Join(dir,"state.json"))
 if e!=nil{t.Fatal(e)}
 t.Cleanup(func(){db.Close()})
 return &App{db:db,state:s,token:"long-password"}
}
func TestLegacyMigration(t *testing.T){
 dir:=t.TempDir();legacy:=filepath.Join(dir,"state.json");path:=filepath.Join(dir,"stockpilot.db")
 old:=State{Stocks:[]Stock{{Code:"600105",Name:"永鼎股份"}},Reports:[]Report{{ID:"first",Status:"done"}},LastScheduled:"2026-11-29",AI:&AIConfig{BaseURL:"https://example.com/v1",Model:"test",APIKey:"secret"}}
 b,e:=json.Marshal(old);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(legacy,b,0600);e!=nil{t.Fatal(e)}
 db,s,e:=openState(path,legacy);if e!=nil{t.Fatal(e)}
 if len(s.Stocks)!=1||len(s.Reports)!=1||s.AI==nil||s.AI.APIKey!="secret"||s.LastScheduled!=old.LastScheduled{t.Fatalf("migration incomplete")}
 s.Stocks=append(s.Stocks,Stock{Code:"002185"});if e=saveState(db,s);e!=nil{t.Fatal(e)}
 db.Close()
 db,s,e=openState(path,legacy);if e!=nil{t.Fatal(e)};defer db.Close()
 if len(s.Stocks)!=2{t.Fatal("legacy reimport overwrote DB")}
 kept,e:=os.ReadFile(legacy);if e!=nil||string(kept)!=string(b){t.Fatal("legacy modified")}
}
func TestMigrationRejectsInvalidJSON(t *testing.T){
 dir:=t.TempDir();legacy:=filepath.Join(dir,"state.json")
 if e:=os.WriteFile(legacy,[]byte("{"),0600);e!=nil{t.Fatal(e)}
 db,_,e:=openState(filepath.Join(dir,"db"),legacy)
 if e==nil{db.Close();t.Fatal("accepted invalid legacy")}
}
func TestStorageTransactionRollback(t *testing.T){
 a:=testApp(t);a.state.Stocks=[]Stock{{Code:"600105",Name:"old"}}
 if e:=a.save();e!=nil{t.Fatal(e)}
 a.state.Stocks=[]Stock{{Code:"002185"},{Code:"002185"}}
 if e:=a.save();e==nil{t.Fatal("duplicate unexpectedly persisted")}
 s,e:=loadState(a.db);if e!=nil||len(s.Stocks)!=1||s.Stocks[0].Code!="600105"{t.Fatal("transaction rollback failed",e)}
}

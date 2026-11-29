package main

import (
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"

 _ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS stocks (
 code TEXT PRIMARY KEY, name TEXT NOT NULL, ordinal INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS reports (
 id TEXT PRIMARY KEY, ordinal INTEGER NOT NULL, payload BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS settings (
 key TEXT PRIMARY KEY, value BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
 token_hash TEXT PRIMARY KEY, expires_at INTEGER NOT NULL, created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires_at);`

func openState(path,legacy string)(*sql.DB,State,error){
 state:=State{Stocks:[]Stock{},Reports:[]Report{}}
 if filepath.Clean(path)==filepath.Clean(legacy){return nil,state,errors.New("database and legacy paths must differ")}
 if e:=os.MkdirAll(filepath.Dir(path),0700);e!=nil{return nil,state,e}
 f,e:=os.OpenFile(path,os.O_CREATE|os.O_RDWR,0600)
 if e!=nil{return nil,state,e}
 if e=f.Close();e!=nil{return nil,state,e}
 if e=os.Chmod(path,0600);e!=nil{return nil,state,e}
 db,e:=sql.Open("sqlite",path)
 if e!=nil{return nil,state,e}
 db.SetMaxOpenConns(1)
 db.SetMaxIdleConns(1)
 closeOnErr:=func(err error)(*sql.DB,State,error){db.Close();return nil,state,err}
 for _,stmt:=range []string{"PRAGMA busy_timeout=5000","PRAGMA journal_mode=DELETE","PRAGMA synchronous=FULL",schema}{
  if _,e=db.Exec(stmt);e!=nil{return closeOnErr(e)}
 }
 var version string
 e=db.QueryRow("SELECT value FROM settings WHERE key='schema_version'").Scan(&version)
 if errors.Is(e,sql.ErrNoRows){
  // The old JSON is read only, and the migration marker is committed with the data.
  // A malformed legacy file aborts migration rather than silently creating empty state.
  b,readErr:=os.ReadFile(legacy)
  if readErr==nil {
   if e=json.Unmarshal(b,&state);e!=nil{return closeOnErr(fmt.Errorf("legacy JSON: %w",e))}
  } else if !os.IsNotExist(readErr){return closeOnErr(readErr)}
  if e=saveState(db,state);e!=nil{return closeOnErr(e)}
 }else if e!=nil{return closeOnErr(e)
 }else if version!="1"{return closeOnErr(fmt.Errorf("unsupported schema version %s",version))
 }else{
  state,e=loadState(db)
  if e!=nil{return closeOnErr(e)}
 }
 if state.Stocks==nil{state.Stocks=[]Stock{}}
 if state.Reports==nil{state.Reports=[]Report{}}
 return db,state,nil
}
func loadState(db *sql.DB)(State,error){
 s:=State{Stocks:[]Stock{},Reports:[]Report{}}
 rows,e:=db.Query("SELECT code,name FROM stocks ORDER BY ordinal")
 if e!=nil{return s,e}
 for rows.Next(){var v Stock;if e=rows.Scan(&v.Code,&v.Name);e!=nil{rows.Close();return s,e};s.Stocks=append(s.Stocks,v)}
 e=rows.Err();rows.Close();if e!=nil{return s,e}
 rows,e=db.Query("SELECT payload FROM reports ORDER BY ordinal")
 if e!=nil{return s,e}
 for rows.Next(){var b []byte;var r Report;if e=rows.Scan(&b);e==nil{e=json.Unmarshal(b,&r)};if e!=nil{rows.Close();return s,e};s.Reports=append(s.Reports,r)}
 e=rows.Err();rows.Close();if e!=nil{return s,e}
 e=db.QueryRow("SELECT value FROM settings WHERE key='last_scheduled'").Scan(&s.LastScheduled)
 if e!=nil && !errors.Is(e,sql.ErrNoRows){return s,e}
 var b []byte
 e=db.QueryRow("SELECT value FROM settings WHERE key='ai'").Scan(&b)
 if e==nil{if e=json.Unmarshal(b,&s.AI);e!=nil{return s,e}}else if !errors.Is(e,sql.ErrNoRows){return s,e}
 e=db.QueryRow("SELECT value FROM settings WHERE key='runtime'").Scan(&b)
 if e==nil{if e=json.Unmarshal(b,&s.Runtime);e!=nil{return s,e}}else if !errors.Is(e,sql.ErrNoRows){return s,e}
 return s,nil
}
func saveState(db *sql.DB,s State)error{
 if db==nil{return errors.New("database unavailable")}
 tx,e:=db.Begin()
 if e!=nil{return e}
 defer tx.Rollback()
 // Small bounded single-user snapshot; all rows and settings change atomically.
 for _,q:=range []string{"DELETE FROM stocks","DELETE FROM reports"}{
  if _,e=tx.Exec(q);e!=nil{return e}
 }
 for i,v:=range s.Stocks{
  if _,e=tx.Exec("INSERT INTO stocks(code,name,ordinal) VALUES(?,?,?)",v.Code,v.Name,i);e!=nil{return e}
 }
 for i,v:=range s.Reports{
  b,e:=json.Marshal(v);if e!=nil{return e}
  if _,e=tx.Exec("INSERT INTO reports(id,ordinal,payload) VALUES(?,?,?)",v.ID,i,b);e!=nil{return e}
 }
 b,e:=json.Marshal(s.AI);if e!=nil{return e}
 runtime,e:=json.Marshal(s.Runtime);if e!=nil{return e}
 for key,val:=range map[string][]byte{"schema_version":[]byte("1"),"last_scheduled":[]byte(s.LastScheduled),"ai":b,"runtime":runtime}{
  if _,e=tx.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",key,val);e!=nil{return e}
 }
 return tx.Commit()
}
func (a *App) save()error{return saveState(a.db,a.state)}

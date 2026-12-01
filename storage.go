package main

import (
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strings"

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
CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS monitor_events (id TEXT PRIMARY KEY, kind TEXT NOT NULL, created INTEGER NOT NULL, status TEXT NOT NULL, payload BLOB NOT NULL);
CREATE INDEX IF NOT EXISTS monitor_events_created ON monitor_events(created);
CREATE TABLE IF NOT EXISTS screening_runs (id TEXT PRIMARY KEY, created_at INTEGER NOT NULL, status TEXT NOT NULL, payload BLOB NOT NULL);
CREATE INDEX IF NOT EXISTS screening_runs_created ON screening_runs(created_at);
CREATE TABLE IF NOT EXISTS chat_sessions (id TEXT PRIMARY KEY, updated_at INTEGER NOT NULL, revision INTEGER NOT NULL, payload BLOB NOT NULL);
CREATE INDEX IF NOT EXISTS chat_sessions_updated ON chat_sessions(updated_at);`

func openState(path,legacy string)(*sql.DB,State,error){
 state:=State{Stocks:[]Stock{},Reports:[]Report{}}
 if _,e:=configCipher();e!=nil{return nil,state,e}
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
 for _,stmt:=range []string{"PRAGMA busy_timeout=5000","PRAGMA journal_mode=DELETE","PRAGMA synchronous=FULL","PRAGMA secure_delete=ON",schema}{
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
 if e==nil{b,e=decodeConfig("ai",b);if e!=nil{return s,e};if e=json.Unmarshal(b,&s.AI);e!=nil{return s,e}}else if !errors.Is(e,sql.ErrNoRows){return s,e}
 e=db.QueryRow("SELECT value FROM settings WHERE key='runtime'").Scan(&b)
 if e==nil{b,e=decodeConfig("runtime",b);if e!=nil{return s,e};if e=json.Unmarshal(b,&s.Runtime);e!=nil{return s,e}}else if !errors.Is(e,sql.ErrNoRows){return s,e}
 e=db.QueryRow("SELECT value FROM settings WHERE key='positions'").Scan(&b)
 if e==nil{if e=json.Unmarshal(b,&s.Positions);e!=nil{return s,e}}else if !errors.Is(e,sql.ErrNoRows){return s,e}
 e=db.QueryRow("SELECT value FROM settings WHERE key='ledgers'").Scan(&b)
 if e==nil{if e=json.Unmarshal(b,&s.Ledgers);e!=nil{return s,e}}else if !errors.Is(e,sql.ErrNoRows){return s,e}
 if e=validatePositions(s);e!=nil{return s,e}
 if e=validateLedgers(s);e!=nil{return s,e}
 return s,nil
}
func saveState(db *sql.DB,s State)error{
 if db==nil{return errors.New("database unavailable")}
 if e:=validatePositions(s);e!=nil{return e}
 if e:=validateLedgers(s);e!=nil{return e}
 tx,e:=db.Begin()
 if e!=nil{return e}
 defer tx.Rollback()
 // Preserve rows that have not changed; reject duplicate identifiers before writing.
 stockIDs:=make([]string,0,len(s.Stocks));seen:=map[string]bool{}
 for _,v:=range s.Stocks{if seen[v.Code]{return errors.New("duplicate stock code")};seen[v.Code]=true;stockIDs=append(stockIDs,v.Code)}
 reportIDs:=make([]string,0,len(s.Reports));seen=map[string]bool{}
 for _,v:=range s.Reports{if seen[v.ID]{return errors.New("duplicate report ID")};seen[v.ID]=true;reportIDs=append(reportIDs,v.ID)}
 if e=deleteMissing(tx,"stocks","code",stockIDs);e!=nil{return e}
 if e=deleteMissing(tx,"reports","id",reportIDs);e!=nil{return e}
 for i,v:=range s.Stocks{
  if _,e=tx.Exec("INSERT INTO stocks(code,name,ordinal) VALUES(?,?,?) ON CONFLICT(code) DO UPDATE SET name=excluded.name,ordinal=excluded.ordinal WHERE stocks.name IS NOT excluded.name OR stocks.ordinal IS NOT excluded.ordinal",v.Code,v.Name,i);e!=nil{return e}
 }
 for i,v:=range s.Reports{
  b,e:=json.Marshal(v);if e!=nil{return e}
  if _,e=tx.Exec("INSERT INTO reports(id,ordinal,payload) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET ordinal=excluded.ordinal,payload=excluded.payload WHERE reports.ordinal IS NOT excluded.ordinal OR reports.payload IS NOT excluded.payload",v.ID,i,b);e!=nil{return e}
 }
 b,e:=json.Marshal(s.AI);if e!=nil{return e}
 runtime,e:=json.Marshal(s.Runtime);if e!=nil{return e}
 positions,e:=json.Marshal(s.Positions);if e!=nil{return e}
 ledgers,e:=json.Marshal(s.Ledgers);if e!=nil{return e}
 for key,val:=range map[string][]byte{"ledgers":ledgers,"positions":positions,"schema_version":[]byte("1"),"last_scheduled":[]byte(s.LastScheduled),"ai":b,"runtime":runtime}{
  if key=="ai"||key=="runtime" {
   val,e=prepareConfig(tx,key,val);if e!=nil{return e}
  }
  if _,e=tx.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value WHERE settings.value IS NOT excluded.value",key,val);e!=nil{return e}
 }
 return tx.Commit()
}
func (a *App) save()error{return saveState(a.db,a.state)}

func deleteMissing(tx *sql.Tx,table,column string,ids []string)error{
 // Callers use only fixed internal table and column identifiers.
 if len(ids)==0{_,e:=tx.Exec("DELETE FROM "+table);return e}
 placeholders:=make([]string,len(ids));args:=make([]any,len(ids))
 for i,id:=range ids{placeholders[i]="?";args[i]=id}
 _,e:=tx.Exec("DELETE FROM "+table+" WHERE "+column+" NOT IN ("+strings.Join(placeholders,",")+")",args...)
 return e
}

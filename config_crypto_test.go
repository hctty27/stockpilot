package main

import (
 "bytes"
 "path/filepath"
 "strings"
 "testing"
)
func TestEncryptedConfigMigration(t *testing.T){
 t.Setenv("CONFIG_ENCRYPTION_KEY","")
 dir:=t.TempDir();path:=filepath.Join(dir,"db");legacy:=filepath.Join(dir,"legacy.json")
 db,s,e:=openState(path,legacy);if e!=nil{t.Fatal(e)}
 s.AI=&AIConfig{BaseURL:"https://example.com/v1",Model:"model",APIKey:"secret-example"}
 s.Runtime=&RuntimeConfig{ScheduleTime:"08:00",TavilyKey:"another-secret"}
 if e=saveState(db,s);e!=nil{t.Fatal(e)}
 db.Close()
 key:=strings.Repeat("01",32)
 t.Setenv("CONFIG_ENCRYPTION_KEY",key)
 db,s,e=openState(path,legacy);if e!=nil{t.Fatal(e)}
 if e=saveState(db,s);e!=nil{t.Fatal(e)}
 var first,second []byte
 if e=db.QueryRow("SELECT value FROM settings WHERE key='ai'").Scan(&first);e!=nil{t.Fatal(e)}
 if !bytes.HasPrefix(first,[]byte(encryptedPrefix))||bytes.Contains(first,[]byte("secret-example")){t.Fatal("plaintext configuration")}
 if e=saveState(db,s);e!=nil{t.Fatal(e)}
 if e=db.QueryRow("SELECT value FROM settings WHERE key='ai'").Scan(&second);e!=nil||!bytes.Equal(first,second){t.Fatal("unchanged config rewritten",e)}
 db.Close()
 db,s,e=openState(path,legacy);if e!=nil{t.Fatal(e)}
 if s.AI.APIKey!="secret-example"||s.Runtime.TavilyKey!="another-secret"{t.Fatal("decryption mismatch")}
 db.Close()
 for _,wrong:=range []string{"",strings.Repeat("02",32),"invalid"}{
  t.Setenv("CONFIG_ENCRYPTION_KEY",wrong)
  db,_,e=openState(path,legacy);if e==nil{db.Close();t.Fatal("bad key accepted")}
 }
 t.Setenv("CONFIG_ENCRYPTION_KEY",key)
 db,s,e=openState(path,legacy);if e!=nil{t.Fatal(e)};defer db.Close()
 if s.AI.APIKey!="secret-example"{t.Fatal("data lost after bad key")}
}

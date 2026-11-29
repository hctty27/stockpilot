package main

import (
 "bytes"
 "crypto/aes"
 "crypto/cipher"
 "database/sql"
 "encoding/hex"
 "errors"
 "fmt"
 "os"
 "strings"
)

const encryptedPrefix = "spenc:v1:"
func configCipher()(cipher.AEAD,error){
 raw:=os.Getenv("CONFIG_ENCRYPTION_KEY")
 if raw==""{return nil,nil}
 key,e:=hex.DecodeString(raw)
 if e!=nil||len(key)!=32{return nil,errors.New("CONFIG_ENCRYPTION_KEY must be 64 hexadecimal characters (32 random bytes)")}
 block,e:=aes.NewCipher(key);if e!=nil{return nil,e}
 return cipher.NewGCMWithRandomNonce(block)
}
func decodeConfig(name string,stored []byte)([]byte,error){
 if !bytes.HasPrefix(stored,[]byte(encryptedPrefix)){return stored,nil}
 a,e:=configCipher();if e!=nil{return nil,e}
 if a==nil{return nil,errors.New("encrypted settings require CONFIG_ENCRYPTION_KEY; restore the original key")}
 cipherText,e:=hex.DecodeString(strings.TrimPrefix(string(stored),encryptedPrefix))
 if e!=nil{return nil,fmt.Errorf("invalid encrypted %s configuration",name)}
 plain,e:=a.Open(nil,nil,cipherText,[]byte("stockpilot:settings:"+name))
 if e!=nil{return nil,fmt.Errorf("cannot decrypt %s configuration; check CONFIG_ENCRYPTION_KEY",name)}
 return plain,nil
}
func prepareConfig(tx *sql.Tx,name string,plain []byte)([]byte,error){
 a,e:=configCipher();if e!=nil{return nil,e}
 var old []byte
 e=tx.QueryRow("SELECT value FROM settings WHERE key=?",name).Scan(&old)
 if e!=nil&&!errors.Is(e,sql.ErrNoRows){return nil,e}
 if e==nil{
  decoded,err:=decodeConfig(name,old);if err!=nil{return nil,err}
  // Keep existing randomized ciphertext for unchanged settings.
  if bytes.Equal(decoded,plain)&&(a==nil||bytes.HasPrefix(old,[]byte(encryptedPrefix))){return old,nil}
 }
 if a==nil{return plain,nil}
 sealed:=a.Seal(nil,nil,plain,[]byte("stockpilot:settings:"+name))
 return []byte(encryptedPrefix+hex.EncodeToString(sealed)),nil
}

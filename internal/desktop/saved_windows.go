package desktop

import (
 "runtime"
 "syscall"
 "unsafe"
)

type winBlob struct {
 size uint32
 data *byte
}

func init() {
 dll:=syscall.NewLazyDLL("crypt32.dll")
 protect:=dll.NewProc("CryptProtectData")
 unprotect:=dll.NewProc("CryptUnprotectData")
 vaultCrypt=func(input,entropy []byte,seal bool)([]byte,error){
  if len(input)==0 || len(entropy)==0{return nil,errNative}
  in:=winBlob{uint32(len(input)),&input[0]}
  extra:=winBlob{uint32(len(entropy)),&entropy[0]}
  var out winBlob
  proc:=protect
  if !seal {proc=unprotect}
  ok,_,err:=proc.Call(uintptr(unsafe.Pointer(&in)),0,uintptr(unsafe.Pointer(&extra)),0,0,1,uintptr(unsafe.Pointer(&out)))
  runtime.KeepAlive(input)
  runtime.KeepAlive(entropy)
  if ok==0{return nil,err}
  defer syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(out.data))))
  buf:=unsafe.Slice(out.data,out.size)
  result:=append([]byte(nil),buf...)
  clear(buf)
  return result,nil
 }
}

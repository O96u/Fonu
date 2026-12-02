package api

import("bytes";"mime/multipart";"net/http/httptest";"testing")

func TestRestoreMultipartStreamsAndRejectsDuplicates(t *testing.T){
 for _,duplicate:=range []bool{false,true}{
  var payload,got bytes.Buffer
  m:=multipart.NewWriter(&payload)
  f,_:=m.CreateFormFile("file","backup.tar.gz");_,_=f.Write([]byte("archive"))
  _=m.WriteField("original_key","key")
  if duplicate{f,_=m.CreateFormFile("file","other.tar.gz");_,_=f.Write([]byte("other"))}
  _=m.Close()
  r:=httptest.NewRequest("POST","/api/backup/restore",&payload);r.Header.Set("Content-Type",m.FormDataContentType())
  key,err:=receiveRestoreMultipart(r,&got)
  if duplicate{if err==nil{t.Fatal("duplicate accepted")}}else if err!=nil||key!="key"||got.String()!="archive"{t.Fatalf("%q %q %v",key,got.String(),err)}
 }
}

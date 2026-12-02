package main
import("encoding/json";"net/http";"net/http/httptest";"testing";"io";"strings")
func TestDeployAndVerify(t *testing.T){
 data:=[]byte("keep;\n");var saved []byte;active:=false;sets:=0;var host string
 server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  u,p,ok:=r.BasicAuth();if !ok||u!="user"||p!="pass"{w.WriteHeader(401);return}
  send:=func(v any){if e:=json.NewEncoder(w).Encode(v);e!=nil{t.Error(e)}}
  switch r.URL.Path{
  case "/.well-known/jmap":send(map[string]any{"apiUrl":host+"/api","uploadUrl":host+"/upload/{accountId}","downloadUrl":host+"/download/{accountId}/{blobId}/{name}?type={type}","primaryAccounts":map[string]string{sieve:"a"},"accounts":map[string]any{"a":map[string]any{"accountCapabilities":map[string]any{sieve:map[string]any{}}}}})
  case "/upload/a":b,_:=io.ReadAll(r.Body);saved=b;send(map[string]any{"accountId":"a","blobId":"temporary","size":len(b)})
  case "/download/a/permanent/script.sieve":w.Write(saved)
  case "/api":
   var req struct{MethodCalls [][]json.RawMessage};json.NewDecoder(r.Body).Decode(&req);var m string;json.Unmarshal(req.MethodCalls[0][0],&m)
   result:=map[string]any{"accountId":"a"}
   switch m{
   case "SieveScript/get":list:=[]script{};if active{list=append(list,script{ID:"id",Name:"test",Blob:"permanent",Active:true})};result["list"]=list;result["state"]="state"
   case "SieveScript/set":sets++;active=true;result["created"]=map[string]script{"new":{ID:"id",Blob:"permanent",Active:true}}
   default:t.Errorf("unexpected method %s",m)
   };send(map[string]any{"methodResponses":[][]any{{m,result,"0"}}})
  default:t.Errorf("unexpected path %s",r.URL.Path);w.WriteHeader(404)
  }
 }));defer server.Close();host=server.URL
 c,e:=newClient(config{Server:host,Username:"user",Password:"pass",Name:"test",Activate:true},server.Client());if e!=nil{t.Fatal(e)};if e=c.discover();e!=nil{t.Fatal(e)}
 if e=c.deploy(data);e!=nil{t.Fatal(e)};if e=c.deploy(data);e!=nil{t.Fatal(e)};if sets!=1{t.Fatalf("expected one set, got %d",sets)}
 if e=c.verify([]byte("discard;\n"),"",true);e==nil{t.Fatal("expected mismatch")};if e=c.verify(data,"wrong",true);e==nil{t.Fatal("expected ID mismatch")}
 if _,e=c.request("GET","https://example.com/","",nil);e==nil||!strings.Contains(e.Error(),"untrusted"){t.Fatal("expected untrusted origin rejection")}
}
func TestNoRedirect(t *testing.T){
 s:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){http.Redirect(w,r,"https://example.com/",302)}));defer s.Close()
 c,e:=newClient(config{Server:s.URL,Username:"u",Password:"p"},s.Client());if e!=nil{t.Fatal(e)}
 if _,e=c.request("GET",s.URL,"",nil);e==nil{t.Fatal("expected redirect rejection")}
}

func TestTrustedDiscoveryRedirect(t *testing.T){
 target:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  u,p,ok:=r.BasicAuth();if !ok||u!="u"||p!="p"{w.WriteHeader(401);return};w.Write([]byte("ok"))
 }));defer target.Close()
 start:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){http.Redirect(w,r,target.URL,307)}));defer start.Close()
 c,e:=newClient(config{Server:start.URL,TrustedOrigin:target.URL,Username:"u",Password:"p"},start.Client());if e!=nil{t.Fatal(e)}
 b,e:=c.request("GET",start.URL,"",nil);if e!=nil||string(b)!="ok"{t.Fatalf("trusted redirect failed: %s %v",b,e)}
 if _,e=c.request("POST",start.URL,"application/json",nil);e==nil{t.Fatal("mutation redirect must fail")}
}

func TestReverseProxyRouting(t *testing.T){
 s:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path!="/jmap/download/a/b/script.sieve"||r.URL.Query().Get("type")!="application/sieve"{t.Errorf("unexpected URL: %s",r.URL)}
  u,p,ok:=r.BasicAuth();if !ok||u!="u"||p!="p"{w.WriteHeader(401);return}
  w.Write([]byte("keep;"))
 }));defer s.Close()
 c,e:=newClient(config{Server:s.URL,RewriteOrigin:"https://internal.example",Username:"u",Password:"p"},s.Client());if e!=nil{t.Fatal(e)}
 b,e:=c.request("GET","https://internal.example/jmap/download/a/b/script.sieve?type=application%2Fsieve","",nil);if e!=nil||string(b)!="keep;"{t.Fatalf("routing failed: %s %v",b,e)}
 if _,e=c.request("GET","https://other.example/jmap/","",nil);e==nil{t.Fatal("unrelated origin was accepted")}
 if _,e=c.request("GET","http://internal.example/jmap/","",nil);e==nil{t.Fatal("HTTP URL was accepted")}
 if _,e=newClient(config{Server:s.URL,RewriteOrigin:"https://internal.example/path",Username:"u",Password:"p"},s.Client());e==nil{t.Fatal("rewrite origin accepted a path")}
}

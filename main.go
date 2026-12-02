package main

import (
 "bytes"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "time"
)

const core = "urn:ietf:params:jmap:core"
const sieve = "urn:ietf:params:jmap:sieve"
const limit = 64 << 20

type config struct { Server, Username, Password, Token, File, Name, Mode, Account, TrustedOrigin, RewriteOrigin string; Activate, RequireActive bool }
type session struct {
 API string `json:"apiUrl"`
 Upload string `json:"uploadUrl"`
 Download string `json:"downloadUrl"`
 Primary map[string]string `json:"primaryAccounts"`
 Accounts map[string]struct{ Capabilities map[string]json.RawMessage `json:"accountCapabilities"` } `json:"accounts"`
}
type script struct { ID string `json:"id"`; Name string `json:"name"`; Blob string `json:"blobId"`; Active bool `json:"isActive"` }
type listing struct { State string; List []script }
type client struct { cfg config; http *http.Client; origin, trusted string; sess session; account string }
func origin(s string) (string,error) {
 u,e:=url.Parse(s); if e!=nil || u.Scheme!="https" || u.Host=="" || u.User!=nil {return "",errors.New("expected HTTPS URL without embedded credentials")}
 return strings.ToLower(u.Scheme+"://"+u.Host),nil
}
func newClient(c config, h *http.Client) (*client,error) {
 o,e:=origin(c.Server); if e!=nil{return nil,e}
 t:=""; if c.TrustedOrigin!="" {t,e=origin(c.TrustedOrigin); if e!=nil{return nil,e}}
 if c.RewriteOrigin!="" {
  r,err:=origin(c.RewriteOrigin); if err!=nil{return nil,err}
  if r!=strings.TrimSuffix(strings.ToLower(c.RewriteOrigin),"/") || r==o {return nil,errors.New("rewrite-origin must be a distinct HTTPS origin without a path")}
  c.RewriteOrigin=r
 }
 if (c.Token!="" && (c.Username!="" || c.Password!="")) || (c.Token=="" && (c.Username=="" || c.Password=="")) {return nil,errors.New("provide either username/password or token")}
 hc:=*h; hc.CheckRedirect=func(req *http.Request, via []*http.Request)error{
  // Never replay a mutation, downgrade HTTPS, or forward credentials to an unknown origin.
  if len(via)>=5 || len(via)==0 || via[0].Method!="GET" || req.Method!="GET" {return http.ErrUseLastResponse}
  target,e:=origin(req.URL.String());if e!=nil || (target!=o && target!=t){return http.ErrUseLastResponse}
  req.Header.Set("Authorization",via[0].Header.Get("Authorization"))
  return nil
 }
 return &client{cfg:c,http:&hc,origin:o,trusted:t},nil
}
// A configured reverse proxy can serve the same JMAP paths as the advertised origin.
func (c *client) route(raw string)(string,error){
 o,e:=origin(raw);if e!=nil{return "",e}
 if c.cfg.RewriteOrigin!="" && o==c.cfg.RewriteOrigin {
  u,e:=url.Parse(raw);if e!=nil{return "",e}; target,e:=url.Parse(c.origin);if e!=nil{return "",e}
  u.Scheme=target.Scheme;u.Host=target.Host
  return u.String(),nil
 }
 return raw,nil
}
func (c *client) request(method, raw, media string, body []byte) ([]byte,error) {
 raw,e:=c.route(raw);if e!=nil{return nil,e}
 o,e:=origin(raw); if e!=nil || (o!=c.origin && o!=c.trusted) {return nil,errors.New("JMAP endpoint has an untrusted origin; configure trusted-origin explicitly")}
 req,e:=http.NewRequest(method,raw,bytes.NewReader(body)); if e!=nil{return nil,errors.New("invalid JMAP request URL")}
 if c.cfg.Token!="" {req.Header.Set("Authorization","Bearer "+c.cfg.Token)} else {req.SetBasicAuth(c.cfg.Username,c.cfg.Password)}
 if media!="" {req.Header.Set("Content-Type",media)}
 resp,e:=c.http.Do(req); if e!=nil{return nil,fmt.Errorf("%s request failed: %w",method,e)}
 defer resp.Body.Close()
 if resp.StatusCode<200 || resp.StatusCode>=300{return nil,fmt.Errorf("%s request returned HTTP %d",method,resp.StatusCode)}
 b,e:=io.ReadAll(io.LimitReader(resp.Body,limit+1)); if e!=nil{return nil,e}; if len(b)>limit{return nil,errors.New("response exceeds size limit")}; return b,nil
}
func (c *client) discover() error {
 raw,e:=c.request("GET",c.origin+"/.well-known/jmap","",nil); if e!=nil{return fmt.Errorf("session discovery: %w",e)}
 if e=json.Unmarshal(raw,&c.sess);e!=nil{return fmt.Errorf("invalid JMAP session: %w",e)}
 c.account=c.cfg.Account; if c.account==""{c.account=c.sess.Primary[sieve]}
 if c.account==""{return errors.New("no primary Sieve account; specify account-id")}
 a,ok:=c.sess.Accounts[c.account]; if !ok{return errors.New("Sieve account not found")}
 if _,ok=a.Capabilities[sieve];!ok{return errors.New("account does not advertise JMAP Sieve")}
 if c.sess.API=="" || c.sess.Upload=="" || c.sess.Download==""{return errors.New("session is missing endpoint URLs")}
 return nil
}
func (c *client) call(method string,args map[string]any,out any) error {
 args["accountId"]=c.account
 body,e:=json.Marshal(map[string]any{"using":[]string{core,sieve},"methodCalls":[][]any{{method,args,"0"}}});if e!=nil{return e}
 data,e:=c.request("POST",c.sess.API,"application/json",body);if e!=nil{return fmt.Errorf("%s: %w",method,e)}
 var r struct{ MethodResponses [][]json.RawMessage }
 if e=json.Unmarshal(data,&r);e!=nil{return e}
 if len(r.MethodResponses)!=1 || len(r.MethodResponses[0])!=3{return fmt.Errorf("%s: unexpected JMAP response",method)}
 v:=r.MethodResponses[0];var name,tag string
 if json.Unmarshal(v[0],&name)!=nil || json.Unmarshal(v[2],&tag)!=nil || tag!="0" {return errors.New("invalid JMAP response correlation")}
 if name!=method{return fmt.Errorf("%s: unexpected method response %s",method,name)}
 var account struct{AccountID string};if e=json.Unmarshal(v[1],&account);e!=nil{return e};if account.AccountID!=c.account{return errors.New("unexpected response account")}
 return json.Unmarshal(v[1],out)
}
func (c *client) get() (listing,error) {
 var l listing
 e:=c.call("SieveScript/get",map[string]any{"properties":[]string{"id","name","blobId","isActive"}},&l)
 if e==nil && (l.List==nil || l.State==""){e=errors.New("incomplete SieveScript/get response")}
 return l,e
}
func find(l listing,name string)(*script,error){
 var found *script
 for _,s:=range l.List{if s.Name==name{if found!=nil{return nil,errors.New("duplicate remote script name")};if s.ID==""||s.Blob==""{return nil,errors.New("incomplete script metadata")};x:=s;found=&x}}
 return found,nil
}
func expand(raw string, vars map[string]string)(string,error){
 for k,v:=range vars{raw=strings.ReplaceAll(raw,"{"+k+"}",url.PathEscape(v))}
 if strings.ContainsAny(raw,"{}"){return "",errors.New("unsupported JMAP URL template")}
 return raw,nil
}
func (c *client) download(s *script)([]byte,error){
 u,e:=expand(c.sess.Download,map[string]string{"accountId":c.account,"blobId":s.Blob,"name":"script.sieve","type":"application/sieve"});if e!=nil{return nil,e}
 b,e:=c.request("GET",u,"",nil);if e!=nil{return nil,fmt.Errorf("download stored script: %w",e)};return b,nil
}
func (c *client) verify(data []byte, id string, active bool)error{
 l,e:=c.get();if e!=nil{return e};s,e:=find(l,c.cfg.Name);if e!=nil{return e}
 if s==nil{return errors.New("remote script not found")};if id!=""&&s.ID!=id{return errors.New("remote script ID changed")}
 if active&&!s.Active{return errors.New("remote script is not active")}
 b,e:=c.download(s);if e!=nil{return e};if !bytes.Equal(b,data){return errors.New("remote script content differs from local file")}
 fmt.Printf("Verified remote Sieve script contents (active: %t)\n",s.Active);return nil
}
func (c *client) deploy(data []byte)error{
 l,e:=c.get();if e!=nil{return e};s,e:=find(l,c.cfg.Name);if e!=nil{return e}
 args:=map[string]any{"ifInState":l.State}
 id:="";same:=false
 if s!=nil{id=s.ID;b,e:=c.download(s);if e!=nil{return e};same=bytes.Equal(b,data);if same&&(!c.cfg.Activate||s.Active){return c.verify(data,id,c.cfg.Activate)}}
 if !same {
  u,e:=expand(c.sess.Upload,map[string]string{"accountId":c.account});if e!=nil{return e}
  b,e:=c.request("POST",u,"application/sieve",data);if e!=nil{return fmt.Errorf("upload: %w",e)}
  var upload struct{AccountID,BlobID string;Size int}
  if e=json.Unmarshal(b,&upload);e!=nil{return e};if upload.BlobID==""||upload.AccountID!=c.account||upload.Size!=len(data){return errors.New("invalid upload response")}
  if s==nil{args["create"]=map[string]any{"new":map[string]string{"name":c.cfg.Name,"blobId":upload.BlobID}}}else{args["update"]=map[string]any{id:map[string]string{"blobId":upload.BlobID}}}
 }
 if c.cfg.Activate {if s==nil{args["onSuccessActivateScript"]="#new"}else{args["onSuccessActivateScript"]=id}}
 var result struct{Created map[string]script;Updated map[string]json.RawMessage;NotCreated,NotUpdated,NotDestroyed map[string]json.RawMessage}
 if e=c.call("SieveScript/set",args,&result);e!=nil{return e}
 if len(result.NotCreated)+len(result.NotUpdated)+len(result.NotDestroyed)>0{return errors.New("server rejected SieveScript/set; check server logs for details")}
 if s==nil{id=result.Created["new"].ID;if id==""{return errors.New("missing created script ID")}}else if !same{if _,ok:=result.Updated[id];!ok{return errors.New("missing updated script ID")}}
 return c.verify(data,id,c.cfg.Activate)
}
func boolEnv(k string, def bool)(bool,error){switch os.Getenv(k){case "":return def,nil;case "true":return true,nil;case "false":return false,nil;default:return false,fmt.Errorf("%s must be true or false",k)}}
func run()error{
 c:=config{Server:os.Getenv("JMAP_SERVER"),Username:os.Getenv("JMAP_USERNAME"),Password:os.Getenv("JMAP_PASSWORD"),Token:os.Getenv("JMAP_TOKEN"),File:os.Getenv("JMAP_SCRIPT"),Name:os.Getenv("JMAP_NAME"),Mode:os.Getenv("JMAP_MODE"),Account:os.Getenv("JMAP_ACCOUNT"),TrustedOrigin:os.Getenv("JMAP_TRUSTED_ORIGIN"),RewriteOrigin:os.Getenv("JMAP_REWRITE_ORIGIN")}
 if c.File==""{return errors.New("script file is required")};if c.Name==""{c.Name=filepath.Base(c.File)}
 var e error;c.Activate,e=boolEnv("JMAP_ACTIVATE",true);if e!=nil{return e};c.RequireActive,e=boolEnv("JMAP_REQUIRE_ACTIVE",true);if e!=nil{return e}
 data,e:=os.ReadFile(c.File);if e!=nil{return e};if len(data)>limit{return errors.New("script exceeds size limit")}
 cl,e:=newClient(c,&http.Client{Timeout:60*time.Second});if e!=nil{return e};if e=cl.discover();e!=nil{return e}
 switch c.Mode{case "","deploy":return cl.deploy(data);case "verify":return cl.verify(data,"",c.RequireActive);default:return errors.New("unknown operation")}
}
func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}

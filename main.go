package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Msg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Tool struct {
	Type     string                 `json:"type"`
	Function map[string]interface{} `json:"function"`
}
type ChatReq struct {
	Model    string `json:"model"`
	Messages []Msg  `json:"messages"`
	Stream   bool   `json:"stream"`
	Tools    []Tool `json:"tools,omitempty"`
}
type ChatResp struct {
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}
type ModelInfo struct {
	ID      string `json:"id"`
	Chat    bool   `json:"chat"`
	Tools   bool   `json:"tools"`
	Ctx     string `json:"ctx"`
	Verdict string `json:"verdict"`
}
type Result struct {
	URL    string      `json:"url"`
	Base   string      `json:"base"`
	OK     bool        `json:"ok"`
	Error  string      `json:"error,omitempty"`
	Models []ModelInfo `json:"models"`
	Ready  []string    `json:"ready"`
}

var httpc = &http.Client{Timeout: 30 * time.Second}

const indexHTML = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>ARTEX Ollama Checker</title>
<style>
body{font-family:system-ui,sans-serif;max-width:1200px;margin:20px auto;padding:0 20px;background:#0d1117;color:#c9d1d9}
h1{color:#58a6ff}
textarea{width:100%;background:#161b22;color:#c9d1d9;border:1px solid #30363d;padding:10px;font-family:monospace;border-radius:6px}
button{background:#238636;color:white;border:0;padding:10px 20px;border-radius:6px;cursor:pointer;font-size:14px;margin-top:8px}
button:disabled{background:#30363d;cursor:wait}
.endpoint{background:#161b22;border:1px solid #30363d;padding:16px;margin:16px 0;border-radius:6px}
.endpoint h3{margin:0 0 8px 0;word-break:break-all;color:#58a6ff}
table{width:100%;border-collapse:collapse;margin-top:10px}
th,td{padding:6px 10px;text-align:left;border-bottom:1px solid #21262d;font-family:monospace;font-size:13px}
th{background:#1c2128;color:#8b949e}
.ok{color:#56d364}.fail{color:#f85149}.ready{background:#0f2416}.skip{opacity:.4}
.summary{background:#0f2416;border:1px solid #238636;padding:12px;border-radius:6px;margin-top:10px}
.summary code{background:#161b22;padding:2px 6px;border-radius:3px;cursor:pointer;display:inline-block;margin:2px 0}
.err{color:#f85149;font-family:monospace;font-size:12px;white-space:pre-wrap}
.parsed{background:#1c2128;padding:8px 12px;border-radius:6px;margin-top:10px;font-family:monospace;font-size:12px;color:#8b949e}
</style></head><body>
<h1>ARTEX Ollama Checker</h1>
<p>Paste URL Ollama bebas — acak, spasi, koma, dengan/tanpa http://, dengan path. Parser otomatis rapihin.</p>
<textarea id="urls" rows="8" placeholder="ollama.example.com&#10;https://foo.bar/v1/models"></textarea>
<div id="preview"></div>
<br><button id="go">Test All</button> <span id="status"></span>
<div id="parsed"></div><div id="out"></div>
<script>
function pNormalize(s){
s=s.trim().replace(/^[.,;:\/()\[\]{}"']+|[.,;:\/()\[\]{}"']+$/g,'');
if(!s)return '';
var hs=s.startsWith('http://')||s.startsWith('https://');
if(!hs)s='https://'+s;
try{
  var u=new URL(s);var h=u.hostname.toLowerCase();var port=u.port;
  if(!h)return '';
  var ipv4=/^(?:(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d\d?)$/;
  var domain=/^(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$/;
  if(ipv4.test(h)){
    if(!hs&&!port)return '';
    var o=h.split('.').map(Number);
    if(o[0]===0||o[0]>=224)return '';
    if(o[0]===169&&o[1]===254)return '';
  }else if(!domain.test(h))return '';
  return u.protocol+'//'+h+(port?':'+port:'')+'/v1';
}catch(e){return ''}
}
function pExtract(x){var parts=x.split(/[\s,;"'<>|]+/);var seen=new Set();var out=[];for(var i=0;i<parts.length;i++){var n=pNormalize(parts[i]);if(n&&!seen.has(n)){seen.add(n);out.push(n)}}return out}
function pUpdate(){var v=document.getElementById('urls').value;var urls=pExtract(v);var el=document.getElementById('preview');if(!urls.length){el.innerHTML='';return}el.innerHTML='<div class="parsed"><b>'+urls.length+' URL terdeteksi:</b><br>'+urls.map(function(u){return '<span style="color:#56d364">- '+u+'</span>'}).join('<br>')+'</div>'}
document.getElementById('urls').addEventListener('input',pUpdate);
document.getElementById('go').onclick=async()=>{
  const b=document.getElementById('go'),s=document.getElementById('status'),o=document.getElementById('out'),p=document.getElementById('parsed');
  const text=document.getElementById('urls').value;
  if(!text.trim()){alert('Masukkan minimal 1 URL');return}
  b.disabled=true;s.textContent=' Running...';o.innerHTML='';p.innerHTML='';
  try{
    const r=await fetch('/test',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({text})});
    const d=await r.json();
    p.innerHTML='<div class="parsed">Tested '+d.length+' URL:<br>'+d.map(x=>'- '+x.base).join('<br>')+'</div>';
    o.innerHTML=d.map(render).join('');s.textContent=' Done';
  }catch(e){s.textContent=' Error: '+e}
  b.disabled=false;
};
function render(r){
  if(!r.ok)return '<div class="endpoint"><h3>'+r.url+'</h3><div class="err">'+r.error+'</div></div>';
  const rows=r.models.map(m=>{
    const c=m.verdict==='ARTEX-READY'?'ready':(m.verdict==='SKIP'?'skip':'');
    return '<tr class="'+c+'"><td>'+m.id+'</td><td class="'+(m.chat?'ok':'fail')+'">'+(m.chat?'OK':'FAIL')+'</td><td class="'+(m.tools?'ok':'fail')+'">'+(m.tools?'OK':'FAIL')+'</td><td>'+m.ctx+'</td><td>'+m.verdict+'</td></tr>'
  }).join('');
  let s='';
  if(r.ready&&r.ready.length){
    s='<div class="summary"><b>ARTEX-ready models</b> (klik untuk copy):<br>'+
      r.ready.map(m=>'<code onclick="navigator.clipboard.writeText(this.textContent);this.style.background=\'#238636\'">'+m+'</code>').join('<br>')+
      '<br><br>Base URL: <code onclick="navigator.clipboard.writeText(this.textContent)">'+r.base+'</code> · API key: <code>ollama</code></div>'
  }else{s='<div class="err">No ARTEX-compatible models.</div>'}
  return '<div class="endpoint"><h3>'+r.base+'</h3><table><tr><th>Model</th><th>Chat</th><th>Tools</th><th>Ctx</th><th>Verdict</th></tr>'+rows+'</table>'+s+'</div>'
}
</script></body></html>`

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listen address, e.g. 0.0.0.0:8099")
	flag.Parse()
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(indexHTML))
	})
	http.HandleFunc("/test", handleTest)
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	host := ln.Addr().(*net.TCPAddr).String()
	u := "http://" + host
	fmt.Println("ARTEX Ollama Checker UI: " + u)
	fmt.Println("(ctrl+c to exit)")
	openBrowser(u)
	log.Fatal(http.Serve(ln, nil))
}

func openBrowser(u string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		c = exec.Command("open", u)
	default:
		c = exec.Command("xdg-open", u)
	}
	if c != nil {
		c.Start()
	}
}

func extractURLs(in string) []string {
	parts := strings.FieldsFunc(in, func(r rune) bool {
		switch r {
		case ' ', '\n', '\r', '\t', ',', ';', '"', '\'', '`', '<', '>', '|':
			return true
		}
		return false
	})
	seen := map[string]bool{}
	var out []string
	for _, p := range parts {
		n := normalize(p)
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func normalize(s string) string {
	s = strings.Trim(strings.TrimSpace(s), ".,;:/()[]{}\"'`")
	if s == "" {
		return ""
	}
	hs := strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
	if !hs {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	ipv4 := regexp.MustCompile(`^(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)$`)
	domain := regexp.MustCompile(`^(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$`)
	if ipv4.MatchString(host) {
		if !hs && port == "" {
			return ""
		}
		octs := strings.Split(host, ".")
		o0, _ := strconv.Atoi(octs[0])
		o1, _ := strconv.Atoi(octs[1])
		if o0 == 0 || o0 >= 224 {
			return ""
		}
		if o0 == 169 && o1 == 254 {
			return ""
		}
	} else if !domain.MatchString(host) {
		return ""
	}
	hp := host
	if port != "" {
		hp = host + ":" + port
	}
	return u.Scheme + "://" + hp + "/v1"
}

func handleTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	urls := extractURLs(req.Text)
	results := make([]Result, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) { defer wg.Done(); results[i] = checkEndpoint(u) }(i, u)
	}
	wg.Wait()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func checkEndpoint(u string) Result {
	res := Result{URL: u, Base: u}
	root := strings.TrimSuffix(u, "/v1")
	resp, err := httpc.Get(u + "/models")
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var mr struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &mr) != nil || len(mr.Data) == 0 {
		res.Error = "invalid /v1/models response: " + trunc(string(body), 200)
		return res
	}
	res.OK = true
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 10)
	for _, m := range mr.Data {
		id := m.ID
		mu.Lock()
		res.Models = append(res.Models, ModelInfo{ID: id})
		idx := len(res.Models) - 1
		mu.Unlock()
		low := strings.ToLower(id)
		if strings.Contains(low, "embed") || strings.Contains(low, "nomic") ||
			strings.Contains(low, "bge-") || strings.HasPrefix(id, "MARK-") ||
			strings.HasPrefix(id, "dsh_") || strings.Contains(low, "smollm") ||
			strings.Contains(id, ":0.5b") || strings.Contains(id, ":135m") ||
			strings.Contains(id, ":1.5b") {
			mu.Lock()
			res.Models[idx].Verdict = "SKIP"
			mu.Unlock()
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, id string) {
			defer wg.Done()
			defer func() { <-sem }()
			chat, _ := testChat(u, id, nil)
			tools := false
			if chat {
				tools, _ = testChat(u, id, []Tool{{
					Type: "function",
					Function: map[string]interface{}{
						"name":        "ping",
						"description": "test",
						"parameters":  map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
					},
				}})
			}
			ctx := probeCtx(root, id)
			v := "Not ARTEX-ready"
			if chat && tools {
				v = "ARTEX-READY"
			} else if chat {
				v = "Chat-only"
			}
			mu.Lock()
			res.Models[idx].Chat = chat
			res.Models[idx].Tools = tools
			res.Models[idx].Ctx = ctx
			res.Models[idx].Verdict = v
			if v == "ARTEX-READY" {
				res.Ready = append(res.Ready, id)
			}
			mu.Unlock()
		}(idx, id)
	}
	wg.Wait()
	return res
}

func testChat(base, model string, tools []Tool) (bool, string) {
	req := ChatReq{Model: model, Messages: []Msg{{Role: "user", Content: "hi"}}, Stream: false, Tools: tools}
	b, _ := json.Marshal(req)
	r, _ := http.NewRequest("POST", base+"/chat/completions", bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer ollama")
	resp, err := httpc.Do(r)
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var cr ChatResp
	json.Unmarshal(body, &cr)
	if cr.Error != nil {
		return false, cr.Error.Message
	}
	if len(cr.Choices) == 0 {
		return false, trunc(string(body), 200)
	}
	return true, ""
}

func probeCtx(root, model string) string {
	b, _ := json.Marshal(map[string]string{"model": model})
	r, _ := http.NewRequest("POST", root+"/api/show", bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	resp, err := httpc.Do(r)
	if err != nil {
		return "?"
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var s struct {
		ModelInfo map[string]interface{} `json:"model_info"`
	}
	if json.Unmarshal(body, &s) != nil {
		return "?"
	}
	for k, v := range s.ModelInfo {
		if strings.HasSuffix(k, ".context_length") {
			if f, ok := v.(float64); ok {
				return fmt.Sprintf("%dK", int(f/1024))
			}
		}
	}
	return "?"
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n-3] + "..."
	}
	return s
}

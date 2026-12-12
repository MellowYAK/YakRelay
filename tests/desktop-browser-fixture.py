"""Real Chromium click regression; isolated profile, no live account or secrets."""
import argparse, base64, hashlib, json, os, socket, struct, subprocess, tempfile, time, urllib.request
from pathlib import Path

class CDP:
    def __init__(self, url):
        from urllib.parse import urlsplit
        u=urlsplit(url)
        assert u.scheme=="ws" and u.hostname=="127.0.0.1"
        self.s=socket.create_connection((u.hostname,u.port),timeout=8)
        self.f=self.s.makefile("rb")
        key=base64.b64encode(os.urandom(16)).decode()
        self.s.sendall(("GET "+u.path+" HTTP/1.1\r\nHost: "+u.netloc+"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: "+key+"\r\nSec-WebSocket-Version: 13\r\n\r\n").encode())
        assert b" 101 " in self.f.readline()
        headers={}
        while True:
            line=self.f.readline()
            if line==b"\r\n":break
            k,v=line.decode().split(":",1);headers[k.lower()]=v.strip()
        assert headers["sec-websocket-accept"]==base64.b64encode(hashlib.sha1((key+"258EAFA5-E914-47DA-95CA-C5AB0DC85B11").encode()).digest()).decode()
        self.i=0;self.events=[]
    def send(self,obj):
        b=json.dumps(obj).encode();n=len(b);mask=os.urandom(4)
        header=bytes([129,128|n]) if n<126 else bytes([129,254])+struct.pack("!H",n) if n<65536 else bytes([129,255])+struct.pack("!Q",n)
        self.s.sendall(header+mask+bytes(v^mask[i%4] for i,v in enumerate(b)))
    def receive(self):
        h=self.f.read(2)
        if len(h)!=2:raise RuntimeError("DevTools disconnected")
        n=h[1]&127
        if n==126:n=struct.unpack("!H",self.f.read(2))[0]
        elif n==127:n=struct.unpack("!Q",self.f.read(8))[0]
        if h[1]&128 or n>8_000_000 or h[0]!=129:raise RuntimeError("Unexpected DevTools frame")
        return json.loads(self.f.read(n))
    def call(self,method,params=None):
        self.i+=1;i=self.i;self.send({"id":i,"method":method,"params":params or {}})
        while True:
            obj=self.receive()
            if obj.get("id")==i:
                if "error" in obj:raise RuntimeError("DevTools command failed: "+method)
                return obj.get("result",{})
            self.events.append(obj)
    def event(self,method):
        while True:
            for i,v in enumerate(self.events):
                if v.get("method")==method:return self.events.pop(i)["params"]
            self.events.append(self.receive())
    def close(self):
        self.f.close();self.s.close()

def stop(p):
    if p and p.poll() is None:
        p.terminate()
        try:p.wait(5)
        except subprocess.TimeoutExpired:p.kill();p.wait()

def main():
    a=argparse.ArgumentParser();a.add_argument("--client",required=True);a.add_argument("--chrome",required=True);args=a.parse_args()
    client=browser=cdp=None
    with tempfile.TemporaryDirectory(prefix="yakrelay-browser-") as tmp:
        try:
            client=subprocess.Popen([str(Path(args.client).resolve()),"desktop"],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,text=True)
            local=client.stdout.readline().strip()
            assert local.startswith("http://127.0.0.1:18779/local/") and len(local.rsplit("/",2)[1])==43
            profile=Path(tmp)/"profile"
            browser=subprocess.Popen([args.chrome,"--headless","--no-first-run","--no-default-browser-check","--disable-background-networking","--remote-debugging-address=127.0.0.1","--remote-debugging-port=0","--user-data-dir="+str(profile),"about:blank"],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
            active=profile/"DevToolsActivePort"
            for _ in range(100):
                if active.exists():break
                if browser.poll() is not None:raise RuntimeError("isolated browser exited")
                time.sleep(.1)
            port=int(active.read_text().splitlines()[0])
            opener=urllib.request.build_opener(urllib.request.ProxyHandler({}))
            pages=json.load(opener.open(f"http://127.0.0.1:{port}/json/list",timeout=5))
            cdp=CDP(next(p["webSocketDebuggerUrl"] for p in pages if p["type"]=="page"))
            cdp.call("Page.enable")
            cdp.call("Network.enable")
            cdp.call("Fetch.enable",{"patterns":[{"urlPattern":"https://relay.example.invalid/*","requestStage":"Request"}]})
            cdp.call("Page.navigate",{"url":local})
            cdp.event("Page.loadEventFired")
            v=cdp.call("Runtime.evaluate",{"expression":"document.querySelector('input[name=server]').value='https://relay.example.invalid';document.querySelector('button').click();true","returnByValue":True})
            assert v.get("result",{}).get("value") is True
            paused=cdp.event("Fetch.requestPaused")
            from urllib.parse import urlsplit,parse_qs
            u=urlsplit(paused["request"]["url"]);q=parse_qs(u.query)
            assert u.hostname=="relay.example.invalid" and u.path=="/auth/realms/yakrelay/protocol/openid-connect/auth"
            assert q["code_challenge_method"]==["S256"] and q["redirect_uri"]==["http://127.0.0.1:18779/oauth/callback"] and q["state"][0]
            headers={k.lower():v for k,v in paused["request"]["headers"].items()}
            assert not headers.get("referer"),"local capability leaked"
            cdp.call("Fetch.fulfillRequest",{"requestId":paused["requestId"],"responseCode":200,"responseHeaders":[{"name":"Content-Type","value":"text/html"}],"body":base64.b64encode(b"<title>Fixture identity provider</title><h1>Fixture login reached</h1>").decode()})
            for _ in range(50):
                v=cdp.call("Runtime.evaluate",{"expression":"document.title","returnByValue":True})
                if v.get("result",{}).get("value")=="Fixture identity provider":break
                time.sleep(.1)
            else:raise RuntimeError("fixture navigation did not finish")
            print("CHROMIUM_REAL_BUTTON_LOGIN_HANDOFF_PASS; NO_REFERRER; MOCK_PROVIDER_ONLY")
        finally:
            if cdp:cdp.close()
            stop(browser)
            if client and client.poll() is None:
                client.stdin.close()
                try:client.wait(5)
                except subprocess.TimeoutExpired:stop(client)
    print("Owned browser and client fixture stopped")
if __name__=="__main__":main()

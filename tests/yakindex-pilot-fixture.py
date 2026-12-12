"""Isolated real YakIndex MCP integration without FRP or public ingress."""
import argparse, asyncio, hashlib, json, os, secrets, socket, subprocess, tempfile, time
from pathlib import Path
import httpx2
from mcp import ClientSession
from mcp.client.streamable_http import streamable_http_client
from yakindex.service import Service

def free_port(low=0, high=0):
    for port in range(low, high+1):
        with socket.socket() as s:
            try:
                s.bind(("127.0.0.1",port))
                return s.getsockname()[1]
            except OSError:
                pass
    raise RuntimeError("no fixture port")
def wait(port,p):
    for _ in range(100):
        if p.poll() is not None:
            raise RuntimeError("fixture exited: "+str(p.returncode))
        try:
            with socket.create_connection(("127.0.0.1",port),timeout=.2): return
        except OSError: time.sleep(.1)
    raise RuntimeError("fixture listener not ready")
def run(cmd,**kw):
    p=subprocess.run(cmd,text=True,capture_output=True,**kw)
    if p.returncode: raise RuntimeError("fixture setup command failed: "+str(p.returncode)+" "+p.stderr[-500:])
    return p.stdout.strip()
async def verify(url,token,rid,other):
    async with httpx2.AsyncClient(headers={"Authorization":"Bearer "+token},trust_env=False,timeout=15) as hc:
        async with streamable_http_client(url,http_client=hc) as streams:
            async with ClientSession(streams[0],streams[1]) as sess:
                await sess.initialize()
                tools=await sess.list_tools()
                assert "yakindex_project_status" in [t.name for t in tools.tools]
                result=await sess.call_tool("yakindex_project_status",{"root_id":rid})
                assert not result.is_error
                data=result.structured_content or json.loads(result.content[0].text)
                assert data["status"]=="ok"
                result=await sess.call_tool("yakindex_project_status",{"root_id":other})
                assert result.is_error or (result.structured_content or json.loads(result.content[0].text))["status"]=="error"
        print("MCP initialize/list_tools/project_status/read scope PASS")
    async with httpx2.AsyncClient(trust_env=False,timeout=5) as hc:
        for url2,h,status in [(url,{},403),(url,{"Authorization":"Bearer "+secrets.token_urlsafe(36)},403),(url.replace("/yakindex/","/unknown/"),{"Authorization":"Bearer "+token},404)]:
            resp=await hc.get(url2,headers=h)
            assert resp.status_code==status,(resp.status_code,status)
        print("Unauthenticated/wrong token/unknown route PASS")
def main():
    parser=argparse.ArgumentParser()
    parser.add_argument("--client",required=True);parser.add_argument("--server",required=True)
    args=parser.parse_args();client=str(Path(args.client).resolve());server=str(Path(args.server).resolve())
    import sys
    with tempfile.TemporaryDirectory(prefix="yakrelay-mcp-fixture-") as temp:
        base=Path(temp);root=base/"project";root.mkdir();other=base/"other";other.mkdir()
        (root/"example.py").write_text("def sample(): return 42\n")
        db=base/"fixture.sqlite3";svc=Service(db)
        try: rid=svc.register(root)["id"];other_id=svc.register(other)["id"]
        finally: svc.close()
        token=secrets.token_urlsafe(36);digest=hashlib.sha256(token.encode()).hexdigest()
        digestfile=base/"digest";digestfile.write_text(digest+"\n")
        certdir=base/"cert";pin=run([client,"pilot","cert",str(certdir)])
        assert len(pin)==64
        reg=base/"registry.json"
        run([server,"pilot","init",str(reg),"MIKE"])
        op=free_port();ap=free_port(20000,29999);ep=free_port()
        assert len({op,ap,ep})==3
        origin=f"http://127.0.0.1:{op}/mcp"
        run([server,"pilot","add",str(reg),"mike","yakindex","desktop",origin,str(ap)],input=digest+"\n"+pin+"\n")
        env=dict(os.environ);env["YAKINDEX_MCP_TOKEN"]=token
        children=[]
        try:
            def start(cmd,port,env=None):
                proc=subprocess.Popen(cmd,env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
                children.append(proc);wait(port,proc)
            start([sys.executable,"-m","yakindex.mcp_server","--db",str(db),"--root",rid,"--role","read","--transport","streamable-http","--port",str(op)],op,env)
            start([client,"pilot","adapter",f"127.0.0.1:{ap}",origin,str(digestfile),str(certdir/"adapter.crt"),str(certdir/"adapter.key")],ap)
            start([server,"start","--headless","--listen",f"127.0.0.1:{ep}","--pilot-config",str(reg)],ep)
            asyncio.run(verify(f"http://127.0.0.1:{ep}/mike/yakindex/mcp",token,rid,other_id))
        finally:
            for p in reversed(children):
                if p.poll() is None: p.terminate()
                try: p.wait(5)
                except subprocess.TimeoutExpired: p.kill();p.wait()
    print("REAL_YAKINDEX_LOOPBACK_PILOT_PASS; FRP/public/OAuth NOT_RUN")
if __name__=="__main__": main()

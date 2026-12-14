package desktop

import (
	"context"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/diagnostic"
	"net/http"
	"strings"
	"time"

	"github.com/MellowYAK/YakRelay/internal/management"
)

type projectView struct {
	management.Project
	Transport transportView
	LastTest  string
	NativeState, NativeIssuer string
	NativeOAuthReady bool
}

func (s *Session) transportKey(slug string) string { return s.base + "|" + s.user.Slug + "|" + slug }
func (s *Session) currentProject(ctx context.Context, slug, revision string) (management.Project, error) {
	if !management.ValidSlug(slug) || !management.ValidRevision(revision) {
		return management.Project{}, fmt.Errorf("Refresh the project before changing the connection.")
	}
	var list []management.Project
	if e := s.api(ctx, "GET", "/api/v1/projects", nil, &list); e != nil {
		return management.Project{}, e
	}
	for _, p := range list {
		if p.Slug == slug && p.Revision == revision {
			return p, nil
		}
	}
	return management.Project{}, fmt.Errorf("Project binding changed. Refresh and review it.")
}
func (s *Session) authorizeTransport(c transportConfig) func(context.Context) (bool, error) {
	client := s.client
	user := s.user.Slug
	return func(ctx context.Context) (bool, error) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		for !s.mu.TryLock() {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(20 * time.Millisecond):
			}
		}
		if s.base != c.Base || s.user.Slug != user {
			s.mu.Unlock()
			return false, nil
		}
		access, authErr := s.accessTokenLocked(ctx)
		s.mu.Unlock()
		if authErr != nil {
			return false, nil
		}
		q, e := http.NewRequestWithContext(ctx, "GET", c.Base+"/api/v1/projects/"+c.Project+"/connection", nil)
		if e != nil {
			return false, e
		}
		q.Header.Set("Authorization", "Bearer "+access)
		// Same authenticated server and approved route; no access token goes to SSH or MCP.
		resp, e := client.Do(q)
		if e != nil {
			return false, e
		}
		defer resp.Body.Close()
		if resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 404 {
			return false, nil
		}
		if resp.StatusCode != 200 {
			return false, fmt.Errorf("server approval unavailable")
		}
		var st management.ConnectionStatus
		if e = decodeConnection(resp.Body, &st); e != nil {
			return false, e
		}
		return st.Approved && st.RelayPort == c.approval.RelayPort && st.Pin == c.approval.Pin && st.SSHAccount == c.approval.SSHAccount && st.Revision == c.Revision && st.LocalURL == c.LocalURL && st.BridgeDigest == c.approval.BridgeDigest, nil
	}
}
func (s *Session) transportAction(w http.ResponseWriter, r *http.Request, action string) {
	s.connectApplication(w,r,action,"")
}
func (s *Session) connectApplication(w http.ResponseWriter, r *http.Request, action, expectedURL string) {
	slug := r.PostForm.Get("slug")
	rev := r.PostForm.Get("revision")
	if _, err := s.accessTokenLocked(r.Context()); !management.ValidSlug(slug) || err != nil {
		s.transports.stopAll()
		diagnostic.Local("component=desktop event=connection_action_failed reason=sign_in_required")
		s.page(w, r, "Sign in before managing connections.")
		return
	}
	key := s.transportKey(slug)
	if action == "disconnect" {
		s.cancelNativePending(slug)
		if !s.transports.stop(key) {
			diagnostic.Local("component=desktop event=connection_action_failed reason=stop_pending")
			s.page(w, r, "Disconnect requested; owned process has not exited yet.")
			return
		}
		// Keep valid session credentials for the next connection, but discard
		// the expired attempt and its sign-in prompt.
		attempt := key + "|" + rev
		delete(s.nativePlans, attempt)
		if s.nativeStatus[attempt]=="ready" || s.nativeOAuth[attempt]!=nil || s.nativeCredentials[attempt]!="" {s.nativeStatus[attempt]="stopped"} else {delete(s.nativeStatus,attempt)}
		delete(s.tests, attempt)
		s.page(w, r, "Disconnected. Select Connect to check the application again.")
		return
	}
	p, e := s.currentProject(r.Context(), slug, rev)
	if e != nil {
		s.page(w, r, e.Error())
		return
	}
	if action!="cancel_approval"&&action!="forget"{
 expected:=expectedURL
 if expected==""{expected=r.PostForm.Get("expected_url")}
 if err:=s.approveLocalBinding(p,expected);err!=nil{s.page(w,r,err.Error());return}
 }
	native := r.PostForm.Get("native_token")
	if len(native) > 8192 || strings.ContainsAny(native, "\r\n") {
		diagnostic.Local("component=desktop event=connection_action_failed reason=native_token_invalid")
		s.page(w, r, "Invalid local bearer token")
		return
	}
	credentialKey := key + "|" + rev
	if action=="cancel_approval" {
		s.cancelNativePending(slug)
		s.page(w,r,"Pending approval cancelled. You can start a new sign-in.")
		return
	}
	if action=="forget" {
		if !s.transports.stop(key){s.page(w,r,"Wait for the connection to stop.");return}
		if forgetSaved(credentialKey)!=nil{s.page(w,r,"Could not remove saved access.");return}
		s.clearNativeProject(slug,rev)
		s.page(w,r,"Saved access removed from this computer.")
		return
	}
	s.restoreAccess(p)
	startOnly:=action=="start"
	if startOnly{action="connect";native=""}
	saveKey := action=="save_key"
	if saveKey {action="connect"}
	if (action=="connect"||action=="reconnect") && s.nativeState(credentialKey)=="approval_pending" && !saveKey {
		s.waitingApproval(w,r)
		return
	}
	provided:=strings.TrimSpace(native)
	if strings.HasPrefix(strings.ToLower(provided),"bearer "){provided=strings.TrimSpace(provided[7:])}
	// Do not submit a pairing code to the local MCP bearer endpoint.
	if (saveKey || action=="test") && s.nativeState(credentialKey)=="approval_pending" && len(provided)==12 && strings.Trim(provided,"0123456789abcdefABCDEF")=="" {
		diagnostic.Local("component=native_oauth event=pairing_code_not_submitted")
		s.page(w,r,"Approval code detected. Open the application's tray menu and approve there. For YakIndex select Approve MCP connection, enter the code and click Approve. Keep the browser tab open. If this is a permanent key, cancel approval first.")
		return
	}
	if saveKey && (provided=="" || p.Connection==nil || p.Connection.Transport!="https") {
		s.page(w,r,"Enter an application connection key. Approval codes belong in the application.")
		return
	}
	native=provided
	if native==""{
		native=s.nativeCredentials[credentialKey]
		if a:=s.nativeOAuth[credentialKey];a!=nil{
			if v,err:=a.get(r.Context());err==nil{native=v}else{delete(s.nativeOAuth,credentialKey);native=""}
		}
	}
	if action == "test" {
		local := "Local TCP: unavailable"
		if localReachable(p.LocalURL) {
			local = "Local TCP: reachable | " + probeLocalMCP(r.Context(), p.LocalURL, native)
		}
		var st management.ConnectionStatus
		remote := "Private MCP test unavailable"
		if e = s.api(r.Context(), "POST", "/api/v1/projects/"+slug+"/connection", nil, &st); e == nil {
			switch st.State {
			case "private_mcp_verified":
				remote = "Private MCP initialize: passed"
			case "binding_mismatch":
				remote = "Private MCP: binding differs from approval"
			case "approval_required":
				remote = "Private MCP: approval required"
			case "native_auth_required":
				remote = "Private MCP: local authentication required"
			case "dynamic_ready":
				remote = "Private MCP: connect the HTTPS tunnel first"
			case "offline":
				remote = "Private MCP: offline or TLS pin not verified"
			default:
				remote = "Private MCP initialize: not verified"
			}
		}
		public := "Public MCP: no response"
		// This is only an unauthenticated discovery check; never attach a management bearer.
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		q, e := http.NewRequestWithContext(ctx, "GET", s.base+"/"+s.user.Slug+"/"+slug+"/mcp", nil)
		if e == nil {
			q.Header.Set("Accept", "text/event-stream, application/json")
			if resp, e := s.client.Do(q); e == nil {
				public = fmt.Sprintf("Public MCP HTTP %d (OAuth login not tested)", resp.StatusCode)
				if resp.StatusCode == 401 && strings.Contains(resp.Header.Get("WWW-Authenticate"), "resource_metadata=") {
					public = "Public MCP OAuth challenge present; authenticated access not verified"
				}
				resp.Body.Close()
			}
		}
		cancel()
		result := local + " | " + remote + " | " + public + " | " + time.Now().Format("2006-01-02 15:04:05")
		if len(s.tests) >= 128 {
			s.tests = map[string]string{}
		}
		diagnostic.Local("component=desktop event=connection_test result=" + result)
		s.tests[key+"|"+rev] = result
		s.page(w, r, result)
		return
	}
	if action != "connect" && action != "reconnect" {
		http.NotFound(w, r)
		return
	}
	if p.Connection == nil {
		diagnostic.Local("component=desktop event=connection_action_failed reason=server_update_required")
		s.page(w, r, "Update the relay server to enable connection approval and status.")
		return
	}
	if p.Connection.Transport == "https" && p.Connection.Approved {
		var challenge nativeChallenge
		result := probeLocalMCPChallenge(r.Context(),p.LocalURL,&challenge,native)
		diagnostic.Local("component=desktop event=native_preflight result="+result)
		if len(s.tests)>=128{s.tests=map[string]string{}}
		s.tests[credentialKey]=result
		if !nativeProbePassed(result){
			if startOnly {
				if challenge.Status==401||challenge.Status==403 {
					s.nativeStatus[credentialKey]="reauth_required"
					s.page(w,r,"Access needs renewal. Select Connect to approve again.")
				} else {s.page(w,r,"Application unavailable. Open it and try Start again.")}
				return
			}
			if saveKey || (provided!="" && expectedURL=="") {
				s.page(w,r,"Key not saved. The application did not verify it. Enter approval codes in the application, not here. No new sign-in started.")
				return
			}
			stopped:=s.transports.stop(key)
			delete(s.nativeCredentials,credentialKey)
			delete(s.nativeOAuth,credentialKey)
			delete(s.nativePlans,credentialKey)
			if !stopped{s.nativeStatus[credentialKey]="unavailable";s.page(w,r,"Previous connection is still stopping. Connect again after it stops.");return}
			if challenge.Status==401||challenge.Status==403{
				s.nativeStatus[credentialKey]="key_required"
				ctx,cancel:=context.WithTimeout(r.Context(),14*time.Second)
				plan,err:=discoverNative(ctx,p.LocalURL,challenge)
				cancel()
				if err==nil{
					s.nativePlans[credentialKey]=plan
					s.nativeStatus[credentialKey]="oauth_ready"
					diagnostic.Local("component=native_oauth event=discovery_success")
					s.nativeLogin(w,r)
					return
				}
				diagnostic.Local(fmt.Sprintf("component=native_oauth event=connection_key_required status=%d credential_supplied=%t", challenge.Status, native != ""))
				if native != "" {
					s.nativeStatus[credentialKey] = "access_denied"
					s.page(w, r, fmt.Sprintf("%s refused access with the supplied credentials (HTTP %d). Check access permissions or replace the connection key, then select Connect.", p.Name, challenge.Status))
					return
				}
				s.page(w, r, fmt.Sprintf("%s refused access (HTTP %d). No compatible automatic sign-in was found. Use a link with access, a connection file or a key.", p.Name, challenge.Status))
				return
			}
			s.nativeStatus[credentialKey]="unavailable"
			s.page(w,r,result+". No new connection has been opened.")
			return
		}
		s.cancelNativePending(slug)
		s.nativeStatus[credentialKey]="ready"
		delete(s.nativePlans,credentialKey)
		remembered:=false
		if provided!=""{
			remembered=saveAccess(credentialKey,p.LocalURL,savedAccess{Bearer:provided})==nil
			if !remembered{_ = forgetSaved(credentialKey)}
			if len(s.nativeCredentials)>=32{s.nativeCredentials=map[string]string{}}
			delete(s.nativeOAuth,credentialKey)
			s.nativeCredentials[credentialKey]=provided
		}

		if e = s.startReverse(key, p, native, r.PostForm.Get("auto") == "yes", action == "reconnect" || s.transports.view(key).Active); e != nil {
			s.page(w, r, e.Error())
			return
		}
		if provided!="" {
			if remembered{s.page(w,r,"Verified and saved securely on this PC. Starting relay.")}else{s.page(w,r,"Verified for this session only. Secure storage unavailable.")}
			return
		}
		s.page(w, r, "Application verified. Connecting secure tunnel. ChatGPT authorization is a separate step.")
		return
	}
	if !p.Connection.Approved {
		if p.Connection.State == "binding_mismatch" {
			s.page(w, r, "The relay approval is stale or bound to a different endpoint. This is a YakRelay enrollment issue, not a request to change the local MCP application. No connection started.")
			return
		}
		diagnostic.Local("component=desktop event=connection_action_failed reason=approval_required")
		s.page(w, r, "No operator-approved device binding for this project. No connection started.")
		return
	}
	c, e := loadTransport(s.base, s.user.Slug, p, *p.Connection)
	if e != nil {
		s.page(w, r, e.Error())
		return
	}
	if action == "reconnect" && !s.transports.stop(key) {
		diagnostic.Local("component=desktop event=connection_action_failed reason=previous_connection_stopping")
		s.page(w, r, "Previous owned connection is still stopping.")
		return
	}
	if e = s.transports.start(key, c, r.PostForm.Get("auto") == "yes", s.authorizeTransport(c)); e != nil {
		s.page(w, r, e.Error())
		return
	}
	s.page(w, r, "Connection requested. Refresh to see actual process and server status.")
}

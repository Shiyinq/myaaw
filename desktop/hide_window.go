package main

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
)

const (
	// hideWindowPath lets the desktop WebView ask the native host to hide the
	// window when Cmd/Ctrl+W is pressed with no closable file/diff tab active.
	hideWindowPath = "/_desktop/hide-window"

	// desktopEventsPath streams native menu events (close-tab, reopen-tab,
	// open-about, open-updates) to the desktop WebView over same-origin SSE.
	// Wails v3's WebviewWindow.ExecJS queues into pendingJS unless
	// /wails/runtime.js is loaded, which does not happen when the window loads
	// our local loopback HTTP server directly.
	desktopEventsPath = "/_desktop/events"
)

// desktopBootstrapJS returns the WKUserScript/init JS injected into every page
// loaded by the desktop WebView. It marks the environment as desktop and opens
// a same-origin EventSource to desktopEventsPath so native menu accelerators
// and actions (close-tab, reopen-tab, open-about, open-updates) reach the
// dashboard reliably.
func desktopBootstrapJS(goos string) string {
	js := fmt.Sprintf(
		`window.__MYAAW_DESKTOP__ = true; window.__MYAAW_PLATFORM__ = %q;`+
			`(function(){`+
			`if(window.__MYAAW_DESKTOP_BRIDGE__)return;`+
			`window.__MYAAW_DESKTOP_BRIDGE__=true;`+
			`try{`+
			`var es=new EventSource(%q);`+
			`es.addEventListener('close-tab',function(){`+
			`var e=new CustomEvent('myaaw:close-tab',{cancelable:true});`+
			`window.dispatchEvent(e);`+
			`if(!e.defaultPrevented){`+
			`fetch(%q,{method:'POST',headers:{'Content-Type':'application/json'},body:'{}'}).catch(function(){});`+
			`}`+
			`});`+
			`es.addEventListener('reopen-tab',function(){`+
			`window.dispatchEvent(new CustomEvent('myaaw:reopen-tab'));`+
			`});`+
			`es.addEventListener('open-about',function(){`+
			`window.dispatchEvent(new CustomEvent('myaaw:open-about'));`+
			`});`+
			`es.addEventListener('open-updates',function(){`+
			`window.dispatchEvent(new CustomEvent('myaaw:open-updates'));`+
			`});`+
			`}catch(_){}`+
			`})();`,
		goos,
		desktopEventsPath,
		hideWindowPath,
	)
	if goos == "darwin" {
		js += fmt.Sprintf(
			`(function(){`+
				`if(window.__MYAAW_MAC_CHROME__)return;`+
				`window.__MYAAW_MAC_CHROME__=true;`+
				`function apply(m){`+
				`if(!m||!m.ok||!m.dockWidth||!m.dockHeight)return;`+
				`var root=document.documentElement;`+
				`if(!root){document.addEventListener('DOMContentLoaded',function(){apply(m);},{once:true});return;}`+
				`root.style.setProperty('--mac-tl-dock-w',m.dockWidth+'px');`+
				`root.style.setProperty('--mac-tl-dock-h',m.dockHeight+'px');`+
				`}`+
				`try{var c=sessionStorage.getItem('myaaw_mac_chrome_v1');if(c)apply(JSON.parse(c));}catch(_){}`+
				`function sync(left){`+
				`fetch(%q,{cache:'no-store'}).then(function(r){return r.ok?r.json():null;}).then(function(m){`+
				`if(m&&m.ok){apply(m);try{sessionStorage.setItem('myaaw_mac_chrome_v1',JSON.stringify(m));}catch(_){}}`+
				`else if(left>0){setTimeout(function(){sync(left-1);},250);}`+
				`}).catch(function(){});`+
				`}`+
				`sync(8);`+
				`})();`+
				`(function(){`+
				`if(window.__MYAAW_MAC_DRAG__)return;`+
				`window.__MYAAW_MAC_DRAG__=true;`+
				`var armed=false;`+
				`var noDrag='button,a,input,textarea,select,option,[role="button"],[contenteditable="true"],[data-no-drag]';`+
				`function post(msg){try{if(window.webkit&&window.webkit.messageHandlers&&window.webkit.messageHandlers.external){window.webkit.messageHandlers.external.postMessage(msg);}}catch(_){}}`+
				`function isDragHit(e){`+
				`if(e.clientX<5||e.clientX>window.innerWidth-5||e.clientY<5)return false;`+
				`var el=e.target&&e.target.nodeType===1?e.target:(e.target&&e.target.parentElement);`+
				`if(!el)return false;`+
				`if(el.closest(noDrag))return false;`+
				`if(el.closest('[data-desktop-titlebar]'))return true;`+
				`return e.clientY<=32;`+
				`}`+
				`window.addEventListener('mousedown',function(e){armed=e.button===0&&e.detail===1&&isDragHit(e);},true);`+
				`window.addEventListener('mousemove',function(e){if(!armed)return;armed=false;if((e.buttons&1)===0)return;post('wails:drag');},true);`+
				`window.addEventListener('mouseup',function(){armed=false;},true);`+
				`window.addEventListener('blur',function(){armed=false;});`+
				`window.addEventListener('dblclick',function(e){if(e.button!==0||!isDragHit(e))return;post('wails:drag:doubleclick');},true);`+
				`})();`,
			macChromePath,
		)
	}
	return js
}

type desktopBridge struct {
	mu      sync.Mutex
	clients map[chan string]struct{}
	closed  bool
}

func newDesktopBridge() *desktopBridge {
	return &desktopBridge{
		clients: make(map[chan string]struct{}),
	}
}

// Send pushes a named SSE event to all connected desktop WebView listeners.
// It returns true if at least one listener was connected to receive the event.
func (b *desktopBridge) Send(eventName string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || len(b.clients) == 0 {
		return false
	}
	delivered := false
	for ch := range b.clients {
		select {
		case ch <- eventName:
			delivered = true
		default:
			// Slow consumer; still counts as connected so we don't duplicate.
			delivered = true
		}
	}
	return delivered
}

// Close terminates all active SSE streams so http.Server.Shutdown returns immediately.
func (b *desktopBridge) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for ch := range b.clients {
		close(ch)
		delete(b.clients, ch)
	}
}

func (b *desktopBridge) addClient() (chan string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, false
	}
	ch := make(chan string, 8)
	b.clients[ch] = struct{}{}
	return ch, true
}

func (b *desktopBridge) removeClient(ch chan string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.clients[ch]; ok {
		delete(b.clients, ch)
		close(ch)
	}
}

// withDesktopBridge serves desktopEventsPath (GET SSE) and hideWindowPath
// (same-origin JSON POST) and passes all other requests through.
func withDesktopBridge(next http.Handler, localOrigin string, bridge *desktopBridge, hide func()) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case desktopEventsPath:
			serveDesktopEvents(w, r, localOrigin, bridge)
			return
		case hideWindowPath:
			serveHideWindow(w, r, localOrigin, hide)
			return
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func serveDesktopEvents(w http.ResponseWriter, r *http.Request, localOrigin string, bridge *desktopBridge) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != localOrigin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if ref := r.Header.Get("Referer"); ref != "" && ref != localOrigin && !strings.HasPrefix(ref, localOrigin+"/") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); site != "" && site != "same-origin" && site != "none" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok || bridge == nil {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	ch, alive := bridge.addClient()
	if !alive {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer bridge.removeClient(ch)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(": ok\n\n"))
	flusher.Flush()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: {}\n\n", ev); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// serveHideWindow only accepts a JSON POST from the desktop's own loopback
// origin (matching withOpenExternal's CSRF defense: a JSON Content-Type
// triggers a CORS preflight this server never answers, and Origin + optional
// Referer checks block cross-origin local pages from hiding the window).
func serveHideWindow(w http.ResponseWriter, r *http.Request, localOrigin string, hide func()) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Header.Get("Origin") != localOrigin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if ref := r.Header.Get("Referer"); ref != "" && ref != localOrigin && !strings.HasPrefix(ref, localOrigin+"/") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		http.Error(w, "unsupported media type", http.StatusUnsupportedMediaType)
		return
	}
	if hide != nil {
		hide()
	}
	w.WriteHeader(http.StatusNoContent)
}

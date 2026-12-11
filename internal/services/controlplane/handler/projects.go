package handler

import (
	"bytes"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strings"

	"myaaw/internal/services/controlplane/service"

	"github.com/gofiber/fiber/v3"
)

// ProjectStatus classifies a project and returns its preview state.
// @Summary      Project preview status
// @Description  Reports the detected type, size, build state, and a signed preview URL for a project directory.
// @Tags         Projects
// @Produce      json
// @Security     BearerAuth
// @Param        name path string true "Agent name"
// @Param        path query string true "Virtual project path" default(/home/workspace/site)
// @Success      200 {object} service.ProjectStatus
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /agents/{name}/project/status [get]
func (h *Handler) ProjectStatus(c fiber.Ctx) error {
	name := c.Params("name")
	status, err := h.projects.Status(name, c.Query("path"))
	if err != nil {
		return projectError(c, err)
	}
	h.attachPreviewURL(name, &status)
	return c.JSON(status)
}

// BuildProject starts a sandboxed build for a built project.
// @Summary      Build a project preview
// @Description  Copies the project to a temp directory, installs dependencies, runs the build, and caches the output for 15 minutes.
// @Tags         Projects
// @Produce      json
// @Security     BearerAuth
// @Param        name path string true "Agent name"
// @Param        path query string true "Virtual project path"
// @Success      202 {object} service.ProjectStatus
// @Failure      400 {object} common.ErrorResponse
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /agents/{name}/project/build [post]
func (h *Handler) BuildProject(c fiber.Ctx) error {
	name := c.Params("name")
	status, _, err := h.projects.StartBuild(name, c.Query("path"))
	if err != nil {
		return projectError(c, err)
	}
	h.attachPreviewURL(name, &status)
	return c.Status(fiber.StatusAccepted).JSON(status)
}

// ProjectPreview serves one file from a project preview. The signed token lives
// in the path so relative subresources keep working inside the iframe.
// @Summary      Serve a project preview file
// @Tags         Projects
// @Produce      application/octet-stream
// @Param        name path string true "Agent name"
// @Param        token path string true "Signed preview token"
// @Success      200 {file} file
// @Success      206 {file} file "Partial content"
// @Failure      401 {object} common.ErrorResponse
// @Failure      404 {object} common.ErrorResponse
// @Router       /agents/{name}/project/preview/{token} [get]
func (h *Handler) ProjectPreview(c fiber.Ctx) error {
	name := c.Params("name")
	token := c.Params("token")
	virtualPath, ok := h.auth.ValidateProjectPreview(name, token)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid or expired preview signature"})
	}

	abs, err := h.projects.PreviewFile(name, virtualPath, c.Params("*"))
	if err != nil {
		return projectError(c, err)
	}

	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "no-store")
	// The iframe is sandboxed without allow-same-origin, so this document has an
	// opaque (null) origin. Module scripts and crossorigin stylesheets are then
	// cross-origin requests even though the URL is on this host, which needs CORS.
	c.Set("Access-Control-Allow-Origin", "*")
	c.Set("Cross-Origin-Resource-Policy", "cross-origin")
	if strings.HasSuffix(strings.ToLower(abs), ".html") || strings.HasSuffix(strings.ToLower(abs), ".htm") {
		// The iframe is sandboxed by the dashboard as well; this keeps a directly
		// opened preview from acquiring the control-plane origin's privileges.
		//
		// 'self' cannot be used here: in an opaque origin it matches no URL. The
		// scheme sources let the document load its own scripts, styles, images,
		// and the webfonts a project links. connect-src only allows this signed
		// preview root, so a project can fetch its own data files while
		// fetch/XHR/WebSocket exfiltration to any other URL stays blocked.
		c.Set("Content-Security-Policy",
			"sandbox allow-scripts allow-forms allow-modals allow-popups; "+
				"default-src 'none'; "+
				"script-src http: https: 'unsafe-inline' 'unsafe-eval'; "+
				"style-src http: https: 'unsafe-inline'; "+
				"img-src http: https: data: blob:; "+
				"font-src http: https: data:; "+
				"media-src http: https: data: blob:; "+
				"worker-src http: https: blob:; "+
				"connect-src "+previewConnectSource(c, name, token)+"; "+
				"frame-src 'none'; "+
				"form-action 'none'")
		body, readErr := os.ReadFile(abs)
		if readErr != nil {
			return projectError(c, readErr)
		}
		c.Set("Content-Type", service.ContentTypeForPreview(abs))
		return c.Send(injectPreviewShim(body))
	}
	c.Set("Content-Type", service.ContentTypeForPreview(abs))
	return c.SendFile(abs, fiber.SendFile{ByteRange: true, CacheDuration: -1})
}

// previewStorageShim runs before any project script. The sandboxed preview has
// an opaque origin, so touching localStorage, sessionStorage, or document.cookie
// throws a SecurityError and breaks apps that persist state. Granting
// allow-same-origin would hand the project the control-plane origin (and the
// dashboard session), so instead each blocked API gets an in-memory stand-in
// that lives for the page's lifetime.
const previewStorageShim = `<script data-myaaw-preview-shim>(function(){` +
	`function mem(){var d=Object.create(null);var s={` +
	`getItem:function(k){k=String(k);return k in d?d[k]:null},` +
	`setItem:function(k,v){d[String(k)]=String(v)},` +
	`removeItem:function(k){delete d[String(k)]},` +
	`clear:function(){d=Object.create(null)},` +
	`key:function(i){var ks=Object.keys(d);return i>=0&&i<ks.length?ks[i]:null}};` +
	`Object.defineProperty(s,'length',{get:function(){return Object.keys(d).length}});` +
	`return typeof Proxy==='function'?new Proxy(s,{` +
	`get:function(t,p){if(p in t)return t[p];return typeof p==='string'?t.getItem(p)===null?undefined:t.getItem(p):undefined},` +
	`set:function(t,p,v){if(p in t)return false;t.setItem(p,v);return true},` +
	`deleteProperty:function(t,p){t.removeItem(p);return true},` +
	`has:function(t,p){return p in t||t.getItem(p)!==null},` +
	`ownKeys:function(){return Object.keys(d)},` +
	`getOwnPropertyDescriptor:function(t,p){var v=t.getItem(p);return v===null?undefined:{value:v,writable:true,enumerable:true,configurable:true}}` +
	`}):s}` +
	`['localStorage','sessionStorage'].forEach(function(n){` +
	`try{window[n].getItem('__myaaw__');}catch(e){` +
	`try{Object.defineProperty(window,n,{value:mem(),configurable:true,enumerable:true});}catch(_){}}});` +
	`try{void document.cookie;}catch(e){var jar=Object.create(null);try{Object.defineProperty(document,'cookie',{configurable:true,` +
	`get:function(){return Object.keys(jar).map(function(k){return k+'='+jar[k]}).join('; ')},` +
	`set:function(v){var p=String(v).split(';')[0],i=p.indexOf('=');if(i<0)return;var k=p.slice(0,i).trim(),val=p.slice(i+1).trim();` +
	`if(/max-age=0|expires=thu, 01 jan 1970/i.test(String(v)))delete jar[k];else jar[k]=val}});}catch(_){}}` +
	`})();</script>`

var (
	previewHeadTag    = regexp.MustCompile(`(?i)<head(?:\s[^>]*)?>`)
	previewHTMLTag    = regexp.MustCompile(`(?i)<html(?:\s[^>]*)?>`)
	previewDoctypeTag = regexp.MustCompile(`(?i)<!doctype[^>]*>`)
	previewHostSafe   = regexp.MustCompile(`^[A-Za-z0-9.\-:\[\]]+$`)
)

// injectPreviewShim places the storage shim ahead of every project script
// without pushing content above the doctype (which would trigger quirks mode).
func injectPreviewShim(body []byte) []byte {
	shim := []byte(previewStorageShim)
	for _, re := range []*regexp.Regexp{previewHeadTag, previewHTMLTag, previewDoctypeTag} {
		if loc := re.FindIndex(body); loc != nil {
			out := make([]byte, 0, len(body)+len(shim))
			out = append(out, body[:loc[1]]...)
			out = append(out, shim...)
			return append(out, body[loc[1]:]...)
		}
	}
	return append(shim, bytes.Clone(body)...)
}

// previewConnectSource limits fetch/XHR to this preview's signed root. Path
// sources ending in "/" match by prefix, so only files of the same project are
// reachable.
func previewConnectSource(c fiber.Ctx, agent, token string) string {
	host := c.Host()
	scheme := c.Scheme()
	if !previewHostSafe.MatchString(host) || (scheme != "http" && scheme != "https") || strings.ContainsAny(token, " ;,'\"") {
		return "'none'"
	}
	return scheme + "://" + host + "/agents/" + url.PathEscape(agent) + "/project/preview/" + token + "/"
}

// attachPreviewURL signs a ready project's preview root and points the UI at
// its entry file.
func (h *Handler) attachPreviewURL(agent string, status *service.ProjectStatus) {
	if status.State != "ready" {
		return
	}
	token, exp, err := h.auth.SignProjectPreview(agent, status.Path)
	if err != nil {
		return
	}
	entry := status.Entry
	if entry == "" {
		entry = "index.html"
	}
	segments := strings.Split(entry, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	status.URL = "/agents/" + url.PathEscape(agent) + "/project/preview/" + token + "/" + strings.Join(segments, "/")
	status.ExpiresAt = exp
}

func projectError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, service.ErrAgentNotFound), errors.Is(err, service.ErrPathNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, service.ErrProjectNotDirectory), errors.Is(err, service.ErrProjectNotBuildable):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, service.ErrProjectNotReady), errors.Is(err, service.ErrProjectBuilding):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, service.ErrInvalidPath), errors.Is(err, service.ErrRootProtected):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
}

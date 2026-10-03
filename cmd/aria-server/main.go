// Command aria-server exposes the Aria Go backend as a local
// HTTP+WebSocket server (Iris), the first step of the Wails→Electron
// migration. It constructs the same services as the Wails entrypoint
// (main.go) but drives events through a WebSocket hub instead of the Wails
// runtime, and serves the built frontend over plain HTTP.
//
// Endpoints:
//
//	GET  /                      built frontend (frontend/dist)
//	GET  /img?u=<cdn url>       image proxy (long-TTL cached)
//	GET  /health                {"ok":true}
//	GET  /ws                    WebSocket event stream
//	POST /api/<MethodName>      call an App method; JSON result, or
//	                            non-2xx {"error": msg, code?, status?}
//	                            (see errorEnvelope)
//
// Only a few proof /api endpoints are wired here (getVersion,
// getSettings, getPlaybackState); the full surface lands in a later chunk.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"aria.fm/app"
	"aria.fm/internal/apicred"
	"aria.fm/internal/audio"
	"aria.fm/internal/cache"
	"aria.fm/internal/imgproxy"
	"aria.fm/internal/librespot"
	"aria.fm/internal/localorigin"
	"aria.fm/internal/settings"
	"aria.fm/internal/shellauth"
	"aria.fm/internal/upstream"
	"aria.fm/internal/webapi"
	"aria.fm/internal/webui"
	"aria.fm/internal/wshub"

	"github.com/kataras/iris/v12"
	icache "github.com/kataras/iris/v12/cache"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// defaultAddr is the loopback bind address. The Electron shell will load
// http://127.0.0.1:34115.
const defaultAddr = "127.0.0.1:34115"

// maxCSPReportBytes caps a violation report read. Reports are a few hundred
// bytes; anything larger is not a report worth keeping.
const maxCSPReportBytes = 16 << 10

// addr is the address this process actually binds, and the host the origin
// allowlist is derived from. It is resolved once at startup.
var addr = defaultAddr

// resolveAddr reads ARIA_SERVER_ADDR and validates it is loopback.
//
// The override exists so a probe suite can drive a real listener without
// colliding with a running aria.fm on the fixed port (aria.fm-hvdl). It
// deliberately cannot widen the bind surface: the whole security posture of
// this server is that it is reachable only from this machine, and an env var
// that could publish it to a LAN would trade that away for test convenience.
// Anything that is not a loopback host is refused, and the process exits
// rather than starting on an address the operator did not mean.
func resolveAddr(env string) (string, error) {
	if env == "" {
		return defaultAddr, nil
	}
	host, port, err := net.SplitHostPort(env)
	if err != nil {
		return "", fmt.Errorf("ARIA_SERVER_ADDR %q is not host:port: %w", env, err)
	}
	if _, err := strconv.Atoi(port); err != nil {
		return "", fmt.Errorf("ARIA_SERVER_ADDR %q has a non-numeric port", env)
	}
	switch strings.ToLower(host) {
	case "localhost":
		// Resolves to loopback everywhere in practice, but it is a name, and
		// a name is resolved by something this process does not control.
		return "", fmt.Errorf("ARIA_SERVER_ADDR %q: use a literal loopback IP, not a hostname", env)
	case "":
		return "", fmt.Errorf("ARIA_SERVER_ADDR %q binds every interface, which would publish the API", env)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return "", fmt.Errorf("ARIA_SERVER_ADDR %q: host is not an IP literal", env)
	}
	if !ip.IsLoopback() {
		return "", fmt.Errorf("ARIA_SERVER_ADDR %q is not a loopback address; "+
			"this server is reachable only from this machine by design", env)
	}
	return env, nil
}

func main() {
	resolved, err := resolveAddr(os.Getenv("ARIA_SERVER_ADDR"))
	if err != nil {
		log.Fatalf("aria-server: %v", err)
	}
	addr = resolved

	// Every /api and /ws caller must present this (aria.fm-hl3n.6). The shell
	// hands it over in the environment; a hand-started server mints its own
	// and prints where to open the UI, since nothing else can learn it.
	apiCredential, minted, err := apicred.Load(os.Getenv)
	if err != nil {
		log.Fatalf("aria-server: %v", err)
	}
	if minted {
		// The fragment never reaches a server, so the credential doesn't
		// land in any access log on the way in.
		fmt.Fprintf(os.Stderr, "aria-server: no %s given; open the UI at http://%s/#credential=%s\n",
			apicred.EnvVar, addr, apiCredential)
	}

	// Must run before librespot.Open loads the cdylib — on windows it
	// redirects the process std handles the Rust logger writes to.
	setupLogging()

	// Must also run before the cdylib starts threads of its own, since a
	// SIGPIPE from one of them is fatal by default (aria.fm-0in3).
	ignoreSIGPIPE()

	startedAt := time.Now()

	// Shell-lifetime watchdog (aria.fm-9zr). The Electron shell spawns us with
	// a piped stdin and this env set; stdin EOF means the shell died — by ANY
	// means, including SIGKILL, where no signal ever reaches us. Env-guarded so
	// terminal-launched servers (interactive stdin, or </dev/null under nohup)
	// are unaffected.
	//
	// This used to be io.Copy with both return values discarded and an
	// unconditional os.Exit(0), which cannot tell EOF from a read error: a
	// transient pipe error killed the sidecar as thoroughly as a dead shell,
	// with exit status 0 and no other trace. That is the shape of the silent
	// deaths in aria.fm-zj0k / aria.fm-y70. See classifyStdinEnd for what each
	// path now means and why only one of them is fatal on its own (aria.fm-qltj).
	if os.Getenv(watchdogEnv) == "1" {
		w := watchdog{
			stdin:     os.Stdin,
			getppid:   os.Getppid,
			uptime:    func() time.Duration { return time.Since(startedAt) },
			sleep:     time.Sleep,
			logf:      log.Printf,
			exit:      os.Exit,
			pollEvery: orphanPollEvery,
		}
		go w.run()
	}

	// --- Services: mirror main.go, minus the Wails app/window. ---
	// Providers come first: sign-in lives in the provider now, and the Web
	// API client and librespot session below read their tokens from it.
	linked, err := registerProviders(slog.Default())
	if err != nil {
		log.Fatalf("aria-server: providers: %v", err)
	}
	authMgr, sessionAuthMgr := linked.spotify.WebAPI, linked.spotify.Session
	// Warm the OAuth access token off the critical path. On boots where the
	// persisted token has expired (>1h since last run) the first Web API
	// call otherwise serializes behind keyring load + the
	// accounts.spotify.com refresh; racing callers coalesce on refreshMu, so
	// kicking the refresh now means the home page's first fetch finds a
	// token already in flight (or done).
	if authMgr.IsSignedIn() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, _ = authMgr.GetAccessToken(ctx)
		}()
	}
	apiClient := webapi.New(authMgr)

	var lrs *librespot.Session
	if s, err := librespot.Open(); err != nil {
		log.Printf("aria-server: librespot.Open: %v — Connect device will be unavailable", err)
	} else {
		lrs = s
	}

	var audioPlayer *audio.Player
	if p, err := audio.New(); err != nil {
		log.Printf("aria-server: audio.New: %v — playback will be silent", err)
	} else {
		audioPlayer = p
	}

	cacheRoot, err := cache.Resolve()
	if err != nil {
		log.Printf("aria-server: cache.Resolve: %v — librespot will run uncached", err)
		cacheRoot = ""
	}

	settingsStore, err := settings.NewStore("")
	if err != nil {
		log.Printf("aria-server: settings.NewStore: %v — preferences will not persist", err)
		settingsStore = nil
	}

	// Headless App: nil Wails app + nil window. Window ops in app are
	// nil-guarded, and events flow through the WebSocket hub.
	hub := wshub.New(func(r *http.Request) bool { return apicred.Valid(r, apiCredential) }, addr)
	appInstance := app.New(authMgr, sessionAuthMgr, apiClient, lrs, audioPlayer, cacheRoot, settingsStore)
	if signIn, ok := linked.spotifyH.Auth(); ok {
		app.ConnectSignIn(appInstance, signIn, linked.spotify.Credentials)
	}
	appInstance.SetEmitter(hub)

	// --- Iris app + routes. ---
	irisApp := iris.New()

	// Security response headers, above the router so they reach the static
	// frontend, /img, /health, /api and 404s alike (aria.fm-3mqe).
	// The image proxy fetches only from what the registered providers
	// declare, and the CSP's img-src names exactly those hosts (aria.fm-9mnj).
	imgSvc := imgproxy.New(cacheRoot, linked.declaredDomains())
	irisApp.UseRouter(securityHeaders(addr, imgSvc.CSPSources()))

	// Frontend at "/". Production builds serve the dist embedded into the
	// binary (location-independent, single-file release); dev builds serve
	// frontend/dist from the working directory so a Vite rebuild needs no Go
	// recompile. See internal/webui.
	// index.html is served by hand so the per-request CSP nonce can be
	// substituted into it (aria.fm-x1a1). Everything else is static.
	irisApp.Get("/", serveIndex(webui.Assets()))
	irisApp.Get("/index.html", serveIndex(webui.Assets()))
	if webui.Embedded {
		irisApp.HandleDir("/", webui.Assets())
	} else {
		irisApp.HandleDir("/", iris.Dir("frontend/dist"))
	}

	// Image proxy at /img with a long server-side cache, matching the
	// immutable Cache-Control the proxy already sets on responses.
	// The image cache had no cap and no eviction: 634 MB after two months of
	// ordinary use, and invisible in the Preferences cache panel because that
	// walks only the audio directory (aria.fm-92k). The sweeper runs once at
	// startup — the interesting case is an install that has been accumulating
	// since before this existed — and every few hours after.
	// Closed on interrupt so the sweeper's ticker does not outlive the
	// process's intent to exit. It holds no resource shutdown waits on, so
	// it is not part of the bounded-shutdown sequence below.
	sweeperDone := make(chan struct{})
	imgSvc.StartSweeper(sweeperDone, imgproxy.DefaultMaxBytes)
	irisApp.Get(imgproxy.Route, icache.Handler(24*time.Hour), iris.FromStd(imgSvc))

	// Health check, and the shell's identity challenge (aria.fm-36u).
	//
	// Without ?nonce= this is the same {"ok":true} the shell's startup poll
	// has always waited for, and that shape must not change: the poll is how
	// the window gets shown at all.
	//
	// With ?nonce=, the responder proves it holds the per-launch secret the
	// shell handed its own child at spawn. An attacker who binds this port
	// after killing us can answer {"ok":true} trivially; it cannot produce
	// the HMAC without reading our environment. The shell refuses to load
	// anything from a responder that fails this.
	//
	// A process with no secret answers WITHOUT a proof field rather than with
	// an empty or fabricated one. The shell treats a missing proof as a
	// refusal, so silence is the safe answer; inventing a proof would train
	// the shell to accept one.
	shellSecret := os.Getenv(shellauth.EnvVar)
	irisApp.Get("/health", func(ctx iris.Context) {
		nonce := ctx.URLParam("nonce")
		if nonce == "" {
			_ = ctx.JSON(iris.Map{"ok": true})
			return
		}
		proof, err := shellauth.Proof(shellSecret, nonce)
		if err != nil {
			// Deliberately not an HTTP error: the startup poll treats a
			// non-200 as "not up yet" and would wait out its whole timeout
			// on a server that is running perfectly well.
			log.Printf("aria-server: health challenge unanswerable: %v", err)
			_ = ctx.JSON(iris.Map{"ok": true})
			return
		}
		_ = ctx.JSON(iris.Map{"ok": true, "proof": proof})
	})

	// CSP violation sink (aria.fm-xix5). The report-only stage of the policy
	// rollout needs somewhere for the browser to send what the candidate
	// policy would have blocked; in the enforcing steady state this should
	// receive nothing, so a report arriving later is a regression signal
	// rather than noise.
	//
	// Deliberately NOT under /api: that party is behind originGuard, and a
	// browser posts a violation report with no Origin header at all — the
	// guard would allow it today, but coupling the sink's reachability to the
	// origin policy is how a report endpoint quietly stops receiving.
	irisApp.Post("/csp-report", func(ctx iris.Context) {
		// A violation report is a small JSON object. Reading a bounded prefix
		// rather than the whole body keeps a hostile or runaway poster from
		// making this an allocation lever — the sink exists to observe, and
		// anything past the cap is not information we act on.
		body, _ := io.ReadAll(io.LimitReader(ctx.Request().Body, maxCSPReportBytes))
		if len(body) > 0 {
			log.Printf("csp-report: %s", strings.TrimSpace(string(body)))
		}
		// 204: the browser is not waiting on us and has nothing to do with a
		// response body.
		ctx.StatusCode(http.StatusNoContent)
	})

	// WebSocket event stream. Served via WrapRouter (not a normal route) so
	// the hub's handler gets the raw net/http ResponseWriter. Iris's own
	// context writer buffers the response, which breaks the hijack
	// websocket.Accept needs to write the 101 upgrade.
	irisApp.WrapRouter(func(w http.ResponseWriter, r *http.Request, router http.HandlerFunc) {
		if r.URL.Path == "/ws" {
			hub.ServeHTTP(w, r)
			return
		}
		router(w, r)
	})

	// API surface. Convention: POST /api/<MethodName> with a JSON array of
	// positional args; the method's data result is returned as JSON, errors
	// as 500/400 {"error": msg}. Wired reflectively over every exported App
	// method (minus lifecycle methods the server drives itself).
	registerAPI(irisApp, appInstance, apiCredential)

	// --- Lifecycle: mirror main.go. Startup is async-safe (session
	// bring-up is a goroutine hop inside it) and the frontend re-queries
	// session state on mount, so nothing needs the listener up first —
	// the old flat 500ms sleep here just delayed session readiness. ---
	go appInstance.Startup()

	// Bounded shutdown (aria.fm-pak). iris's interrupt listener runs the
	// registered tasks and then simply returns — it never exits the process,
	// and with WithoutInterruptHandler it does not stop the listener either —
	// while main is parked in RunNowPlaying below. So a task that blocks left
	// the sidecar alive on SIGTERM with :34115 held and /health answering 200
	// for a server on its way out. Stop accepting first, then tear the services
	// down, and exit on a deadline whether or not that finished.
	iris.RegisterOnInterrupt(func() {
		close(sweeperDone)
		ok := runBoundedShutdown(func() {
			ctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
			defer cancel()
			_ = irisApp.Shutdown(ctx)
			appInstance.Shutdown()
			if audioPlayer != nil {
				_ = audioPlayer.Close()
			}
		}, shutdownGrace)
		if ok {
			log.Printf("aria-server: shutdown complete after %s — exiting", time.Since(startedAt).Round(time.Second))
		} else {
			log.Printf("aria-server: shutdown did not finish within %s — exiting hard (aria.fm-pak)", shutdownGrace)
		}
		os.Exit(0)
	})

	// Serve HTTP on a goroutine so the main thread is free for the macOS Now
	// Playing run loop, which MediaPlayer requires there (bead aria.fm-npm).
	log.Printf("aria-server: listening on http://%s", addr)
	go func() {
		// WithoutServerError keeps iris from logging the shutdown as an [ERRO],
		// and the ErrServerClosed guard keeps a deliberate Shutdown from
		// reaching log.Fatalf — which would exit(1) mid-cleanup and race the
		// interrupt handler out of closing the audio player.
		err := irisApp.Listen(addr, iris.WithoutInterruptHandler, iris.WithoutServerError(iris.ErrServerClosed))
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("aria-server: %v", err)
		}
	}()

	// Hand the main thread to Now Playing. On darwin this pumps the MediaPlayer
	// run loop; elsewhere it logs "disabled" and parks, so main never returns
	// and the HTTP goroutine keeps serving on every platform.
	appInstance.RunNowPlaying()
}

// errorType is the reflect.Type of the error interface, used to detect a
// trailing error return value.
var errorType = reflect.TypeOf((*error)(nil)).Elem()

// excludedMethods are exported App methods that must NOT be reachable over
// /api: lifecycle/wiring methods the server drives itself (and which can't be
// expressed as a JSON request — SetEmitter takes an interface).
var excludedMethods = map[string]bool{
	"Startup":    true,
	"Shutdown":   true,
	"SetEmitter": true,
}

// apiGuards is the full middleware chain in front of every /api route, in
// order. Tests build their party from this same function, so they exercise
// the production wiring rather than a copy of it.
func apiGuards(credential string) []iris.Handler {
	return []iris.Handler{originGuard(addr), credentialGuard(credential)}
}

// timingEnv turns on a log line per /api call with its server-side wall time
// and the upstream busy time inside it, for the perf harness
// (aria.fm-lf48.17). Off by default: it logs every call.
const timingEnv = "ARIA_TIMING"

// timing logs, for each /api call, how long the server spent on it and how
// much of that some upstream request was in flight (upstream.Busy). The
// difference is aria.fm's own time. When calls overlap they share the busy
// time, so the harness reads these lines for calls it made one at a time.
func timing() iris.Handler {
	return func(ctx iris.Context) {
		start, busy := time.Now(), upstream.Busy()
		ctx.Next()
		log.Printf("timing: %s wall_us=%d upstream_us=%d",
			strings.TrimPrefix(ctx.Path(), "/api/"),
			time.Since(start).Microseconds(), (upstream.Busy() - busy).Microseconds())
	}
}

// credentialGuard refuses any /api call that doesn't carry this launch's
// credential (aria.fm-hl3n.6). originGuard alone lets every non-browser local
// process through; this is what stops them.
func credentialGuard(credential string) iris.Handler {
	return func(ctx iris.Context) {
		if !apicred.Valid(ctx.Request(), credential) {
			ctx.StopWithJSON(iris.StatusUnauthorized, iris.Map{"error": "missing or invalid api credential", "code": "api_credential"})
			return
		}
		ctx.Next()
	}
}

// originGuard rejects cross-origin browser requests (CSRF/DNS-rebinding) to
// the state-changing /api surface. Loopback binding stops remote callers but
// not a malicious web page on the same machine; a present Origin must match an
// allowed host, while non-browser clients (no Origin) pass through.
func originGuard(allowedHosts ...string) iris.Handler {
	return func(ctx iris.Context) {
		if !localorigin.Allowed(ctx.Request(), allowedHosts...) {
			ctx.StopWithJSON(iris.StatusForbidden, iris.Map{"error": "cross-origin request rejected"})
			return
		}
		ctx.Next()
	}
}

// errorEnvelope is the JSON body of a failed /api call. "error" is always
// the message; the two optional fields let the frontend choose copy by
// kind instead of regexing the message (aria.fm-n7mc): "code" names a
// webapi sentinel the error wraps (see webapi.ErrorCode), "status" is the
// upstream Spotify HTTP status when an *APIError is in the chain. The
// frontend reads both off Error.cause — see frontend/src/lib/rpc.ts.
func errorEnvelope(err error) iris.Map {
	env := iris.Map{"error": err.Error()}
	if code := webapi.ErrorCode(err); code != "" {
		env["code"] = code
	}
	var apiErr *webapi.APIError
	if errors.As(err, &apiErr) {
		env["status"] = apiErr.Status
	}
	return env
}

// registerAPI reflectively wires POST /api/<MethodName> for every exported App
// method except the excluded lifecycle ones. Each handler decodes the request
// body as a JSON array of positional args, invokes the method, and writes the
// data result (or an error envelope). The whole party sits behind originGuard.
func registerAPI(irisApp *iris.Application, a *app.App, credential string) {
	v := reflect.ValueOf(a)
	t := v.Type()

	api := irisApp.Party("/api")
	api.Use(apiGuards(credential)...)
	if os.Getenv(timingEnv) == "1" {
		api.Use(timing())
	}

	for i := 0; i < t.NumMethod(); i++ {
		m := t.Method(i)
		if excludedMethods[m.Name] {
			continue
		}
		method := v.Method(i)
		api.Handle("POST", "/"+m.Name, makeHandler(method))
	}
}

// makeHandler builds an Iris handler that dispatches to a single bound App
// method via reflection.
func makeHandler(method reflect.Value) iris.Handler {
	mt := method.Type()
	numIn := mt.NumIn()

	// Detect a trailing error return.
	numOut := mt.NumOut()
	hasError := numOut > 0 && mt.Out(numOut-1) == errorType
	dataOuts := numOut
	if hasError {
		dataOuts--
	}

	return func(ctx iris.Context) {
		// Decode the request body as a JSON array of positional args.
		var raw []json.RawMessage
		body, _ := ctx.GetBody()
		if len(body) > 0 {
			if err := json.Unmarshal(body, &raw); err != nil {
				ctx.StopWithJSON(iris.StatusBadRequest, iris.Map{"error": "invalid request body: " + err.Error()})
				return
			}
		}

		if len(raw) != numIn {
			ctx.StopWithJSON(iris.StatusBadRequest, iris.Map{
				"error": "argument count mismatch: expected " +
					strconv.Itoa(numIn) + ", got " + strconv.Itoa(len(raw)),
			})
			return
		}

		args := make([]reflect.Value, numIn)
		for i := 0; i < numIn; i++ {
			pt := mt.In(i)
			pv := reflect.New(pt)
			if err := json.Unmarshal(raw[i], pv.Interface()); err != nil {
				ctx.StopWithJSON(iris.StatusBadRequest, iris.Map{
					"error": "invalid argument " + strconv.Itoa(i) + ": " + err.Error(),
				})
				return
			}
			args[i] = pv.Elem()
		}

		out := method.Call(args)

		// Surface a trailing non-nil error as 500.
		if hasError {
			if errVal := out[numOut-1]; !errVal.IsNil() {
				ctx.StopWithJSON(iris.StatusInternalServerError, errorEnvelope(errVal.Interface().(error)))
				return
			}
		}

		// Shapes: (), (error) -> {}; (T), (T, error) -> JSON of T.
		if dataOuts == 0 {
			_ = ctx.JSON(iris.Map{})
			return
		}
		// Providers SDK messages go out as protojson, which the frontend's
		// generated types parse (aria.fm-lf48.3.2); everything else as
		// plain JSON.
		if m, ok := out[0].Interface().(proto.Message); ok {
			if !m.ProtoReflect().IsValid() {
				_ = ctx.JSON(nil)
				return
			}
			b, err := protojson.Marshal(m)
			if err != nil {
				ctx.StopWithJSON(iris.StatusInternalServerError, errorEnvelope(err))
				return
			}
			ctx.ContentType("application/json")
			_, _ = ctx.Write(b)
			return
		}
		_ = ctx.JSON(out[0].Interface())
	}
}

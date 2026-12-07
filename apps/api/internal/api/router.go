// Package api wires the article/tag/upload endpoints through huma
// (github.com/danielgtaylor/huma/v2) on top of the stdlib net/http mux -
// see huma_articles.go.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"go.opentelemetry.io/otel/trace"

	"github.com/dsek-lth/web/apps/api/internal/accesspolicies"
	"github.com/dsek-lth/web/apps/api/internal/adminsettings"
	"github.com/dsek-lth/web/apps/api/internal/alerts"
	"github.com/dsek-lth/web/apps/api/internal/articles"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/booking"
	"github.com/dsek-lth/web/apps/api/internal/cafe"
	"github.com/dsek-lth/web/apps/api/internal/committees"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/documents"
	"github.com/dsek-lth/web/apps/api/internal/doors"
	"github.com/dsek-lth/web/apps/api/internal/elections"
	"github.com/dsek-lth/web/apps/api/internal/events"
	"github.com/dsek-lth/web/apps/api/internal/gallery"
	"github.com/dsek-lth/web/apps/api/internal/governingdocs"
	"github.com/dsek-lth/web/apps/api/internal/infopages"
	"github.com/dsek-lth/web/apps/api/internal/links"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/markdown"
	"github.com/dsek-lth/web/apps/api/internal/medals"
	"github.com/dsek-lth/web/apps/api/internal/members"
	"github.com/dsek-lth/web/apps/api/internal/metrics"
	"github.com/dsek-lth/web/apps/api/internal/nollning"
	"github.com/dsek-lth/web/apps/api/internal/notifications"
	"github.com/dsek-lth/web/apps/api/internal/pings"
	"github.com/dsek-lth/web/apps/api/internal/readme"
	"github.com/dsek-lth/web/apps/api/internal/search"
	"github.com/dsek-lth/web/apps/api/internal/songs"
	"github.com/dsek-lth/web/apps/api/internal/tickets"
	"github.com/dsek-lth/web/apps/api/internal/tracing"
)

// Services is everything the API's handlers call into.
type Services struct {
	Articles        *articles.Service
	Events          *events.Service
	Members         *members.Service
	Committees      *committees.Service
	AccessPolicies  *accesspolicies.Service
	Nollning        *nollning.Service
	Songs           *songs.Service
	Alerts          *alerts.Service
	Markdown        *markdown.Service
	InfoPages       *infopages.Service
	GoverningDocs   *governingdocs.Service
	Medals          *medals.Service
	Gallery         *gallery.Service
	Documents       *documents.Service
	Doors           *doors.Service
	Booking         *booking.Service
	Elections       *elections.Service
	Cafe            *cafe.Service
	Notifications   *notifications.Service
	AdminSettings   *adminsettings.Service
	Links           *links.Service
	Pings           *pings.Service
	Readme          *readme.Service
	Tickets         *tickets.Service
	TicketScheduler *tickets.Scheduler
	Search          *search.Service
	Queries         *db.Queries
	// SyncPassword guards POST /search/sync/password (SYNC_PASSWORD).
	SyncPassword string
	// MetricsToken is the bearer token GET /metrics wants (METRICS_TOKEN);
	// without one, /metrics answers 404.
	MetricsToken string
}

// OpenAPI returns the API's OpenAPI document without any services, for
// cmd/openapi.
func OpenAPI() *huma.OpenAPI {
	return registerRoutes(http.NewServeMux(), Services{}).OpenAPI()
}

// NewRouter registers every endpoint. Every request is authenticated via
// authenticator before reaching a handler; handlers and Service methods
// read "who is doing this" from the request context (see internal/auth),
// never from the request body. oidcClient is nil when AUTH_MOCK is active
// (see cmd/api) - /auth/login, /auth/callback, /auth/logout are simply not
// registered in that case, same as a real deployment never mocking auth.
func NewRouter(
	s Services,
	authenticator auth.Authenticator,
	oidcClient *auth.OIDCClient,
	frontendOrigin string,
) http.Handler {
	mux := http.NewServeMux()
	registerRoutes(mux, s)
	if oidcClient != nil {
		handlePlain(mux, "GET /auth/login", oidcClient.LoginHandler)
		handlePlain(mux, "GET /auth/callback", oidcClient.CallbackHandler)
		handlePlain(mux, "GET /auth/logout", oidcClient.LogoutHandler)
	}

	api := tracing.Handler(withLogging(
		withCORS(frontendOrigin)(withCrossOriginProtection(frontendOrigin)(
			withSeasonCache(auth.Middleware(authenticator)(withMemberLog(locale.Middleware(mux)))),
		)),
	))
	// The scraper's requests skip the API's middleware: no identity, log
	// line or metrics of their own.
	top := http.NewServeMux()
	top.Handle("GET /metrics", metrics.Handler(s.MetricsToken))
	top.Handle("/", api)
	return top
}

// registerRoutes registers every endpoint except /auth/* on mux, and
// returns the huma API (for tests, which read its OpenAPI document).
func registerRoutes(mux *http.ServeMux, s Services) huma.API {
	api := newHumaAPI(mux)
	registerMeRoutes(api, s.Queries)
	registerArticleRoutes(api, s.Articles)
	registerEventRoutes(api, s.Events)
	registerEventFeedRoutes(api, s.Events, s.Nollning)
	registerMemberRoutes(api, s.Members)
	registerCommitteeRoutes(api, s.Committees)
	registerAccessPolicyRoutes(api, s.AccessPolicies)
	registerNollningRoutes(api, s.Nollning)
	registerSongRoutes(api, s.Songs)
	registerSongBookRoutes(api, s.Songs)
	registerTicketRoutes(api, s.Tickets, s.TicketScheduler)
	registerAlertRoutes(api, s.Alerts)
	registerMarkdownRoutes(api, s.Markdown)
	registerInfoPageRoutes(api, s.InfoPages)
	registerGoverningDocumentRoutes(api, s.GoverningDocs)
	registerMedalRoutes(api, s.Medals)
	registerGalleryRoutes(api, s.Gallery)
	registerDocumentRoutes(api, s.Documents)
	registerDoorRoutes(api, s.Doors)
	registerBookingRoutes(api, s.Booking)
	registerElectionRoutes(api, s.Elections)
	registerCafeRoutes(api, s.Cafe)
	registerNotificationRoutes(api, s.Notifications)
	registerAdminSettingsRoutes(api, s.AdminSettings)
	registerLinksRoutes(api, s.Links)
	registerPingRoutes(api, s.Pings)
	registerReadmeRoutes(api, s.Readme)
	registerSearchRoutes(api, s.Search)

	// Plain handlers: their responses aren't JSON, or (Salto, the password
	// sync) they take a raw body. They're still behind the same middleware.
	// This exact path is polled by the university's own Salto door-lock
	// system, unauthenticated - see SaltoHandler's doc comment and
	// apps/web/src/routes/(app)/salto/README.md ("this URL must not be changed").
	handlePlain(mux, "GET /salto/{door}", SaltoHandler(s.Doors))
	handlePlain(
		mux,
		"POST /search/sync/password",
		SearchSyncPasswordHandler(s.Search, s.SyncPassword),
	)
	return api
}

// handlePlain registers a handler that isn't a huma operation, reporting
// its route pattern to the request log and metrics like huma's are.
func handlePlain(mux *http.ServeMux, pattern string, h http.HandlerFunc) {
	_, route, _ := strings.Cut(pattern, " ")
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if entry := requestLogFrom(r.Context()); entry != nil {
			entry.route = route
		}
		h(w, r)
	})
}

// withLogging writes one log line per request: method, route, status,
// duration and (when signed in) the member. Inner handlers fill in what only
// they know - the route pattern (huma) and the member (after auth) - through
// the requestLog withLogging puts in the context.
func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		done := metrics.RequestStarted()
		entry := &requestLog{}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), requestLogKey{}, entry)))

		route := entry.route
		// A path matching no route (a 404 or a CORS preflight) is one
		// series, not one per URL.
		metricsRoute := route
		if metricsRoute == "" {
			metricsRoute = "unmatched"
		}
		done(r.Method, metricsRoute, rec.status, time.Since(start))
		if route == "" {
			route = r.URL.Path
		}
		attrs := []any{
			"method", r.Method,
			"route", route,
			"status", rec.status,
			"duration_ms", float64(time.Since(start).Microseconds()) / 1000,
		}
		if entry.memberID != "" {
			attrs = append(attrs, "member_id", entry.memberID)
		}
		if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
			attrs = append(attrs, "trace_id", sc.TraceID().String())
		}
		level := slog.LevelInfo
		if rec.status >= 500 {
			level = slog.LevelError
		}
		slog.Log(r.Context(), level, "request", attrs...)
	})
}

type requestLogKey struct{}

// requestLog collects what withLogging reports about a request.
type requestLog struct {
	route    string
	memberID string
}

func requestLogFrom(ctx context.Context) *requestLog {
	entry, _ := ctx.Value(requestLogKey{}).(*requestLog)
	return entry
}

// withMemberLog records the signed-in member for the request log; it runs
// right after auth.Middleware has resolved the identity.
func withMemberLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if entry := requestLogFrom(r.Context()); entry != nil {
			if identity, ok := auth.FromContext(r.Context()); ok {
				entry.memberID = identity.MemberID
			}
		}
		next.ServeHTTP(w, r)
	})
}

// statusRecorder remembers the status code a handler wrote.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the real writer (flushing).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// withCORS echoes allowedOrigin (SvelteKit's own origin, PUBLIC_FRONTEND_URL)
// rather than "*", and sets Allow-Credentials - required now that the
// session cookie (see internal/auth) rides along on every request, since
// browsers reject "*" combined with credentialed requests outright. This is
// the revisit the old comment here flagged as coming once real auth
// existed.
func withCORS(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept-Language")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// withCrossOriginProtection rejects cross-origin writes from browsers (CSRF):
// the session cookie is SameSite=Lax and scoped to the parent domain, so a
// page on any sibling host (or one that is merely same-site) could otherwise
// POST to the API with the member's session, and huma decodes a body sent
// without a JSON Content-Type (a "simple" request needing no preflight)
// all the same. GET, HEAD and OPTIONS always pass, so /auth/* and the
// preflights withCORS answers keep working. A write passes when the browser
// says it is same-origin (Sec-Fetch-Site, or Origin matching Host), when its
// Origin is the frontend's, or when it carries neither header - a
// server-to-server call (SvelteKit's server, the search cron job, the
// native app), which no browser can be tricked into making with someone
// else's cookies. SvelteKit's server must make its writes with Node's global
// fetch (serverApi does): the event's fetch adds the SvelteKit server's own
// Origin to a cross-origin POST, which need not be PUBLIC_FRONTEND_URL's.
func withCrossOriginProtection(frontendOrigin string) func(http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	origin, err := originOf(frontendOrigin)
	if err == nil {
		err = protection.AddTrustedOrigin(origin)
	}
	if err != nil {
		panic(
			fmt.Sprintf("api: PUBLIC_FRONTEND_URL %q as a trusted origin: %v", frontendOrigin, err),
		)
	}
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(huma.ErrorModel{
			Title:  http.StatusText(http.StatusForbidden),
			Status: http.StatusForbidden,
			Detail: "cross-origin request rejected",
		})
	}))
	return protection.Handler
}

// originOf reduces a URL such as PUBLIC_FRONTEND_URL to its origin
// (scheme://host[:port]), dropping any path or trailing slash.
func originOf(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	if u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("%q has no scheme or host", rawURL)
	}
	return u.Scheme + "://" + u.Host, nil
}

// withSeasonCache lets a request look the current nollning season up once,
// however many places ask (authentication alone asks twice).
func withSeasonCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(nollning.WithRequestCache(r.Context())))
	})
}

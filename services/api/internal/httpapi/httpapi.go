// Package httpapi wires the generated OpenAPI handler to the fixture catalog,
// mock pipeline, real-share flow, and local store.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/fixtures"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/pipeline"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/places"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/realflow"
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/store"
	"github.com/google/uuid"
)

// Server implements the generated strict OpenAPI server interface.
type Server struct {
	catalog        *fixtures.Catalog
	store          *store.Store
	fetcher        realflow.Fetcher
	profileFetcher realflow.ProfileFetcher
	websiteFetcher realflow.WebsiteFetcher
	geocoder       realflow.Geocoder
	placesSearcher places.Searcher
	now            func() time.Time
}

// Option configures optional real-share dependencies.
type Option func(*Server)

// WithFetcher injects the Instagram caption fetcher.
func WithFetcher(fetcher realflow.Fetcher) Option {
	return func(s *Server) { s.fetcher = fetcher }
}

// WithProfileFetcher injects the anonymous Instagram profile fetcher.
func WithProfileFetcher(fetcher realflow.ProfileFetcher) Option {
	return func(s *Server) { s.profileFetcher = fetcher }
}

// WithWebsiteFetcher injects the external website fetcher.
func WithWebsiteFetcher(fetcher realflow.WebsiteFetcher) Option {
	return func(s *Server) { s.websiteFetcher = fetcher }
}

// WithGeocoder injects the address geocoder.
func WithGeocoder(geocoder realflow.Geocoder) Option {
	return func(s *Server) { s.geocoder = geocoder }
}

// WithPlacesSearcher injects the optional unresolved-name Places search provider.
func WithPlacesSearcher(searcher places.Searcher) Option {
	return func(s *Server) { s.placesSearcher = searcher }
}

// New creates a Server backed by the given catalog and store.
func New(catalog *fixtures.Catalog, store *store.Store, opts ...Option) *Server {
	server := &Server{catalog: catalog, store: store, now: time.Now}
	for _, opt := range opts {
		opt(server)
	}
	return server
}

// NewHandler returns the HTTP handler for the contract routes.
func NewHandler(server *Server) http.Handler {
	strict := api.NewStrictHandlerWithOptions(server, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeJSONError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		},
	})
	mux := http.NewServeMux()
	return api.HandlerFromMux(strict, mux)
}

func (s *Server) ListFixtures(_ context.Context, _ api.ListFixturesRequestObject) (api.ListFixturesResponseObject, error) {
	fixtureList := s.catalog.List()
	if fixtureList == nil {
		fixtureList = []api.Fixture{}
	}
	return api.ListFixtures200JSONResponse(api.FixtureList{Fixtures: fixtureList}), nil
}

func (s *Server) GetFixtureMedia(_ context.Context, request api.GetFixtureMediaRequestObject) (api.GetFixtureMediaResponseObject, error) {
	path, ok := s.catalog.MediaPath(request.FixtureId, request.AssetId)
	if !ok {
		return api.GetFixtureMedia404JSONResponse{
			NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("not_found", "fixture media asset not found")),
		}, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return api.GetFixtureMediadefaultJSONResponse{
			Body:       errorResponse("internal_error", "failed to open fixture media"),
			StatusCode: http.StatusInternalServerError,
		}, nil
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return api.GetFixtureMediadefaultJSONResponse{
			Body:       errorResponse("internal_error", "failed to inspect fixture media"),
			StatusCode: http.StatusInternalServerError,
		}, nil
	}
	return api.GetFixtureMedia200ApplicationoctetStreamResponse{
		Body:          file,
		ContentLength: info.Size(),
	}, nil
}

func (s *Server) ListSubmissions(_ context.Context, _ api.ListSubmissionsRequestObject) (api.ListSubmissionsResponseObject, error) {
	submissions := s.store.List()
	if submissions == nil {
		submissions = []api.Submission{}
	}
	return api.ListSubmissions200JSONResponse(api.SubmissionList{Submissions: submissions}), nil
}

func (s *Server) ClearSubmissions(_ context.Context, _ api.ClearSubmissionsRequestObject) (api.ClearSubmissionsResponseObject, error) {
	if err := s.store.Clear(); err != nil {
		return api.ClearSubmissionsdefaultJSONResponse{
			Body:       errorResponse("internal_error", "failed to clear stored submissions"),
			StatusCode: http.StatusInternalServerError,
		}, nil
	}
	clearResolverCaches(s.fetcher, s.profileFetcher, s.websiteFetcher, s.geocoder, s.placesSearcher)
	return api.ClearSubmissions204Response{}, nil
}

func clearResolverCaches(targets ...any) {
	for _, target := range targets {
		if clearer, ok := target.(interface{ ClearCache() }); ok {
			clearer.ClearCache()
		}
	}
}

func (s *Server) CreateSubmission(ctx context.Context, request api.CreateSubmissionRequestObject) (api.CreateSubmissionResponseObject, error) {
	if request.Body == nil {
		return createBadRequest("invalid_request", "request body is required"), nil
	}
	body := request.Body

	if body.Simulation != nil {
		return s.createFixtureSubmission(body), nil
	}
	return s.createRealSubmission(ctx, body), nil
}

func (s *Server) createFixtureSubmission(body *api.CreateSubmissionRequest) api.CreateSubmissionResponseObject {
	simulation := body.Simulation
	if strings.TrimSpace(simulation.FixtureId) == "" {
		return createBadRequest("missing_fixture", "simulation.fixtureId is required for the local mock pipeline")
	}
	fixtureID := strings.TrimSpace(simulation.FixtureId)
	fx, ok := s.catalog.Get(fixtureID)
	if !ok {
		return createBadRequest("unknown_fixture", "unknown fixture id")
	}
	if err := pipeline.ValidateSubmission(fx, body.Payload, simulation); err != nil {
		var validationErr *pipeline.ValidationError
		if errors.As(err, &validationErr) {
			return createBadRequest(validationErr.Code, validationErr.Message)
		}
		return createBadRequest("invalid_payload", err.Error())
	}

	result := pipeline.Run(fx, body.Payload, simulation.EvidenceProfile)
	submission := api.Submission{
		Id:              uuid.New(),
		CreatedAt:       s.now().UTC(),
		Payload:         body.Payload,
		PayloadTypes:    result.PayloadTypes,
		EvidenceProfile: result.EvidenceProfile,
		Status:          result.Status,
		Mode:            result.Mode,
		Stages:          result.Stages,
		Extractions:     nonNilExtractions(result.Extractions),
		Pins:            nonNilPins(result.Pins),
	}
	return s.persistSubmission(submission)
}

func (s *Server) createRealSubmission(ctx context.Context, body *api.CreateSubmissionRequest) api.CreateSubmissionResponseObject {
	output, err := realflow.Run(ctx, realflow.Input{Payload: body.Payload}, realflow.Deps{
		Fetcher:        s.fetcher,
		ProfileFetcher: s.profileFetcher,
		WebsiteFetcher: s.websiteFetcher,
		Geocoder:       s.geocoder,
		Places:         s.placesSearcher,
	})
	if err != nil {
		var validationErr *realflow.ValidationError
		if errors.As(err, &validationErr) {
			return createBadRequest(validationErr.Code, validationErr.Message)
		}
		var fetchErr *realflow.FetchError
		if errors.As(err, &fetchErr) {
			return api.CreateSubmission502JSONResponse{
				UpstreamErrorJSONResponse: api.UpstreamErrorJSONResponse(
					errorResponse("caption_fetch_failed", fetchErr.Error()),
				),
			}
		}
		return api.CreateSubmissiondefaultJSONResponse{
			Body:       errorResponse("internal_error", "real share pipeline failed"),
			StatusCode: http.StatusInternalServerError,
		}
	}

	submission := api.Submission{
		Id:              uuid.New(),
		CreatedAt:       s.now().UTC(),
		Payload:         output.Payload,
		PayloadTypes:    pipeline.PayloadTypes(output.Payload),
		EvidenceProfile: output.EvidenceProfile,
		Status:          output.Status,
		Mode:            output.Mode,
		Stages:          output.Stages,
		Extractions:     nonNilExtractions(output.Extractions),
		Pins:            nonNilPins(output.Pins),
	}
	return s.persistSubmission(submission)
}

func (s *Server) persistSubmission(submission api.Submission) api.CreateSubmissionResponseObject {
	if err := s.store.Create(submission); err != nil {
		return api.CreateSubmissiondefaultJSONResponse{
			Body:       errorResponse("internal_error", "failed to persist submission"),
			StatusCode: http.StatusInternalServerError,
		}
	}
	return api.CreateSubmission201JSONResponse(submission)
}

func (s *Server) GetSubmission(_ context.Context, request api.GetSubmissionRequestObject) (api.GetSubmissionResponseObject, error) {
	submission, ok := s.store.Get(request.SubmissionId)
	if !ok {
		return api.GetSubmission404JSONResponse{
			NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("not_found", "submission not found")),
		}, nil
	}
	return api.GetSubmission200JSONResponse(submission), nil
}

func nonNilExtractions(items []api.ExtractionResult) []api.ExtractionResult {
	if items == nil {
		return []api.ExtractionResult{}
	}
	return items
}

func nonNilPins(items []api.MapPin) []api.MapPin {
	if items == nil {
		return []api.MapPin{}
	}
	return items
}

func createBadRequest(code, message string) api.CreateSubmissionResponseObject {
	return api.CreateSubmission400JSONResponse{
		BadRequestJSONResponse: api.BadRequestJSONResponse(errorResponse(code, message)),
	}
}

func errorResponse(code, message string) api.ErrorResponse {
	var response api.ErrorResponse
	response.Error.Code = code
	response.Error.Message = message
	return response
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorResponse(code, message))
}

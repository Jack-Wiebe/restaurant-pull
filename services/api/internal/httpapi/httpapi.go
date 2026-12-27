// Package httpapi wires the generated OpenAPI handler to the fixture catalog,
// mock pipeline, and local store.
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
	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/store"
	"github.com/google/uuid"
)

// Server implements the generated strict OpenAPI server interface.
type Server struct {
	catalog *fixtures.Catalog
	store   *store.Store
	now     func() time.Time
}

// New creates a Server backed by the given catalog and store.
func New(catalog *fixtures.Catalog, store *store.Store) *Server {
	return &Server{catalog: catalog, store: store, now: time.Now}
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

func (s *Server) CreateSubmission(_ context.Context, request api.CreateSubmissionRequestObject) (api.CreateSubmissionResponseObject, error) {
	if request.Body == nil {
		return createBadRequest("invalid_request", "request body is required"), nil
	}
	body := request.Body
	if body.Simulation == nil || strings.TrimSpace(body.Simulation.FixtureId) == "" {
		return createBadRequest("missing_fixture", "simulation.fixtureId is required for the local mock pipeline"), nil
	}

	fixtureID := strings.TrimSpace(body.Simulation.FixtureId)
	fx, ok := s.catalog.Get(fixtureID)
	if !ok {
		return createBadRequest("unknown_fixture", "unknown fixture id"), nil
	}

	if err := pipeline.ValidateSubmission(fx, body.Payload, body.Simulation); err != nil {
		var validationErr *pipeline.ValidationError
		if errors.As(err, &validationErr) {
			return createBadRequest(validationErr.Code, validationErr.Message), nil
		}
		return createBadRequest("invalid_payload", err.Error()), nil
	}

	result := pipeline.Run(fx, body.Payload, body.Simulation.EvidenceProfile)
	extraction := result.Extraction
	pin := result.Pin
	submission := api.Submission{
		Id:              uuid.New(),
		CreatedAt:       s.now().UTC(),
		Payload:         body.Payload,
		PayloadTypes:    result.PayloadTypes,
		EvidenceProfile: result.EvidenceProfile,
		Status:          result.Status,
		Stages:          result.Stages,
		Extraction:      &extraction,
		Pin:             &pin,
		Mock:            result.Mock,
	}

	if err := s.store.Create(submission); err != nil {
		return api.CreateSubmissiondefaultJSONResponse{
			Body:       errorResponse("internal_error", "failed to persist submission"),
			StatusCode: http.StatusInternalServerError,
		}, nil
	}

	return api.CreateSubmission201JSONResponse(submission), nil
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

// Package store persists submissions in a local JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/Jack-Wiebe/restaurant-pull/services/api/internal/api"
	"github.com/google/uuid"
)

type persistedSubmission struct {
	api.Submission
	LegacyExtraction *api.ExtractionResult `json:"extraction,omitempty"`
	LegacyPin        *api.MapPin           `json:"pin,omitempty"`
}

type persistedSubmissionList struct {
	Submissions []persistedSubmission `json:"submissions"`
}

// Store is a mutex-protected in-memory list of submissions persisted after each write.
type Store struct {
	mu          sync.RWMutex
	path        string
	submissions []api.Submission
}

// New loads submissions from path. A missing file starts an empty store.
func New(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("store path is required")
	}
	s := &Store{path: path, submissions: []api.Submission{}}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read submissions file: %w", err)
	}
	if len(data) == 0 {
		return s, nil
	}

	var persisted persistedSubmissionList
	if err := json.Unmarshal(data, &persisted); err != nil {
		return nil, fmt.Errorf("decode submissions file: %w", err)
	}
	submissions := make([]api.Submission, 0, len(persisted.Submissions))
	seen := make(map[uuid.UUID]bool, len(persisted.Submissions))
	for _, legacy := range persisted.Submissions {
		sub := legacy.Submission
		if sub.Extractions == nil {
			sub.Extractions = []api.ExtractionResult{}
		}
		if sub.Pins == nil {
			sub.Pins = []api.MapPin{}
		}
		if len(sub.Extractions) == 0 && legacy.LegacyExtraction != nil {
			sub.Extractions = append(sub.Extractions, *legacy.LegacyExtraction)
		}
		if len(sub.Pins) == 0 && legacy.LegacyPin != nil {
			sub.Pins = append(sub.Pins, *legacy.LegacyPin)
		}
		if seen[sub.Id] {
			return nil, fmt.Errorf("duplicate submission id %s in store", sub.Id)
		}
		seen[sub.Id] = true
		submissions = append(submissions, sub)
	}
	sortNewestFirst(submissions)
	s.submissions = submissions
	return s, nil
}

// List returns submissions newest first. The returned slice is a copy.
func (s *Store) List() []api.Submission {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]api.Submission{}, s.submissions...)
}

// Get finds a submission by id.
func (s *Store) Get(id uuid.UUID) (api.Submission, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sub := range s.submissions {
		if sub.Id == id {
			return sub, true
		}
	}
	return api.Submission{}, false
}

// Create stores a new submission and persists the updated list atomically.
func (s *Store) Create(sub api.Submission) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sub.Extractions == nil {
		sub.Extractions = []api.ExtractionResult{}
	}
	if sub.Pins == nil {
		sub.Pins = []api.MapPin{}
	}
	for _, existing := range s.submissions {
		if existing.Id == sub.Id {
			return fmt.Errorf("submission %s already exists", sub.Id)
		}
	}

	next := make([]api.Submission, 0, len(s.submissions)+1)
	next = append(next, sub)
	next = append(next, s.submissions...)
	sortNewestFirst(next)

	if err := s.writeLocked(next); err != nil {
		return err
	}
	s.submissions = next
	return nil
}

// Clear removes every stored submission and persists an empty list.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := []api.Submission{}
	if err := s.writeLocked(next); err != nil {
		return err
	}
	s.submissions = next
	return nil
}

func (s *Store) writeLocked(submissions []api.Submission) error {
	list := api.SubmissionList{Submissions: submissions}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("encode submissions: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create store directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".submissions-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary store file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary store file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary store file: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace store file: %w", err)
	}
	return nil
}

func sortNewestFirst(submissions []api.Submission) {
	sort.SliceStable(submissions, func(i, j int) bool {
		if submissions[i].CreatedAt.Equal(submissions[j].CreatedAt) {
			return submissions[i].Id.String() > submissions[j].Id.String()
		}
		return submissions[i].CreatedAt.After(submissions[j].CreatedAt)
	})
}

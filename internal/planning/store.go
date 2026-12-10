// Package planning stores generated plan drafts and approved test cases.
package planning

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DraftPlan struct {
	ID        string      `json:"id"`
	ProjectID string      `json:"project_id"`
	Status    string      `json:"status"`
	Cases     []DraftCase `json:"cases"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

type DraftCase struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Type       string   `json:"type"`
	Feature    string   `json:"feature"`
	Priority   string   `json:"priority"`
	Enabled    bool     `json:"enabled"`
	Steps      []string `json:"steps"`
	Assertions []string `json:"assertions"`
	Tags       []string `json:"tags"`
	Confidence float64  `json:"confidence"`
}

type TestCase struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"project_id"`
	PlanID     string    `json:"plan_id,omitempty"`
	Title      string    `json:"title"`
	Type       string    `json:"type"`
	Feature    string    `json:"feature"`
	Priority   string    `json:"priority"`
	Steps      []string  `json:"steps"`
	Assertions []string  `json:"assertions"`
	Tags       []string  `json:"tags"`
	Version    int       `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type TestList struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	ProjectID   string    `json:"project_id,omitempty"`
	Tags        []string  `json:"tags"`
	TestCaseIDs []string  `json:"test_case_ids"`
	Pinned      bool      `json:"pinned"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ChangeProposal struct {
	ID            string     `json:"id"`
	TestCaseID    string     `json:"test_case_id"`
	Status        string     `json:"status"`
	Prompt        string     `json:"prompt"`
	Rationale     string     `json:"rationale"`
	Original      TestCase   `json:"original"`
	Proposed      TestCase   `json:"proposed"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	ReviewedAt    *time.Time `json:"reviewed_at,omitempty"`
	Reviewer      string     `json:"reviewer,omitempty"`
	ReviewComment string     `json:"review_comment,omitempty"`
}

type Store interface {
	CreateDraft(context.Context, *DraftPlan) error
	UpdateDraft(context.Context, *DraftPlan) error
	GetDraft(context.Context, string) (*DraftPlan, error)
	CreateTestCases(context.Context, []*TestCase) error
	GetTestCase(context.Context, string) (*TestCase, error)
	ListTestCases(context.Context, string) ([]*TestCase, error)
	UpdateTestCase(context.Context, *TestCase) error
	CreateTestList(context.Context, *TestList) error
	GetTestList(context.Context, string) (*TestList, error)
	ListTestLists(context.Context, string) ([]*TestList, error)
	CreateChangeProposal(context.Context, *ChangeProposal) error
	GetChangeProposal(context.Context, string) (*ChangeProposal, error)
	ListChangeProposals(context.Context, string) ([]*ChangeProposal, error)
	UpdateChangeProposal(context.Context, *ChangeProposal) error
}

type MemoryStore struct {
	mu            sync.RWMutex
	drafts        map[string]*DraftPlan
	testCases     map[string]*TestCase
	testLists     map[string]*TestList
	proposals     map[string]*ChangeProposal
	order         []string
	listOrder     []string
	proposalOrder []string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{drafts: make(map[string]*DraftPlan), testCases: make(map[string]*TestCase), testLists: make(map[string]*TestList), proposals: make(map[string]*ChangeProposal)}
}

func (s *MemoryStore) CreateDraft(_ context.Context, plan *DraftPlan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prepareDraft(plan)
	s.drafts[plan.ID] = plan
	return nil
}

func (s *MemoryStore) UpdateDraft(_ context.Context, plan *DraftPlan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.drafts[plan.ID]; !ok {
		return pgx.ErrNoRows
	}
	plan.UpdatedAt = time.Now()
	s.drafts[plan.ID] = plan
	return nil
}

func (s *MemoryStore) GetDraft(_ context.Context, id string) (*DraftPlan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	plan, ok := s.drafts[id]
	if !ok {
		return nil, pgx.ErrNoRows
	}
	return plan, nil
}

func (s *MemoryStore) CreateTestCases(_ context.Context, cases []*TestCase) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, tc := range cases {
		prepareTestCase(tc)
		s.testCases[tc.ID] = tc
		s.order = append([]string{tc.ID}, s.order...)
	}
	return nil
}

func (s *MemoryStore) GetTestCase(_ context.Context, id string) (*TestCase, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tc, ok := s.testCases[id]
	if !ok {
		return nil, pgx.ErrNoRows
	}
	return tc, nil
}

func (s *MemoryStore) ListTestCases(_ context.Context, projectID string) ([]*TestCase, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*TestCase
	for _, id := range s.order {
		tc := s.testCases[id]
		if projectID == "" || tc.ProjectID == projectID {
			result = append(result, tc)
		}
	}
	if result == nil {
		result = []*TestCase{}
	}
	return result, nil
}

func (s *MemoryStore) UpdateTestCase(_ context.Context, tc *TestCase) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.testCases[tc.ID]; !ok {
		return pgx.ErrNoRows
	}
	tc.UpdatedAt = time.Now()
	s.testCases[tc.ID] = tc
	return nil
}

func (s *MemoryStore) CreateTestList(_ context.Context, list *TestList) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prepareTestList(list)
	s.testLists[list.ID] = list
	s.listOrder = append([]string{list.ID}, s.listOrder...)
	return nil
}

func (s *MemoryStore) GetTestList(_ context.Context, id string) (*TestList, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list, ok := s.testLists[id]
	if !ok {
		return nil, pgx.ErrNoRows
	}
	return list, nil
}

func (s *MemoryStore) ListTestLists(_ context.Context, projectID string) ([]*TestList, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*TestList
	for _, id := range s.listOrder {
		list := s.testLists[id]
		if projectID == "" || list.ProjectID == projectID {
			result = append(result, list)
		}
	}
	if result == nil {
		result = []*TestList{}
	}
	return result, nil
}

func (s *MemoryStore) CreateChangeProposal(_ context.Context, p *ChangeProposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prepareChangeProposal(p)
	s.proposals[p.ID] = p
	s.proposalOrder = append([]string{p.ID}, s.proposalOrder...)
	return nil
}

func (s *MemoryStore) GetChangeProposal(_ context.Context, id string) (*ChangeProposal, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.proposals[id]
	if !ok {
		return nil, pgx.ErrNoRows
	}
	return p, nil
}

func (s *MemoryStore) ListChangeProposals(_ context.Context, testCaseID string) ([]*ChangeProposal, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []*ChangeProposal
	for _, id := range s.proposalOrder {
		p := s.proposals[id]
		if testCaseID == "" || p.TestCaseID == testCaseID {
			result = append(result, p)
		}
	}
	if result == nil {
		result = []*ChangeProposal{}
	}
	return result, nil
}

func (s *MemoryStore) UpdateChangeProposal(_ context.Context, p *ChangeProposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.proposals[p.ID]; !ok {
		return pgx.ErrNoRows
	}
	p.UpdatedAt = time.Now()
	s.proposals[p.ID] = p
	return nil
}

type DBStore struct {
	pool *pgxpool.Pool
}

func NewDBStore(pool *pgxpool.Pool) *DBStore {
	return &DBStore{pool: pool}
}

func (s *DBStore) CreateDraft(ctx context.Context, plan *DraftPlan) error {
	prepareDraft(plan)
	cases, _ := json.Marshal(plan.Cases)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO test_plan_drafts (id, project_id, status, cases, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		plan.ID, plan.ProjectID, plan.Status, cases, plan.CreatedAt, plan.UpdatedAt)
	return err
}

func (s *DBStore) UpdateDraft(ctx context.Context, plan *DraftPlan) error {
	plan.UpdatedAt = time.Now()
	cases, _ := json.Marshal(plan.Cases)
	_, err := s.pool.Exec(ctx, `
		UPDATE test_plan_drafts SET status = $2, cases = $3, updated_at = $4
		WHERE id = $1`, plan.ID, plan.Status, cases, plan.UpdatedAt)
	return err
}

func (s *DBStore) GetDraft(ctx context.Context, id string) (*DraftPlan, error) {
	var plan DraftPlan
	var cases []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, project_id, status, cases, created_at, updated_at
		FROM test_plan_drafts WHERE id = $1`, id).
		Scan(&plan.ID, &plan.ProjectID, &plan.Status, &cases, &plan.CreatedAt, &plan.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(cases, &plan.Cases)
	return &plan, nil
}

func (s *DBStore) CreateTestCases(ctx context.Context, cases []*TestCase) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, tc := range cases {
		prepareTestCase(tc)
		steps, _ := json.Marshal(tc.Steps)
		assertions, _ := json.Marshal(tc.Assertions)
		tags, _ := json.Marshal(tc.Tags)
		if _, err := tx.Exec(ctx, `
			INSERT INTO test_cases (
				id, project_id, plan_id, title, type, feature, priority,
				steps, assertions, tags, version, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			tc.ID, tc.ProjectID, tc.PlanID, tc.Title, tc.Type, tc.Feature,
			tc.Priority, steps, assertions, tags, tc.Version, tc.CreatedAt, tc.UpdatedAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *DBStore) GetTestCase(ctx context.Context, id string) (*TestCase, error) {
	var tc TestCase
	var steps, assertions, tags []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, project_id, COALESCE(plan_id, ''), title, type, feature,
			priority, steps, assertions, tags, version, created_at, updated_at
		FROM test_cases WHERE id = $1`, id).
		Scan(&tc.ID, &tc.ProjectID, &tc.PlanID, &tc.Title, &tc.Type,
			&tc.Feature, &tc.Priority, &steps, &assertions, &tags,
			&tc.Version, &tc.CreatedAt, &tc.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(steps, &tc.Steps)
	_ = json.Unmarshal(assertions, &tc.Assertions)
	_ = json.Unmarshal(tags, &tc.Tags)
	return &tc, nil
}

func (s *DBStore) ListTestCases(ctx context.Context, projectID string) ([]*TestCase, error) {
	query := `
		SELECT id, project_id, COALESCE(plan_id, ''), title, type, feature,
			priority, steps, assertions, tags, version, created_at, updated_at
		FROM test_cases`
	args := []interface{}{}
	if projectID != "" {
		query += " WHERE project_id = $1"
		args = append(args, projectID)
	}
	query += " ORDER BY created_at DESC"

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*TestCase
	for rows.Next() {
		var tc TestCase
		var steps, assertions, tags []byte
		if err := rows.Scan(&tc.ID, &tc.ProjectID, &tc.PlanID, &tc.Title,
			&tc.Type, &tc.Feature, &tc.Priority, &steps, &assertions,
			&tags, &tc.Version, &tc.CreatedAt, &tc.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(steps, &tc.Steps)
		_ = json.Unmarshal(assertions, &tc.Assertions)
		_ = json.Unmarshal(tags, &tc.Tags)
		result = append(result, &tc)
	}
	if result == nil {
		result = []*TestCase{}
	}
	return result, rows.Err()
}

func (s *DBStore) UpdateTestCase(ctx context.Context, tc *TestCase) error {
	tc.UpdatedAt = time.Now()
	steps, _ := json.Marshal(tc.Steps)
	assertions, _ := json.Marshal(tc.Assertions)
	tags, _ := json.Marshal(tc.Tags)
	_, err := s.pool.Exec(ctx, `
		UPDATE test_cases SET
			title = $2, type = $3, feature = $4, priority = $5,
			steps = $6, assertions = $7, tags = $8, version = $9, updated_at = $10
		WHERE id = $1`,
		tc.ID, tc.Title, tc.Type, tc.Feature, tc.Priority, steps, assertions, tags,
		tc.Version, tc.UpdatedAt)
	return err
}

func (s *DBStore) CreateTestList(ctx context.Context, list *TestList) error {
	prepareTestList(list)
	tags, _ := json.Marshal(list.Tags)
	testCaseIDs, _ := json.Marshal(list.TestCaseIDs)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO test_lists (
			id, name, project_id, tags, test_case_ids, pinned, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		list.ID, list.Name, list.ProjectID, tags, testCaseIDs, list.Pinned,
		list.CreatedAt, list.UpdatedAt)
	return err
}

func (s *DBStore) GetTestList(ctx context.Context, id string) (*TestList, error) {
	var list TestList
	var tags, testCaseIDs []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, COALESCE(project_id, ''), tags, test_case_ids,
			pinned, created_at, updated_at
		FROM test_lists WHERE id = $1`, id).
		Scan(&list.ID, &list.Name, &list.ProjectID, &tags, &testCaseIDs,
			&list.Pinned, &list.CreatedAt, &list.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(tags, &list.Tags)
	_ = json.Unmarshal(testCaseIDs, &list.TestCaseIDs)
	return &list, nil
}

func (s *DBStore) ListTestLists(ctx context.Context, projectID string) ([]*TestList, error) {
	query := `
		SELECT id, name, COALESCE(project_id, ''), tags, test_case_ids,
			pinned, created_at, updated_at
		FROM test_lists`
	args := []interface{}{}
	if projectID != "" {
		query += " WHERE project_id = $1"
		args = append(args, projectID)
	}
	query += " ORDER BY pinned DESC, created_at DESC"
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*TestList
	for rows.Next() {
		var list TestList
		var tags, testCaseIDs []byte
		if err := rows.Scan(&list.ID, &list.Name, &list.ProjectID, &tags,
			&testCaseIDs, &list.Pinned, &list.CreatedAt, &list.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(tags, &list.Tags)
		_ = json.Unmarshal(testCaseIDs, &list.TestCaseIDs)
		result = append(result, &list)
	}
	if result == nil {
		result = []*TestList{}
	}
	return result, rows.Err()
}

func (s *DBStore) CreateChangeProposal(ctx context.Context, p *ChangeProposal) error {
	prepareChangeProposal(p)
	original, _ := json.Marshal(p.Original)
	proposed, _ := json.Marshal(p.Proposed)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO change_proposals (
			id, test_case_id, status, prompt, rationale, original, proposed,
			created_at, updated_at, reviewed_at, reviewer, review_comment
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		p.ID, p.TestCaseID, p.Status, p.Prompt, p.Rationale, original, proposed,
		p.CreatedAt, p.UpdatedAt, p.ReviewedAt, p.Reviewer, p.ReviewComment)
	return err
}

func (s *DBStore) GetChangeProposal(ctx context.Context, id string) (*ChangeProposal, error) {
	var p ChangeProposal
	var original, proposed []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, test_case_id, status, prompt, rationale, original, proposed,
			created_at, updated_at, reviewed_at, COALESCE(reviewer, ''), COALESCE(review_comment, '')
		FROM change_proposals WHERE id = $1`, id).
		Scan(&p.ID, &p.TestCaseID, &p.Status, &p.Prompt, &p.Rationale, &original, &proposed,
			&p.CreatedAt, &p.UpdatedAt, &p.ReviewedAt, &p.Reviewer, &p.ReviewComment)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(original, &p.Original)
	_ = json.Unmarshal(proposed, &p.Proposed)
	return &p, nil
}

func (s *DBStore) ListChangeProposals(ctx context.Context, testCaseID string) ([]*ChangeProposal, error) {
	query := `
		SELECT id, test_case_id, status, prompt, rationale, original, proposed,
			created_at, updated_at, reviewed_at, COALESCE(reviewer, ''), COALESCE(review_comment, '')
		FROM change_proposals`
	args := []interface{}{}
	if testCaseID != "" {
		query += " WHERE test_case_id = $1"
		args = append(args, testCaseID)
	}
	query += " ORDER BY created_at DESC"
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*ChangeProposal
	for rows.Next() {
		var p ChangeProposal
		var original, proposed []byte
		if err := rows.Scan(&p.ID, &p.TestCaseID, &p.Status, &p.Prompt, &p.Rationale, &original, &proposed,
			&p.CreatedAt, &p.UpdatedAt, &p.ReviewedAt, &p.Reviewer, &p.ReviewComment); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(original, &p.Original)
		_ = json.Unmarshal(proposed, &p.Proposed)
		result = append(result, &p)
	}
	if result == nil {
		result = []*ChangeProposal{}
	}
	return result, rows.Err()
}

func (s *DBStore) UpdateChangeProposal(ctx context.Context, p *ChangeProposal) error {
	p.UpdatedAt = time.Now()
	original, _ := json.Marshal(p.Original)
	proposed, _ := json.Marshal(p.Proposed)
	_, err := s.pool.Exec(ctx, `
		UPDATE change_proposals SET
			status = $2, prompt = $3, rationale = $4, original = $5, proposed = $6,
			updated_at = $7, reviewed_at = $8, reviewer = $9, review_comment = $10
		WHERE id = $1`,
		p.ID, p.Status, p.Prompt, p.Rationale, original, proposed,
		p.UpdatedAt, p.ReviewedAt, p.Reviewer, p.ReviewComment)
	return err
}

func prepareDraft(plan *DraftPlan) {
	now := time.Now()
	if plan.ID == "" {
		plan.ID = uuid.New().String()
	}
	if plan.Status == "" {
		plan.Status = "draft"
	}
	for i := range plan.Cases {
		if plan.Cases[i].ID == "" {
			plan.Cases[i].ID = uuid.New().String()
		}
		if plan.Cases[i].Priority == "" {
			plan.Cases[i].Priority = "medium"
		}
	}
	if plan.CreatedAt.IsZero() {
		plan.CreatedAt = now
	}
	if plan.UpdatedAt.IsZero() {
		plan.UpdatedAt = now
	}
}

func prepareTestCase(tc *TestCase) {
	now := time.Now()
	if tc.ID == "" {
		tc.ID = uuid.New().String()
	}
	if tc.Version == 0 {
		tc.Version = 1
	}
	if tc.CreatedAt.IsZero() {
		tc.CreatedAt = now
	}
	if tc.UpdatedAt.IsZero() {
		tc.UpdatedAt = now
	}
}

func prepareTestList(list *TestList) {
	now := time.Now()
	if list.ID == "" {
		list.ID = uuid.New().String()
	}
	if list.CreatedAt.IsZero() {
		list.CreatedAt = now
	}
	if list.UpdatedAt.IsZero() {
		list.UpdatedAt = now
	}
}

func prepareChangeProposal(p *ChangeProposal) {
	now := time.Now()
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	if p.Status == "" {
		p.Status = "pending"
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = now
	}
}

package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// fakePolicyStore is an in-memory stand-in for the policies endpoints, close enough to
// the real ones to drive an on-call readiness policy through Terraform without an
// account. Like the real API it takes readiness rules under either name of a pair, or
// both if they match, and answers with all four names.
//
// It only covers what the readiness tests need: conditions and assignment rules are not
// stored, so a config driven through it leaves them empty.
type fakePolicyStore struct {
	t *testing.T

	mu       sync.Mutex
	policies map[string]client.PolicyV2
	nextID   int

	// lastReadiness is the on_call_readiness of the last write, as sent.
	lastReadiness *client.PolicyOnCallReadinessPayloadV2
}

func startFakePolicyStore(t *testing.T) (*fakePolicyStore, string) {
	t.Helper()

	fake := &fakePolicyStore{t: t, policies: map[string]client.PolicyV2{}}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/policies", fake.create)
	mux.HandleFunc("GET /v2/policies/{id}", fake.show)
	mux.HandleFunc("PUT /v2/policies/{id}", fake.update)
	mux.HandleFunc("DELETE /v2/policies/{id}", fake.destroy)
	mux.HandleFunc("POST /v2/managed_resources", func(w http.ResponseWriter, _ *http.Request) {
		fake.respond(w, http.StatusCreated, map[string]any{})
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return fake, server.URL
}

// seed adds an on-call readiness policy directly, for an import to find.
func (f *fakePolicyStore) seed(name string, high, low []client.PolicyReadinessRuleV2) client.PolicyV2 {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.nextID++
	policy := f.readinessPolicy(fmt.Sprintf("01POLICY%04d", f.nextID), name, high, low, nil)
	f.policies[policy.Id] = policy

	return policy
}

func (f *fakePolicyStore) create(w http.ResponseWriter, r *http.Request) {
	var payload client.PoliciesCreatePayloadV2
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		f.respond(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	policy, err := f.write("", payload.Name, payload.Description, payload.OnCallReadiness)
	if err != nil {
		f.respond(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}

	f.respond(w, http.StatusCreated, client.PoliciesCreateResultV2{Policy: policy})
}

func (f *fakePolicyStore) update(w http.ResponseWriter, r *http.Request) {
	var payload client.PoliciesUpdatePayloadV2
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		f.respond(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	id := r.PathValue("id")
	if _, ok := f.policies[id]; !ok {
		f.respond(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	policy, err := f.write(id, payload.Name, payload.Description, payload.OnCallReadiness)
	if err != nil {
		f.respond(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}

	f.respond(w, http.StatusOK, client.PoliciesUpdateResultV2{Policy: policy})
}

func (f *fakePolicyStore) show(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	policy, ok := f.policies[r.PathValue("id")]
	if !ok {
		f.respond(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	f.respond(w, http.StatusOK, client.PoliciesShowResultV2{Policy: policy})
}

func (f *fakePolicyStore) destroy(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.policies, r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

// write stores a readiness policy, choosing between the two names of each pair the way
// the API does. Callers hold the lock.
func (f *fakePolicyStore) write(
	id, name, description string, readiness *client.PolicyOnCallReadinessPayloadV2,
) (client.PolicyV2, error) {
	if readiness == nil {
		return client.PolicyV2{}, fmt.Errorf("the fake only stores on_call_readiness policies")
	}
	f.lastReadiness = readiness

	high, err := renamedRules(readiness.HighUrgency, readiness.HighInterruptionLevel)
	if err != nil {
		return client.PolicyV2{}, fmt.Errorf("high: %w", err)
	}
	low, err := renamedRules(readiness.LowUrgency, readiness.LowInterruptionLevel)
	if err != nil {
		return client.PolicyV2{}, fmt.Errorf("low: %w", err)
	}

	if id == "" {
		f.nextID++
		id = fmt.Sprintf("01POLICY%04d", f.nextID)
	}

	var enforcement *client.PolicyOnCallReadinessV2Enforcement
	if readiness.Enforcement != nil {
		enforcement = lo.ToPtr(client.PolicyOnCallReadinessV2Enforcement(*readiness.Enforcement))
	}

	policy := f.readinessPolicy(id, name, high, low, enforcement)
	policy.Description = lo.ToPtr(description)
	f.policies[id] = policy

	return policy, nil
}

// renamedRules picks the rules from a pair, refusing two different sets.
func renamedRules(deprecated, current *[]client.PolicyReadinessRuleV2) ([]client.PolicyReadinessRuleV2, error) {
	switch {
	case deprecated != nil && current != nil:
		if !reflect.DeepEqual(*deprecated, *current) {
			return nil, fmt.Errorf("urgency and interruption level rules differ")
		}
		return *current, nil
	case current != nil:
		return *current, nil
	case deprecated != nil:
		return *deprecated, nil
	}

	return []client.PolicyReadinessRuleV2{}, nil
}

func (f *fakePolicyStore) readinessPolicy(
	id, name string, high, low []client.PolicyReadinessRuleV2,
	enforcement *client.PolicyOnCallReadinessV2Enforcement,
) client.PolicyV2 {
	if enforcement == nil {
		enforcement = lo.ToPtr(client.PolicyOnCallReadinessV2EnforcementAdvisory)
	}

	return client.PolicyV2{
		Id:          id,
		Name:        name,
		Description: lo.ToPtr("Test"),
		Status:      client.PolicyV2StatusEnabled,
		PolicyType:  client.PolicyV2PolicyTypeOnCallReadiness,
		Conditions:  []client.ConditionGroupV2{},
		OnCallReadiness: &client.PolicyOnCallReadinessV2{
			Enforcement:           enforcement,
			HighInterruptionLevel: high,
			HighUrgency:           lo.ToPtr(high),
			LowInterruptionLevel:  low,
			LowUrgency:            lo.ToPtr(low),
		},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
}

// sent returns the on_call_readiness of the last write.
func (f *fakePolicyStore) sent() *client.PolicyOnCallReadinessPayloadV2 {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.lastReadiness
}

func (f *fakePolicyStore) respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		f.t.Errorf("encoding fake response: %s", err)
	}
}

package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type retentionJSON struct {
	ContractEndDate *string `json:"contractEndDate"`
	RetentionMonths *int    `json:"retentionMonths"`
}

func (b *browser) retention(clientID int64) retentionJSON {
	b.e.t.Helper()
	var r retentionJSON
	if st := b.do("GET", fmt.Sprintf("/api/v1/clients/%d", clientID), nil, &r); st != http.StatusOK {
		b.e.t.Fatalf("get client %d: status %d", clientID, st)
	}
	return r
}

// retentionAudit lists the Client's retention policy audit events, oldest first, as "actor email: old -> new".
func (e *env) retentionAudit(clientID int64) []string {
	e.t.Helper()
	rows, err := e.pool.Query(e.t.Context(), `SELECT u.email,
		(a.metadata->>'oldContractEndDate') || '/' || (a.metadata->>'oldRetentionMonths'),
		(a.metadata->>'newContractEndDate') || '/' || (a.metadata->>'newRetentionMonths')
		FROM audit_events a JOIN users u ON u.id = a.actor_user_id
		WHERE a.action = 'client.retention_policy_changed' AND a.subject_type = 'client' AND a.subject_id = $1 ORDER BY a.id`, clientID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var who, from, to string
		if err := rows.Scan(&who, &from, &to); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s: %s -> %s", who, from, to))
	}
	return out
}

func TestAgencyAdminSetsChangesAndClearsTheRetentionPolicyAndEveryChangeIsAudited(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	c := admin.createClient("Kopi Lereng")
	path := fmt.Sprintf("/api/v1/clients/%d", c.ID)

	if got := admin.retention(c.ID); got.ContractEndDate != nil || got.RetentionMonths != nil {
		t.Fatalf("a new Client has no Retention Policy, got %+v", got)
	}

	if st := admin.do("PATCH", path, map[string]any{"contractEndDate": "2027-06-30", "retentionMonths": 12}, nil); st != http.StatusOK {
		t.Fatalf("set: status %d", st)
	}
	if got := admin.retention(c.ID); got.ContractEndDate == nil || *got.ContractEndDate != "2027-06-30" || got.RetentionMonths == nil || *got.RetentionMonths != 12 {
		t.Fatalf("after set: %+v", got)
	}

	// A field left out stays as it is; the other one changes.
	if st := admin.do("PATCH", path, map[string]any{"retentionMonths": 24}, nil); st != http.StatusOK {
		t.Fatalf("change one: status %d", st)
	}
	if got := admin.retention(c.ID); *got.ContractEndDate != "2027-06-30" || *got.RetentionMonths != 24 {
		t.Fatalf("after changing the months only: %+v", got)
	}

	// Saving the same values again changes nothing and writes no audit entry.
	if st := admin.do("PATCH", path, map[string]any{"contractEndDate": "2027-06-30", "retentionMonths": 24}, nil); st != http.StatusOK {
		t.Fatalf("unchanged: status %d", st)
	}

	// null clears one field; the other stays.
	if st := admin.do("PATCH", path, map[string]any{"contractEndDate": nil}, nil); st != http.StatusOK {
		t.Fatalf("clear date: status %d", st)
	}
	if got := admin.retention(c.ID); got.ContractEndDate != nil || *got.RetentionMonths != 24 {
		t.Fatalf("after clearing the date: %+v", got)
	}
	if st := admin.do("PATCH", path, map[string]any{"retentionMonths": nil}, nil); st != http.StatusOK {
		t.Fatalf("clear months: status %d", st)
	}
	if got := admin.retention(c.ID); got.ContractEndDate != nil || got.RetentionMonths != nil {
		t.Fatalf("after clearing both: %+v", got)
	}

	// A value that is not set is recorded as an empty string.
	want := []string{
		adminEmail + ": / -> 2027-06-30/12",
		adminEmail + ": 2027-06-30/12 -> 2027-06-30/24",
		adminEmail + ": 2027-06-30/24 -> /24",
		adminEmail + ": /24 -> /",
	}
	got := e.retentionAudit(c.ID)
	if len(got) != len(want) {
		t.Fatalf("audit entries %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("audit entry %d is %q, want %q", i, got[i], want[i])
		}
	}
}

func TestOnlyAnAgencyAdminMayWriteTheRetentionPolicyAndAnAccountManagerSeesIt(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	am := e.signedIn("am@agency.test", "account_manager")
	c := admin.createClient("Kopi Lereng")
	path := fmt.Sprintf("/api/v1/clients/%d", c.ID)
	if st := admin.do("PATCH", path, map[string]any{"contractEndDate": "2027-06-30", "retentionMonths": 12}, nil); st != http.StatusOK {
		t.Fatalf("set: status %d", st)
	}

	for name, body := range map[string]map[string]any{
		"set both":    {"contractEndDate": "2028-01-31", "retentionMonths": 6},
		"set date":    {"contractEndDate": "2028-01-31"},
		"clear":       {"retentionMonths": nil},
		"with a name": {"name": "Kopi Lereng 2", "retentionMonths": 6},
	} {
		if st := am.do("PATCH", path, body, nil); st != http.StatusForbidden {
			t.Errorf("account manager %s: status %d, want 403", name, st)
		}
	}
	got := am.retention(c.ID)
	if got.ContractEndDate == nil || *got.ContractEndDate != "2027-06-30" || got.RetentionMonths == nil || *got.RetentionMonths != 12 {
		t.Fatalf("an Account Manager reads the policy unchanged, got %+v", got)
	}
	if c2, _ := am.client(c.ID); c2.Name != "Kopi Lereng" {
		t.Fatalf("a refused request renamed the Client: %q", c2.Name)
	}
	if st := am.do("PATCH", path, map[string]any{"name": "Kopi Lereng Co"}, nil); st != http.StatusOK {
		t.Fatalf("an Account Manager still renames: status %d", st)
	}
	if n := len(e.retentionAudit(c.ID)); n != 1 {
		t.Fatalf("refused requests wrote audit entries: %d retention entries, want 1", n)
	}
}

func TestInvalidRetentionPolicyValuesAreRefusedWithTheirFields(t *testing.T) {
	e := newEnv(t)
	admin := e.bootstrapAdmin()
	admin.signIn(adminEmail, adminPassword)
	c := admin.createClient("Kopi Lereng")
	path := fmt.Sprintf("/api/v1/clients/%d", c.ID)

	for name, tc := range map[string]struct {
		body   map[string]any
		fields []string
	}{
		"zero months":         {map[string]any{"retentionMonths": 0}, []string{"retentionMonths"}},
		"negative months":     {map[string]any{"retentionMonths": -3}, []string{"retentionMonths"}},
		"fractional months":   {map[string]any{"retentionMonths": 1.5}, []string{"retentionMonths"}},
		"text months":         {map[string]any{"retentionMonths": "12"}, []string{"retentionMonths"}},
		"huge months":         {map[string]any{"retentionMonths": 99999999999}, []string{"retentionMonths"}},
		"day-first date":      {map[string]any{"contractEndDate": "30/06/2027"}, []string{"contractEndDate"}},
		"impossible date":     {map[string]any{"contractEndDate": "2027-02-30"}, []string{"contractEndDate"}},
		"number date":         {map[string]any{"contractEndDate": 20270630}, []string{"contractEndDate"}},
		"both wrong":          {map[string]any{"contractEndDate": "besok", "retentionMonths": 0}, []string{"contractEndDate", "retentionMonths"}},
		"one wrong, one fine": {map[string]any{"contractEndDate": "2027-06-30", "retentionMonths": 0}, []string{"retentionMonths"}},
	} {
		if st := admin.do("PATCH", path, tc.body, nil); st != http.StatusBadRequest || !strings.Contains(admin.body, `"error":"invalid_input"`) {
			t.Errorf("%s: status %d body %s, want 400 invalid_input", name, st, admin.body)
			continue
		}
		var res struct {
			Fields []string `json:"fields"`
		}
		if err := json.Unmarshal([]byte(admin.body), &res); err != nil || fmt.Sprint(res.Fields) != fmt.Sprint(tc.fields) {
			t.Errorf("%s: fields %v (%v), want %v", name, res.Fields, err, tc.fields)
		}
	}
	if got := admin.retention(c.ID); got.ContractEndDate != nil || got.RetentionMonths != nil {
		t.Fatalf("a refused request saved something: %+v", got)
	}
	if n := len(e.retentionAudit(c.ID)); n != 0 {
		t.Fatalf("refused requests wrote %d audit entries", n)
	}
	if st := admin.do("PATCH", path, map[string]any{}, nil); st != http.StatusBadRequest {
		t.Fatalf("an empty update: status %d, want 400", st)
	}
}

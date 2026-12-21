package api_test

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// ADR-0016 migration 00078: a Shot's one Selected Take becomes the Selected Take of every locked Storyboard Version that
// lists the Shot, and nothing is assembled for it. The test rolls 00078 back to the per-Shot table and applies it again.
func TestTheMigrationKeepsEverySelectionForEveryLockedVersionAndQueuesNoAssembly(t *testing.T) {
	f := newQCFixture(t)
	v1, v2 := f.vs[0], f.vs[1]
	shared := f.sharedShotTakes()[0]
	f.pass(shared.ID)
	if st := f.other.selectTake(f.brandID, v1.ID, shared.ShotID, shared.ID); st != http.StatusOK {
		t.Fatalf("select: status %d, %s", st, f.other.body)
	}
	editor := f.e.userID("editor@mitra.test")
	assemblies := f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'assemble'`)

	db := stdlib.OpenDBFromPool(f.e.pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../db/migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyVersion(t.Context(), 78, false); err != nil {
		t.Fatal(err)
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE shot_id = $1 AND take_id = $2`, shared.ShotID, shared.ID); n != 1 {
		t.Fatalf("before 00078: %d rows for the Shot, want its one Selected Take", n)
	}
	if _, err := p.ApplyVersion(t.Context(), 78, true); err != nil {
		t.Fatal(err)
	}

	for _, v := range f.vs {
		if n := f.e.count(`SELECT count(*) FROM selected_takes WHERE storyboard_version_id = $1 AND shot_id = $2 AND take_id = $3 AND selected_by = $4`,
			v.ID, shared.ShotID, shared.ID, editor); n != 1 {
			t.Errorf("version %d: the Shot's Selected Take was not kept", v.ID)
		}
	}
	if n := f.e.count(`SELECT count(*) FROM selected_takes`); n != 2 {
		t.Errorf("%d Selected Takes, want the one Shot's in both versions", n)
	}
	time.Sleep(300 * time.Millisecond) // an assembly queued by the migration would show by now
	if n := f.e.count(`SELECT count(*) FROM river_job WHERE kind = 'assemble'`); n != assemblies {
		t.Errorf("%d assembly jobs, were %d", n, assemblies)
	}
	if n := f.e.count(`SELECT count(*) FROM video_versions WHERE storyboard_version_id IN ($1, $2)`, v1.ID, v2.ID); n != 0 {
		t.Errorf("%d Video Versions, want none", n)
	}
}

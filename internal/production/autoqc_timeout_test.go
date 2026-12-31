package production

import (
	"testing"
	"time"
)

// An Automated QC call is paid and never retried, so its job must outlast sampling the frames (up to a minute) and the live
// adapters' two-minute HTTP client. River's default of one minute would cancel a call Claude is still answering.
func TestAnAutomatedQCJobOutlastsTheCallItPaysFor(t *testing.T) {
	if got := (&autoQCWorker{}).Timeout(nil); got <= 3*time.Minute {
		t.Errorf("the job is cancelled after %v (0 is River's default of one minute)", got)
	}
}

package production

import (
	"testing"
	"time"
)

// An Automated QC call is paid and never retried, so its job must outlast sampling a Take and its two references (up to a
// minute each) and the live adapter's two-minute HTTP client. River's default of one minute would cancel a call Claude is still answering.
func TestAnAutomatedQCJobOutlastsTheCallItPaysFor(t *testing.T) {
	if got := (&autoQCWorker{}).Timeout(nil); got <= 5*time.Minute {
		t.Errorf("the job is cancelled after %v (0 is River's default of one minute)", got)
	}
}

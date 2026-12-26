package config

import "time"

// A maintenance day starts at the component's local window start. A window
// that crosses midnight or a DST fold must not count its retries twice.
func maintenanceDay(p Updates, started time.Time) string {
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		loc = time.UTC
	}
	t := started.In(loc)
	if t.Format("15:04") < p.WindowStart {
		t = t.AddDate(0, 0, -1)
	}
	return t.Format("2006-01-02")
}

func (r UpdateResult) successfulObservation() bool {
	switch r.Status {
	case "current", "updated", "checked", "refreshed":
		return true
	case "unchanged":
		return r.Component == "subscription" || !r.FailedInstall
	case "available":
		return !r.FailedInstall
	}
	return false
}

func (r *UpdateResult) observeMaintenance(p Updates, started time.Time, checkOnly bool) {
	if r.Status == "failed" {
		r.ConsecutiveFailures++
		r.FailureCode = r.ErrorCode
		if !checkOnly {
			day := maintenanceDay(p, started)
			if day > r.LastFailedWindow {
				r.FailedWindows++
				r.LastFailedWindow = day
			}
			if r.FailedWindows >= p.AlertAfterWindows {
				r.AlertActive = true
			}
		}
	} else if r.successfulObservation() {
		if r.ConsecutiveFailures > 0 || r.AlertActive {
			r.LastRecovery = r.LastAttempt
		}
		r.ConsecutiveFailures, r.FailedWindows = 0, 0
		r.FailureCode, r.LastFailedWindow = "", ""
		r.FailedInstall, r.AlertActive = false, false
	}
}

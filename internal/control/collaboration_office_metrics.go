package control

import (
	"slices"
	"time"
)

// The executor reports a cumulative thread total and the most recent model
// request. Count only observed increments. Never charge earlier turns to a
// resumed worker when a new transport has no baseline.
type reportedUsage struct {
	Last struct {
		Tokens int64 `json:"totalTokens"`
	} `json:"last"`
	Total struct {
		Tokens int64 `json:"totalTokens"`
	} `json:"total"`
}

func (t *Thread) observeUsage(req *Request, usage reportedUsage) {
	total, last := usage.Total.Tokens, usage.Last.Tokens
	if total <= 0 || last < 0 || last > total || total > 1<<50 || total == t.lastUsage {
		return
	}
	increment := last
	if t.lastUsage > 0 && total > t.lastUsage {
		increment = total - t.lastUsage
	}
	t.lastUsage = total
	if increment > 0 && req.ObservedTokens < 1<<50 {
		req.ObservedTokens += increment
	}
}

type officeMeter struct {
	Request   string    `json:"request,omitempty"`
	Member    string    `json:"member"`
	Device    string    `json:"device"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end,omitzero"`
	Tokens    int64     `json:"tokens,omitempty"`
	Uncertain bool      `json:"uncertain,omitempty"`
}

// Clone through both levels: failed persistence must not mutate a previous
// message or its accounting. Only the owner projection receives measurements.
func (run *collaborationRun) meterMessage() *officeMessage {
	if run.Office == nil || run.Loan != nil || len(run.History) >= len(run.Office.Messages) {
		return nil
	}
	o := *run.Office
	o.Messages = slices.Clone(o.Messages)
	run.Office = &o
	m := &o.Messages[len(run.History)]
	m.Meters = slices.Clone(m.Meters)
	return m
}

func (run *collaborationRun) startMeters(jobs []collaborationJob, now time.Time) {
	if len(jobs) == 0 || run.Office == nil {
		return
	}
	m := run.meterMessage()
	if m == nil {
		return
	}
	tasks := collaborationTaskIndex(run.Tasks)
	for _, job := range jobs {
		member := "coordinator"
		if t := tasks[job.TaskID]; t != nil {
			member = t.ProfileID
		}
		m.Meters = append(m.Meters, officeMeter{Request: job.Turn.RequestID, Member: member, Device: job.Turn.DeviceID, Start: now})
	}
}

func (s *Server) endMeterLocked(run *collaborationRun, id string, unknown bool) {
	if run.Office == nil || id == "" {
		return
	}
	m := run.meterMessage()
	if m == nil {
		return
	}
	for i := range m.Meters {
		meter := &m.Meters[i]
		if meter.Request != id || !meter.End.IsZero() {
			continue
		}
		meter.End, meter.Uncertain = time.Now().UTC(), unknown
		if req := s.store.data.Requests[run.Group+"/"+id]; req.ID == id {
			meter.Tokens = req.ObservedTokens
		}
		meter.Request = ""
		return
	}
}

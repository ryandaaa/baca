package app

import "context"

type documentJobKind uint8

const (
	jobOpen documentJobKind = iota
	jobRaster
	jobWords
	jobEbookImage
	jobCover
	jobIndex
)

// All queue state belongs to the UI thread. At most two document operations
// run concurrently across the entire application. Admission reserves one
// slot for interactive work; if focus changes and demotes two active jobs,
// a canceled/requeued open releases a slot instead of blocking the new tab.
const (
	documentWorkers    = 2
	backgroundPriority = 4
)

type documentJob struct {
	tab              *Tab
	kind             documentJobKind
	ctx              context.Context
	valid            func() bool
	discard          func()
	run              func(context.Context) func()
	cancel           context.CancelFunc
	canceling, retry bool
}

type documentQueue struct {
	pending, running []*documentJob
	priority         func(*documentJob) int
	launch, post     func(func())
	pumping, stopped bool
}

func (q *documentQueue) add(job *documentJob) {
	if q.stopped || !job.valid() {
		if job.discard != nil {
			job.discard()
		}
		return
	}
	q.pending = append(q.pending, job)
	q.pump()
}

func (q *documentQueue) prune() {
	keep := q.pending[:0]
	for _, job := range q.pending {
		if job.valid() {
			keep = append(keep, job)
		} else if job.discard != nil {
			job.discard()
		}
	}
	clear(q.pending[len(keep):])
	q.pending = keep
	// In-flight work cooperatively cancels when a page is no longer wanted.
	// Its completion still releases the slot; there can never be more than
	// documentWorkers expensive operations running simultaneously.
	for _, job := range q.running {
		if !job.valid() && !job.canceling {
			job.canceling = true
			job.cancel()
		}
	}
}

func (q *documentQueue) pump() {
	if q.stopped || q.pumping || q.launch == nil {
		return
	}
	q.pumping = true
	defer func() { q.pumping = false }()
	q.prune()
	q.reserveInteractiveSlot()
	for len(q.running) < documentWorkers {
		background := 0
		for _, job := range q.running {
			if q.priority(job) >= backgroundPriority {
				background++
			}
		}
		best, bestPriority := -1, int(^uint(0)>>1)
		for i, job := range q.pending {
			pri := q.priority(job)
			if pri >= backgroundPriority && background >= 1 {
				continue
			}
			if pri < bestPriority {
				best, bestPriority = i, pri
			}
		}
		if best < 0 {
			return
		}
		job := q.pending[best]
		copy(q.pending[best:], q.pending[best+1:])
		q.pending[len(q.pending)-1] = nil
		q.pending = q.pending[:len(q.pending)-1]
		ctx, cancel := context.WithCancel(job.ctx)
		job.cancel = cancel
		job.canceling = false
		q.running = append(q.running, job)
		q.launch(func() {
			apply := job.run(ctx)
			q.post(func() {
				for i, active := range q.running {
					if active == job {
						copy(q.running[i:], q.running[i+1:])
						q.running[len(q.running)-1] = nil
						q.running = q.running[:len(q.running)-1]
						break
					}
				}
				// Apply before canceling a successful context: callbacks may need to
				// distinguish cancellation from a true decode error.
				if apply != nil {
					apply()
				}
				cancel()
				// A preempted open has cleaned up any partial document. It
				// may retry after the latest active request, unless closed.
				if job.retry {
					job.retry = false
					if !q.stopped && job.valid() {
						q.pending = append(q.pending, job)
					}
				}
				q.pump()
			})
		})
	}
}

// Focus can change after admission: two running operations may now both
// be background work. Stale render/word/image jobs already cancel via
// prune; an open remains wanted until its tab closes, so explicitly
// preempt the newest demoted open and retry it later.
func (q *documentQueue) reserveInteractiveSlot() {
	if len(q.running) < documentWorkers {
		return
	}
	for _, job := range q.running {
		if job.canceling || q.priority(job) < backgroundPriority {
			return
		}
	}
	interactiveWaiting := false
	for _, job := range q.pending {
		if q.priority(job) < backgroundPriority {
			interactiveWaiting = true
			break
		}
	}
	if !interactiveWaiting {
		return
	}
	for i := len(q.running) - 1; i >= 0; i-- {
		job := q.running[i]
		if job.kind != jobOpen {
			continue
		}
		job.canceling = true
		job.retry = true
		job.cancel()
		return
	}
}

func (q *documentQueue) stop() {
	q.stopped = true
	for _, job := range q.pending {
		if job.discard != nil {
			job.discard()
		}
	}
	clear(q.pending)
	q.pending = nil
	for _, job := range q.running {
		job.cancel()
	}
}

func (a *App) documentPriority(job *documentJob) int {
	if job.kind == jobCover || job.kind == jobIndex {
		if job.tab == a.current() {
			if job.kind == jobIndex {
				return backgroundPriority
			}
			return backgroundPriority + 1
		}
		return backgroundPriority + 3
	}
	if job.tab != a.current() {
		if a.palette && job.kind == jobRaster && job.tab == a.previewTab {
			return 1
		}
		return backgroundPriority + 1 + int(job.kind)
	}
	switch job.kind {
	case jobOpen:
		return 0
	case jobRaster:
		return 1
	default:
		return 2
	}
}

func (a *App) scheduleDocument(t *Tab, kind documentJobKind, wanted func() bool, discard func(), run func(context.Context) func()) {
	if a.sync {
		if apply := run(t.ctx); apply != nil {
			apply()
		}
		return
	}
	if a.documentJobs.launch == nil {
		a.documentJobs.launch = func(f func()) { go f() }
		a.documentJobs.post = a.dispatch
		a.documentJobs.priority = a.documentPriority
	}
	a.documentJobs.add(&documentJob{tab: t, kind: kind, ctx: t.ctx, valid: func() bool {
		return a.alive(t) && t.ctx.Err() == nil && (wanted == nil || wanted())
	}, discard: discard, run: run})
}

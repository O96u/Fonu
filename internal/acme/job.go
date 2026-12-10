package acme

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	certstore "github.com/fonu/fonu/internal/certificate"
)

type JobEvent struct {
	Type    string          `json:"type"`
	Level   string          `json:"level,omitempty"`
	Message string          `json:"message,omitempty"`
	Result  *JobDonePayload `json:"result,omitempty"`
}

type JobDonePayload struct {
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	Domain    string `json:"domain,omitempty"`
	CertPath  string `json:"cert_path,omitempty"`
	KeyPath   string `json:"key_path,omitempty"`
	CertDir   string `json:"cert_dir,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
}

type JobSnapshot struct {
 ID string `json:"id"`
 StartedAt time.Time `json:"started_at"`
 Done bool `json:"done"`
 Events []JobEvent `json:"events"`
}

type Job struct {
 startedAt time.Time
	id     string
	mu     sync.Mutex
	events []JobEvent
	done   bool
	finishedAt time.Time
	waiters map[chan JobEvent]struct{}
}

type JobManager struct {
	mu   sync.Mutex
	jobs map[string]*Job
}

func NewJobManager() *JobManager {
	return &JobManager{jobs: map[string]*Job{}}
}

func (m *JobManager) Create() *Job {
	job := &Job{
		id:      fmt.Sprintf("%d", time.Now().UnixNano()),
 startedAt: time.Now().UTC(),
		waiters: map[chan JobEvent]struct{}{},
	}
	m.mu.Lock()
	for id, old := range m.jobs {
		old.mu.Lock()
		expired := old.done && time.Since(old.finishedAt) > time.Hour
		old.mu.Unlock()
		if expired { delete(m.jobs, id) }
	}
 // Keep bounded history, evicting only completed jobs.
 if len(m.jobs)>=128{
  var oldestID string
  var oldest time.Time
  for id,old:=range m.jobs{old.mu.Lock();finished,at:=old.done,old.finishedAt;old.mu.Unlock();if finished&&(oldestID==""||at.Before(oldest)){oldestID,oldest=id,at}}
  if oldestID==""{m.mu.Unlock();return nil}
  delete(m.jobs,oldestID)
 }
	m.jobs[job.id] = job
	m.mu.Unlock()
	return job
}

func (m *JobManager) Get(id string) *Job {
	m.mu.Lock()
	job := m.jobs[id]
	if job != nil {
		job.mu.Lock()
		expired := job.done && time.Since(job.finishedAt) > time.Hour
		job.mu.Unlock()
		if expired { delete(m.jobs, id); job = nil }
	}
	m.mu.Unlock()
	return job
}

func (j *Job) Snapshot() JobSnapshot {
 j.mu.Lock();defer j.mu.Unlock();return JobSnapshot{ID:j.id,StartedAt:j.startedAt,Done:j.done,Events:append([]JobEvent{},j.events...)}
}

func (j *Job) ID() string {
	return j.id
}

func (j *Job) Append(level, message string) {
	j.emit(JobEvent{Type: "log", Level: level, Message: message})
}

func (j *Job) Info(message string)  { j.Append("info", message) }
func (j *Job) Warn(message string)  { j.Append("warn", message) }
func (j *Job) Error(message string) { j.Append("error", message) }

func (j *Job) Finish(result JobDonePayload) {
	j.emit(JobEvent{Type: "done", Result: &result})
}

func (j *Job) emit(ev JobEvent) {
	j.mu.Lock()
	if j.done { j.mu.Unlock(); return }
	j.events = append(j.events, ev)
	if len(j.events) > 1024 { j.events = append([]JobEvent(nil), j.events[len(j.events)-1024:]...) }
	if ev.Type == "done" {
		j.done = true
		j.finishedAt = time.Now()
	}
	for ch := range j.waiters {
		select { case ch <- ev: default: delete(j.waiters, ch); close(ch) }
	}
	j.mu.Unlock()
}

// Snapshot and subscription share a lock so events cannot be replayed twice.
func(j *Job) subscribeSnapshot()([]JobEvent,chan JobEvent){
 j.mu.Lock();defer j.mu.Unlock()
 history:=append([]JobEvent(nil),j.events...)
 ch:=make(chan JobEvent,32)
 if j.done{close(ch)}else{j.waiters[ch]=struct{}{}}
 return history,ch
}
func (j *Job) Unsubscribe(ch chan JobEvent) {
	j.mu.Lock()
	if _, ok := j.waiters[ch]; ok { delete(j.waiters, ch); close(ch) }
	j.mu.Unlock()
}

func (m *JobManager) Stream(ctx context.Context, w http.ResponseWriter, id string, flush func() error) error {
	job := m.Get(id)
	if job == nil {
		return fmt.Errorf("任务不存在或已过期")
	}

 history,ch:=job.subscribeSnapshot()
	defer job.Unsubscribe(ch)

	for _, ev := range history {
		if err := writeJobSSE(w, ev); err != nil {
			return err
		}
		if err := flush(); err != nil {
			return err
		}
		if ev.Type == "done" {
			return nil
		}
	}

	 heartbeat:=time.NewTicker(15*time.Second);defer heartbeat.Stop()
	for {
		select {
  case <-heartbeat.C:
   if _,err:=io.WriteString(w,": heartbeat\n\n");err!=nil{return err};if err:=flush();err!=nil{return err}
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-ch:
			if !ok { return fmt.Errorf("日志订阅过慢，请重新连接") }
			if err := writeJobSSE(w, ev); err != nil {
				return err
			}
			if err := flush(); err != nil {
				return err
			}
			if ev.Type == "done" {
				return nil
			}
		}
	}
}

func writeJobSSE(w io.Writer, ev JobEvent) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, data)
	return err
}

func jobDoneFromRecord(rec certstore.Record, err error) JobDonePayload {
	if err != nil {
		return JobDonePayload{OK: false, Error: err.Error()}
	}
	payload := JobDonePayload{
		OK:       true,
		Domain:   rec.Domain,
		CertPath: rec.CertPath,
		KeyPath:  rec.KeyPath,
	}
	if rec.CertPath != "" {
		payload.CertDir = filepath.Dir(rec.CertPath)
	}
	if rec.ExpiresAt != nil {
		payload.ExpiresAt = rec.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return payload
}

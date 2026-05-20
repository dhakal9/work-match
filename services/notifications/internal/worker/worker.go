// Package worker consumes notification jobs from Redis queues.
package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/workmatch/notifications/internal/provider"
)

const queueKey = "bull:notifications:wait"

// NotificationJob represents a single notification task.
type NotificationJob struct {
	Channel  string            `json:"channel"` // "email" | "sms" | "push"
	ToAddr   string            `json:"to_addr,omitempty"`
	ToName   string            `json:"to_name,omitempty"`
	ToPhone  string            `json:"to_phone,omitempty"`
	DevToken string            `json:"device_token,omitempty"`
	Subject  string            `json:"subject,omitempty"`
	Body     string            `json:"body"`
	Data     map[string]string `json:"data,omitempty"`
}

// NotificationWorker consumes jobs from Redis and routes to the right provider.
type NotificationWorker struct {
	rdb          *redis.Client
	emailProv    *provider.EmailProvider
	smsProv      *provider.SMSProvider
	pushProv     *provider.PushProvider
	logger       *zap.Logger
}

func NewNotificationWorker(
	rdb *redis.Client,
	email *provider.EmailProvider,
	sms *provider.SMSProvider,
	push *provider.PushProvider,
	logger *zap.Logger,
) *NotificationWorker {
	return &NotificationWorker{rdb: rdb, emailProv: email, smsProv: sms, pushProv: push, logger: logger}
}

// Run blocks and continuously polls the Redis queue for notification jobs.
func (w *NotificationWorker) Run(ctx context.Context) {
	w.logger.Info("Notification worker started")
	for {
		select {
		case <-ctx.Done():
			w.logger.Info("Notification worker shutting down")
			return
		default:
		}

		// BLPOP blocks for 2s, returns the next job or times out
		result, err := w.rdb.BLPop(ctx, 2*time.Second, queueKey).Result()
		if err != nil {
			if err == redis.Nil || err == context.Canceled || err == context.DeadlineExceeded {
				continue
			}
			w.logger.Error("Redis BLPOP error", zap.Error(err))
			time.Sleep(time.Second)
			continue
		}

		if len(result) < 2 {
			continue
		}

		var job NotificationJob
		if err := json.Unmarshal([]byte(result[1]), &job); err != nil {
			w.logger.Error("Invalid notification job JSON", zap.Error(err), zap.String("raw", result[1]))
			continue
		}

		w.dispatch(job)
	}
}

func (w *NotificationWorker) dispatch(job NotificationJob) {
	switch job.Channel {
	case "email":
		if err := w.emailProv.Send(provider.EmailMessage{
			ToAddr:  job.ToAddr,
			ToName:  job.ToName,
			Subject: job.Subject,
			HTMLBody: job.Body,
		}); err != nil {
			w.logger.Error("Email send failed", zap.Error(err), zap.String("to", job.ToAddr))
		}
	case "sms":
		if err := w.smsProv.Send(provider.SMSMessage{To: job.ToPhone, Body: job.Body}); err != nil {
			w.logger.Error("SMS send failed", zap.Error(err))
		}
	case "push":
		if err := w.pushProv.Send(provider.PushMessage{
			DeviceToken: job.DevToken,
			Title:       job.Subject,
			Body:        job.Body,
			Data:        job.Data,
		}); err != nil {
			w.logger.Error("Push send failed", zap.Error(err))
		}
	default:
		w.logger.Warn("Unknown notification channel", zap.String("channel", job.Channel))
	}
}

// HandleHTTPNotify is an internal HTTP endpoint that other services call to enqueue notifications.
func (w *NotificationWorker) HandleHTTPNotify(rw http.ResponseWriter, r *http.Request) {
	var job NotificationJob
	if err := json.NewDecoder(r.Body).Decode(&job); err != nil {
		http.Error(rw, "bad request", http.StatusBadRequest)
		return
	}
	data, _ := json.Marshal(job)
	if err := w.rdb.RPush(r.Context(), queueKey, data).Err(); err != nil {
		w.logger.Error("Enqueue notification failed", zap.Error(err))
		http.Error(rw, "internal error", http.StatusInternalServerError)
		return
	}
	rw.WriteHeader(http.StatusAccepted)
	rw.Write([]byte(`{"queued":true}`)) //nolint:errcheck
}

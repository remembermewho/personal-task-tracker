package bot

import (
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	tele "gopkg.in/telebot.v3"
)

type backoffPoller struct {
	timeout  time.Duration
	log      *slog.Logger
	lastID   int
	maxDelay time.Duration
}

func (p *backoffPoller) Poll(b *tele.Bot, dest chan tele.Update, stop chan struct{}) {
	delay := time.Second
	failures := 0
	for {
		select {
		case <-stop:
			return
		default:
		}

		updates, err := p.fetch(b)
		if err != nil {
			failures++
			if failures == 1 || failures%10 == 0 {
				p.log.Warn("telegram getUpdates failed", "err", err, "failures", failures, "retry_in", delay.String())
			}
			select {
			case <-stop:
				return
			case <-time.After(delay):
			}
			delay = min(delay*2, p.maxDelay)
			continue
		}
		if failures > 0 {
			p.log.Info("telegram polling recovered", "after_failures", failures)
		}
		failures = 0
		delay = time.Second

		for _, u := range updates {
			p.lastID = u.ID
			select {
			case dest <- u:
			case <-stop:
				return
			}
		}
	}
}

func (p *backoffPoller) fetch(b *tele.Bot) ([]tele.Update, error) {
	params := map[string]string{
		"offset":          strconv.Itoa(p.lastID + 1),
		"timeout":         strconv.Itoa(int(p.timeout.Seconds())),
		"allowed_updates": `["message","callback_query"]`,
	}
	data, err := b.Raw("getUpdates", params)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result []tele.Update `json:"result"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	return resp.Result, nil
}

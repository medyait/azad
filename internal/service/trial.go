package service

import (
	"errors"
	"log"
	"time"

	"azad/internal/auth"
	"azad/internal/store"
)

// Limits of the test account settings.
const (
	TrialMinMB, TrialMaxMB       = 50, 10240
	TrialMinHours, TrialMaxHours = 1, 168
	TrialMaxDaily                = 1000

	trialKept = 3 * 24 * 3600 // seconds an ended test account stays in the list before it is removed
)

var (
	ErrTrialOff      = errors.New("test accounts are switched off")
	ErrTrialUsed     = errors.New("this Telegram account has had its test account")
	ErrTrialCustomer = errors.New("test accounts are for new customers")
	ErrTrialFull     = errors.New("today's test accounts are all taken")
	ErrTrialRenew    = errors.New("a test account cannot be renewed; buy a service instead")
)

// TrialRules are the owner's settings for test accounts.
type TrialRules struct {
	On               bool
	MB, Hours, Daily int
}

func (s *Service) TrialRules() TrialRules {
	in := func(key string, def, lo, hi int) int {
		n := s.St.SettingInt(key, def)
		if n < lo || n > hi {
			return def
		}
		return n
	}
	return TrialRules{On: s.St.Setting("trial_enabled") == "1",
		MB:    in("trial_mb", 500, TrialMinMB, TrialMaxMB),
		Hours: in("trial_hours", 24, TrialMinHours, TrialMaxHours),
		Daily: in("trial_daily", 10, 1, TrialMaxDaily)}
}

// TrialRefusal says why tg cannot have a test account, or nil. The daily limit is checked when one is taken.
func (s *Service) TrialRefusal(tg int64) error {
	if !s.TrialRules().On {
		return ErrTrialOff
	}
	used, err := s.St.TrialUsed(tg)
	if err != nil {
		return err
	}
	if used {
		return ErrTrialUsed
	}
	had, err := s.St.HasHistory(tg)
	if err != nil {
		return err
	}
	if had {
		return ErrTrialCustomer
	}
	return nil
}

// StartTrial gives tg its one test account: on the default inbound, for one device.
func (s *Service) StartTrial(tg int64, username string) (store.Client, error) {
	var zero store.Client
	if tg <= 0 {
		return zero, ErrTrialOff
	}
	if err := s.TrialRefusal(tg); err != nil {
		return zero, err
	}
	r := s.TrialRules()
	now := time.Now().Unix()
	ok, err := s.St.ClaimTrial(tg, now, now-24*3600, r.Daily)
	if err != nil {
		return zero, err
	}
	if !ok {
		if used, _ := s.St.TrialUsed(tg); used {
			return zero, ErrTrialUsed
		}
		return zero, ErrTrialFull
	}
	inb, err := s.pickInbound(true)
	var c store.Client
	if err == nil {
		c = store.Client{InboundID: inb, Email: "trial-" + auth.RandString(8), Enable: true, Trial: true,
			TgUserID: tg, Note: CleanLabel(username, 40), TotalBytes: int64(r.MB) << 20, Expiry: now + int64(r.Hours)*3600, IPLimit: 1}
		err = s.CreateClient(&c)
	}
	if err != nil {
		if derr := s.St.DropTrialClaim(tg); derr != nil {
			log.Printf("a trial failed and its reservation stayed: %v", derr)
		}
		return zero, err
	}
	if err := s.St.SetTrialClient(tg, c.ID); err != nil {
		log.Printf("trial of client %d: %v", c.ID, err)
	}
	s.Record("bot", "trial.create", c.Email)
	return c, nil
}

// PurgeTrials removes test accounts that ended some days ago, so they do not pile up in the client list.
func (s *Service) PurgeTrials(now time.Time) {
	cs, err := s.St.Clients("trial=1 AND expiry>0 AND expiry<?", now.Unix()-trialKept)
	if err != nil {
		log.Printf("trials: %v", err)
		return
	}
	for _, c := range cs {
		if err := s.DeleteClient(c.ID); err != nil {
			log.Printf("remove ended trial of client %d: %v", c.ID, err)
		}
	}
}

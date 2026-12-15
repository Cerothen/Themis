package rules

import (
	"context"
	"time"

	"github.com/Cerothen/themis/server/internal/ids"
)

// Attempt is one earning question a device reports (snake_case like the bundle).
type Attempt struct {
	ChildID         string `json:"child_id"`
	DeviceSeq       int64  `json:"device_seq"`
	Type            string `json:"type" maxLength:"40"`
	Grade           string `json:"grade" maxLength:"4"`
	Seed            int64  `json:"seed,omitempty"`
	Prompt          string `json:"prompt" maxLength:"500"`
	Expected        string `json:"expected" maxLength:"50"`
	Given           string `json:"given,omitempty" maxLength:"50"`
	Outcome         string `json:"outcome" enum:"correct,wrong,skipped"`
	CreditedSeconds int64  `json:"credited_seconds,omitempty" minimum:"0"`
	AnswerMs        int64  `json:"answer_ms,omitempty" minimum:"0"`
	AnsweredAt      string `json:"answered_at" format:"date-time"`
}

// AddAttempts stores attempts from a device, ignoring repeats (same device_seq) and children
// that no longer exist. Returns how many were new.
func (s *Service) AddAttempts(ctx context.Context, deviceID string, list []Attempt) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, a := range list {
		t, err := time.Parse(time.RFC3339Nano, a.AnsweredAt)
		if err != nil {
			return 0, invalid("answered_at %q", a.AnsweredAt)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO question_attempt (id, child_id, device_id, device_seq, type, grade, seed, prompt,
			expected, given, outcome, credited_seconds, answer_ms, answered_at)
			SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM child WHERE id = ?)
			ON CONFLICT (device_id, device_seq) DO NOTHING`,
			ids.New(), a.ChildID, deviceID, a.DeviceSeq, a.Type, a.Grade, a.Seed, a.Prompt, a.Expected, a.Given, a.Outcome,
			a.CreditedSeconds, a.AnswerMs, t.UTC().Format("2006-01-02T15:04:05.000Z"), a.ChildID)
		if err != nil {
			return 0, err
		}
		if k, _ := res.RowsAffected(); k > 0 {
			n++
		}
	}
	return n, tx.Commit()
}

// AttemptView is one attempt in the guardian API.
type AttemptView struct {
	ID              string `json:"id"`
	ChildID         string `json:"childId"`
	DeviceID        string `json:"deviceId,omitempty"`
	Type            string `json:"type"`
	Grade           string `json:"grade"`
	Seed            int64  `json:"seed,omitempty"`
	Prompt          string `json:"prompt"`
	Expected        string `json:"expected"`
	Given           string `json:"given"`
	Outcome         string `json:"outcome"`
	CreditedSeconds int64  `json:"creditedSeconds"`
	AnswerMs        int64  `json:"answerMs"`
	AnsweredAt      string `json:"answeredAt" format:"date-time"`
}

// Attempts lists a child's newest attempts.
func (s *Service) Attempts(ctx context.Context, childID string, limit int) ([]AttemptView, error) {
	if _, err := s.Child(ctx, childID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, child_id, coalesce(device_id, ''), type, grade, seed, prompt, expected, given, outcome,
		credited_seconds, answer_ms, answered_at FROM question_attempt WHERE child_id = ? ORDER BY answered_at DESC LIMIT ?`, childID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AttemptView{}
	for rows.Next() {
		var a AttemptView
		if err := rows.Scan(&a.ID, &a.ChildID, &a.DeviceID, &a.Type, &a.Grade, &a.Seed, &a.Prompt, &a.Expected, &a.Given, &a.Outcome,
			&a.CreditedSeconds, &a.AnswerMs, &a.AnsweredAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LearningRow sums one child's attempts of one question type.
type LearningRow struct {
	ChildID       string `json:"childId"`
	Type          string `json:"type"`
	Answered      int    `json:"answered"`
	Correct       int    `json:"correct"`
	Skipped       int    `json:"skipped"`
	EarnedSeconds int64  `json:"earnedSeconds"`
	AvgAnswerMs   int64  `json:"avgAnswerMs" doc:"Average time to answer, skips excluded"`
}

// Learning sums attempts since a time, per child and type; childID empty means every child.
func (s *Service) Learning(ctx context.Context, kids Kids, since time.Time) ([]LearningRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT child_id, type,
		sum(outcome != 'skipped'), sum(outcome = 'correct'), sum(outcome = 'skipped'), sum(credited_seconds),
		coalesce(cast(avg(CASE WHEN outcome != 'skipped' THEN answer_ms END) AS INTEGER), 0)
		FROM question_attempt WHERE answered_at >= ? AND (? IS NULL OR child_id IN (SELECT value FROM json_each(?)))
		GROUP BY child_id, type ORDER BY child_id, type`, since.UTC().Format("2006-01-02T15:04:05.000Z"), kids.arg(), kids.arg())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LearningRow{}
	for rows.Next() {
		var r LearningRow
		if err := rows.Scan(&r.ChildID, &r.Type, &r.Answered, &r.Correct, &r.Skipped, &r.EarnedSeconds, &r.AvgAnswerMs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PruneAttempts deletes attempts older than the retention period.
func (s *Service) PruneAttempts(ctx context.Context, retention time.Duration) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM question_attempt WHERE answered_at < ?`,
		time.Now().Add(-retention).UTC().Format("2006-01-02T15:04:05.000Z"))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

const complaintColumns = `
	SELECT co.complaint_id, co.student_id, st.full_name, COALESCE(co.course_code, '') AS course_code,
	       co.subject, co.message, co.status, co.reply, co.answered_by, co.answered_at, co.created_at
	FROM complaint co
	JOIN student st ON st.student_id = co.student_id`

// sendComplaint saves a student's complaint. It always starts as Open.
func (s *Server) sendComplaint(c *call) (any, error) {
	var in struct {
		StudentID  string `json:"student_id"`
		Subject    string `json:"subject"`
		Message    string `json:"message"`
		CourseCode string `json:"course_code"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	if err := requireOwnStudentData(c.user, in.StudentID); err != nil {
		return nil, err
	}
	subject, err := requireText(in.Subject, "Subject")
	if err != nil {
		return nil, err
	}
	message, err := requireText(in.Message, "Message")
	if err != nil {
		return nil, err
	}
	if err := requireLength(subject, "Subject", 120); err != nil {
		return nil, err
	}
	if err := requireLength(message, "Message", 4000); err != nil {
		return nil, err
	}

	ctx := c.ctx()
	var courseCode *string
	if in.CourseCode != "" {
		if _, err := findCourse(ctx, s.db, in.CourseCode); err != nil {
			return nil, err
		}
		courseCode = &in.CourseCode
	}
	var id int
	err = s.db.QueryRow(ctx, `
		INSERT INTO complaint (student_id, course_code, subject, message)
		VALUES ($1, $2, $3, $4) RETURNING complaint_id`,
		in.StudentID, courseCode, subject, message).Scan(&id)
	if err != nil {
		return nil, err
	}
	return findComplaint(ctx, s.db, id)
}

func findComplaint(ctx context.Context, q querier, id int) (Complaint, error) {
	complaint, err := queryOne[Complaint](ctx, q, complaintColumns+` WHERE co.complaint_id = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Complaint{}, notFound("That complaint was not found.")
	}
	return complaint, err
}

func (s *Server) getStudentComplaints(c *call) (any, error) {
	studentID := c.r.PathValue("id")
	if err := requireOwnStudentData(c.user, studentID); err != nil {
		return nil, err
	}
	return queryAll[Complaint](c.ctx(), s.db, complaintColumns+`
		WHERE co.student_id = $1 ORDER BY co.created_at DESC, co.complaint_id DESC`, studentID)
}

// getAllComplaints lists complaints for the registrar's office, newest first.
// ?status=Open shows one status only.
func (s *Server) getAllComplaints(c *call) (any, error) {
	status := c.r.URL.Query().Get("status")
	if status != "" && !slices.Contains(complaintStatuses, status) {
		return nil, badRequest("Please choose a valid status.")
	}
	return queryAll[Complaint](c.ctx(), s.db, complaintColumns+`
		WHERE ($1 = '' OR co.status = $1) ORDER BY co.created_at DESC, co.complaint_id DESC`, status)
}

// answerComplaint saves the office's reply and the new status. A complaint can
// only be Resolved with a reply, because the student must learn what happened.
// The student gets a complaint notification when a reply is saved, and again when
// the reply or the status changes later; saving the same answer again tells nothing new.
func (s *Server) answerComplaint(c *call) (any, error) {
	id, err := c.id()
	if err != nil {
		return nil, err
	}
	var in struct {
		Reply  string `json:"reply"`
		Status string `json:"status"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	if !slices.Contains(complaintStatuses, in.Status) {
		return nil, badRequest("Please choose a valid status.")
	}
	reply := strings.TrimSpace(in.Reply)
	if in.Status == "Resolved" && reply == "" {
		return nil, badRequest("Write a reply before you mark the complaint as Resolved.")
	}
	if err := requireLength(reply, "Reply", 4000); err != nil {
		return nil, err
	}

	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// The lock makes two answers at once wait for each other, so each one
		// compares with the answer that is really saved.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM complaint WHERE complaint_id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		complaint, err := findComplaint(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE complaint
			SET reply = $2, status = $3, answered_by = $4,
			    answered_at = CASE WHEN $2 = '' THEN NULL ELSE now() END
			WHERE complaint_id = $1`, id, reply, in.Status, c.user.Name)
		if err != nil {
			return err
		}
		if reply != "" && (reply != complaint.Reply || in.Status != complaint.Status) {
			err = notifyStudent(ctx, tx, complaint.StudentID, "complaint",
				map[string]any{"complaint_id": id, "subject": complaint.Subject, "status": in.Status})
			if err != nil {
				return err
			}
		}
		return addLog(ctx, tx, c.user, "Answer complaint",
			fmt.Sprintf("Complaint #%d from %s, status: %s", id, complaint.StudentID, in.Status))
	})
}

package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

const newsColumns = `SELECT news_id, title, body, category, pinned, author, source, audience,
	COALESCE(course_code, '') AS course_code, created_at FROM news`

var newsAudiences = []string{"All", "Students", "Instructors"}

// getNews lists announcements: pinned ones first, then the newest. A student sees
// news for everybody and for students, an instructor news for everybody and for
// instructors. ?scope=mine keeps only news for everybody and for the person's own
// courses. ?category=Exams shows one category only.
func (s *Server) getNews(c *call) (any, error) {
	category := c.r.URL.Query().Get("category")
	if category != "" && !slices.Contains(newsCategories, category) {
		return nil, badRequest("Please choose a valid category.")
	}
	ctx := c.ctx()
	audiences := newsAudiences
	mineOnly := c.r.URL.Query().Get("scope") == "mine"
	myCourses := []string{}
	var err error
	switch c.user.Role {
	case "student":
		audiences = []string{"All", "Students"}
		myCourses, err = queryList[string](ctx, s.db, `SELECT course_code FROM enrollment
			WHERE student_id = $1 AND status = 'Confirmed'`, *c.user.StudentID)
	case "instructor":
		audiences = []string{"All", "Instructors"}
		myCourses, err = queryList[string](ctx, s.db, `SELECT course_code FROM course WHERE instructor_id = $1`,
			*c.user.InstructorID)
	default:
		mineOnly = false // the office sees everything
	}
	if err != nil {
		return nil, err
	}
	return queryAll[News](ctx, s.db, newsColumns+`
		WHERE ($1 = '' OR category = $1) AND audience = ANY($2)
		  AND (NOT $3 OR course_code IS NULL OR course_code = ANY($4))
		ORDER BY pinned DESC, created_at DESC, news_id DESC`, category, audiences, mineOnly, myCourses)
}

type newsForm struct {
	Title      string `json:"title"`
	Body       string `json:"body"`
	Category   string `json:"category"`
	Pinned     bool   `json:"pinned"`
	Audience   string `json:"audience"`
	CourseCode string `json:"course_code"`
}

// courseOrNull checks the course of a news item: "" means news for everybody.
func (form *newsForm) courseOrNull(ctx context.Context, q querier) (*string, error) {
	if form.CourseCode == "" {
		return nil, nil
	}
	if _, err := findCourse(ctx, q, form.CourseCode); err != nil {
		return nil, err
	}
	return &form.CourseCode, nil
}

// check validates the form and trims the text.
func (form *newsForm) check() error {
	var err error
	if form.Title, err = requireText(form.Title, "Title"); err != nil {
		return err
	}
	if form.Body, err = requireText(form.Body, "Text"); err != nil {
		return err
	}
	if !slices.Contains(newsCategories, form.Category) {
		return badRequest("Please choose a valid category.")
	}
	if form.Audience == "" {
		form.Audience = "All"
	}
	if !slices.Contains(newsAudiences, form.Audience) {
		return badRequest("Please choose who the news is for.")
	}
	form.CourseCode = strings.ToUpper(strings.TrimSpace(form.CourseCode))
	if err := requireLength(form.Title, "Title", 160); err != nil {
		return err
	}
	return requireLength(strings.TrimSpace(form.Body), "Text", 10000)
}

func (s *Server) addNews(c *call) (any, error) {
	var form newsForm
	if err := c.read(&form); err != nil {
		return nil, err
	}
	if err := form.check(); err != nil {
		return nil, err
	}
	ctx := c.ctx()
	var saved News
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		course, err := form.courseOrNull(ctx, tx)
		if err != nil {
			return err
		}
		saved, err = queryOne[News](ctx, tx, `
			INSERT INTO news (title, body, category, pinned, author, audience, course_code)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING news_id, title, body, category, pinned, author, source, audience,
			          COALESCE(course_code, '') AS course_code, created_at`,
			form.Title, form.Body, form.Category, form.Pinned, c.user.Name, form.Audience, course)
		if err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Publish news", form.Title)
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (s *Server) updateNews(c *call) (any, error) {
	id, err := c.id()
	if err != nil {
		return nil, err
	}
	var form newsForm
	if err := c.read(&form); err != nil {
		return nil, err
	}
	if err := form.check(); err != nil {
		return nil, err
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var source, storedTitle, storedBody string
		err := tx.QueryRow(ctx, `SELECT source, title, body FROM news WHERE news_id = $1 FOR UPDATE`, id).
			Scan(&source, &storedTitle, &storedBody)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("That news item was not found.")
		}
		if err != nil {
			return err
		}
		if source == "WSP" {
			return conflict("News from WSP is shown as WSP published it, so it cannot be edited here.")
		}
		course, err := form.courseOrNull(ctx, tx)
		if err != nil {
			return err
		}
		form.Title = keepStored(ctx, storedTitle, form.Title, false)
		form.Body = keepStored(ctx, storedBody, form.Body, false)
		_, err = tx.Exec(ctx, `
			UPDATE news SET title = $2, body = $3, category = $4, pinned = $5, audience = $6, course_code = $7,
			       updated_at = now()
			WHERE news_id = $1`, id, form.Title, form.Body, form.Category, form.Pinned, form.Audience, course)
		if err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Edit news", form.Title)
	})
}

func (s *Server) deleteNews(c *call) (any, error) {
	id, err := c.id()
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var title string
		err := tx.QueryRow(ctx, `DELETE FROM news WHERE news_id = $1 RETURNING title`, id).Scan(&title)
		if err == pgx.ErrNoRows {
			return notFound("That news item was not found.")
		}
		if err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Delete news", fmt.Sprintf("#%d %s", id, title))
	})
}

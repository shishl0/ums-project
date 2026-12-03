package api

import (
	"strings"
)

// search looks for a text in several kinds of records at once: courses,
// instructors and news for everybody, and students for the registrar's office.
// News that the person may not read (for another audience) is not found either.

const searchLimit = 20

// likeEscaper keeps the user's % and _ from working as SQL wildcards.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// translatedLike is the names whose translation matches the search: a course stored
// in Russian is found by its English title too (schema.sql, table translation).
const translatedLike = `IN (SELECT source FROM translation WHERE text ILIKE $1)`

type InstructorHit struct {
	InstructorID int    `json:"instructor_id"`
	FullName     string `json:"full_name" i18n:"name"`
	Department   string `json:"department" i18n:"name"`
	Courses      int    `json:"courses"`
}

type StudentHit struct {
	StudentID string `json:"student_id"`
	FullName  string `json:"full_name" i18n:"name"`
	Email     string `json:"email"`
}

type SearchResult struct {
	Query       string          `json:"query"`
	Courses     []Course        `json:"courses"`
	Instructors []InstructorHit `json:"instructors"`
	News        []News          `json:"news"`
	Students    []StudentHit    `json:"students"`
}

func (s *Server) search(c *call) (any, error) {
	query := strings.Join(strings.Fields(c.r.URL.Query().Get("q")), " ")
	if len([]rune(query)) < 2 {
		return nil, badRequest("Type at least 2 characters to search.")
	}
	if len([]rune(query)) > 100 {
		return nil, badRequest("The search text is too long: the limit is 100 characters.")
	}
	pattern := "%" + likeEscaper.Replace(query) + "%"
	ctx := c.ctx()
	result := SearchResult{Query: query, Students: []StudentHit{}}
	var err error

	result.Courses, err = queryAll[Course](ctx, s.db, courseColumns+`
		WHERE c.course_code ILIKE $1 OR c.title ILIKE $1 OR i.full_name ILIKE $1
		   OR c.title `+translatedLike+` OR i.full_name `+translatedLike+`
		ORDER BY c.course_code LIMIT $2`, pattern, searchLimit)
	if err != nil {
		return nil, err
	}
	result.Instructors, err = queryAll[InstructorHit](ctx, s.db, `
		SELECT i.instructor_id, i.full_name, i.department,
		       (SELECT COUNT(*)::int FROM course c WHERE c.instructor_id = i.instructor_id) AS courses
		FROM instructor i
		WHERE i.full_name ILIKE $1 OR i.department ILIKE $1
		   OR i.full_name `+translatedLike+` OR i.department `+translatedLike+`
		ORDER BY i.full_name LIMIT $2`, pattern, searchLimit)
	if err != nil {
		return nil, err
	}
	audiences := newsAudiences
	switch c.user.Role {
	case "student":
		audiences = []string{"All", "Students"}
	case "instructor":
		audiences = []string{"All", "Instructors"}
	}
	result.News, err = queryAll[News](ctx, s.db, newsColumns+`
		WHERE audience = ANY($3) AND (title ILIKE $1 OR body ILIKE $1
		                              OR title `+translatedLike+` OR body `+translatedLike+`)
		ORDER BY created_at DESC, news_id DESC LIMIT $2`, pattern, searchLimit, audiences)
	if err != nil {
		return nil, err
	}
	if c.user.Role == "registrar" {
		result.Students, err = queryAll[StudentHit](ctx, s.db, `
			SELECT student_id, full_name, email FROM student
			WHERE student_id ILIKE $1 OR full_name ILIKE $1 OR email ILIKE $1 OR full_name `+translatedLike+`
			ORDER BY student_id LIMIT $2`, pattern, searchLimit)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

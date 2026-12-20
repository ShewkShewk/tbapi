package tbapi

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TabroomApi struct {
	username string
	password string
	client   httpClient
	// loginMu serialises logins so concurrent callers don't all log in at once.
	loginMu   sync.Mutex
	telemetry telemetry
}

// GetTournaments returns the tournaments the logged-in user can see.
func (t *TabroomApi) GetTournaments(ctx context.Context) (_ []Tournament, err error) {
	ctx, span := t.telemetry.startSpan(ctx, "tbapi.GetTournaments")
	defer func() { endSpan(span, err) }()

	resp, err := t.authenticatedDo(ctx, func(ctx context.Context) (*http.Response, error) {
		return t.client.get(ctx, "/user/tourn/all.mhtml")
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return parseTournaments(string(content))
}

// GetTournamentData returns the data Tabroom exports for a tournament.
func (t *TabroomApi) GetTournamentData(ctx context.Context, tournamentId int) (_ *TournamentData, err error) {
	ctx, span := t.telemetry.startSpan(ctx, "tbapi.GetTournamentData", attrTournamentID.Int(tournamentId))
	defer func() { endSpan(span, err) }()

	params := url.Values{}
	params.Add("tourn_id", strconv.Itoa(tournamentId))

	resp, err := t.authenticatedDo(ctx, func(ctx context.Context) (*http.Response, error) {
		return t.client.post(ctx, "/api/download_data.mhtml", "application/x-www-form-urlencoded", params.Encode())
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	tabroomTournamentData := TournamentData{}
	err = json.Unmarshal(content, &tabroomTournamentData)
	if err != nil {
		return nil, err
	}
	return &tabroomTournamentData, nil
}

// GetStudentData returns a student's details from their chapter edit page.
func (t *TabroomApi) GetStudentData(ctx context.Context, studentId int) (_ *StudentData, err error) {
	ctx, span := t.telemetry.startSpan(ctx, "tbapi.GetStudentData", attrStudentID.Int(studentId))
	defer func() { endSpan(span, err) }()

	params := url.Values{}
	params.Add("student_id", strconv.Itoa(studentId))
	params.Add("from", strconv.Itoa(studentId))

	resp, err := t.authenticatedDo(ctx, func(ctx context.Context) (*http.Response, error) {
		return t.client.get(ctx, "/user/chapter/student_edit.mhtml?"+params.Encode())
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return parseStudentData(string(content))
}

func parseTournaments(html string) ([]Tournament, error) {
	otherRe := regexp.MustCompile(`(?is)<td[^>]*>\s*([0-9]{4}-[0-9]{2}-[0-9]{2})\s*</td>.*?href="select\.mhtml\?tourn_id=([0-9]+)".*?>\s*([^<\s](?:[^<]*?[^<\s])?)\s*</a>`)

	matches := otherRe.FindAllStringSubmatch(html, -1)
	tournaments := make([]Tournament, 0, len(matches))
	for _, match := range matches {
		tournamentDate, err := time.Parse(time.DateOnly, match[1])
		if err != nil {
			log.Printf("Unable to convert %s to time.Time", matches[1])
			continue
		}
		tournamentId, err := strconv.Atoi(match[2])
		if err != nil {
			log.Printf("Unable to convert %s to int", match[2])
			continue
		}
		tournamentName := match[3]
		tournaments = append(tournaments, Tournament{
			Id:   tournamentId,
			Date: tournamentDate,
			Name: tournamentName,
		})
	}

	return tournaments, nil
}

// inputValue returns the (HTML-unescaped) value of the <input> with the given name attribute.
func inputValue(page string, name string) (string, bool) {
	re := regexp.MustCompile(`(?is)<input[^>]*?name\s*=\s*"` + regexp.QuoteMeta(name) + `"[^>]*?value\s*=\s*"([^"]*)"`)
	match := re.FindStringSubmatch(page)
	if match == nil {
		return "", false
	}
	return strings.TrimSpace(html.UnescapeString(match[1])), true
}

func parseStudentData(page string) (*StudentData, error) {
	firstName, ok := inputValue(page, "first")
	if !ok {
		return nil, errors.New("unable to find student data in response")
	}
	middleName, _ := inputValue(page, "middle")
	lastName, _ := inputValue(page, "last")

	studentData := StudentData{
		FirstName:  firstName,
		MiddleName: middleName,
		LastName:   lastName,
	}

	if schoolSid, ok := inputValue(page, "school_sid"); ok && schoolSid != "" {
		studentId, err := strconv.ParseInt(schoolSid, 10, 32)
		if err != nil {
			log.Printf("Unable to convert %s to int32", schoolSid)
		} else {
			id := int32(studentId)
			studentData.StudentId = &id
		}
	}

	return &studentData, nil
}

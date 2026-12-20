package tbapi

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestEndToEnd(t *testing.T) {
	tests := []struct {
		name          string
		scenario      string
		username      string
		password      string
		toCall        func(api *TabroomApi) (interface{}, error)
		expected      interface{}
		expectedError string // substring of the error; "" means no error
		expectedIs    error  // sentinel the error must match with errors.Is
		expectedToken string // TabroomToken held afterwards; "" skips the check
	}{
		{
			name:     "End to End GetTournaments",
			scenario: "test_scenarios/end_to_end/get_tournaments.json",
			username: "right_username",
			password: "right_password",
			toCall:   getTournamentsFunc(),
			expected: []Tournament{
				{
					Id:   27632,
					Date: getTimeForDate("2026-12-31"),
					Name: "dElo Test Tournament",
				},
				{
					Id:   39832,
					Date: getTimeForDate("2026-04-25"),
					Name: "dElo Test Tournament 2",
				},
				{
					Id:   39722,
					Date: getTimeForDate("2026-04-18"),
					Name: "dElo Test Tournament 3",
				},
			},
		},
		{
			name:     "End to End GetTournamentData",
			scenario: "test_scenarios/end_to_end/get_tournament_data.json",
			username: "right_username",
			password: "right_password",
			toCall:   getTournamentData(27632),
			expected: &TournamentData{
				Timezone: "America/Chicago",
				Start:    "2026-12-31 09:00:00",
				Name:     "dElo Test Tournament",
				Webname:  "delo",
				City:     "Dallas",
			},
		},
		{
			name:     "GetStudentData twice logs in once",
			scenario: "test_scenarios/end_to_end/get_student_data_login_once.json",
			username: "right_username",
			password: "right_password",
			toCall:   callTwice(getStudentData(4166886)),
			expected: &StudentData{
				FirstName: "Blair",
				LastName:  "Collins",
				StudentId: int32Ptr(4166886),
			},
			expectedToken: "tabroom_token_value",
		},
		{
			name:     "GetStudentData logs in again when the session expired",
			scenario: "test_scenarios/end_to_end/get_student_data_relogin.json",
			username: "right_username",
			password: "right_password",
			toCall:   getStudentData(4166886),
			expected: &StudentData{
				FirstName: "Blair",
				LastName:  "Collins",
				StudentId: int32Ptr(4166886),
			},
			expectedToken: "tabroom_token_value_2",
		},
		{
			name:          "GetStudentData fails when logging in again is rejected",
			scenario:      "test_scenarios/end_to_end/get_student_data_relogin_fails.json",
			username:      "right_username",
			password:      "right_password",
			toCall:        getStudentData(4166886),
			expected:      (*StudentData)(nil),
			expectedError: "unable to find TabroomToken within cookies after login",
			expectedIs:    ErrNotAuthenticated,
		},
		{
			name:          "GetStudentData returns non-session redirect errors without logging in again",
			scenario:      "test_scenarios/end_to_end/get_student_data_no_access.json",
			username:      "right_username",
			password:      "right_password",
			toCall:        getStudentData(4166886),
			expected:      (*StudentData)(nil),
			expectedError: "tabroom: You do not have access to that chapter",
			expectedIs:    ErrAccessDenied,
		},
		{
			name:          "GetStudentData fails when the retry is still not logged in",
			scenario:      "test_scenarios/end_to_end/get_student_data_relogin_still_rejected.json",
			username:      "right_username",
			password:      "right_password",
			toCall:        getStudentData(4166886),
			expected:      (*StudentData)(nil),
			expectedError: "tabroom: You are not logged in",
			expectedIs:    ErrNotAuthenticated,
		},
		{
			name:          "GetTournaments fails when the retry lands on the login page",
			scenario:      "test_scenarios/end_to_end/get_tournaments_relogin_lands_on_login.json",
			username:      "right_username",
			password:      "right_password",
			toCall:        getTournamentsFunc(),
			expected:      ([]Tournament)(nil),
			expectedError: "session rejected after logging in again",
			expectedIs:    ErrNotAuthenticated,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testServer, scripted, err := getTestServer(test.scenario)
			if err != nil {
				t.Errorf("unable to start up test server %v", err)
				t.Fail()
			}
			defer testServer.Close()
			tabroomApi, err := NewBuilder().WithUsername(test.username).WithPassword(test.password).WithHostname(testServer.URL).Build()
			if err != nil {
				t.Errorf("unable to create TabroomApi for scenario %s", test.name)
			}
			got, err := test.toCall(tabroomApi)
			if !reflect.DeepEqual(got, test.expected) {
				t.Errorf("outcome: got: %v, expected: %v", got, test.expected)
			}
			if test.expectedError == "" && err != nil {
				t.Errorf("error: got: %v, expected none", err)
			}
			if test.expectedError != "" && (err == nil || !strings.Contains(err.Error(), test.expectedError)) {
				t.Errorf("error: got: %v, expected one containing %q", err, test.expectedError)
			}
			if test.expectedIs != nil && !errors.Is(err, test.expectedIs) {
				t.Errorf("error: %v does not match %v", err, test.expectedIs)
			}
			if test.expectedToken != "" && tabroomApi.currentToken() != test.expectedToken {
				t.Errorf("token: got: %v, expected: %v", tabroomApi.currentToken(), test.expectedToken)
			}
			if unused := scripted.unusedResponses(); len(unused) > 0 {
				t.Errorf("scripted responses never requested: %v", unused)
			}
		})
	}
}

func getTournamentsFunc() func(api *TabroomApi) (interface{}, error) {
	return func(api *TabroomApi) (interface{}, error) {
		return api.GetTournaments(context.Background())
	}
}

func getTournamentData(tournamentId int) func(api *TabroomApi) (interface{}, error) {
	return func(api *TabroomApi) (interface{}, error) {
		return api.GetTournamentData(context.Background(), tournamentId)
	}
}

func getStudentData(studentId int) func(api *TabroomApi) (interface{}, error) {
	return func(api *TabroomApi) (interface{}, error) {
		return api.GetStudentData(context.Background(), studentId)
	}
}

// callTwice makes the call twice on the same api and returns the second result,
// failing fast if the first call errors.
func callTwice(call func(api *TabroomApi) (interface{}, error)) func(api *TabroomApi) (interface{}, error) {
	return func(api *TabroomApi) (interface{}, error) {
		if got, err := call(api); err != nil {
			return got, err
		}
		return call(api)
	}
}

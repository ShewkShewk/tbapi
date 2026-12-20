package tbapi

import (
	"errors"
	url2 "net/url"
	"reflect"
	"testing"
)

func Test(t *testing.T) {
	tests := []struct {
		name          string
		scenario      string
		username      string
		password      string
		expectedToken string
		expectedErr   string // full error message; "" means no error
		expectedIs    error  // sentinel the error must match with errors.Is
	}{
		{
			name:          "Token successfully retrieved",
			scenario:      "test_scenarios/auth/successful_login.json",
			username:      "right_username",
			password:      "right_password",
			expectedToken: "tabroom_token_value",
			expectedErr:   "",
		},
		{
			name:          "Missing salt",
			scenario:      "test_scenarios/auth/missing_salt.json",
			username:      "right_username",
			password:      "right_password",
			expectedToken: "",
			expectedErr:   "unable to find salt in login parameters",
		},
		{
			name:          "Missing sha",
			scenario:      "test_scenarios/auth/missing_sha.json",
			username:      "right_username",
			password:      "right_password",
			expectedToken: "",
			expectedErr:   "unable to find sha in login parameters",
		},
		{
			name:          "Wrong Login",
			scenario:      "test_scenarios/auth/wrong_login.json",
			username:      "wrong_username",
			password:      "wrong_password",
			expectedToken: "",
			expectedErr:   "tabroom: not authenticated: unable to find TabroomToken within cookies after login",
			expectedIs:    ErrNotAuthenticated,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testServer, err := getTestServerConfiguration(test.scenario)
			if err != nil {
				t.Errorf("unable to start up test server %v", err)
				t.Fail()
			}
			defer testServer.Close()
			url, _ := url2.Parse(testServer.URL)
			api := TabroomApi{
				username: test.username,
				password: test.password,
				client:   newDefaultHttpClient(*url, nil, nil),
			}
			token, err := api.login(t.Context(), loginReasonInitial)
			if !reflect.DeepEqual(token, test.expectedToken) {
				t.Errorf("login token got = %v, want %v", token, test.expectedToken)
			}
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if gotErr != test.expectedErr {
				t.Errorf("login error got = %q, want %q", gotErr, test.expectedErr)
			}
			if test.expectedIs != nil && !errors.Is(err, test.expectedIs) {
				t.Errorf("login error %v does not match %v", err, test.expectedIs)
			}
		})
	}
}

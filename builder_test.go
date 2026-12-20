package tbapi

import (
	"errors"
	"net/url"
	"reflect"
	"testing"
)

func Test_newBuilder(t *testing.T) {
	tests := []struct {
		name string
		want Builder
	}{
		{"NewBuilder returns an empty builder", Builder{
			hostname: "",
			username: "",
			password: "",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewBuilder(); !reflect.DeepEqual(*got, tt.want) { // Dereference got with *got
				t.Errorf("NewBuilder() = %v, want %v", *got, tt.want)
			}
		})
	}
}

func TestBuilder_withApiUrl(t *testing.T) {
	type fields struct {
		Hostname string
		Username string
		Password string
	}
	type args struct {
		apiUrl string
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   *Builder
	}{
		{
			name: "WithHostname returns a builder with the URL set",
			fields: fields{
				Hostname: "",
				Username: "",
				Password: "",
			},
			args: args{
				apiUrl: "https://www.tabroom.com",
			},
			want: &Builder{
				hostname: "https://www.tabroom.com",
				username: "",
				password: "",
			},
		},
		{
			name: "WithHostname will overwrite existing URL",
			fields: fields{
				Hostname: "https://www.tabroom.com",
				Username: "",
				Password: "",
			},
			args: args{
				apiUrl: "https://www.other.tabroom.com",
			},
			want: &Builder{
				hostname: "https://www.other.tabroom.com",
				username: "",
				password: "",
			},
		},
		{
			name: "WithHostname will not effect other fields",
			fields: fields{
				Hostname: "",
				Username: "a_username_value",
				Password: "a_password_value",
			},
			args: args{
				apiUrl: "https://www.tabroom.com",
			},
			want: &Builder{
				hostname: "https://www.tabroom.com",
				username: "a_username_value",
				password: "a_password_value",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Builder{
				hostname: tt.fields.Hostname,
				username: tt.fields.Username,
				password: tt.fields.Password,
			}
			if got := b.WithHostname(tt.args.apiUrl); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("WithHostname() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuilder_withUsername(t *testing.T) {
	type fields struct {
		Hostname string
		Username string
		Password string
	}
	type args struct {
		username string
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   *Builder
	}{
		{
			name: "WithUsername will populate the username field",
			fields: fields{
				Hostname: "",
				Username: "",
				Password: "",
			},
			args: args{
				username: "example_username",
			},
			want: &Builder{
				hostname: "",
				username: "example_username",
				password: "",
			},
		},
		{
			name: "WithUsername will overwrite existing username",
			fields: fields{
				Hostname: "",
				Username: "example_username",
				Password: "",
			},
			args: args{
				username: "new_username",
			},
			want: &Builder{
				hostname: "",
				username: "new_username",
				password: "",
			},
		},
		{
			name: "WithUsername will not modify other fields",
			fields: fields{
				Hostname: "https://tabroom.com",
				Username: "",
				Password: "example_password",
			},
			args: args{
				username: "example_username",
			},
			want: &Builder{
				hostname: "https://tabroom.com",
				username: "example_username",
				password: "example_password",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Builder{
				hostname: tt.fields.Hostname,
				username: tt.fields.Username,
				password: tt.fields.Password,
			}
			if got := b.WithUsername(tt.args.username); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("WithUsername() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuilder_WithPassword(t *testing.T) {
	type fields struct {
		Hostname string
		Username string
		Password string
	}
	type args struct {
		password string
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   *Builder
	}{
		{
			name: "withPassword will populate the password field",
			fields: fields{
				Hostname: "",
				Username: "",
				Password: "",
			},
			args: args{
				password: "example_password",
			},
			want: &Builder{
				hostname: "",
				username: "",
				password: "example_password",
			},
		},
		{
			name: "withPassword will overwrite the password field",
			fields: fields{
				Hostname: "",
				Username: "",
				Password: "example_password",
			},
			args: args{
				password: "other_password",
			},
			want: &Builder{
				hostname: "",
				username: "",
				password: "other_password",
			},
		},
		{
			name: "withPassword will not modify other fields",
			fields: fields{
				Hostname: "https://tabroom.com",
				Username: "example_username",
				Password: "",
			},
			args: args{
				password: "example_password",
			},
			want: &Builder{
				hostname: "https://tabroom.com",
				username: "example_username",
				password: "example_password",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Builder{
				hostname: tt.fields.Hostname,
				username: tt.fields.Username,
				password: tt.fields.Password,
			}
			if got := b.WithPassword(tt.args.password); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("WithPassword() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuilder_Build(t *testing.T) {
	type fields struct {
		Hostname string
		Username string
		Password string
	}
	tests := []struct {
		name    string
		fields  fields
		wantErr error
		wantApi *TabroomApi
	}{
		{
			name: "Builder with all fields populated will return a TabroomApi",
			fields: fields{
				Hostname: "https://tabroom.com",
				Username: "example_username",
				Password: "example_password",
			},
			wantErr: nil,
			wantApi: &TabroomApi{
				username: "example_username",
				password: "example_password",
				client:   newDefaultHttpClient(url.URL{Scheme: "https", Host: "tabroom.com"}, nil, nil),
			},
		},
		{
			name: "Builder with url missing will return an error",
			fields: fields{
				Hostname: "",
				Username: "example_username",
				Password: "example_password",
			},
			wantErr: errors.New("missing API URL in builder"),
			wantApi: nil,
		},
		{
			name: "Builder with username missing will return an error",
			fields: fields{
				Hostname: "https://tabroom.com",
				Username: "",
				Password: "example_password",
			},
			wantErr: errors.New("missing username in builder"),
			wantApi: nil,
		},
		{
			name: "Builder with username missing will return an error",
			fields: fields{
				Hostname: "https://tabroom.com",
				Username: "example_username",
				Password: "",
			},
			wantErr: errors.New("missing password in builder"),
			wantApi: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Builder{
				hostname: tt.fields.Hostname,
				username: tt.fields.Username,
				password: tt.fields.Password,
			}
			got, gotError := b.Build()
			// http.Client holds a CheckRedirect func, which reflect.DeepEqual
			// never treats as equal, so compare the parts Build sets instead.
			if !sameApi(got, tt.wantApi) {
				t.Errorf("Build() got = %v, want %v", got, tt.wantApi)
			}
			if !reflect.DeepEqual(gotError, tt.wantErr) {
				t.Errorf("Build() got = %v, want %v", got, tt.wantErr)
			}
		})
	}
}

func sameApi(got, want *TabroomApi) bool {
	if got == nil || want == nil {
		return got == want
	}
	gotClient, ok1 := got.client.(*defaultHttpClient)
	wantClient, ok2 := want.client.(*defaultHttpClient)
	return got.username == want.username &&
		got.password == want.password &&
		ok1 && ok2 &&
		gotClient.url == wantClient.url &&
		gotClient.client.Timeout == wantClient.client.Timeout &&
		gotClient.client.Jar != nil &&
		gotClient.client.CheckRedirect != nil
}

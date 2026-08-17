/*
** Copyright (C) 2001-2026 Zabbix SIA
**
** This program is free software: you can redistribute it and/or modify it under the terms of
** the GNU Affero General Public License as published by the Free Software Foundation, version 3.
**
** This program is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY;
** without even the implied warranty of MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
** See the GNU Affero General Public License for more details.
**
** You should have received a copy of the GNU Affero General Public License along with this program.
** If not, see <https://www.gnu.org/licenses/>.
**/

package plugin

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

const (
	testPassword   = "pass123"
	testReplicaSet = "rs0"
	directDisabled = "false"
)

func TestSession_fuseWithSession(t *testing.T) {
	t.Parallel()

	type fields struct {
		URI               string
		Password          string
		User              string
		Direct            string
		AuthMechanism     string
		AuthSource        string
		ReplicaSet        string
		ReadPreference    string
		TLSConnect        string
		TLSCAFile         string
		TLSCertFile       string
		TLSKeyFile        string
		ConnectionTimeout string
	}

	type args struct {
		defaultSession *Session
	}

	tests := []struct {
		name   string
		fields fields
		args   args
		want   *Session
	}{
		{
			name:   "+emptySessionGetsAllDefaults",
			fields: fields{},
			args: args{
				defaultSession: &Session{
					URI:               rawURI,
					User:              defaultAuthSource,
					Password:          testPassword,
					Direct:            directDisabled,
					AuthMechanism:     authMechanismScramSHA256,
					AuthSource:        defaultAuthSource,
					ReplicaSet:        testReplicaSet,
					ReadPreference:    legacyPrimaryMode,
					TLSConnect:        require,
					TLSCAFile:         "/path/to/ca",
					TLSCertFile:       "/path/to/cert",
					TLSKeyFile:        "/path/to/key",
					ConnectionTimeout: "67",
				},
			},
			want: &Session{
				URI:               rawURI,
				User:              defaultAuthSource,
				Password:          testPassword,
				Direct:            directDisabled,
				AuthMechanism:     authMechanismScramSHA256,
				AuthSource:        defaultAuthSource,
				ReplicaSet:        testReplicaSet,
				ReadPreference:    legacyPrimaryMode,
				TLSConnect:        require,
				TLSCAFile:         "/path/to/ca",
				TLSCertFile:       "/path/to/cert",
				TLSKeyFile:        "/path/to/key",
				ConnectionTimeout: "67",
			},
		},
		{
			name: "+sessionValuesOverrideDefaults",
			fields: fields{
				URI:               "mongodb://custom:27017",
				User:              "customuser",
				Password:          "custompass",
				ConnectionTimeout: "67",
			},
			args: args{
				defaultSession: &Session{
					URI:               rawURI,
					User:              defaultAuthSource,
					Password:          testPassword,
					Direct:            directDisabled,
					AuthMechanism:     authMechanismScramSHA256,
					AuthSource:        defaultAuthSource,
					ReplicaSet:        testReplicaSet,
					ReadPreference:    legacyPrimaryMode,
					ConnectionTimeout: "23",
				},
			},
			want: &Session{
				URI:               "mongodb://custom:27017",
				User:              "customuser",
				Password:          "custompass",
				Direct:            directDisabled,
				AuthMechanism:     authMechanismScramSHA256,
				AuthSource:        defaultAuthSource,
				ReplicaSet:        testReplicaSet,
				ReadPreference:    legacyPrimaryMode,
				ConnectionTimeout: "67",
			},
		},
		{
			name: "+partialOverrideKeepsOtherDefaults",
			fields: fields{
				Direct:     "true",
				TLSConnect: "verify_full",
			},
			args: args{
				defaultSession: &Session{
					URI:           rawURI,
					User:          defaultAuthSource,
					Password:      testPassword,
					Direct:        directDisabled,
					AuthMechanism: "SCRAM-SHA-1",
					TLSConnect:    require,
					TLSCAFile:     "/default/ca",
				},
			},
			want: &Session{
				URI:           rawURI,
				User:          defaultAuthSource,
				Password:      testPassword,
				Direct:        "true",
				AuthMechanism: "SCRAM-SHA-1",
				TLSConnect:    "verify_full",
				TLSCAFile:     "/default/ca",
			},
		},
		{
			name:   "+bothSessionsEmpty",
			fields: fields{},
			args: args{
				defaultSession: &Session{},
			},
			want: &Session{},
		},
		{
			name: "+defaultSessionEmptyFieldsTreatedAsEmpty",
			fields: fields{
				URI:  rawURI,
				User: "user",
			},
			args: args{
				defaultSession: &Session{},
			},
			want: &Session{
				URI:  rawURI,
				User: "user",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &Session{
				URI:               tt.fields.URI,
				Password:          tt.fields.Password,
				User:              tt.fields.User,
				Direct:            tt.fields.Direct,
				AuthMechanism:     tt.fields.AuthMechanism,
				AuthSource:        tt.fields.AuthSource,
				ReplicaSet:        tt.fields.ReplicaSet,
				ReadPreference:    tt.fields.ReadPreference,
				TLSConnect:        tt.fields.TLSConnect,
				TLSCAFile:         tt.fields.TLSCAFile,
				TLSCertFile:       tt.fields.TLSCertFile,
				TLSKeyFile:        tt.fields.TLSKeyFile,
				ConnectionTimeout: tt.fields.ConnectionTimeout,
			}

			got := s.fuseWithSession(tt.args.defaultSession)

			diff := cmp.Diff(tt.want, got)
			if diff != "" {
				t.Fatalf("Session.fuseWithSession() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSession_validate(t *testing.T) {
	t.Parallel()

	type fields struct {
		URI            string
		Password       string
		User           string
		Direct         string
		AuthMechanism  string
		AuthSource     string
		ReplicaSet     string
		ReadPreference string
		TLSConnect     string
		TLSCAFile      string
		TLSCertFile    string
		TLSKeyFile     string
	}

	tests := []struct {
		name    string
		fields  fields
		wantErr bool
	}{
		{
			name: "+validSessionWithDirectConnection",
			fields: fields{
				URI:           rawURI,
				Direct:        "true",
				User:          defaultAuthSource,
				Password:      "pass",
				AuthMechanism: authMechanismScramSHA256,
				AuthSource:    defaultAuthSource,
			},
			wantErr: false,
		},
		{
			name: "-directConnectionWithReplicaSetFails",
			fields: fields{
				Direct:     "true",
				ReplicaSet: testReplicaSet,
			},
			wantErr: true,
		},
		{
			name: "-directConnectionWithReadPreferenceFails",
			fields: fields{
				Direct:         "true",
				ReadPreference: legacyPrimaryMode,
			},
			wantErr: true,
		},
		{
			name: "-externalAuthWithAuthSourceFails",
			fields: fields{
				AuthMechanism: authMechanismX509,
				AuthSource:    defaultAuthSource,
			},
			wantErr: true,
		},
		{
			name: "+externalAuthWithoutAuthSourceValid",
			fields: fields{
				AuthMechanism: authMechanismX509,
			},
			wantErr: false,
		},
		{
			name: "+externalAuthWithExternalAuthSourceValid",
			fields: fields{
				AuthMechanism: authMechanismX509,
				AuthSource:    externalAuthSource,
			},
			wantErr: false,
		},
		{
			name: "+emptyAuthMechanismWithAuthSourceValid",
			fields: fields{
				AuthSource: defaultAuthSource,
			},
			wantErr: false,
		},
		{
			name: "+scramSHA1WithAuthSourceValid",
			fields: fields{
				AuthMechanism: "SCRAM-SHA-1",
				AuthSource:    defaultAuthSource,
			},
			wantErr: false,
		},
		{
			name: "+scramSHA256WithAuthSourceValid",
			fields: fields{
				AuthMechanism: authMechanismScramSHA256,
				AuthSource:    defaultAuthSource,
			},
			wantErr: false,
		},
		{
			name: "+emptyURIValid",
			fields: fields{
				URI: "",
			},
			wantErr: false,
		},
		{
			name: "+validMinimalSession",
			fields: fields{
				URI: rawURI,
			},
			wantErr: false,
		},
		{
			name: "+replicaSetAndReadPreferenceWithoutDirect",
			fields: fields{
				URI:            rawURI,
				ReplicaSet:     testReplicaSet,
				ReadPreference: "SecondaryMode",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &Session{
				URI:            tt.fields.URI,
				Password:       tt.fields.Password,
				User:           tt.fields.User,
				Direct:         tt.fields.Direct,
				AuthMechanism:  tt.fields.AuthMechanism,
				AuthSource:     tt.fields.AuthSource,
				ReplicaSet:     tt.fields.ReplicaSet,
				ReadPreference: tt.fields.ReadPreference,
				TLSConnect:     tt.fields.TLSConnect,
				TLSCAFile:      tt.fields.TLSCAFile,
				TLSCertFile:    tt.fields.TLSCertFile,
				TLSKeyFile:     tt.fields.TLSKeyFile,
			}

			err := s.validate()

			if (err != nil) != tt.wantErr {
				t.Fatalf("Session.validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSession_validateURI(t *testing.T) {
	t.Parallel()

	type fields struct {
		URI      string
		User     string
		Password string
	}

	tests := []struct {
		name    string
		fields  fields
		wantErr bool
	}{
		{
			name: "+emptyURIValid",
			fields: fields{
				URI: "",
			},
			wantErr: false,
		},
		{
			name: "+validMongodbScheme",
			fields: fields{
				URI: rawURI,
			},
			wantErr: false,
		},
		{
			name: "+validMongodbSrvScheme",
			fields: fields{
				URI: "mongodb+srv://cluster.mongodb.net",
			},
			wantErr: false,
		},
		{
			name: "+validURIWithCredentials",
			fields: fields{
				URI:      rawURI,
				User:     defaultAuthSource,
				Password: "password",
			},
			wantErr: false,
		},
		{
			name: "-invalidSchemeHttp",
			fields: fields{
				URI: "http://localhost:27017",
			},
			wantErr: true,
		},
		{
			name: "-invalidSchemeHttps",
			fields: fields{
				URI: "https://localhost:27017",
			},
			wantErr: true,
		},
		{
			name: "-malformedURI",
			fields: fields{
				URI: "://invalid",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &Session{
				URI:      tt.fields.URI,
				User:     tt.fields.User,
				Password: tt.fields.Password,
			}

			err := s.validateURI()

			if (err != nil) != tt.wantErr {
				t.Fatalf("Session.validateURI() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

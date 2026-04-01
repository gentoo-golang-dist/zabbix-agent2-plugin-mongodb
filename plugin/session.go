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
	"fmt"
	"reflect"
	"strings"

	"golang.zabbix.com/plugin/mongodb/plugin/handlers"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/uri"
)

// Session holds config information either for default or session.
type Session struct {
	URI            string `conf:"name=Uri,optional"`
	Password       string `conf:"optional"`
	User           string `conf:"optional"`
	Direct         string `conf:"optional,enum=true;false,default=false"`
	AuthMechanism  string `conf:"optional,enum=SCRAM-SHA-1;SCRAM-SHA-256;MONGODB-X509"`
	AuthSource     string `conf:"optional"`
	ReplicaSet     string `conf:"optional"`
	ReadPreference string `conf:"optional,enum=PrimaryMode;PrimaryPreferredMode;SecondaryMode;SecondaryPreferredMode;NearestMode"` //nolint:lll //tag cannot be split.

	TLSConnect  string `conf:"name=TLSConnect,optional,enum=required;verify_ca;verify_full"`
	TLSCAFile   string `conf:"name=TLSCAFile,optional"`
	TLSCertFile string `conf:"name=TLSCertFile,optional"`
	TLSKeyFile  string `conf:"name=TLSKeyFile,optional"`

	// json tag is a temporary workaround until metric.SetDefaults() supports integers
	ConnectionTimeout int `conf:"optional,range=1:30" json:"ConnectionTimeout,string"` //nolint:tagalign,tagliatelle
}

// fuseWithSession creates a new session by merging current session with default session.
// Current session values are set from default if session value is empty.
// Panics if Session struct contains non-string-and-non-int fields.
func (s *Session) fuseWithSession(defaultSession *Session) *Session {
	fused := *s

	vFused := reflect.ValueOf(&fused).Elem()
	vDefault := reflect.ValueOf(defaultSession).Elem()

	for i := range vFused.NumField() {
		fusedField := vFused.Field(i)
		defaultField := vDefault.Field(i)
		fieldType := vFused.Type().Field(i)

		if !fusedField.CanSet() {
			continue
		}

		switch fusedField.Kind() {
		case reflect.String:
			if fusedField.String() == "" {
				fusedField.SetString(defaultField.String())
			}
		case reflect.Int:
			if fusedField.Int() == 0 {
				fusedField.SetInt(defaultField.Int())
			}
		default:
			panic(errs.Errorf(
				"Session.fuseWithSession: field %s has unsupported type %s (only string and int fields supported)",
				fieldType.Name,
				fusedField.Kind(),
			))
		}
	}

	return &fused
}

func (s *Session) validate() error {
	if s.Direct == "true" {
		if s.ReplicaSet != "" {
			return errs.New("cannot use ReplicaSet with direct connection")
		}

		if s.ReadPreference != "" {
			return errs.New("cannot use ReadPreference with direct connection")
		}
	}

	var internalAuthMethod bool
	if s.AuthMechanism == "SCRAM-SHA-1" || s.AuthMechanism == "SCRAM-SHA-256" {
		internalAuthMethod = true
	}

	if !internalAuthMethod && s.AuthSource != "" {
		return errs.New("cannot use AuthSource with external authentication mechanism")
	}

	err := s.validateURI()
	if err != nil {
		return err
	}

	return nil
}

func (s *Session) validateURI() error {
	if s.URI == "" {
		return nil
	}

	u, err := uri.NewWithCreds(s.URI, s.User, s.Password, handlers.UriDefaults)
	if err != nil {
		return errs.Wrap(err, "invalid URI")
	}

	schemeValid := false

	for _, validScheme := range allowedURISchemes {
		if u.Scheme() == validScheme {
			schemeValid = true

			break
		}
	}

	if !schemeValid {
		return errs.New(fmt.Sprintf("invalid URI scheme: %s, valid schemes: %s",
			u.Scheme(),
			strings.Join(allowedURISchemes, ", ")),
		)
	}

	return nil
}

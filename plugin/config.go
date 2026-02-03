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
	"strings"

	"golang.zabbix.com/plugin/mongodb/plugin/handlers"
	"golang.zabbix.com/sdk/conf"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/plugin"
	"golang.zabbix.com/sdk/uri"
)

// Session holds config information either for default or session.
type Session struct {
	URI            string `conf:"name=Uri,optional"`
	Password       string `conf:"optional"`
	User           string `conf:"optional"`
	Direct         string `conf:"optional,default=false,enum=true;false'"`
	AuthMechanism  string `conf:"optional,enum=SCRAM-SHA-1;SCRAM-SHA-256;MONGODB-X509"`
	AuthSource     string `conf:"optional"`
	ReplicaSet     string `conf:"optional"`
	ReadPreference string `conf:"optional,enum=PrimaryMode;PrimaryPreferredMode;SecondaryMode;SecondaryPreferredMode;NearestMode"` //nolint:lll //tag cannot be split.

	TLSConnect  string `conf:"name=TLSConnect,optional,enum=required;verify_ca;verify_full"`
	TLSCAFile   string `conf:"name=TLSCAFile,optional"`
	TLSCertFile string `conf:"name=TLSCertFile,optional"`
	TLSKeyFile  string `conf:"name=TLSKeyFile,optional"`
}

type PluginOptions struct {
	System plugin.SystemOptions `conf:"optional"` //nolint:staticcheck
	// Timeout is the amount of time to wait for a server to respond when
	// first connecting and on follow up operations in the session.
	Timeout int `conf:"optional,range=1:30"`

	// KeepAlive is a time to wait before unused connections will be closed.
	KeepAlive int `conf:"optional,range=60:900,default=60"`

	// Sessions stores pre-defined named sets of connections settings.
	Sessions map[string]Session `conf:"optional"`

	// Default stores default connection parameter values from configuration file
	Default Session `conf:"optional"`
}

// Configure implements the Configurator interface.
// Initializes configuration structures.
func (p *Plugin) Configure(global *plugin.GlobalOptions, options any) {
	if err := conf.UnmarshalStrict(options, &p.options); err != nil {
		p.Errf("cannot unmarshal configuration options: %s", err)
	}

	if p.options.Timeout == 0 {
		p.options.Timeout = global.Timeout
	}
}

// Validate implements the Configurator interface.
// Returns an error if validation of a plugin's configuration is failed.
func (*Plugin) Validate(options any) error {
	var opts PluginOptions

	err := conf.UnmarshalStrict(options, &opts)
	if err != nil {
		return err
	}

	for sessionName := range opts.Sessions {
		s := opts.Sessions[sessionName]

		err = s.validate()
		if err != nil {
			return errs.Wrapf(err, "invalid session `%s`", sessionName)
		}
	}

	err = opts.Default.validate()
	if err != nil {
		return errs.Wrap(err, "invalid default")
	}

	return nil
}

func (s *Session) validate() error {
	if s.Direct == "true" {
		if s.ReplicaSet != "" ||
			s.ReadPreference != "" {
			return errs.New("cannot use direct connection in conjunction with ReplicaSet or ReadPreference")
		}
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

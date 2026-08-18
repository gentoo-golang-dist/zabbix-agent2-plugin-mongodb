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
	"strconv"

	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"golang.zabbix.com/sdk/errs"
	"golang.zabbix.com/sdk/tlsconfig"
	"golang.zabbix.com/sdk/uri"
	"golang.zabbix.com/sdk/zbxerr"
)

type connKey struct {
	uri            uri.URI
	rawURI         string
	direct         bool
	authMechanism  string
	authSource     string
	replicaSet     string
	readPreference readpref.Mode

	tlsConnect string
	tlsCA      string
	tlsCert    string
	tlsKey     string
}

func newConnKey(u *uri.URI, params map[string]string) *connKey {
	tlsType := params[tlsConnectParam]
	if tlsType == "" || tlsType == disable {
		tlsType = string(tlsconfig.Disabled)
	}

	direct, err := strconv.ParseBool(params[directParam])
	if err != nil {
		direct = false
	}

	return &connKey{
		uri:            *u,
		rawURI:         params[uriParam],
		direct:         direct,
		authMechanism:  params[authMechanismParam],
		authSource:     resolveAuthSource(params),
		replicaSet:     params[replicaSetParam],
		readPreference: readPreferenceMode(params[readPreferenceParam]),

		tlsConnect: tlsType,
		tlsCA:      params[tlsCAParam],
		tlsCert:    params[tlsCertParam],
		tlsKey:     params[tlsKeyParam],
	}
}

func resolveAuthSource(params map[string]string) string {
	if isExternalAuthMechanism(params[authMechanismParam]) {
		return externalAuthSource
	}

	return params[authSourceParam]
}

func readPreferenceMode(value string) readpref.Mode {
	//nolint:revive // No default conversion is needed for current read preference values.
	switch value {
	case legacyPrimaryMode:
		value = currentPrimaryMode
	case legacyPrimaryPreferredMode:
		value = currentPrimaryPreferredMode
	case legacySecondaryMode:
		value = currentSecondaryMode
	case legacySecondaryPreferredMode:
		value = currentSecondaryPreferredMode
	case legacyNearestMode:
		value = currentNearestMode
	}

	mode, err := readpref.ModeFromString(value)
	if err != nil {
		return readpref.PrimaryMode
	}

	return mode
}

func (k *connKey) createTLS() (*tlsconfig.Details, error) {
	var (
		validateCA     = true
		validateClient = false
	)

	connectionType, err := tlsconfig.NewTLSConnectionType(k.tlsConnect)
	if err != nil {
		return nil, errs.Wrap(err, "failed to parse TLS connection type")
	}

	details := tlsconfig.NewDetails(
		"",
		k.rawURI,
		tlsconfig.WithTLSCaFile(k.tlsCA),
		tlsconfig.WithTLSCertFile(k.tlsCert),
		tlsconfig.WithTLSKeyFile(k.tlsKey),
		tlsconfig.WithTLSConnect(connectionType),
		tlsconfig.WithAllowedConnections(
			string(tlsconfig.Disabled),
			require,
			verifyCa,
			verifyFull,
		),
	)

	if k.tlsConnect == string(tlsconfig.Disabled) || k.tlsConnect == require {
		validateCA = false
	}

	if details.TLSKeyFile != "" || details.TLSCertFile != "" {
		validateClient = true
	}

	err = details.Validate(validateCA, validateClient, validateClient)
	if err != nil {
		return nil, errs.WrapConst(err, zbxerr.ErrorInvalidConfiguration)
	}

	return &details, nil
}

func (k *connKey) hasAuth() bool {
	if k.authMechanism != "" {
		return true
	}

	if k.uri.User() != "" {
		return true
	}

	return false
}

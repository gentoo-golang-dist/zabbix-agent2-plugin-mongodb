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

	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"golang.zabbix.com/plugin/mongodb/plugin/handlers"
	"golang.zabbix.com/sdk/uri"
)

func TestReadPreferenceMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		want  readpref.Mode
	}{
		{name: "legacy primary", value: legacyPrimaryMode, want: readpref.PrimaryMode},
		{name: "legacy primary preferred", value: legacyPrimaryPreferredMode, want: readpref.PrimaryPreferredMode},
		{name: "legacy secondary", value: legacySecondaryMode, want: readpref.SecondaryMode},
		{
			name:  "legacy secondary preferred",
			value: legacySecondaryPreferredMode,
			want:  readpref.SecondaryPreferredMode,
		},
		{name: "legacy nearest", value: legacyNearestMode, want: readpref.NearestMode},
		{name: "current primary", value: currentPrimaryMode, want: readpref.PrimaryMode},
		{name: "current primary preferred", value: currentPrimaryPreferredMode, want: readpref.PrimaryPreferredMode},
		{name: "current secondary", value: currentSecondaryMode, want: readpref.SecondaryMode},
		{
			name:  "current secondary preferred",
			value: currentSecondaryPreferredMode,
			want:  readpref.SecondaryPreferredMode,
		},
		{name: "current nearest", value: currentNearestMode, want: readpref.NearestMode},
		{name: "empty falls back to primary", want: readpref.PrimaryMode},
		{name: "invalid falls back to primary", value: "invalid", want: readpref.PrimaryMode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := readPreferenceMode(tt.value)
			if got != tt.want {
				t.Errorf("readPreferenceMode(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestResolveAuthSource(t *testing.T) {
	t.Parallel()

	const otherAuthSource = "users"

	tests := []struct {
		name   string
		params map[string]string
		want   string
	}{
		{
			name: "X509 replaces generic default",
			params: map[string]string{
				authMechanismParam: authMechanismX509,
				authSourceParam:    defaultAuthSource,
			},
			want: externalAuthSource,
		},
		{
			name: "X509 supplies external source",
			params: map[string]string{
				authMechanismParam: authMechanismX509,
			},
			want: externalAuthSource,
		},
		{
			name: "empty mechanism preserves source",
			params: map[string]string{
				authSourceParam: otherAuthSource,
			},
			want: otherAuthSource,
		},
		{
			name: "SCRAM preserves source",
			params: map[string]string{
				authMechanismParam: authMechanismScramSHA256,
				authSourceParam:    otherAuthSource,
			},
			want: otherAuthSource,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := resolveAuthSource(tt.params)
			if got != tt.want {
				t.Errorf("resolveAuthSource() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewConnKeyEquivalentParametersReuseCacheEntry(t *testing.T) {
	t.Parallel()

	const rawURI = "mongodb://localhost:27017"

	u, err := uri.New(rawURI, handlers.UriDefaults)
	if err != nil {
		t.Fatalf("failed to create test URI: %v", err)
	}

	params := map[string]string{
		uriParam:            rawURI,
		readPreferenceParam: "secondaryPreferred",
	}
	firstKey := newConnKey(u, params)
	connections := map[connKey]struct{}{
		*firstKey: {},
	}

	secondKey := newConnKey(u, params)

	_, found := connections[*secondKey]
	if !found {
		t.Fatal("equivalent connection parameters produced different cache keys")
	}
}

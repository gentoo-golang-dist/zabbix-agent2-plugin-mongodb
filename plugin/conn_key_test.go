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

	"golang.zabbix.com/plugin/mongodb/plugin/handlers"
	"golang.zabbix.com/sdk/uri"
)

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

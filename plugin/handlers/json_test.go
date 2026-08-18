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

package handlers

import (
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func assertJSONEqual(t *testing.T, got, want any) {
	t.Helper()

	if want == nil || got == nil {
		diff := cmp.Diff(want, got)
		if diff != "" {
			t.Errorf("JSON mismatch (-want +got):\n%s", diff)
		}

		return
	}

	gotString, ok := got.(string)
	if !ok {
		t.Fatalf("actual value has type %T, want string", got)
	}

	var gotJSON any

	err := json.Unmarshal([]byte(gotString), &gotJSON)
	if err != nil {
		t.Fatalf("failed to parse actual JSON: %s", err)
	}

	wantString, ok := want.(string)
	if !ok {
		t.Fatalf("expected value has type %T, want string", want)
	}

	var wantJSON any

	err = json.Unmarshal([]byte(wantString), &wantJSON)
	if err != nil {
		t.Fatalf("failed to parse expected JSON: %s", err)
	}

	diff := cmp.Diff(wantJSON, gotJSON)
	if diff != "" {
		t.Errorf("JSON mismatch (-want +got):\n%s", diff)
	}
}

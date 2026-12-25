// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRewriteCopiedLinks(t *testing.T) {
	r := &linkRewriter{
		copied: CopiedItems{
			Attachments: map[AttachmentRef]AttachmentRef{{TaskID: 1, AttachmentID: 1}: {TaskID: 20, AttachmentID: 30}},
			Tasks:       map[int64]int64{1: 20},
			Projects:    map[int64]int64{2: 40},
			Views:       map[int64]int64{9: 90},
		},
		roots: []string{"https://x/sub"},
	}

	for text, expected := range map[string]string{
		`src="https://x/sub/api/v2/tasks/1/attachments/1"`: `src="https://x/sub/api/v2/tasks/20/attachments/30"`,
		`src="/api/v1/tasks/1/attachments/1"`:              `src="/api/v1/tasks/20/attachments/30"`,
		`href="https://x/sub/tasks/1#comment-3"`:           `href="https://x/sub/tasks/20#comment-3"`,
		`href="https://x/sub/projects/2/9"`:                `href="https://x/sub/projects/40/90"`,
		`href="https://x/sub/projects/2/-1"`:               `href="https://x/sub/projects/40/-1"`,
		// not copied, or somewhere else
		`https://x/sub/api/v1/tasks/1/attachments/12`: `https://x/sub/api/v1/tasks/1/attachments/12`,
		`https://x/sub/tasks/11`:                      `https://x/sub/tasks/11`,
		`https://example.com/tasks/1`:                 `https://example.com/tasks/1`,
		`https://x/sub/other/tasks/1`:                 `https://x/sub/other/tasks/1`,
	} {
		assert.Equal(t, expected, r.rewrite(text), text)
	}

	// an import learns the other instance from its attachments
	r.newRoot = "https://new"
	r.addRoots(`<img src="http://old:3456/api/v2/tasks/1/attachments/1">`)
	assert.Equal(t, `https://new/tasks/20 https://new/api/v2/tasks/20/attachments/30`,
		r.rewrite(`http://old:3456/tasks/1 http://old:3456/api/v2/tasks/1/attachments/1`))
}

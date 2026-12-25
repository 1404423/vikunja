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
	"regexp"
	"slices"
	"strconv"
	"strings"

	"code.vikunja.io/api/pkg/config"

	"xorm.io/xorm"
)

// AttachmentRef identifies an attachment the way its URL does.
type AttachmentRef struct {
	TaskID       int64
	AttachmentID int64
}

// CopiedItems maps the ids of the originals to the ids of their copies.
type CopiedItems struct {
	Attachments map[AttachmentRef]AttachmentRef
	Tasks       map[int64]int64
	Projects    map[int64]int64
	Views       map[int64]int64
}

var (
	// The groups are the root of the instance (empty for a relative URL), the
	// API path, the task id and the attachment id.
	attachmentURL = regexp.MustCompile(`(https?://[^\s"'<>()?#]*?)?(/api/v[12]/tasks/)(\d+)/attachments/(\d+)`)
	// The groups are the root, "tasks" or "projects", the id and the view id.
	pageURL = regexp.MustCompile(`(https?://[^\s"'<>()?#]*?)/(tasks|projects)/(\d+)(/\d+)?`)
)

func publicRoot() string {
	return strings.TrimRight(config.ServicePublicURL.GetString(), "/")
}

func parseID(s string) int64 {
	id, _ := strconv.ParseInt(s, 10, 64)
	return id
}

type linkRewriter struct {
	copied CopiedItems
	// roots of the URLs of tasks and projects which point to the originals
	roots []string
	// newRoot replaces the root of attachment and page URLs, for copies which
	// may come from another instance
	newRoot string
}

// addRoots learns the address of the instance the originals are on from the
// URLs of the copied attachments.
func (r *linkRewriter) addRoots(text string) {
	for _, parts := range attachmentURL.FindAllStringSubmatch(text, -1) {
		_, copied := r.copied.Attachments[AttachmentRef{TaskID: parseID(parts[3]), AttachmentID: parseID(parts[4])}]
		if copied && parts[1] != "" {
			r.roots = append(r.roots, parts[1])
		}
	}
}

func (r *linkRewriter) rewrite(text string) string {
	text = attachmentURL.ReplaceAllStringFunc(text, func(match string) string {
		parts := attachmentURL.FindStringSubmatch(match)
		copied, has := r.copied.Attachments[AttachmentRef{TaskID: parseID(parts[3]), AttachmentID: parseID(parts[4])}]
		if !has {
			return match
		}
		root := parts[1]
		if r.newRoot != "" {
			root = r.newRoot
		}
		return root + parts[2] + strconv.FormatInt(copied.TaskID, 10) + "/attachments/" + strconv.FormatInt(copied.AttachmentID, 10)
	})

	return pageURL.ReplaceAllStringFunc(text, func(match string) string {
		parts := pageURL.FindStringSubmatch(match)
		root, kind := parts[1], parts[2]
		// Any site can have a /tasks/1, so only links to the originals' instance count
		if !slices.Contains(r.roots, root) {
			return match
		}
		ids := r.copied.Tasks
		if kind == "projects" {
			ids = r.copied.Projects
		}
		id, has := ids[parseID(parts[3])]
		if !has {
			return match
		}
		view := parts[4]
		if kind == "projects" && view != "" {
			if newView, has := r.copied.Views[parseID(view[1:])]; has {
				view = "/" + strconv.FormatInt(newView, 10)
			}
		}
		if r.newRoot != "" {
			root = r.newRoot
		}
		return root + "/" + kind + "/" + strconv.FormatInt(id, 10) + view
	})
}

// RewriteCopiedLinks points the links and images in the descriptions and
// comments of copied tasks to the copies instead of the originals. Links to
// anything which was not copied stay as they are. With fromImport the originals
// may be on another instance.
func RewriteCopiedLinks(s *xorm.Session, taskIDs []int64, copied CopiedItems, fromImport bool) error {
	if len(taskIDs) == 0 {
		return nil
	}

	tasks := []*Task{}
	if err := s.In("id", taskIDs).Cols("id", "description").Find(&tasks); err != nil {
		return err
	}
	comments := []*TaskComment{}
	if err := s.In("task_id", taskIDs).Find(&comments); err != nil {
		return err
	}

	r := &linkRewriter{copied: copied}
	if root := publicRoot(); root != "" {
		r.roots = []string{root}
	}
	if fromImport {
		r.newRoot = publicRoot()
		for _, t := range tasks {
			r.addRoots(t.Description)
		}
		for _, c := range comments {
			r.addRoots(c.Comment)
		}
	}

	for _, t := range tasks {
		description := r.rewrite(t.Description)
		if description == t.Description {
			continue
		}
		if _, err := s.ID(t.ID).Cols("description").Update(&Task{Description: description}); err != nil {
			return err
		}
	}
	for _, c := range comments {
		comment := r.rewrite(c.Comment)
		if comment == c.Comment {
			continue
		}
		// NoAutoTime: rewriting a link is not an edit of the comment
		if _, err := s.ID(c.ID).Cols("comment").NoAutoTime().Update(&TaskComment{Comment: comment}); err != nil {
			return err
		}
	}
	return nil
}

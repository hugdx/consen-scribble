package main

import (
	"fmt"
)

var vietnamese bool

// tr translates a UI text; the English text is the key.
func tr(s string) string {
	if v, ok := vi[s]; ok && vietnamese {
		return v
	}
	return s
}

func trf(s string, args ...any) string { return fmt.Sprintf(tr(s), args...) }

var vi = map[string]string{
	// general
	"Cancel":                             "Hủy",
	"Close":                              "Đóng",
	"Name":                               "Tên",
	"Copy":                               "Copy",
	"Select all":                         "Chọn tất cả",
	"Loading…":                           "Đang tải…",
	"Refresh":                            "Làm mới",
	"Another operation is still running": "Một thao tác khác vẫn đang chạy",
	"%s: cancelled":                      "%s: đã hủy",
	"%s: done":                           "%s: xong",
	"Stopped by conflicts in:\n%s\n\nResolve them, stage the files, then continue.": "Dừng vì có xung đột ở:\n%s\n\nHãy giải quyết, stage các tệp rồi tiếp tục.",
	"Git asks for credentials":      "Git yêu cầu xác thực",
	"Remember until the app closes": "Nhớ đến khi đóng ứng dụng",
	"Wrong passphrase.":             "Sai passphrase.",

	// repositories
	"Open":                     "Mở",
	"Open repository":          "Mở repository",
	"Open another repository…": "Mở repository khác…",
	"Folder":                   "Thư mục",
	"Recent repositories":      "Repository gần đây",
	"No recent repositories":   "Chưa có repository nào",
	"Remove from list":         "Xóa khỏi danh sách",

	// history
	"History":                "Lịch sử",
	"detached at %s":         "detached tại %s",
	"%d commits":             "%d commit",
	"%d commits, more below": "%d commit, còn nữa",
	"Search messages, or author:name (Enter)": "Tìm trong message, hoặc author:tên (Enter)",
	"Clear":                "Xóa",
	"No commits":           "Không có commit",
	"No file selected":     "Chưa chọn tệp",
	"No changes":           "Không có thay đổi",
	"Binary file: %s":      "Tệp nhị phân: %s",
	"Copy path":            "Copy đường dẫn",
	"Copy hash":            "Copy hash",
	"Copy message":         "Copy message",
	"Checkout this commit": "Checkout commit này",
	"This detaches HEAD: new commits will not belong to any branch.": "HEAD sẽ bị detach: commit mới sẽ không thuộc branch nào.",
	"Create branch here…":              "Tạo branch tại đây…",
	"Create tag here…":                 "Tạo tag tại đây…",
	"Create tag":                       "Tạo tag",
	"Message (empty: lightweight tag)": "Message (để trống: lightweight tag)",
	"Create a commit that undoes %s?":  "Tạo commit đảo ngược %s?",
	"Reset %s to here (soft)":          "Reset %s về đây (soft)",
	"Reset %s to here (mixed)":         "Reset %s về đây (mixed)",
	"Reset %s to here (hard)…":         "Reset %s về đây (hard)…",
	"All uncommitted changes to tracked files will be lost. This cannot be undone.": "Mọi thay đổi chưa commit của tệp đang theo dõi sẽ mất. Không thể hoàn tác.",

	// branches, tags, stashes
	"Local branches":                     "Branch local",
	"Remote branches":                    "Branch remote",
	"Tags":                               "Tag",
	"Stashes":                            "Stash",
	"Copy name":                          "Copy tên",
	"Create branch":                      "Tạo branch",
	"Check out after creating":           "Checkout sau khi tạo",
	"Merge into %s":                      "Merge vào %s",
	"Rename…":                            "Đổi tên…",
	"Rename branch":                      "Đổi tên branch",
	"Delete…":                            "Xóa…",
	"Delete":                             "Xóa",
	"Delete branch":                      "Xóa branch",
	"Delete tag":                         "Xóa tag",
	"Delete %s?":                         "Xóa %s?",
	"Force (also when it is not merged)": "Bắt buộc (kể cả khi chưa merge)",
	"Create stash":                       "Tạo stash",
	"Message":                            "Message",
	"Include untracked files":            "Gồm cả tệp chưa theo dõi",

	// remotes
	"Pull (fast-forward only)": "Pull (chỉ fast-forward)",
	"Push tags":                "Push tag",
	"This overwrites %s on the remote if nobody else has pushed to it.": "Thao tác này ghi đè %s trên remote nếu chưa có ai khác push lên.",
	"Push new branch": "Push branch mới",
	"%s has no upstream. Push it to %s and track it?": "%s chưa có upstream. Push lên %s và theo dõi nó?",
	"There is no remote to push to.":                  "Không có remote để push.",
	"You are not on a branch.":                        "Bạn không ở trên branch nào.",

	// commit tab
	"Changes (%d)":       "Thay đổi (%d)",
	"Staged (%d)":        "Đã stage (%d)",
	"Stage all":          "Stage hết",
	"Unstage all":        "Unstage hết",
	"Discard changes…":   "Bỏ thay đổi…",
	"Discard changes":    "Bỏ thay đổi",
	"Discard":            "Bỏ thay đổi",
	"Commit message":     "Message của commit",
	"Amend last commit":  "Sửa commit cuối (amend)",
	"Nothing is staged.": "Chưa stage gì.",
	"These changes will be lost. Untracked files will be deleted. This cannot be undone.\n\n%s": "Các thay đổi này sẽ mất. Tệp chưa theo dõi sẽ bị xóa. Không thể hoàn tác.\n\n%s",
	"Enter a commit message.": "Hãy nhập message.",

	// operation in progress
	"Merge in progress":       "Đang merge",
	"Rebase in progress":      "Đang rebase",
	"Cherry-pick in progress": "Đang cherry-pick",
	"Revert in progress":      "Đang revert",
	"Patch apply in progress": "Đang áp patch",
	"Continue":                "Tiếp tục",
	"Skip":                    "Bỏ qua",
	"Abort":                   "Hủy thao tác",
	"The branch returns to where it was before. Conflict resolutions made so far are lost.": "Branch trở về trạng thái trước đó. Các xung đột đã giải quyết sẽ mất.",
}
